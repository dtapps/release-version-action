// Package version 提供 release-version-action 的核心版本号解析与校验能力。
// 该包不读取 GitHub Actions 的 INPUT_* 环境变量或配置文件，可被其他 Go 程序直接引用；
// Action 入口、参数读取与 GITHUB_OUTPUT 输出仍保留在 main 包。
package version

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// ResolveOptions 控制 nightly 版本推导。
type ResolveOptions struct {
	NightlyBaseVersion string
	NightlyDate        string
	NightlyFallback    string
}

// Version 是解析后的版本信息。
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
	// Name 是名称前缀（如 lib-v1.2.3 中的 lib），不带前缀的解析结果为空。
	Name string
}

// TagReader 提供 Git Tag 列表，便于测试或接入自定义数据源。
type TagReader interface {
	ListTags() ([]string, error)
}

var (
	allowedVersionPattern = regexp.MustCompile(`^[0-9A-Za-z._+-]+$`)
	prereleasePattern     = regexp.MustCompile(`(?i)-(rc|beta|alpha|nightly)([.-]?[0-9A-Za-z.-]*)$`)
	strictVersionPattern  = regexp.MustCompile(`^[vV]([0-9]+)\.([0-9]+)\.([0-9]+)$`)
	versionCorePattern    = regexp.MustCompile(`^[vV]([0-9]+)\.([0-9]+)\.([0-9]+)(?:$|-)`)
	packagingCorePattern  = regexp.MustCompile(`^([0-9]+\.[0-9]+\.[0-9]+)`)
	prereleaseBasePattern = regexp.MustCompile(`(?i)^[vV]([0-9]+\.[0-9]+\.[0-9]+)-(?:rc|beta|alpha|nightly)(?:[.-][0-9A-Za-z.-]*)?$`)
	// prefixedVersionPattern 匹配「名称-版本」形式：名称在前，版本部分为
	// [vV]X.Y.Z 或 X.Y.Z（至少两段数字），可再带 -rc.1 / +build 等后缀。
	prefixedVersionPattern = regexp.MustCompile(`^(.+)-([vV]?[0-9]+(?:\.[0-9]+)+(?:[-+][0-9A-Za-z._+-]+)?)$`)
	// prefixedNightlyPattern 匹配「名称-nightly」与「名称-nightly.YYYYMMDD」形式。
	prefixedNightlyPattern = regexp.MustCompile(`^(.+)-(?i:nightly)(?:\.([0-9]{8}))?$`)
)

