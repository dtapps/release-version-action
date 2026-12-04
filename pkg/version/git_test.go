package version

import (
	"context"
	"os"
	"os/exec"
	"testing"
)

// runGit 在指定目录执行固定 git 子命令，用于测试辅助。
func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", dir}, args...)...) // #nosec G204 -- 测试辅助：仅在 t.TempDir() 创建的临时仓库上执行固定 git 子命令。
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v 失败: %v\n%s", args, err, out)
	}
}

// initTempRepo 在临时目录创建带一次空提交和 v1.2.3 Tag 的真实 Git 仓库。
func initTempRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "--quiet")
	runGit(t, dir, "config", "user.name", "test")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "--message", "init")
	runGit(t, dir, "tag", "v1.2.3")
	return dir
}

func TestGitRepositoryListTags(t *testing.T) {
	tags, err := NewGitRepository(initTempRepo(t)).ListTags()
	if err != nil {
		t.Fatalf("ListTags() error = %v", err)
	}
	if len(tags) != 1 || tags[0] != "v1.2.3" {
		t.Fatalf("ListTags() = %v", tags)
	}
}

func TestGitRepositoryTagCommitAndHead(t *testing.T) {
	repo := NewGitRepository(initTempRepo(t))
	commit, err := repo.TagCommit("v1.2.3")
	if err != nil {
		t.Fatalf("TagCommit() error = %v", err)
	}
	if len(commit) != 40 {
		t.Fatalf("TagCommit() = %q", commit)
	}
	head, err := repo.HeadCommit()
	if err != nil || head != commit {
		t.Fatalf("HeadCommit() = %q, %v", head, err)
	}
	if _, err := repo.TagCommit("v9.9.9"); err == nil {
		t.Fatal("TagCommit() on missing tag should fail")
	}
}
