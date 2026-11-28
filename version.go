package main

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const (
	modeParse    = "parse"
	modeValidate = "validate"
)

type ResolveOptions struct {
	NightlyBaseVersion string
	NightlyDate        string
	NightlyFallback    string
}

type Version struct {
	Tag         string
	Bare        string
	Prerelease  bool
	VersionType string
	Channel     string
	VersionBase string
	VersionPkg  string
	NightlyBase string
	PreNote     string
}

type tagReader interface {
	ListTags() ([]string, error)
}

var (
	allowedVersionPattern = regexp.MustCompile(`^[0-9A-Za-z._+-]+$`)
	prereleasePattern     = regexp.MustCompile(`(?i)-(rc|beta|alpha|nightly)([.-]?[0-9A-Za-z.-]*)$`)
	strictVersionPattern  = regexp.MustCompile(`^[vV]([0-9]+)\.([0-9]+)\.([0-9]+)$`)
	versionCorePattern    = regexp.MustCompile(`^[vV]([0-9]+)\.([0-9]+)\.([0-9]+)(?:$|-)`)
	packagingCorePattern  = regexp.MustCompile(`^([0-9]+\.[0-9]+\.[0-9]+)`)
	prereleaseBasePattern = regexp.MustCompile(`(?i)^[vV]([0-9]+\.[0-9]+\.[0-9]+)-(?:rc|beta|alpha|nightly)(?:[.-][0-9A-Za-z.-]*)?$`)
)

func resolveVersion(input string, opts ResolveOptions, tags tagReader) (Version, error) {
	input = normalizeVersionInput(input)
	if input == "" {
		return Version{}, fmt.Errorf("版本号不能为空。示例: v1.2.3 / v1.2.3-rc.1 / v1.2.3-beta.1 / v1.2.3-alpha.1 / nightly")
	}

	if isNightlyKeyword(input) {
		return resolveNightly(input, opts, tags)
	}
	if !allowedVersionPattern.MatchString(input) {
		return Version{}, fmt.Errorf("版本号含非法字符（只允许字母、数字、. _ + -）: %s", input)
	}

	tag := input
	if !strings.HasPrefix(tag, "v") && !strings.HasPrefix(tag, "V") {
		tag = "v" + tag
	}
	return versionFromTag(tag), nil
}

func normalizeVersionInput(input string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, input)
}

func resolveNightly(input string, opts ResolveOptions, tags tagReader) (Version, error) {
	datePart := opts.NightlyDate
	if datePart == "" {
		lower := strings.ToLower(input)
		if strings.HasPrefix(lower, "nightly.") {
			datePart = lower[len("nightly."):]
		}
	}
	if datePart == "" {
		datePart = formatNightlyDate(time.Now())
	}
	if !regexp.MustCompile(`^[0-9]{8}$`).MatchString(datePart) {
		return Version{}, fmt.Errorf("nightly 日期不是 YYYYMMDD: %s", datePart)
	}

	base, bump, err := nightlyBase(opts, tags)
	if err != nil {
		return Version{}, err
	}
	next := base
	if bump {
		var err error
		next, err = incrementPatch(base)
		if err != nil {
			return Version{}, err
		}
	}

	version := versionFromTag(fmt.Sprintf("v%s-nightly.%s", next, datePart))
	version.NightlyBase = next
	version.PreNote = fmt.Sprintf("版本号: %s（%s，prerelease=%s，channel=nightly，基版本 %s）", version.Tag, version.VersionType, boolString(version.Prerelease), next)
	return version, nil
}

func formatNightlyDate(now time.Time) string {
	return now.In(localLocation()).Format("20060102")
}

func nightlyBase(opts ResolveOptions, tags tagReader) (string, bool, error) {
	if opts.NightlyBaseVersion != "" {
		base, ok := parseBareVersion(opts.NightlyBaseVersion)
		if !ok {
			return "", false, fmt.Errorf("nightly 基版本不是 X.Y.Z: %s", opts.NightlyBaseVersion)
		}
		return base, true, nil
	}
	if tags == nil {
		return "", false, fmt.Errorf("解析 nightly 需要 Git 仓库或 PLUGIN_NIGHTLY_BASE_VERSION")
	}

	allTags, err := tags.ListTags()
	if err != nil {
		return "", false, fmt.Errorf("读取 Git tag 失败: %w", err)
	}
	if latest, ok := latestStableTag(allTags); ok {
		base, _ := parseBareVersion(latest)
		return base, true, nil
	}

	switch opts.NightlyFallback {
	case "error":
		return "", false, fmt.Errorf("找不到任何正式版 tag（vX.Y.Z），推不出 nightly 版本号")
	case "prerelease":
		if latest, ok := latestPrereleaseTag(allTags); ok {
			return latest, false, nil
		}
		return "0.0.0", true, nil
	case "prerelease_bump":
		if latest, ok := latestPrereleaseTag(allTags); ok {
			return latest, true, nil
		}
		return "0.0.0", true, nil
	case "prerelease_or_zero":
		if latest, ok := latestPrereleaseTag(allTags); ok {
			return latest, false, nil
		}
		return "0.0.0", false, nil
	default:
		return "0.0.0", true, nil
	}
}

