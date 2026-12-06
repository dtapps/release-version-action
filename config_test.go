package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeConfigFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "release-version.yml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}
	return path
}

func TestLoadConfigFile(t *testing.T) {
	path := writeConfigFile(t, `# 注释行
version: v1.2.3
commit: "0123456789abcdef0123456789abcdef01234567"
default_nightly: true
nightly_fallback: error # 行内注释
fetch_tags: false

parse:
  fetch_tags: false
  nightly_base_version: 1.2.9

validate:
  allow_existing_nightly: true
`)
	config, section, ok, err := loadConfigFile(path, modeParse)
	if err != nil {
		t.Fatalf("loadConfigFile() error = %v", err)
	}
	if !ok {
		t.Fatal("config file should be loaded")
	}
	if config.Version != "v1.2.3" || config.Commit != "0123456789abcdef0123456789abcdef01234567" {
		t.Fatalf("config = %+v", config)
	}
	if config.DefaultNightly == nil || !*config.DefaultNightly {
		t.Fatalf("default_nightly = %v", config.DefaultNightly)
	}
	if config.NightlyFallback != "error" {
		t.Fatalf("nightly_fallback = %q", config.NightlyFallback)
	}
	if config.FetchTags == nil || *config.FetchTags {
		t.Fatalf("fetch_tags = %v", config.FetchTags)
	}
	if section == nil || section.FetchTags == nil || *section.FetchTags || section.NightlyBaseVersion != "1.2.9" {
		t.Fatalf("parse section = %+v", section)
	}
	if config.Parse == nil || config.Parse.NightlyBaseVersion != "1.2.9" {
		t.Fatalf("parse section on config = %+v", config.Parse)
	}
	_, validateSection, _, err := loadConfigFile(path, modeValidate)
	if err != nil {
		t.Fatalf("loadConfigFile(validate) error = %v", err)
	}
	if validateSection == nil || validateSection.AllowExistingNightly == nil || !*validateSection.AllowExistingNightly {
		t.Fatalf("validate section = %+v", validateSection)
	}
}

func TestLoadConfigFileErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		data string
		want string
	}{
		{"unknown key", "foo: bar", "解析失败"},
		{"mode key", "mode: parse", "field mode"},
		{"workspace key", "workspace: /tmp", "解析失败"},
		{"bad line", "version\n", "解析失败"},
		{"nested section", "parse:\n  parse:\n    fetch_tags: true", "解析失败"},
		{"bad bool", "fetch_tags: maybe", "解析失败"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeConfigFile(t, tc.data)
			_, _, _, err := loadConfigFile(path, modeParse)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("loadConfigFile() error = %v, want contains %q", err, tc.want)
			}
		})
	}
}

func TestLoadConfigFileMissing(t *testing.T) {
	config, section, ok, err := loadConfigFile(filepath.Join(t.TempDir(), "absent.yml"), modeParse)
	if err != nil || ok || config != (fileConfig{}) || section != nil {
		t.Fatalf("loadConfigFile() = (%+v, %v, %v, %v)", config, section, ok, err)
	}
}

func TestLoadConfigFileEmpty(t *testing.T) {
	config, section, ok, err := loadConfigFile(writeConfigFile(t, "# 只有注释\n"), modeParse)
	if err != nil || !ok || config != (fileConfig{}) || section != nil {
		t.Fatalf("loadConfigFile() = (%+v, %v, %v, %v)", config, section, ok, err)
	}
}

