package version

import (
	"math/big"
	"regexp"
	"strings"
	"testing"
	"time"
)

type fakeTagReader struct {
	tags []string
	err  error
}

func (f fakeTagReader) ListTags() ([]string, error) {
	return f.tags, f.err
}

func TestResolveVersion(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		tag        string
		bare       string
		prerelease bool
		channel    string
		base       string
		pkg        string
	}{
		{name: "stable", input: "1.2.3", tag: "v1.2.3", bare: "1.2.3", channel: "stable", base: "1.2.3", pkg: "1.2.3"},
		{name: "uppercase prefix", input: "V1.2.3-RC.1", tag: "V1.2.3-RC.1", bare: "1.2.3-RC.1", prerelease: true, channel: "rc", base: "1.2.3", pkg: "1.2.3~RC.1"},
		{name: "bare rc", input: "v1.2.3-rc", tag: "v1.2.3-rc", bare: "1.2.3-rc", prerelease: true, channel: "rc", base: "1.2.3", pkg: "1.2.3~rc"},
		{name: "beta", input: "v1.2.3-beta.2", tag: "v1.2.3-beta.2", bare: "1.2.3-beta.2", prerelease: true, channel: "beta", base: "1.2.3", pkg: "1.2.3~beta.2"},
		{name: "alpha", input: "v1.2.3-alpha.1.2", tag: "v1.2.3-alpha.1.2", bare: "1.2.3-alpha.1.2", prerelease: true, channel: "alpha", base: "1.2.3", pkg: "1.2.3~alpha.1.2"},
		{name: "nightly", input: "v1.2.3-Nightly.7", tag: "v1.2.3-Nightly.7", bare: "1.2.3-Nightly.7", prerelease: true, channel: "nightly", base: "1.2.3", pkg: "1.2.3~Nightly.7"},
		{name: "unknown suffix stays stable", input: "v1.2.3-hotfix", tag: "v1.2.3-hotfix", bare: "1.2.3-hotfix", channel: "stable", base: "1.2.3", pkg: "1.2.3~hotfix"},
		{name: "whitespace removed", input: " v1.2.3\n", tag: "v1.2.3", bare: "1.2.3", channel: "stable", base: "1.2.3", pkg: "1.2.3"},
		{name: "short base padded", input: "v1.2", tag: "v1.2", bare: "1.2", channel: "stable", base: "1.2.0", pkg: "1.2"},
		{name: "fourth component dropped from base", input: "v1.2.3.4", tag: "v1.2.3.4", bare: "1.2.3.4", channel: "stable", base: "1.2.3", pkg: "1.2.3.4"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveVersion(tt.input, ResolveOptions{}, nil)
			if err != nil {
				t.Fatalf("ResolveVersion() error = %v", err)
			}
			if got.Tag != tt.tag || got.Bare != tt.bare || got.Prerelease != tt.prerelease || got.Channel != tt.channel || got.VersionBase != tt.base || got.VersionPkg != tt.pkg {
				t.Fatalf("ResolveVersion() = %+v, want tag=%q bare=%q prerelease=%v channel=%q base=%q pkg=%q", got, tt.tag, tt.bare, tt.prerelease, tt.channel, tt.base, tt.pkg)
			}
		})
	}
}

func TestResolveVersionGeneratesTimestampWhenEmpty(t *testing.T) {
	for _, input := range []string{"", " \n\t"} {
		got, err := ResolveVersion(input, ResolveOptions{}, nil)
		if err != nil {
			t.Fatalf("ResolveVersion(%q) error = %v", input, err)
		}
		if !regexp.MustCompile(`^v[0-9]{14}$`).MatchString(got.Tag) {
			t.Fatalf("ResolveVersion(%q) tag = %q, want vYYYYMMDDHHmmss", input, got.Tag)
		}
		if got.Bare != got.Tag[1:] || got.Prerelease || got.Channel != "stable" {
			t.Fatalf("ResolveVersion(%q) metadata = %+v", input, got)
		}
	}
}

