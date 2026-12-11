package version

import (
	"io"
	"regexp"
	"strings"
	"testing"
)

func TestResolveVersionPrefixed(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		tag        string
		bare       string
		prefix     string
		prerelease bool
		channel    string
		base       string
		pkg        string
	}{
		{name: "stable with v", input: "lib-v1.2.3", tag: "lib-v1.2.3", bare: "1.2.3", prefix: "lib", channel: "stable", base: "1.2.3", pkg: "1.2.3"},
		{name: "stable without v", input: "lib-1.2.3", tag: "lib-v1.2.3", bare: "1.2.3", prefix: "lib", channel: "stable", base: "1.2.3", pkg: "1.2.3"},
		{name: "uppercase v kept", input: "lib-V1.2.3", tag: "lib-V1.2.3", bare: "1.2.3", prefix: "lib", channel: "stable", base: "1.2.3", pkg: "1.2.3"},
		{name: "prerelease", input: "lib-1.2.3-rc.1", tag: "lib-v1.2.3-rc.1", bare: "1.2.3-rc.1", prefix: "lib", prerelease: true, channel: "rc", base: "1.2.3", pkg: "1.2.3~rc.1"},
		{name: "multi-dash name", input: "my-app-v1.2.3", tag: "my-app-v1.2.3", bare: "1.2.3", prefix: "my-app", channel: "stable", base: "1.2.3", pkg: "1.2.3"},
		{name: "name with dot", input: "app.name-v1.2.3", tag: "app.name-v1.2.3", bare: "1.2.3", prefix: "app.name", channel: "stable", base: "1.2.3", pkg: "1.2.3"},
		{name: "whitespace removed", input: " lib-v1.2.3\n", tag: "lib-v1.2.3", bare: "1.2.3", prefix: "lib", channel: "stable", base: "1.2.3", pkg: "1.2.3"},
		{name: "short base padded", input: "lib-v1.2", tag: "lib-v1.2", bare: "1.2", prefix: "lib", channel: "stable", base: "1.2.0", pkg: "1.2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveVersionPrefixed(tt.input, ResolveOptions{}, nil)
			if err != nil {
				t.Fatalf("ResolveVersionPrefixed() error = %v", err)
			}
			if got.Tag != tt.tag || got.Bare != tt.bare || got.Name != tt.prefix || got.Prerelease != tt.prerelease || got.Channel != tt.channel || got.VersionBase != tt.base || got.VersionPkg != tt.pkg {
				t.Fatalf("ResolveVersionPrefixed() = %+v, want tag=%q bare=%q name=%q prerelease=%v channel=%q base=%q pkg=%q", got, tt.tag, tt.bare, tt.prefix, tt.prerelease, tt.channel, tt.base, tt.pkg)
			}
		})
	}
}

func TestResolveVersionPrefixedRejectsInvalidInput(t *testing.T) {
	for _, input := range []string{"", "   ", "lib", "lib-nightly.2026", "lib-v1.2.3 x", "lib_1.2.3"} {
		if _, err := ResolveVersionPrefixed(input, ResolveOptions{}, nil); err == nil {
			t.Errorf("ResolveVersionPrefixed(%q) should fail", input)
		}
	}
}

func TestIsPrefixedNightlyKeyword(t *testing.T) {
	for _, input := range []string{"lib-nightly", "lib-nightly.20261211", "lib-Nightly.20261211", " lib-nightly "} {
		if !IsPrefixedNightlyKeyword(input) {
			t.Errorf("IsPrefixedNightlyKeyword(%q) should be true", input)
		}
	}
	for _, input := range []string{"nightly", "nightly.20261211", "lib-v1.2.3", "lib-1.2.3-rc.1"} {
		if IsPrefixedNightlyKeyword(input) {
			t.Errorf("IsPrefixedNightlyKeyword(%q) should be false", input)
		}
	}
}

