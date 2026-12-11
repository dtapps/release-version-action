package version

import (
	"fmt"
	"io"
	"strings"
)

// ValidateOptions 控制版本校验行为。
type ValidateOptions struct {
	FetchTags            bool
	AllowExistingNightly bool
	// Prefixed 为 true 时按「名称-版本」形式（如 lib-v1.2.3）校验，
	// 与已有正式版的新旧比较只看同前缀 tag。
	Prefixed bool
}

// ValidationResult 是校验通过后的版本与 Tag 信息。
type ValidationResult struct {
	Tag          string
	Prerelease   bool
	TagExists    bool
	TagCommit    string
	LatestStable string
	HeadCommit   string
}

// Repository 是校验所需的 Git 仓库能力，便于替换为自定义实现。
type Repository interface {
	TagReader
	FetchTags() error
	TagCommit(tag string) (string, error)
	HeadCommit() (string, error)
	HeadCommitShort() (string, error)
}

// ValidateVersion 校验具体版本号与 Git Tag：检查重复 Tag 和正式版新旧关系。
// 传入裸 nightly 会失败，调用方应先通过 ResolveVersion 得到具体 Tag。
// 拉取远端 Tag 失败只写入 stderr 提示，不阻断校验。
func ValidateVersion(input string, opts ValidateOptions, repo Repository, stderr io.Writer) (ValidationResult, error) {
	var resolved Version
	var err error
	if opts.Prefixed {
		resolved, err = ResolveVersionPrefixed(input, ResolveOptions{}, nil)
	} else {
		resolved, err = ResolveVersion(input, ResolveOptions{}, nil)
	}
	if err != nil {
		return ValidationResult{}, err
	}

	if opts.FetchTags {
		if err := repo.FetchTags(); err != nil {
			_, _ = fmt.Fprintln(stderr, "提示：拉取远端 tag 失败，继续使用本地 tag；离线校验可设置 fetch_tags=false")
		}
	}
	tags, err := repo.ListTags()
	if err != nil {
		return ValidationResult{}, fmt.Errorf("当前目录不是可读取的 Git 仓库: %w", err)
	}
	head, err := repo.HeadCommit()
	if err != nil {
		return ValidationResult{}, fmt.Errorf("读取 HEAD 失败: %w", err)
	}

	result := ValidationResult{
		Tag:        resolved.Tag,
		Prerelease: resolved.Prerelease,
		HeadCommit: head,
	}
	if latest, ok := latestStableTag(tags, resolved.Name); ok {
		result.LatestStable = latest
	}
	for _, tag := range tags {
		if tag != resolved.Tag {
			continue
		}
		result.TagExists = true
		result.TagCommit, err = repo.TagCommit(tag)
		if err != nil {
			return ValidationResult{}, fmt.Errorf("读取 tag %s 的提交失败: %w", tag, err)
		}
		break
	}

	if result.TagExists {
		allowNightly := opts.AllowExistingNightly && resolved.Prerelease && resolved.Channel == "nightly"
		if !allowNightly {
			return result, fmt.Errorf("tag %s 已存在，不能重复发布（已有指向 %s，当前 HEAD %s）；nightly 如需同日重跑可设置 allow_existing_nightly=true", resolved.Tag, result.TagCommit, head)
		}
	}

	if !resolved.Prerelease {
		// 前缀模式下先去掉名称前缀再比较版本核心。
		currentTag := strings.TrimPrefix(resolved.Tag, namePrefix(resolved.Name))
		current, ok := parseVersionCore(currentTag)
		if ok && result.LatestStable != "" {
			latest, _ := parseStableVersion(strings.TrimPrefix(result.LatestStable, namePrefix(resolved.Name)))
			if compareVersions(current, latest) < 0 {
				return result, fmt.Errorf("版本号 %s 比已有的正式版 %s 旧", resolved.Tag, result.LatestStable)
			}
		}
	}
	return result, nil
}
