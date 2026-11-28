package main

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type settings struct {
	mode                 string
	version              string
	commit               string
	defaultNightly       bool
	nightlyBaseVersion   string
	nightlyDate          string
	nightlyFallback      string
	fetchTags            bool
	allowExistingNightly bool
}

var commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

func main() {
	if err := run(os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}

func run(stdout, stderr io.Writer) error {
	printTimeInfo(stderr)

	cfg, err := readSettings()
	if err != nil {
		return err
	}

	switch cfg.mode {
	case modeParse:
		repo := repositoryForParse(cfg)
		if repo != nil && cfg.fetchTags {
			if err := repo.FetchTags(); err != nil {
				_, _ = fmt.Fprintln(stderr, "提示：拉取远端 tag 失败，继续使用本地 tag 推导 nightly；离线使用可设置 fetch_tags=false")
			}
		}
		version, err := resolveVersion(cfg.version, ResolveOptions{
			NightlyBaseVersion: cfg.nightlyBaseVersion,
			NightlyDate:        cfg.nightlyDate,
			NightlyFallback:    cfg.nightlyFallback,
		}, repo)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintln(stdout, version.PreNote); err != nil {
			return fmt.Errorf("写入解析结果失败: %w", err)
		}
		outputs := map[string]string{
			"tag":          version.Tag,
			"version":      version.Bare,
			"prerelease":   strconv.FormatBool(version.Prerelease),
			"version_type": version.VersionType,
			"channel":      version.Channel,
			"version_base": version.VersionBase,
			"version_pkg":  version.VersionPkg,
			"pre_note":     version.PreNote,
			"commit":       normalizeCommit(cfg.commit),
		}
		if version.NightlyBase != "" {
			outputs["nightly_base"] = version.NightlyBase
		}
		headRepo := newGitRepository()
		if head, err := headRepo.HeadCommit(); err == nil && head != "" {
			outputs["head_commit"] = head
			outputs["commit_full"] = head
			if short, err := headRepo.HeadCommitShort(); err == nil && short != "" {
				outputs["commit_short"] = short
			}
		}
		return writeOutputs(outputs)

	case modeValidate:
		result, err := validateVersion(cfg.version, ValidateOptions{
			FetchTags:            cfg.fetchTags,
			AllowExistingNightly: cfg.allowExistingNightly,
		}, newGitRepository(), stderr)
		if err != nil {
			return err
		}
		message := fmt.Sprintf("版本号: %s\n", result.Tag)
		if result.TagExists {
			message += fmt.Sprintf("校验通过：tag %s 已存在（%s），符合覆盖策略\n", result.Tag, result.TagCommit)
		} else {
			message += fmt.Sprintf("校验通过：tag %s 不存在，可以发布\n", result.Tag)
		}
		if result.Prerelease {
			message += "校验通过：预发布版本，跳过正式版新旧比较\n"
		} else if result.LatestStable == "" {
			message += "校验通过：本地没有可比较的正式版 tag\n"
		} else {
			message += fmt.Sprintf("校验通过：比上一个正式版 %s 新\n", result.LatestStable)
		}
		if _, err := fmt.Fprintln(stdout, strings.TrimSuffix(message, "\n")); err != nil {
			return fmt.Errorf("写入校验结果失败: %w", err)
		}
		return writeOutputs(map[string]string{
			"validated":     "true",
			"tag":           result.Tag,
			"prerelease":    strconv.FormatBool(result.Prerelease),
			"tag_exists":    strconv.FormatBool(result.TagExists),
			"latest_stable": result.LatestStable,
			"tag_commit":    result.TagCommit,
			"head_commit":   result.HeadCommit,
		})
	default:
		return fmt.Errorf("INPUT_MODE 必须是 parse / validate，当前值: %q", cfg.mode)
	}
}

func readSettings() (settings, error) {
	cfg := settings{
		mode:               getEnv("INPUT_MODE", ""),
		version:            os.Getenv("INPUT_VERSION"),
		commit:             os.Getenv("INPUT_COMMIT"),
		nightlyBaseVersion: os.Getenv("INPUT_NIGHTLY_BASE_VERSION"),
		nightlyDate:        os.Getenv("INPUT_NIGHTLY_DATE"),
		nightlyFallback:    getEnv("INPUT_NIGHTLY_FALLBACK", "zero"),
	}
	defaultNightly, err := parseBoolEnv("INPUT_DEFAULT_NIGHTLY", false)
	if err != nil {
		return settings{}, err
	}
	cfg.defaultNightly = defaultNightly

	var errs []string
	if cfg.mode != modeParse && cfg.mode != modeValidate {
		errs = append(errs, fmt.Sprintf("INPUT_MODE 必须是 parse / validate，当前值: %q", cfg.mode))
	}
	if cfg.mode == modeParse && normalizeVersionInput(cfg.version) == "" && cfg.defaultNightly {
		cfg.version = "nightly"
	}
	if normalizeVersionInput(cfg.version) == "" {
		errs = append(errs, "缺少必要环境变量 INPUT_VERSION")
	}
	switch cfg.nightlyFallback {
	case "zero", "prerelease", "prerelease_bump", "prerelease_or_zero", "error":
	default:
		errs = append(errs, fmt.Sprintf("INPUT_NIGHTLY_FALLBACK 必须是 zero / prerelease / prerelease_bump / prerelease_or_zero / error，当前值: %q", cfg.nightlyFallback))
	}

	fetchTags, err := parseBoolEnv("INPUT_FETCH_TAGS", true)
	if err != nil {
		errs = append(errs, err.Error())
	}
	allowExistingNightly, err := parseBoolEnv("INPUT_ALLOW_EXISTING_NIGHTLY", false)
	if err != nil {
		errs = append(errs, err.Error())
	}
	cfg.fetchTags = fetchTags
	cfg.allowExistingNightly = allowExistingNightly

	if len(errs) > 0 {
		return settings{}, fmt.Errorf("参数校验失败:\n  - %s", strings.Join(errs, "\n  - "))
	}
	return cfg, nil
}

func normalizeCommit(commit string) string {
	commit = strings.TrimSpace(commit)
	if !commitPattern.MatchString(commit) {
		return ""
	}
	return commit
}

func repositoryForParse(cfg settings) repository {
	if !isNightlyKeyword(normalizeVersionInput(cfg.version)) || cfg.nightlyBaseVersion != "" {
		return nil
	}
	return newGitRepository()
}

func writeOutputs(outputs map[string]string) (err error) {
	path := os.Getenv("GITHUB_OUTPUT")
	if path == "" {
		return fmt.Errorf("缺少 GITHUB_OUTPUT，无法传递 Action 输出")
	}
	keys := make([]string, 0, len(outputs))
	for key := range outputs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if strings.ContainsAny(outputs[key], "\r\n") {
			return fmt.Errorf("输出 %s 包含换行，无法通过 GITHUB_OUTPUT 传递", key)
		}
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600) // #nosec G304,G703 -- GITHUB_OUTPUT 由 GitHub Actions 注入，仅用于写入步骤输出。
	if err != nil {
		return fmt.Errorf("打开 GITHUB_OUTPUT 失败: %w", err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("关闭 GITHUB_OUTPUT 失败: %w", closeErr)
		}
	}()
	for _, key := range keys {
		if _, err := fmt.Fprintf(file, "%s=%s\n", key, outputs[key]); err != nil {
			return fmt.Errorf("写入输出 %s 失败: %w", key, err)
		}
	}
	return nil
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func parseBoolEnv(key string, fallback bool) (bool, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s 必须是布尔值，当前值: %q", key, value)
	}
	return parsed, nil
}