// ResolveVersion 归一化并解析版本号；输入为空时按本地时区生成 vYYYYMMDDHHmmss。
// 输入为 nightly / nightly.YYYYMMDD 时按 opts 与 tags 推导 nightly 版本。
func ResolveVersion(input string, opts ResolveOptions, tags TagReader) (Version, error) {
	input = normalizeInput(input)
	if input == "" {
		input = FormatTimestampVersion(time.Now())
	}

	if isNightlyKeyword(input) {
		return resolveNightly("", nightlyInputDate(input), opts, tags)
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

// ResolveVersionPrefixed 解析带名称前缀的版本号（如 lib-v1.2.3、lib-1.2.3-rc.1）。
// 输入为 lib-nightly / lib-nightly.YYYYMMDD 时按 opts 与 tags 推导 nightly 版本，
// 且基版本只从同前缀（lib-vX.Y.Z）的 tag 中查找；nightly_base_version 仍按 X.Y.Z 传裸版本。
// 空版本直接报错：前缀模式必须提供「名称-版本」形式的版本号。
func ResolveVersionPrefixed(input string, opts ResolveOptions, tags TagReader) (Version, error) {
	input = normalizeInput(input)
	if input == "" {
		return Version{}, fmt.Errorf("前缀模式需要版本号，例如 lib-v1.2.3")
	}

	if name, date, ok := splitPrefixedNightly(input); ok {
		return resolveNightly(name, date, opts, tags)
	}
	name, ver, ok := splitPrefixedVersion(input)
	if !ok {
		return Version{}, fmt.Errorf("版本号不是 名称-版本 形式（如 lib-v1.2.3）: %s", input)
	}
	if !allowedVersionPattern.MatchString(name) {
		return Version{}, fmt.Errorf("名称前缀含非法字符（只允许字母、数字、. _ + -）: %s", name)
	}

	if !strings.HasPrefix(ver, "v") && !strings.HasPrefix(ver, "V") {
		ver = "v" + ver
	}
	return versionFromTagPrefixed(name, ver), nil
}

// IsNightlyKeyword 判断输入（忽略空白）是否为 nightly 或 nightly.YYYYMMDD。
func IsNightlyKeyword(input string) bool {
	return isNightlyKeyword(normalizeInput(input))
}

// IsPrefixedNightlyKeyword 判断输入（忽略空白）是否为 lib-nightly 或 lib-nightly.YYYYMMDD 形式。
func IsPrefixedNightlyKeyword(input string) bool {
	_, _, ok := splitPrefixedNightly(normalizeInput(input))
	return ok
}

func normalizeInput(input string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, input)
}

func isNightlyKeyword(input string) bool {
	lower := strings.ToLower(input)
	return lower == "nightly" || strings.HasPrefix(lower, "nightly.")
}

// nightlyInputDate 从 nightly / nightly.YYYYMMDD 输入中提取日期部分，无日期时返回空串。
func nightlyInputDate(input string) string {
	lower := strings.ToLower(input)
	if strings.HasPrefix(lower, "nightly.") {
		return lower[len("nightly."):]
	}
	return ""
}

func splitPrefixedNightly(input string) (string, string, bool) {
	match := prefixedNightlyPattern.FindStringSubmatch(input)
	if match == nil {
		return "", "", false
	}
	return match[1], match[2], true
}

func splitPrefixedVersion(input string) (string, string, bool) {
	match := prefixedVersionPattern.FindStringSubmatch(input)
	if match == nil {
		return "", "", false
	}
	return match[1], match[2], true
}

// resolveNightly 推导 nightly 版本；name 为空表示不带名称前缀，
// 非空时基版本只从同前缀 tag 中查找，产出的 tag 也带上该前缀。
func resolveNightly(name, inputDate string, opts ResolveOptions, tags TagReader) (Version, error) {
	datePart := opts.NightlyDate
	if datePart == "" {
		datePart = inputDate
	}
	if datePart == "" {
		datePart = formatNightlyDate(time.Now())
	}
	if !regexp.MustCompile(`^[0-9]{8}$`).MatchString(datePart) {
		return Version{}, fmt.Errorf("nightly 日期不是 YYYYMMDD: %s", datePart)
	}

	base, bump, err := nightlyBase(name, opts, tags)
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

	prefix := ""
	if name != "" {
		prefix = name + "-"
	}
	tag := fmt.Sprintf("%sv%s-nightly.%s", prefix, next, datePart)
	var version Version
	if name != "" {
		version = versionFromTagPrefixed(name, strings.TrimPrefix(tag, prefix))
	} else {
		version = versionFromTag(tag)
	}
	version.NightlyBase = next
	version.PreNote = fmt.Sprintf("版本号: %s（%s，prerelease=%s，channel=nightly，基版本 %s）", version.Tag, version.VersionType, boolString(version.Prerelease), next)
	return version, nil
}

func formatNightlyDate(now time.Time) string {
	return now.In(LocalLocation()).Format("20060102")
}

// nightlyBase 确定 nightly 基版本；name 非空时只在同前缀 tag 中查找。
func nightlyBase(name string, opts ResolveOptions, tags TagReader) (string, bool, error) {
	if opts.NightlyBaseVersion != "" {
		base, ok := parseBareVersion(opts.NightlyBaseVersion)
		if !ok {
			return "", false, fmt.Errorf("nightly 基版本不是 X.Y.Z: %s", opts.NightlyBaseVersion)
		}
		return base, true, nil
	}
	if tags == nil {
		return "", false, fmt.Errorf("解析 nightly 需要 Git 仓库或 nightly 基版本")
	}

	allTags, err := tags.ListTags()
	if err != nil {
		return "", false, fmt.Errorf("读取 Git tag 失败: %w", err)
	}
	if latest, ok := latestStableTag(allTags, name); ok {
		base, _ := parseBareVersion(strings.TrimPrefix(latest, namePrefix(name)))
		return base, true, nil
	}

	switch opts.NightlyFallback {
	case "error":
		return "", false, fmt.Errorf("找不到任何正式版 tag（vX.Y.Z），推不出 nightly 版本号")
	case "prerelease":
		if latest, ok := latestPrereleaseTag(allTags, name); ok {
			return latest, false, nil
		}
		return "0.0.0", true, nil
	case "prerelease_bump":
		if latest, ok := latestPrereleaseTag(allTags, name); ok {
			return latest, true, nil
		}
		return "0.0.0", true, nil
	case "prerelease_or_zero":
		if latest, ok := latestPrereleaseTag(allTags, name); ok {
			return latest, false, nil
		}
		return "0.0.0", false, nil
	default:
		return "0.0.0", true, nil
	}
}

// namePrefix 返回名称前缀对应的 tag 前缀（如 lib-），name 为空时返回空串。
func namePrefix(name string) string {
	if name == "" {
		return ""
	}
	return name + "-"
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

// versionFromTagPrefixed 从「名称-版本」构造 Version；Bare 只含版本部分（去掉名称与 v 前缀）。
func versionFromTagPrefixed(name, ver string) Version {
	version := versionFromTag(name + "-" + ver)
	version.Name = name
	version.Bare = strings.TrimPrefix(strings.TrimPrefix(ver, "v"), "V")
	version.VersionBase, version.VersionPkg = packagingVersions(version.Bare)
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

// latestStableTag 找出最新的正式版 tag；name 非空时只看 name-vX.Y.Z 形式的同前缀 tag。
func latestStableTag(tags []string, name string) (string, bool) {
	prefix := namePrefix(name)
	var latest string
	var latestVersion [3]*big.Int
	for _, tag := range tags {
		if prefix != "" && !strings.HasPrefix(tag, prefix) {
			continue
		}
		version, ok := parseStableVersion(strings.TrimPrefix(tag, prefix))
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

// latestPrereleaseTag 找出最新的预发布 tag 的裸版本；name 非空时只看同前缀 tag。
func latestPrereleaseTag(tags []string, name string) (string, bool) {
	prefix := namePrefix(name)
	var latest string
	var latestVersion [3]*big.Int
	for _, tag := range tags {
		if prefix != "" && !strings.HasPrefix(tag, prefix) {
			continue
		}
		match := prereleaseBasePattern.FindStringSubmatch(strings.TrimPrefix(tag, prefix))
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
