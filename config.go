package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/dtapps/release-version-action/pkg/version"
	"gopkg.in/yaml.v3"
)

const (
	modeParse          = "parse"
	modeParsePrefix    = "parse-prefix"
	modeValidate       = "validate"
	modeValidatePrefix = "validate-prefix"
)

const defaultConfigPath = ".github/release-version.yml"

// defaultConfigPaths 是未传 config_file 时依次探测的默认配置文件；只支持 yml / yaml。
var defaultConfigPaths = []string{defaultConfigPath, ".github/release-version.yaml"}

var commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

// settings 是合并优先级后得到的 Action 输入参数。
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
	configFile           string
	configLoaded         bool
}

// configKeys 是配置文件允许的键名，用于环境变量合并；mode 不在其中，只能来自 with 参数。
var configKeys = map[string]bool{
	"version":                true,
	"commit":                 true,
	"default_nightly":        true,
	"nightly_base_version":   true,
	"nightly_date":           true,
	"nightly_fallback":       true,
	"fetch_tags":             true,
	"allow_existing_nightly": true,
}

// fileSettings 是配置文件（含 parse/validate 分段）支持的键。
type fileSettings struct {
	Version              string `yaml:"version"`
	Commit               string `yaml:"commit"`
	DefaultNightly       *bool  `yaml:"default_nightly"`
	NightlyBaseVersion   string `yaml:"nightly_base_version"`
	NightlyDate          string `yaml:"nightly_date"`
	NightlyFallback      string `yaml:"nightly_fallback"`
	FetchTags            *bool  `yaml:"fetch_tags"`
	AllowExistingNightly *bool  `yaml:"allow_existing_nightly"`
}

// fileConfig 分全局段与 parse/validate 两个分段；fileSettings 不含分段键，嵌套分段会被拒绝。
type fileConfig struct {
	fileSettings `yaml:",inline"`
	Parse        *fileSettings `yaml:"parse"`
	Validate     *fileSettings `yaml:"validate"`
}

// section 返回与运行模式对应的分段；前缀模式沿用 parse/validate 分段，mode 无效时返回 nil。
func (c fileConfig) section(mode string) *fileSettings {
	switch mode {
	case modeParse, modeParsePrefix:
		return c.Parse
	case modeValidate, modeValidatePrefix:
		return c.Validate
	}
	return nil
}

// loadConfigFile 读取并解析配置文件；文件不存在时 ok=false，不算错误。
// 未知键、嵌套分段或非法类型都会报错；解析成功后按 mode 挑出对应分段。
func loadConfigFile(path, mode string) (fileConfig, *fileSettings, bool, error) {
	data, err := os.ReadFile(path) // #nosec G304 G703 -- 路径来自 with 参数 config_file，读取配置文件本就需要调用方指定路径；解析器只接受白名单键。
	if errors.Is(err, fs.ErrNotExist) {
		return fileConfig{}, nil, false, nil
	}
	if err != nil {
		return fileConfig{}, nil, false, fmt.Errorf("读取配置文件 %s 失败: %w", path, err)
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	var config fileConfig
	if err := decoder.Decode(&config); err != nil && !errors.Is(err, io.EOF) {
		return fileConfig{}, nil, false, fmt.Errorf(
			"配置文件 %s 解析失败（只允许 version、commit、default_nightly、nightly_base_version、nightly_date、nightly_fallback、fetch_tags、allow_existing_nightly 顶层键及 parse/validate 分段）: %w",
			path, err,
		)
	}
	return config, config.section(mode), true, nil
}

// resolveSettings 按「默认值 < 配置文件全局段 < 配置文件 mode 分段 < with 参数环境变量」合并出字符串配置。
// 返回的 map 只包含 configKeys 中的键；loaded 表示配置文件是否成功读取。
func resolveSettings(mode, configFile string) (map[string]string, bool, []string) {
	resolved := map[string]string{
		"version":                "",
		"commit":                 "",
		"default_nightly":        "false",
		"nightly_base_version":   "",
		"nightly_date":           "",
		"nightly_fallback":       "zero",
		"fetch_tags":             "true",
		"allow_existing_nightly": "false",
	}
	var errs []string
	loaded := false

	config, section, ok, err := loadConfigFile(configFile, mode)
	if err != nil {
		errs = append(errs, err.Error())
	}
	if ok {
		loaded = true
		applyFileSettings(resolved, config.fileSettings)
		if section != nil {
			applyFileSettings(resolved, *section)
		}
	}

	for key := range configKeys {
		if value := os.Getenv("INPUT_" + strings.ToUpper(key)); value != "" {
			resolved[key] = value
		}
	}
	return resolved, loaded, errs
}

// applyFileSettings 把配置文件段落写入合并结果；字符串字段仅在非空时覆盖，布尔字段仅在显式给出时覆盖。
func applyFileSettings(resolved map[string]string, s fileSettings) {
	if s.Version != "" {
		resolved["version"] = s.Version
	}
	if s.Commit != "" {
		resolved["commit"] = s.Commit
	}
	if s.NightlyBaseVersion != "" {
		resolved["nightly_base_version"] = s.NightlyBaseVersion
	}
	if s.NightlyDate != "" {
		resolved["nightly_date"] = s.NightlyDate
	}
	if s.NightlyFallback != "" {
		resolved["nightly_fallback"] = s.NightlyFallback
	}
	if s.DefaultNightly != nil {
		resolved["default_nightly"] = strconv.FormatBool(*s.DefaultNightly)
	}
	if s.FetchTags != nil {
		resolved["fetch_tags"] = strconv.FormatBool(*s.FetchTags)
	}
	if s.AllowExistingNightly != nil {
		resolved["allow_existing_nightly"] = strconv.FormatBool(*s.AllowExistingNightly)
	}
}

// isYAMLConfigPath 判断配置文件路径的扩展名是否为支持的 .yml / .yaml。
func isYAMLConfigPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".yml", ".yaml":
		return true
	}
	return false
}

