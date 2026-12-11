package main

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dtapps/release-version-action/pkg/version"
)

func main() {
	if err := run(os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}

// run 是 Action 的入口编排：读取输入、调用 pkg/version，再写出步骤输出。
func run(stdout, stderr io.Writer) error {
	printTimeInfo(stderr)

	cfg, err := readSettings()
	if err != nil {
		return err
	}
	printSettings(stderr, cfg)

	switch cfg.mode {
	case modeParse, modeParsePrefix:
		return runParse(stdout, stderr, cfg)
	case modeValidate, modeValidatePrefix:
		return runValidate(stdout, stderr, cfg)
	default:
		return fmt.Errorf("INPUT_MODE 必须是 parse / parse-prefix / validate / validate-prefix，当前值: %q", cfg.mode)
	}
}

// runParse 解析版本号并写出 parse 模式的输出；parse-prefix 按「名称-版本」形式解析。
func runParse(stdout, stderr io.Writer, cfg settings) error {
	prefixed := cfg.mode == modeParsePrefix
	repo := repositoryForParse(cfg)
	if repo != nil && cfg.fetchTags {
		if err := repo.FetchTags(); err != nil {
			_, _ = fmt.Fprintln(stderr, "提示：拉取远端 tag 失败，继续使用本地 tag 推导 nightly；离线使用可设置 fetch_tags=false")
		}
	}
	var tags version.TagReader
	if repo != nil {
		tags = repo
	}
	resolveOpts := version.ResolveOptions{
		NightlyBaseVersion: cfg.nightlyBaseVersion,
		NightlyDate:        cfg.nightlyDate,
		NightlyFallback:    cfg.nightlyFallback,
	}
	var resolved version.Version
	var err error
	if prefixed {
		resolved, err = version.ResolveVersionPrefixed(cfg.version, resolveOpts, tags)
	} else {
		resolved, err = version.ResolveVersion(cfg.version, resolveOpts, tags)
	}
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(stdout, resolved.PreNote); err != nil {
		return fmt.Errorf("写入解析结果失败: %w", err)
	}
	return writeOutputs(parseOutputs(cfg, prefixed, resolved))
}

// parseOutputs 组装 parse 模式的步骤输出；读取 HEAD 失败时只省略对应字段。
func parseOutputs(cfg settings, prefixed bool, resolved version.Version) map[string]string {
	outputs := map[string]string{
		"tag":          resolved.Tag,
		"version":      resolved.Bare,
		"prerelease":   strconv.FormatBool(resolved.Prerelease),
		"version_type": resolved.VersionType,
		"channel":      resolved.Channel,
		"version_base": resolved.VersionBase,
		"version_pkg":  resolved.VersionPkg,
		"pre_note":     resolved.PreNote,
		"commit":       normalizeCommit(cfg.commit),
	}
	if prefixed {
		outputs["name"] = resolved.Name
	}
	if resolved.NightlyBase != "" {
		outputs["nightly_base"] = resolved.NightlyBase
	}
	headRepo := newGitRepository()
	if head, err := headRepo.HeadCommit(); err == nil && head != "" {
		outputs["head_commit"] = head
		outputs["commit_full"] = head
		if short, err := headRepo.HeadCommitShort(); err == nil && short != "" {
			outputs["commit_short"] = short
		}
	}
	return outputs
}

// runValidate 校验版本号与 Git Tag，并写出 validate 模式的输出；validate-prefix 按「名称-版本」形式校验。
func runValidate(stdout, stderr io.Writer, cfg settings) error {
	result, err := version.ValidateVersion(cfg.version, version.ValidateOptions{
		FetchTags:            cfg.fetchTags,
		AllowExistingNightly: cfg.allowExistingNightly,
		Prefixed:             cfg.mode == modeValidatePrefix,
	}, newGitRepository(), stderr)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(stdout, validateMessage(result)); err != nil {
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
}

// validateMessage 组装校验通过后人读的说明文本。
func validateMessage(result version.ValidationResult) string {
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
	return strings.TrimSuffix(message, "\n")
}

// repositoryForParse 判断解析阶段是否需要读取 Git Tag；不需要时返回 nil。
// 前缀模式下的 lib-nightly 也走自动推导，且基版本只看同前缀 tag。
func repositoryForParse(cfg settings) *version.GitRepository {
	if cfg.nightlyBaseVersion != "" {
		return nil
	}
	if version.IsNightlyKeyword(cfg.version) {
		return newGitRepository()
	}
	if cfg.mode == modeParsePrefix && version.IsPrefixedNightlyKeyword(cfg.version) {
		return newGitRepository()
	}
	return nil
}

// newGitRepository 按 GITHUB_WORKSPACE 创建 Git 仓库读取器；未设置时使用当前目录。
func newGitRepository() *version.GitRepository {
	return version.NewGitRepository(os.Getenv("GITHUB_WORKSPACE"))
}

// printTimeInfo 打印当前时间和时区，便于核对 nightly 日期与时间戳版本号。
func printTimeInfo(w io.Writer) {
	location := version.LocalLocation()
	now := time.Now().In(location)
	_, _ = fmt.Fprintf(w, "当前时间: %s，时区: %s (%s)\n", now.Format(time.DateTime), location, now.Format("Z07:00"))
}

// writeOutputs 按 key 排序追加写入 GITHUB_OUTPUT，供后续步骤通过 outputs 读取。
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
