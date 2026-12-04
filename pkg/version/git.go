package version

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// GitRepository 通过本地 git 命令读取仓库 Tag 与提交信息。
type GitRepository struct {
	workspace string
}

// NewGitRepository 创建指向指定工作区的 Git 仓库读取器；workspace 为空时使用当前目录。
func NewGitRepository(workspace string) *GitRepository {
	if workspace == "" {
		workspace = "."
		if cwd, err := os.Getwd(); err == nil {
			workspace = cwd
		}
	}
	return &GitRepository{workspace: workspace}
}

// ListTags 返回本地全部 Tag。
func (r *GitRepository) ListTags() ([]string, error) {
	output, err := r.run("tag", "--list")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(output) == "" {
		return nil, nil
	}
	return strings.Split(strings.TrimSuffix(output, "\n"), "\n"), nil
}

// FetchTags 尽力从远端拉取 Tag。
func (r *GitRepository) FetchTags() error {
	_, err := r.run("fetch", "--tags", "--quiet", "--force")
	return err
}

// TagCommit 返回 Tag 指向的完整提交 SHA。
func (r *GitRepository) TagCommit(tag string) (string, error) {
	output, err := r.run("rev-parse", "--verify", "--quiet", "refs/tags/"+tag+"^{commit}")
	return strings.TrimSpace(output), err
}

// HeadCommit 返回当前 HEAD 的完整提交 SHA。
func (r *GitRepository) HeadCommit() (string, error) {
	output, err := r.run("rev-parse", "--verify", "HEAD^{commit}")
	return strings.TrimSpace(output), err
}

// HeadCommitShort 返回当前 HEAD 的短提交 SHA。
func (r *GitRepository) HeadCommitShort() (string, error) {
	output, err := r.run("rev-parse", "--short", "HEAD")
	return strings.TrimSpace(output), err
}

func (r *GitRepository) run(args ...string) (string, error) {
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
	// Git 警告写入 stderr，不能混进 Action 日志的 stdout。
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