func TestResolveVersionPrefixedNightly(t *testing.T) {
	tags := fakeTagReader{tags: []string{"lib-v1.0.0", "lib-v1.2.3", "app-v2.0.0", "v9.9.9"}}
	got, err := ResolveVersionPrefixed("lib-nightly", ResolveOptions{}, tags)
	if err != nil {
		t.Fatalf("ResolveVersionPrefixed() error = %v", err)
	}
	if !regexp.MustCompile(`^lib-v1\.2\.4-nightly\.[0-9]{8}$`).MatchString(got.Tag) {
		t.Fatalf("tag = %q, want lib-v1.2.4-nightly.YYYYMMDD", got.Tag)
	}
	if got.Name != "lib" || got.Channel != "nightly" || !got.Prerelease || got.NightlyBase != "1.2.4" || got.Bare != strings.TrimPrefix(strings.TrimPrefix(got.Tag, "lib-"), "v") {
		t.Fatalf("result = %+v", got)
	}

	// nightly.YYYYMMDD 指定日期
	got, err = ResolveVersionPrefixed("lib-nightly.20260101", ResolveOptions{}, tags)
	if err != nil {
		t.Fatalf("ResolveVersionPrefixed() error = %v", err)
	}
	if got.Tag != "lib-v1.2.4-nightly.20260101" {
		t.Fatalf("tag = %q", got.Tag)
	}

	// 指定基版本时不访问 Git
	got, err = ResolveVersionPrefixed("lib-nightly", ResolveOptions{NightlyBaseVersion: "2.0.0"}, nil)
	if err != nil {
		t.Fatalf("ResolveVersionPrefixed() error = %v", err)
	}
	if got.Tag != "lib-v2.0.1-nightly."+got.Tag[len(got.Tag)-8:] {
		t.Fatalf("tag = %q, want lib-v2.0.1-nightly.YYYYMMDD", got.Tag)
	}

	// 没有 nightly_base_version 且无法读 tag 时报错
	if _, err = ResolveVersionPrefixed("lib-nightly", ResolveOptions{}, nil); err == nil {
		t.Error("ResolveVersionPrefixed(lib-nightly) without tags should fail")
	}
}

func TestResolveVersionPrefixedNightlyFallbackScopedToPrefix(t *testing.T) {
	// 同前缀只有预发布 tag，回退策略生效；不同前缀的 tag 不参与
	tags := fakeTagReader{tags: []string{"lib-v1.2.3-rc.2", "app-v5.0.0"}}
	got, err := ResolveVersionPrefixed("lib-nightly", ResolveOptions{NightlyFallback: "prerelease"}, tags)
	if err != nil {
		t.Fatalf("ResolveVersionPrefixed() error = %v", err)
	}
	if !regexp.MustCompile(`^lib-v1\.2\.3-nightly\.[0-9]{8}$`).MatchString(got.Tag) {
		t.Fatalf("tag = %q, want lib-v1.2.3-nightly.YYYYMMDD", got.Tag)
	}
}

func TestValidateVersionPrefixed(t *testing.T) {
	repo := newFakeRepository()
	repo.tags = []string{"lib-v1.2.9", "lib-v1.10.0", "app-v2.0.0", "v9.9.9", "lib-v1.10.0-rc.1"}
	result, err := ValidateVersion("lib-v1.10.1", ValidateOptions{Prefixed: true}, repo, io.Discard)
	if err != nil {
		t.Fatalf("ValidateVersion() error = %v", err)
	}
	if result.Tag != "lib-v1.10.1" || result.TagExists {
		t.Fatalf("result = %+v", result)
	}
	if result.LatestStable != "lib-v1.10.0" {
		t.Fatalf("latest_stable = %q, want lib-v1.10.0", result.LatestStable)
	}
}

func TestValidateVersionPrefixedRejectsOlderThanPrefixedStable(t *testing.T) {
	repo := newFakeRepository()
	repo.tags = []string{"lib-v1.10.0", "app-v0.0.1"}
	// lib-v0.9.0 只比 lib-v1.10.0 旧；app 前缀的 tag 不应干扰比较
	_, err := ValidateVersion("lib-v0.9.0", ValidateOptions{Prefixed: true}, repo, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "比已有的正式版 lib-v1.10.0 旧") {
		t.Fatalf("error = %v", err)
	}
}

func TestValidateVersionPrefixedRejectsDuplicate(t *testing.T) {
	repo := newFakeRepository()
	repo.tags = []string{"lib-v1.2.3"}
	_, err := ValidateVersion("lib-1.2.3", ValidateOptions{Prefixed: true}, repo, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "不能重复发布") {
		t.Fatalf("error = %v", err)
	}
}