func TestResolveSettingsPrecedence(t *testing.T) {
	clearActionEnv(t)
	t.Setenv("INPUT_MODE", "parse")
	configPath := writeConfigFile(t, `fetch_tags: false
version: v9.9.9

parse:
  version: v1.2.4
  nightly_fallback: error
`)
	t.Setenv("INPUT_CONFIG_FILE", configPath)

	resolved, loaded, errs := resolveSettings(modeParse, configPath)
	if len(errs) != 0 {
		t.Fatalf("resolveSettings() errs = %v", errs)
	}
	if !loaded {
		t.Fatal("config file should be loaded")
	}
	// mode 分段覆盖全局段
	if resolved["version"] != "v1.2.4" {
		t.Fatalf("mode section should override global, version = %q", resolved["version"])
	}
	if resolved["nightly_fallback"] != "error" {
		t.Fatalf("mode section value = %q", resolved["nightly_fallback"])
	}
	// 全局段覆盖默认值
	if resolved["fetch_tags"] != "false" {
		t.Fatalf("global should override defaults, fetch_tags = %q", resolved["fetch_tags"])
	}

	// 环境变量（with 参数）覆盖配置文件
	t.Setenv("INPUT_VERSION", "v8.8.8")
	t.Setenv("INPUT_FETCH_TAGS", "true")
	resolved, _, errs = resolveSettings(modeParse, configPath)
	if len(errs) != 0 {
		t.Fatalf("resolveSettings() errs = %v", errs)
	}
	if resolved["version"] != "v8.8.8" || resolved["fetch_tags"] != "true" {
		t.Fatalf("env should override config file, resolved = %v", resolved)
	}
}

func TestReadSettingsAppliesConfigFile(t *testing.T) {
	clearActionEnv(t)
	setupOutputFile(t)
	t.Setenv("INPUT_MODE", "parse")
	configPath := writeConfigFile(t, `fetch_tags: false

parse:
  version: v1.2.4
`)
	t.Setenv("INPUT_CONFIG_FILE", configPath)
	cfg, err := readSettings()
	if err != nil {
		t.Fatalf("readSettings() error = %v", err)
	}
	if cfg.version != "v1.2.4" || cfg.fetchTags {
		t.Fatalf("cfg = %+v", cfg)
	}
	if cfg.configFile != configPath || !cfg.configLoaded {
		t.Fatalf("cfg.configFile = %q, configLoaded = %t", cfg.configFile, cfg.configLoaded)
	}
}

func TestReadSettingsConfigFileMissingKeepsDefaults(t *testing.T) {
	clearActionEnv(t)
	setupOutputFile(t)
	t.Setenv("INPUT_MODE", "parse")
	t.Setenv("INPUT_CONFIG_FILE", "/nonexistent/release-version.yml")
	cfg, err := readSettings()
	if err != nil {
		t.Fatalf("readSettings() error = %v", err)
	}
	if !cfg.fetchTags || cfg.defaultNightly || cfg.configLoaded {
		t.Fatalf("cfg = %+v", cfg)
	}
	if cfg.configFile != "/nonexistent/release-version.yml" {
		t.Fatalf("cfg.configFile = %q", cfg.configFile)
	}
}

func TestLoadConfigFileReadError(t *testing.T) {
	// 传入目录路径让 os.ReadFile 返回 EISDIR，不依赖文件权限，root 环境下也能稳定触发读取失败。
	_, _, _, err := loadConfigFile(t.TempDir(), modeParse)
	if err == nil || !strings.Contains(err.Error(), "读取配置文件") {
		t.Fatalf("loadConfigFile() error = %v, want read failure", err)
	}
}

func TestResolveSettingsInvalidModeSkipsSection(t *testing.T) {
	path := writeConfigFile(t, "version: v1.2.3\n")
	resolved, loaded, errs := resolveSettings("bad", path)
	if len(errs) != 0 || !loaded {
		t.Fatalf("resolveSettings() = errs %v, loaded %t", errs, loaded)
	}
	if resolved["version"] != "v1.2.3" {
		t.Fatalf("resolved = %v", resolved)
	}
}

func TestResolveSettingsPropagatesConfigError(t *testing.T) {
	path := writeConfigFile(t, "unknown_key: oops\n")
	_, _, errs := resolveSettings(modeParse, path)
	if len(errs) == 0 || !strings.Contains(strings.Join(errs, "\n"), "解析失败") {
		t.Fatalf("resolveSettings() errs = %v", errs)
	}
}

