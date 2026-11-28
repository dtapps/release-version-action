package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type ValidateOptions struct {
	FetchTags            bool
	AllowExistingNightly bool
}

type ValidationResult struct {
	Tag          string
	Prerelease   bool
	TagExists    bool
	TagCommit    string
	LatestStable string
	HeadCommit   string
}

type repository interface {
	tagReader
	FetchTags() error
	TagCommit(tag string) (string, error)
	HeadCommit() (string, error)
	HeadCommitShort() (string, error)
}

type gitRepository struct {
	workspace string
}

func newGitRepository() *gitRepository {
	workspace, err := os.Getwd()
	if err != nil {
		workspace = "."
	}
	if configured := os.Getenv("PLUGIN_WORKSPACE"); configured != "" {
		workspace = configured
	}
	return &gitRepository{workspace: workspace}
}

func (r *gitRepository) ListTags() ([]string, error) {
	output, err := r.run("tag", "--list")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(output) == "" {
		return nil, nil
	}
	return strings.Split(strings.TrimSuffix(output, "\n"), "\n"), nil
}

func (r *gitRepository) FetchTags() error {
	_, err := r.run("fetch", "--tags", "--quiet", "--force")
	return err
}

func (r *gitRepository) TagCommit(tag string) (string, error) {
	output, err := r.run("rev-parse", "--verify", "--quiet", "refs/tags/"+tag+"^{commit}")
	return strings.TrimSpace(output), err
}

func (r *gitRepository) HeadCommit() (string, error) {
	output, err := r.run("rev-parse", "--verify", "HEAD^{commit}")
	return strings.TrimSpace(output), err
}

func (r *gitRepository) HeadCommitShort() (string, error) {
	output, err := r.run("rev-parse", "--short", "HEAD")
	return strings.TrimSpace(output), err
}

func (r *gitRepository) run(args ...string) (string, error) {
	workspace, err := filepath.Abs(r.workspace)
	if err != nil {
		return "", fmt.Errorf("工作区路径无效: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	gitArgs := []string{"-c", "safe.directory=" + workspace, "-C", workspace}
	gitArgs = append(gitArgs, args...)
	command := exec.CommandContext(ctx, "git", gitArgs...) // #nosec G204 -- 参数仅含固定子命令、工作区路径和已校验的 tag，不经过 shell。
	command.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	// Git 警告写入 stderr，不能混进后续 set-output 的 stdout。
	output, err := command.Output()
	if err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("git %s 超时", args[0])
		}
		message := ""
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			message = strings.TrimSpace(string(exitErr.Stderr))
		}
		if message == "" {
			message = err.Error()
		}
		return "", fmt.Errorf("git %s 失败: %s", args[0], message)
	}
	return string(output), nil
}

func validateVersion(input string, opts ValidateOptions, repo repository, stderr io.Writer) (ValidationResult, error) {
	version, err := resolveVersion(input, ResolveOptions{}, nil)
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
		Tag:        version.Tag,
		Prerelease: version.Prerelease,
		HeadCommit: head,
	}
	if latest, ok := latestStableTag(tags); ok {
		result.LatestStable = latest
	}
	for _, tag := range tags {
		if tag != version.Tag {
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
		allowNightly := opts.AllowExistingNightly && version.Prerelease && version.Channel == "nightly"
		if !allowNightly {
			return result, fmt.Errorf("tag %s 已存在，不能重复发布（已有指向 %s，当前 HEAD %s）；nightly 如需同日重跑可设置 allow_existing_nightly=true", version.Tag, result.TagCommit, head)
		}
	}

	if !version.Prerelease {
		current, ok := parseVersionCore(version.Tag)
		if ok && result.LatestStable != "" {
			latest, _ := parseStableVersion(result.LatestStable)
			if compareVersions(current, latest) < 0 {
				return result, fmt.Errorf("版本号 %s 比已有的正式版 %s 旧", version.Tag, result.LatestStable)
			}
		}
	}
	return result, nil
}