func TestResolveVersionRejectsInvalidInput(t *testing.T) {
	for _, input := range []string{`v1.2.3"x`, "v1.2.3;rm", "v1.2/3", "v1.2.3@1"} {
		if _, err := ResolveVersion(input, ResolveOptions{}, nil); err == nil {
			t.Errorf("ResolveVersion(%q) should fail", input)
		}
	}
}

func TestResolveNightly(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		opts     ResolveOptions
		tags     []string
		wantTag  string
		wantBase string
		wantErr  bool
	}{
		{
			name:     "explicit base and date",
			input:    "NIGHTLY",
			opts:     ResolveOptions{NightlyBaseVersion: "1.2.9", NightlyDate: "20261127"},
			wantTag:  "v1.2.10-nightly.20261127",
			wantBase: "1.2.10",
		},
		{
			name:     "date in keyword",
			input:    "nightly.20261127",
			opts:     ResolveOptions{NightlyBaseVersion: "v1.2.3", NightlyFallback: "zero"},
			wantTag:  "v1.2.4-nightly.20261127",
			wantBase: "1.2.4",
		},
		{
			name:     "numeric latest stable",
			input:    "nightly",
			opts:     ResolveOptions{NightlyDate: "20261127", NightlyFallback: "zero"},
			tags:     []string{"v1.2.9", "v1.10.0", "v2.0.0-rc.1", "v1.10.0.1", "v9.9.9-nightly.20260101", "latest"},
			wantTag:  "v1.10.1-nightly.20261127",
			wantBase: "1.10.1",
		},
		{
			name:     "zero fallback",
			input:    "nightly",
			opts:     ResolveOptions{NightlyDate: "20261127", NightlyFallback: "zero"},
			tags:     []string{},
			wantTag:  "v0.0.1-nightly.20261127",
			wantBase: "0.0.1",
		},
		{
			name:     "prerelease fallback does not bump",
			input:    "nightly",
			opts:     ResolveOptions{NightlyDate: "20261127", NightlyFallback: "prerelease"},
			tags:     []string{"v1.2.3-beta.1", "v1.3.0-alpha.1", "v1.3.0-rc.1", "v2.0.0-hotfix"},
			wantTag:  "v1.3.0-nightly.20261127",
			wantBase: "1.3.0",
		},
		{
			name:     "prerelease fallback bumps core",
			input:    "nightly",
			opts:     ResolveOptions{NightlyDate: "20261127", NightlyFallback: "prerelease_bump"},
			tags:     []string{"v1.2.3-beta.1", "v1.3.0-alpha.1", "v1.3.0-rc.1"},
			wantTag:  "v1.3.1-nightly.20261127",
			wantBase: "1.3.1",
		},
		{
			name:     "prerelease or zero keeps prerelease core",
			input:    "nightly",
			opts:     ResolveOptions{NightlyDate: "20261127", NightlyFallback: "prerelease_or_zero"},
			tags:     []string{"v1.2.3-beta.1", "v1.3.0-rc.1"},
			wantTag:  "v1.3.0-nightly.20261127",
			wantBase: "1.3.0",
		},
		{
			name:     "prerelease or zero keeps empty base",
			input:    "nightly",
			opts:     ResolveOptions{NightlyDate: "20261127", NightlyFallback: "prerelease_or_zero"},
			tags:     []string{},
			wantTag:  "v0.0.0-nightly.20261127",
			wantBase: "0.0.0",
		},
		{
			name:     "prerelease fallback without prerelease uses zero",
			input:    "nightly",
			opts:     ResolveOptions{NightlyDate: "20261127", NightlyFallback: "prerelease"},
			tags:     []string{},
			wantTag:  "v0.0.1-nightly.20261127",
			wantBase: "0.0.1",
		},
		{
			name:    "no stable with error policy",
			input:   "nightly",
			opts:    ResolveOptions{NightlyDate: "20261127", NightlyFallback: "error"},
			tags:    []string{},
			wantErr: true,
		},
		{
			name:    "bad explicit base",
			input:   "nightly",
			opts:    ResolveOptions{NightlyBaseVersion: "1.2", NightlyDate: "20261127"},
			wantErr: true,
		},
		{
			name:    "bad date",
			input:   "nightly",
			opts:    ResolveOptions{NightlyBaseVersion: "1.2.3", NightlyDate: "2026-11-27"},
			wantErr: true,
		},
		{
			name:     "patch larger than machine integer",
			input:    "nightly",
			opts:     ResolveOptions{NightlyBaseVersion: "1.2.999999999999999999999999", NightlyDate: "20261127"},
			wantTag:  "v1.2.1000000000000000000000000-nightly.20261127",
			wantBase: "1.2.1000000000000000000000000",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var tags TagReader
			if tt.tags != nil {
				tags = fakeTagReader{tags: tt.tags}
			}
			got, err := ResolveVersion(tt.input, tt.opts, tags)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ResolveVersion() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if got.Tag != tt.wantTag || got.NightlyBase != tt.wantBase {
				t.Fatalf("ResolveVersion() = %+v, want tag=%q base=%q", got, tt.wantTag, tt.wantBase)
			}
			if !got.Prerelease || got.Channel != "nightly" {
				t.Fatalf("nightly metadata = %+v", got)
			}
		})
	}
}

