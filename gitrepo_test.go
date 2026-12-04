package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// initTempRepo 创建带一次空提交的临时 Git 仓库，返回仓库路径。
// 添加一个指向不存在路径的远端，使 fetch_tags 的 git fetch 确定性失败，覆盖告警分支。
func initTempRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "test")
	runGit(t, dir, "commit", "--allow-empty", "-m", "init")
	runGit(t, dir, "remote", "add", "origin", "/nonexistent/release-version-action-fake.git")
	return dir
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	command := exec.CommandContext(context.Background(), "git", append([]string{"-C", dir}, args...)...) // #nosec G204 -- 测试辅助仅对 t.TempDir 中的仓库执行固定 git 子命令，参数由测试自身提供，不经过 shell。
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestNewGitRepositoryFallsBackToWorkingDirectory(t *testing.T) {
	clearActionEnv(t)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if got := newGitRepository().workspace; got != cwd {
		t.Fatalf("workspace = %q, want %q", got, cwd)
	}
}

func TestRunValidatePassesWithExistingStableTag(t *testing.T) {
	clearActionEnv(t)
	repoDir := initTempRepo(t)
	runGit(t, repoDir, "tag", "v1.2.3")
	t.Setenv("GITHUB_WORKSPACE", repoDir)
	t.Setenv("INPUT_MODE", "validate")
	t.Setenv("INPUT_VERSION", "v1.2.4")
	outputPath := setupOutputFile(t)
	var stdout, stderr bytes.Buffer
	if err := run(&stdout, &stderr); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	for _, want := range []string{
		"校验通过：tag v1.2.4 不存在，可以发布",
		"校验通过：比上一个正式版 v1.2.3 新",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout.String())
		}
	}
	for _, want := range []string{
		"validated=true\n",
		"latest_stable=v1.2.3\n",
		"tag_exists=false\n",
		"head_commit=",
	} {
		if !strings.Contains(readOutputFile(t, outputPath), want) {
			t.Errorf("GITHUB_OUTPUT missing %q", want)
		}
	}
	// 临时仓库没有远端，fetch_tags 默认开启时应只告警并继续使用本地 Tag。
	if !strings.Contains(stderr.String(), "拉取远端 tag 失败") {
		t.Errorf("stderr missing fetch warning:\n%s", stderr.String())
	}
}

func TestRunValidateRejectsDuplicateTag(t *testing.T) {
	clearActionEnv(t)
	repoDir := initTempRepo(t)
	runGit(t, repoDir, "tag", "v1.2.3")
	t.Setenv("GITHUB_WORKSPACE", repoDir)
	t.Setenv("INPUT_MODE", "validate")
	t.Setenv("INPUT_VERSION", "v1.2.3")
	t.Setenv("INPUT_FETCH_TAGS", "false")
	var stdout, stderr bytes.Buffer
	if err := run(&stdout, &stderr); err == nil {
		t.Fatal("run() should fail for duplicate tag")
	} else if !strings.Contains(err.Error(), "已存在") {
		t.Fatalf("run() error = %v", err)
	}
}

func TestRunParseNightlyFallsBackToZeroWithoutStableTags(t *testing.T) {
	clearActionEnv(t)
	repoDir := initTempRepo(t)
	t.Setenv("GITHUB_WORKSPACE", repoDir)
	t.Setenv("INPUT_MODE", "parse")
	t.Setenv("INPUT_VERSION", "nightly")
	t.Setenv("INPUT_NIGHTLY_DATE", "20261127")
	t.Setenv("INPUT_NIGHTLY_FALLBACK", "prerelease_bump")
	outputPath := setupOutputFile(t)
	var stdout, stderr bytes.Buffer
	if err := run(&stdout, &stderr); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	for _, want := range []string{
		"tag=v0.0.1-nightly.20261127\n",
		"nightly_base=0.0.1\n",
		"channel=nightly\n",
	} {
		if !strings.Contains(readOutputFile(t, outputPath), want) {
			t.Errorf("GITHUB_OUTPUT missing %q", want)
		}
	}
}