// resolveConfigPath 决定要加载的配置文件：显式传入时原样使用，未传入时按默认顺序取第一个存在的默认配置。
func resolveConfigPath(input string) string {
	if input != "" {
		return input
	}
	for _, path := range defaultConfigPaths {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return defaultConfigPath
}

// readSettings 读取并校验 Action 输入；校验失败时聚合所有错误一次性返回。
func readSettings() (settings, error) {
	var errs []string

	mode := os.Getenv("INPUT_MODE")
	switch mode {
	case modeParse, modeParsePrefix, modeValidate, modeValidatePrefix:
	default:
		errs = append(errs, fmt.Sprintf("INPUT_MODE 必须是 parse / parse-prefix / validate / validate-prefix，当前值: %q", mode))
	}

	inputConfigFile := strings.TrimSpace(os.Getenv("INPUT_CONFIG_FILE"))
	if inputConfigFile != "" && !isYAMLConfigPath(inputConfigFile) {
		errs = append(errs, fmt.Sprintf("INPUT_CONFIG_FILE 只支持 .yml / .yaml，当前值: %q", inputConfigFile))
	}
	configFile := resolveConfigPath(inputConfigFile)
	resolved, configLoaded, configErrs := resolveSettings(mode, configFile)
	errs = append(errs, configErrs...)

	cfg := settings{
		mode:               mode,
		version:            resolved["version"],
		commit:             resolved["commit"],
		nightlyBaseVersion: resolved["nightly_base_version"],
		nightlyDate:        resolved["nightly_date"],
		nightlyFallback:    resolved["nightly_fallback"],
		configFile:         configFile,
		configLoaded:       configLoaded,
	}
	cfg.defaultNightly = boolSetting(resolved, "default_nightly", &errs)
	cfg.fetchTags = boolSetting(resolved, "fetch_tags", &errs)
	cfg.allowExistingNightly = boolSetting(resolved, "allow_existing_nightly", &errs)

	if strings.TrimSpace(cfg.version) == "" {
		switch {
		case mode == modeParsePrefix || mode == modeValidatePrefix:
			errs = append(errs, "前缀模式需要 version，例如 lib-v1.2.3")
		case cfg.defaultNightly:
			cfg.version = "nightly"
		default:
			cfg.version = version.FormatTimestampVersion(time.Now())
		}
	}
	switch cfg.nightlyFallback {
	case "zero", "prerelease", "prerelease_bump", "prerelease_or_zero", "error":
	default:
		errs = append(errs, fmt.Sprintf("INPUT_NIGHTLY_FALLBACK / 配置文件 nightly_fallback 必须是 zero / prerelease / prerelease_bump / prerelease_or_zero / error，当前值: %q", cfg.nightlyFallback))
	}

	if len(errs) > 0 {
		return settings{}, fmt.Errorf("参数校验失败:\n  - %s", strings.Join(errs, "\n  - "))
	}
	return cfg, nil
}

// boolSetting 解析合并后的布尔配置；失败时把错误写入 errs 并返回 false。
func boolSetting(resolved map[string]string, key string, errs *[]string) bool {
	parsed, err := strconv.ParseBool(resolved[key])
	if err != nil {
		*errs = append(*errs, fmt.Sprintf("INPUT_%s / 配置文件 %s 必须是布尔值，当前值: %q", strings.ToUpper(key), key, resolved[key]))
		return false
	}
	return parsed
}

// printSettings 在开始执行前打印解析后的输入参数，便于排查流水线配置。
func printSettings(w io.Writer, cfg settings) {
	_, _ = fmt.Fprintln(w, "输入参数:")
	_, _ = fmt.Fprintf(w, "  mode=%s（运行模式）\n", cfg.mode)
	_, _ = fmt.Fprintf(w, "  version=%s（版本号，空版本会显示为解析后的默认值）\n", cfg.version)
	_, _ = fmt.Fprintf(w, "  commit=%s（指定提交）\n", cfg.commit)
	_, _ = fmt.Fprintf(w, "  default_nightly=%t（空版本是否推导 nightly）\n", cfg.defaultNightly)
	_, _ = fmt.Fprintf(w, "  nightly_base_version=%s（nightly 基版本）\n", cfg.nightlyBaseVersion)
	_, _ = fmt.Fprintf(w, "  nightly_date=%s（nightly 日期）\n", cfg.nightlyDate)
	_, _ = fmt.Fprintf(w, "  nightly_fallback=%s（缺少正式版 Tag 时的回退策略）\n", cfg.nightlyFallback)
	_, _ = fmt.Fprintf(w, "  fetch_tags=%t（是否拉取 Tag）\n", cfg.fetchTags)
	_, _ = fmt.Fprintf(w, "  allow_existing_nightly=%t（是否允许同名 nightly Tag 已存在）\n", cfg.allowExistingNightly)
	configState := "未找到，使用默认值"
	if cfg.configLoaded {
		configState = "已加载"
	}
	_, _ = fmt.Fprintf(w, "  config_file=%s（配置文件，%s）\n", cfg.configFile, configState)
}

// normalizeCommit 只接受 40 位小写十六进制 SHA，其他值输出空字符串。
func normalizeCommit(commit string) string {
	commit = strings.TrimSpace(commit)
	if !commitPattern.MatchString(commit) {
		return ""
	}
	return commit
}
