package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func clearActionEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"INPUT_MODE",
		"INPUT_VERSION",
		"INPUT_COMMIT",
		"INPUT_DEFAULT_NIGHTLY",
		"INPUT_NIGHTLY_BASE_VERSION",
		"INPUT_NIGHTLY_DATE",
		"INPUT_NIGHTLY_FALLBACK",
		"INPUT_FETCH_TAGS",
		"INPUT_ALLOW_EXISTING_NIGHTLY",
		"INPUT_CONFIG_FILE",
		"GITHUB_WORKSPACE",
		"GITHUB_OUTPUT",
	} {
		t.Setenv(key, "")
	}
}

func setupOutputFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "github-output")
	t.Setenv("GITHUB_OUTPUT", path)
	return path
}

func readOutputFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path) // #nosec G304 -- 测试路径来自 t.TempDir。
	if err != nil {
		t.Fatalf("read GITHUB_OUTPUT: %v", err)
	}
	return string(content)
}

func TestRunParse(t *testing.T) {
	clearActionEnv(t)
	outputPath := setupOutputFile(t)
	t.Setenv("INPUT_MODE", "parse")
	t.Setenv("INPUT_VERSION", "1.2.3-beta.2")
	var stdout, stderr bytes.Buffer
	if err := run(&stdout, &stderr); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if !strings.HasPrefix(stdout.String(), "版本号: ") || strings.Contains(stdout.String(), "当前时间: ") {
		t.Fatalf("stdout = %q, want only version output", stdout.String())
	}
	if !strings.HasPrefix(stderr.String(), "当前时间: ") {
		t.Fatalf("stderr = %q, want startup time info", stderr.String())
	}
	for _, want := range []string{
		"channel=beta\n",
		"commit=\n",
		"prerelease=true\n",
		"tag=v1.2.3-beta.2\n",
		"version=1.2.3-beta.2\n",
		"version_base=1.2.3\n",
		"version_pkg=1.2.3~beta.2\n",
	} {
		if !strings.Contains(readOutputFile(t, outputPath), want) {
			t.Errorf("GITHUB_OUTPUT missing %q", want)
		}
	}
	if strings.Contains(stdout.String(), "set-output") {
		t.Fatalf("stdout contains deprecated command: %s", stdout.String())
	}
}

func TestPrintSettings(t *testing.T) {
	cfg := settings{
		mode:                 modeParse,
		version:              "v1.2.3",
		commit:               "0123456789abcdef0123456789abcdef01234567",
		defaultNightly:       true,
		nightlyBaseVersion:   "1.2.3",
		nightlyDate:          "20261127",
		nightlyFallback:      "error",
		fetchTags:            true,
		allowExistingNightly: true,
		configFile:           ".github/release-version.yml",
		configLoaded:         true,
	}
	var output bytes.Buffer
	printSettings(&output, cfg)
	for _, want := range []string{
		"输入参数:",
		"mode=parse",
		"version=v1.2.3",
		"commit=0123456789abcdef0123456789abcdef01234567",
		"default_nightly=true",
		"nightly_base_version=1.2.3",
		"nightly_date=20261127",
		"nightly_fallback=error",
		"fetch_tags=true",
		"allow_existing_nightly=true",
		"config_file=.github/release-version.yml（配置文件，已加载）",
	} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("printSettings() missing %q: %s", want, output.String())
		}
	}
}

func TestRunParseGeneratesTimestampVersionWhenEmpty(t *testing.T) {
	clearActionEnv(t)
	outputPath := setupOutputFile(t)
	t.Setenv("INPUT_MODE", "parse")
	var stdout, stderr bytes.Buffer
	if err := run(&stdout, &stderr); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	output := readOutputFile(t, outputPath)
	match := regexp.MustCompile(`(?m)^tag=(v[0-9]{14})$`).FindStringSubmatch(output)
	if match == nil {
		t.Fatalf("GITHUB_OUTPUT missing generated tag:\n%s", output)
	}
	wantVersion := "version=" + strings.TrimPrefix(match[1], "v") + "\n"
	if !strings.Contains(output, wantVersion) {
		t.Fatalf("GITHUB_OUTPUT missing %q:\n%s", wantVersion, output)
	}
}

func TestRunPrintsTimeInfoBeforeSettingsValidation(t *testing.T) {
	clearActionEnv(t)
	var stdout, stderr bytes.Buffer
	if err := run(&stdout, &stderr); err == nil {
		t.Fatal("run() should fail without required settings")
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty output", stdout.String())
	}
	if !strings.HasPrefix(stderr.String(), "当前时间: ") {
		t.Fatalf("stderr = %q, want startup time info before validation error", stderr.String())
	}
}

func TestRunParseNightlyWithExplicitBase(t *testing.T) {
	clearActionEnv(t)
	outputPath := setupOutputFile(t)
	t.Setenv("INPUT_MODE", "parse")
	t.Setenv("INPUT_VERSION", "nightly")
	t.Setenv("INPUT_NIGHTLY_BASE_VERSION", "1.2.3")
	t.Setenv("INPUT_NIGHTLY_DATE", "20261127")
	var stdout bytes.Buffer
	if err := run(&stdout, io.Discard); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if output := readOutputFile(t, outputPath); !strings.Contains(output, "tag=v1.2.4-nightly.20261127\n") {
		t.Fatalf("GITHUB_OUTPUT = %s", output)
	}
}