func TestFormatNightlyDateUsesLocalLocation(t *testing.T) {
	now := time.Date(2026, time.November, 27, 20, 30, 0, 0, time.UTC)
	t.Setenv("TZ", "Asia/Shanghai")
	if got := formatNightlyDate(now); got != "20261128" {
		t.Fatalf("formatNightlyDate() = %q, want 20261128", got)
	}

	t.Setenv("TZ", "America/New_York")
	if got := formatNightlyDate(now); got != "20261127" {
		t.Fatalf("formatNightlyDate() = %q, want 20261127", got)
	}
}

func TestResolveNightlyNeedsRepositoryOrExplicitBase(t *testing.T) {
	_, err := ResolveVersion("nightly", ResolveOptions{}, nil)
	if err == nil || !strings.Contains(err.Error(), "nightly 基版本") {
		t.Fatalf("error = %v", err)
	}
}

func TestResolveNightlyPrereleaseBumpFallsBackToZeroWithoutPrerelease(t *testing.T) {
	t.Setenv("TZ", "Asia/Shanghai")
	got, err := ResolveVersion("nightly", ResolveOptions{NightlyDate: "20261127", NightlyFallback: "prerelease_bump"}, fakeTagReader{tags: []string{}})
	if err != nil {
		t.Fatalf("ResolveVersion() error = %v", err)
	}
	if got.Tag != "v0.0.1-nightly.20261127" || got.NightlyBase != "0.0.1" {
		t.Fatalf("ResolveVersion() = tag=%q base=%q", got.Tag, got.NightlyBase)
	}
}

func TestIsNightlyKeyword(t *testing.T) {
	for _, input := range []string{"nightly", "NIGHTLY", " nightly\n", "nightly.20261127"} {
		if !IsNightlyKeyword(input) {
			t.Errorf("IsNightlyKeyword(%q) = false, want true", input)
		}
	}
	for _, input := range []string{"", "v1.2.3-nightly", "night"} {
		if IsNightlyKeyword(input) {
			t.Errorf("IsNightlyKeyword(%q) = true, want false", input)
		}
	}
}

func TestIncrementPatchErrors(t *testing.T) {
	if _, err := incrementPatch("1.2"); err == nil || !strings.Contains(err.Error(), "不是 X.Y.Z") {
		t.Fatalf("incrementPatch(1.2) error = %v", err)
	}
	if _, err := incrementPatch("1.2.x"); err == nil || !strings.Contains(err.Error(), "补丁号不是数字") {
		t.Fatalf("incrementPatch(1.2.x) error = %v", err)
	}
}

func TestParseVersionCoreRejectsInvalidTag(t *testing.T) {
	if got, ok := parseVersionCore("not-a-version"); ok || got != ([3]*big.Int{}) {
		t.Fatalf("parseVersionCore() = (%v, %t)", got, ok)
	}
}