func versionFromTag(tag string) Version {
	bare := tag
	if strings.HasPrefix(bare, "v") || strings.HasPrefix(bare, "V") {
		bare = bare[1:]
	}

	version := Version{
		Tag:         tag,
		Bare:        bare,
		VersionType: "正式版",
		Channel:     "stable",
	}
	if match := prereleasePattern.FindStringSubmatch(tag); match != nil {
		version.Prerelease = true
		version.VersionType = "预发布"
		version.Channel = strings.ToLower(match[1])
	}
	version.VersionBase, version.VersionPkg = packagingVersions(bare)
	version.PreNote = fmt.Sprintf("版本号: %s（%s，prerelease=%s，channel=%s）", tag, version.VersionType, boolString(version.Prerelease), version.Channel)
	return version
}

func packagingVersions(bare string) (string, string) {
	base := bare
	if match := packagingCorePattern.FindStringSubmatch(bare); match != nil {
		base = match[1]
	}
	switch strings.Count(base, ".") {
	case 0:
		base += ".0.0"
	case 1:
		base += ".0"
	}
	return base, strings.ReplaceAll(bare, "-", "~")
}

func isNightlyKeyword(input string) bool {
	lower := strings.ToLower(input)
	return lower == "nightly" || strings.HasPrefix(lower, "nightly.")
}

func parseBareVersion(input string) (string, bool) {
	input = strings.TrimPrefix(strings.TrimPrefix(input, "v"), "V")
	match := strictVersionPattern.FindStringSubmatch("v" + input)
	if match == nil {
		return "", false
	}
	return strings.Join(match[1:], "."), true
}

func parseStableVersion(tag string) ([3]*big.Int, bool) {
	match := strictVersionPattern.FindStringSubmatch(tag)
	if match == nil {
		return [3]*big.Int{}, false
	}
	var result [3]*big.Int
	for i := range result {
		result[i] = new(big.Int)
		result[i].SetString(match[i+1], 10)
	}
	return result, true
}

func parseVersionCore(tag string) ([3]*big.Int, bool) {
	match := versionCorePattern.FindStringSubmatch(tag)
	if match == nil {
		return [3]*big.Int{}, false
	}
	var result [3]*big.Int
	for i := range result {
		result[i] = new(big.Int)
		result[i].SetString(match[i+1], 10)
	}
	return result, true
}

func compareVersions(a, b [3]*big.Int) int {
	for i := range a {
		if cmp := a[i].Cmp(b[i]); cmp != 0 {
			return cmp
		}
	}
	return 0
}

func incrementPatch(base string) (string, error) {
	parts := strings.Split(base, ".")
	if len(parts) != 3 {
		return "", fmt.Errorf("nightly 基版本不是 X.Y.Z: %s", base)
	}
	patch := new(big.Int)
	if _, ok := patch.SetString(parts[2], 10); !ok {
		return "", fmt.Errorf("nightly 补丁号不是数字: %s", parts[2])
	}
	return parts[0] + "." + parts[1] + "." + patch.Add(patch, big.NewInt(1)).String(), nil
}

func latestStableTag(tags []string) (string, bool) {
	var latest string
	var latestVersion [3]*big.Int
	for _, tag := range tags {
		version, ok := parseStableVersion(tag)
		if !ok {
			continue
		}
		if latest == "" || compareVersions(version, latestVersion) > 0 {
			latest = tag
			latestVersion = version
		}
	}
	return latest, latest != ""
}

func latestPrereleaseTag(tags []string) (string, bool) {
	var latest string
	var latestVersion [3]*big.Int
	for _, tag := range tags {
		match := prereleaseBasePattern.FindStringSubmatch(tag)
		if match == nil {
			continue
		}
		core, ok := parseStableVersion("v" + match[1])
		if !ok {
			continue
		}
		if latest == "" || compareVersions(core, latestVersion) > 0 {
			latest = match[1]
			latestVersion = core
		}
	}
	return latest, latest != ""
}

func boolString(value bool) string {
	if value {
		return "true"
	}
	return "false"
}
