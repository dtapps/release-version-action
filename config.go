package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const defaultConfigPath = ".github/release-version.yml"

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

// section 返回与运行模式对应的分段；mode 无效时返回 nil。
func (c fileConfig) section(mode string) *fileSettings {
	switch mode {
	case modeParse:
		return c.Parse
	case modeValidate:
		return c.Validate
	}
	return nil
}

// loadConfigFile 读取并解析配置文件；文件不存在时 ok=false，不算错误。
// 未知键、嵌套分段或非法类型都会报错；解析成功后按 mode 挑出对应分段。
func loadConfigFile(path, mode string) (fileConfig, *fileSettings, bool, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- 路径来自 with 参数 config_file，读取配置文件本就需要调用方指定路径；解析器只接受白名单键。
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