func TestRunParseUsesDefaultNightlyWhenVersionEmpty(t *testing.T) {
	clearActionEnv(t)
	outputPath := setupOutputFile(t)
	t.Setenv("INPUT_MODE", "parse")
	t.Setenv("INPUT_DEFAULT_NIGHTLY", "true")
	t.Setenv("INPUT_NIGHTLY_BASE_VERSION", "1.2.3")
	t.Setenv("INPUT_NIGHTLY_DATE", "20261127")
	t.Setenv("INPUT_NIGHTLY_FALLBACK", "error")
	var stdout bytes.Buffer
	if err := run(&stdout, io.Discard); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if output := readOutputFile(t, outputPath); !strings.Contains(output, "tag=v1.2.4-nightly.20261127\n") {
		t.Fatalf("GITHUB_OUTPUT missing derived nightly tag:\n%s", output)
	}
}

func TestRunParseNormalizesCommit(t *testing.T) {
	clearActionEnv(t)
	outputPath := setupOutputFile(t)
	t.Setenv("INPUT_MODE", "parse")
	t.Setenv("INPUT_VERSION", "v1.2.3")
	t.Setenv("INPUT_COMMIT", " 0123456789abcdef0123456789abcdef01234567 ")
	var stdout bytes.Buffer
	if err := run(&stdout, io.Discard); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if output := readOutputFile(t, outputPath); !strings.Contains(output, "commit=0123456789abcdef0123456789abcdef01234567\n") {
		t.Fatalf("GITHUB_OUTPUT = %s", output)
	}
}

func TestNormalizeCommitRejectsInvalidSHA(t *testing.T) {
	for _, commit := range []string{"", "012345", "0123456789abcdef0123456789abcdef0123456", "0123456789ABCDEF0123456789ABCDEF01234567", "0123456789abcdef0123456789abcdef01234567x"} {
		if got := normalizeCommit(commit); got != "" {
			t.Errorf("normalizeCommit(%q) = %q", commit, got)
		}
	}
}

func TestRepositoryForParseNormalizesNightlyWhitespace(t *testing.T) {
	if repositoryForParse(settings{version: " nightly\n"}) == nil {
		t.Fatal("nightly with whitespace should use the Git repository")
	}
	if repositoryForParse(settings{version: "nightly", nightlyBaseVersion: "1.2.3"}) != nil {
		t.Fatal("explicit nightly base should not require the Git repository")
	}
	if repositoryForParse(settings{version: "v1.2.3"}) != nil {
		t.Fatal("ordinary versions should not require the Git repository")
	}
}

func TestNewGitRepositoryUsesGitHubWorkspace(t *testing.T) {
	clearActionEnv(t)
	workspace := t.TempDir()
	t.Setenv("GITHUB_WORKSPACE", workspace)
	if got := newGitRepository().workspace; got != workspace {
		t.Fatalf("workspace = %q, want %q", got, workspace)
	}
}

func TestReadSettingsDefaults(t *testing.T) {
	clearActionEnv(t)
	t.Setenv("INPUT_MODE", "validate")
	t.Setenv("INPUT_VERSION", "v1.2.3")
	cfg, err := readSettings()
	if err != nil {
		t.Fatalf("readSettings() error = %v", err)
	}
	if cfg.nightlyFallback != "zero" || !cfg.fetchTags || cfg.allowExistingNightly || cfg.defaultNightly {
		t.Fatalf("defaults = %+v", cfg)
	}
}

func TestReadSettingsAggregatesErrors(t *testing.T) {
	clearActionEnv(t)
	t.Setenv("INPUT_MODE", "unknown")
	t.Setenv("INPUT_NIGHTLY_FALLBACK", "latest")
	t.Setenv("INPUT_FETCH_TAGS", "maybe")
	_, err := readSettings()
	if err == nil {
		t.Fatal("readSettings() should fail")
	}
	for _, want := range []string{"INPUT_MODE", "INPUT_NIGHTLY_FALLBACK", "INPUT_FETCH_TAGS"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error missing %q: %v", want, err)
		}
	}
}

func TestWriteOutputsSortedAndAppended(t *testing.T) {
	outputPath := setupOutputFile(t)
	if err := os.WriteFile(outputPath, []byte("existing=value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeOutputs(map[string]string{"z": "last", "a": "first"}); err != nil {
		t.Fatalf("writeOutputs() error = %v", err)
	}
	want := "existing=value\na=first\nz=last\n"
	if got := readOutputFile(t, outputPath); got != want {
		t.Fatalf("GITHUB_OUTPUT = %q, want %q", got, want)
	}
}

func TestWriteOutputsRejectsNewline(t *testing.T) {
	setupOutputFile(t)
	if err := writeOutputs(map[string]string{"tag": "v1.2.3\nvalid=true"}); err == nil {
		t.Fatal("writeOutputs() should reject newline")
	}
}

func TestWriteOutputsRequiresGitHubOutput(t *testing.T) {
	clearActionEnv(t)
	if err := writeOutputs(map[string]string{"tag": "v1.2.3"}); err == nil || !strings.Contains(err.Error(), "GITHUB_OUTPUT") {
		t.Fatalf("error = %v", err)
	}
}

func TestWriteOutputsReturnsFileError(t *testing.T) {
	t.Setenv("GITHUB_OUTPUT", t.TempDir())
	if err := writeOutputs(map[string]string{"tag": "v1.2.3"}); err == nil {
		t.Fatal("writeOutputs() should fail when GITHUB_OUTPUT cannot be opened")
	}
}
