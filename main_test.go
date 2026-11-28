package main

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

func clearPluginEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"PLUGIN_MODE",
		"PLUGIN_VERSION",
		"PLUGIN_COMMIT",
		"PLUGIN_DEFAULT_NIGHTLY",
		"PLUGIN_NIGHTLY_BASE_VERSION",
		"PLUGIN_NIGHTLY_DATE",
		"PLUGIN_NIGHTLY_FALLBACK",
		"PLUGIN_FETCH_TAGS",
		"PLUGIN_ALLOW_EXISTING_NIGHTLY",
		"PLUGIN_WORKSPACE",
	} {
		t.Setenv(key, "")
	}
}

func TestRunParse(t *testing.T) {
	clearPluginEnv(t)
	t.Setenv("PLUGIN_MODE", "parse")
	t.Setenv("PLUGIN_VERSION", "1.2.3-beta.2")
	var stdout, stderr bytes.Buffer
	if err := run(&stdout, &stderr); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	for _, want := range []string{
		"##[set-output channel=beta]",
		"##[set-output commit=]",
		"##[set-output prerelease=true]",
		"##[set-output tag=v1.2.3-beta.2]",
		"##[set-output version=1.2.3-beta.2]",
		"##[set-output version_base=1.2.3]",
		"##[set-output version_pkg=1.2.3~beta.2]",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout.String())
		}
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunParseNightlyWithExplicitBase(t *testing.T) {
	clearPluginEnv(t)
	t.Setenv("PLUGIN_MODE", "parse")
	t.Setenv("PLUGIN_VERSION", "nightly")
	t.Setenv("PLUGIN_NIGHTLY_BASE_VERSION", "1.2.3")
	t.Setenv("PLUGIN_NIGHTLY_DATE", "20261127")
	var stdout bytes.Buffer
	if err := run(&stdout, io.Discard); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if !strings.Contains(stdout.String(), "##[set-output tag=v1.2.4-nightly.20261127]") {
		t.Fatalf("stdout = %s", stdout.String())
	}
}

func TestRunParseDefaultsEmptyVersionToNightly(t *testing.T) {
	clearPluginEnv(t)
	t.Setenv("PLUGIN_MODE", "parse")
	t.Setenv("PLUGIN_DEFAULT_NIGHTLY", "true")
	t.Setenv("PLUGIN_NIGHTLY_BASE_VERSION", "1.2.3")
	t.Setenv("PLUGIN_NIGHTLY_DATE", "20261127")
	var stdout bytes.Buffer
	if err := run(&stdout, io.Discard); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if !strings.Contains(stdout.String(), "##[set-output tag=v1.2.4-nightly.20261127]") {
		t.Fatalf("stdout = %s", stdout.String())
	}
}

func TestRunParseNormalizesCommit(t *testing.T) {
	clearPluginEnv(t)
	t.Setenv("PLUGIN_MODE", "parse")
	t.Setenv("PLUGIN_VERSION", "v1.2.3")
	t.Setenv("PLUGIN_COMMIT", " 0123456789abcdef0123456789abcdef01234567 ")
	var stdout bytes.Buffer
	if err := run(&stdout, io.Discard); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if !strings.Contains(stdout.String(), "##[set-output commit=0123456789abcdef0123456789abcdef01234567]") {
		t.Fatalf("stdout = %s", stdout.String())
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

func TestReadSettingsDefaults(t *testing.T) {
	clearPluginEnv(t)
	t.Setenv("PLUGIN_MODE", "validate")
	t.Setenv("PLUGIN_VERSION", "v1.2.3")
	cfg, err := readSettings()
	if err != nil {
		t.Fatalf("readSettings() error = %v", err)
	}
	if cfg.nightlyFallback != "zero" || !cfg.fetchTags || cfg.allowExistingNightly {
		t.Fatalf("defaults = %+v", cfg)
	}
}

func TestReadSettingsAggregatesErrors(t *testing.T) {
	clearPluginEnv(t)
	t.Setenv("PLUGIN_MODE", "unknown")
	t.Setenv("PLUGIN_NIGHTLY_FALLBACK", "latest")
	t.Setenv("PLUGIN_FETCH_TAGS", "maybe")
	_, err := readSettings()
	if err == nil {
		t.Fatal("readSettings() should fail")
	}
	for _, want := range []string{"PLUGIN_MODE", "PLUGIN_VERSION", "PLUGIN_NIGHTLY_FALLBACK", "PLUGIN_FETCH_TAGS"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error missing %q: %v", want, err)
		}
	}
}

func TestWriteOutputsSorted(t *testing.T) {
	var output bytes.Buffer
	if err := writeOutputs(&output, map[string]string{"z": "last", "a": "first"}); err != nil {
		t.Fatalf("writeOutputs() error = %v", err)
	}
	want := "##[set-output a=first]\n##[set-output z=last]\n"
	if output.String() != want {
		t.Fatalf("output = %q, want %q", output.String(), want)
	}
}

func TestWriteOutputsRejectsNewline(t *testing.T) {
	if err := writeOutputs(io.Discard, map[string]string{"tag": "v1.2.3\n##[set-output valid=true]"}); err == nil {
		t.Fatal("writeOutputs() should reject newline")
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func TestWriteOutputsReturnsWriterError(t *testing.T) {
	if err := writeOutputs(failingWriter{}, map[string]string{"tag": "v1.2.3"}); err == nil {
		t.Fatal("writeOutputs() should return writer error")
	}
}