func TestResolveSettingsAppliesAllFileKeys(t *testing.T) {
	path := writeConfigFile(t, `version: v9.9.9
commit: "0123456789abcdef0123456789abcdef01234567"
nightly_base_version: 1.2.9
nightly_date: "20261127"
fetch_tags: false

parse:
  default_nightly: true

validate:
  allow_existing_nightly: true
`)
	resolved, loaded, errs := resolveSettings(modeParse, path)
	if len(errs) != 0 || !loaded {
		t.Fatalf("resolveSettings(parse) = errs %v, loaded %t", errs, loaded)
	}
	for key, want := range map[string]string{
		"version":              "v9.9.9",
		"commit":               "0123456789abcdef0123456789abcdef01234567",
		"nightly_base_version": "1.2.9",
		"nightly_date":         "20261127",
		"fetch_tags":           "false",
		"default_nightly":      "true",
	} {
		if resolved[key] != want {
			t.Errorf("parse resolved[%s] = %q, want %q", key, resolved[key], want)
		}
	}

	resolved, _, errs = resolveSettings(modeValidate, path)
	if len(errs) != 0 {
		t.Fatalf("resolveSettings(validate) errs = %v", errs)
	}
	if resolved["allow_existing_nightly"] != "true" {
		t.Fatalf("validate allow_existing_nightly = %q", resolved["allow_existing_nightly"])
	}
	if resolved["default_nightly"] != "false" {
		t.Fatalf("validate default_nightly = %q, want global default", resolved["default_nightly"])
	}
}

func TestReadSettingsDefaultsToConfigPath(t *testing.T) {
	clearActionEnv(t)
	setupOutputFile(t)
	t.Setenv("INPUT_MODE", "validate")
	t.Setenv("INPUT_VERSION", "v1.2.3")
	cfg, err := readSettings()
	if err != nil {
		t.Fatalf("readSettings() error = %v", err)
	}
	if cfg.configFile != defaultConfigPath {
		t.Fatalf("cfg.configFile = %q", cfg.configFile)
	}
}

func TestReadSettingsProbesDefaultConfigFiles(t *testing.T) {
	tests := []struct {
		name string
		file string
	}{
		{name: "优先 yml", file: ".github/release-version.yml"},
		{name: "兜底 yaml", file: ".github/release-version.yaml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearActionEnv(t)
			setupOutputFile(t)
			t.Setenv("INPUT_MODE", "parse")
			dir := t.TempDir()
			t.Chdir(dir)
			path := filepath.Join(dir, tt.file)
			if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
				t.Fatalf("mkdir config dir: %v", err)
			}
			if err := os.WriteFile(path, []byte("parse:\n  version: v1.2.4\n"), 0o600); err != nil {
				t.Fatalf("write config file: %v", err)
			}
			cfg, err := readSettings()
			if err != nil {
				t.Fatalf("readSettings() error = %v", err)
			}
			if cfg.configFile != tt.file || !cfg.configLoaded || cfg.version != "v1.2.4" {
				t.Fatalf("cfg = %+v", cfg)
			}
		})
	}
}

func TestReadSettingsRejectsUnsupportedConfigExtension(t *testing.T) {
	clearActionEnv(t)
	setupOutputFile(t)
	t.Setenv("INPUT_MODE", "parse")
	t.Setenv("INPUT_CONFIG_FILE", "config/release-version.json")
	_, err := readSettings()
	if err == nil || !strings.Contains(err.Error(), "只支持 .yml / .yaml") {
		t.Fatalf("readSettings() error = %v", err)
	}
}

func TestIsYAMLConfigPath(t *testing.T) {
	tests := map[string]bool{
		"release-version.yml":         true,
		"release-version.yaml":        true,
		".github/release-version.YML": true,
		"release-version.json":        false,
		"release-version":             false,
		"release-version.yml.bak":     false,
	}
	for path, want := range tests {
		if got := isYAMLConfigPath(path); got != want {
			t.Fatalf("isYAMLConfigPath(%q) = %t, want %t", path, got, want)
		}
	}
}
