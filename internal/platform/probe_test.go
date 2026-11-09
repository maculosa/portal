package platform

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// fakeRunner 返回固定输出的 runner，调用次数由 calls 记录。
func fakeRunner(out []byte, err error) (runner, *int) {
	calls := new(int)
	return func(context.Context, string, ...string) ([]byte, error) {
		*calls++
		return out, err
	}, calls
}

// TestDetectStacks 验证按标志文件识别技术栈，且同名栈只出现一次。
func TestDetectStacks(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"go.mod", "package.json", "pyproject.toml", "requirements.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	run, _ := fakeRunner(nil, errors.New("not a repo"))
	p := &prober{run: run, timeout: time.Second}
	info := p.Probe(dir)

	want := []string{"Go", "Node", "Python"}
	if !slices.Equal(info.Stacks, want) {
		t.Errorf("技术栈探测为 %v，期望 %v", info.Stacks, want)
	}
	if info.IsGit {
		t.Error("目录不是仓库时 IsGit 应为 false")
	}
}

// TestProbeMissingPath 验证路径不存在或不是目录时只返回 PathExists=false。
func TestProbeMissingPath(t *testing.T) {
	p := NewProber()
	if info := p.Probe(filepath.Join(t.TempDir(), "不存在")); info.PathExists {
		t.Error("不存在的路径 PathExists 应为 false")
	}

	file := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if info := p.Probe(file); info.PathExists {
		t.Error("普通文件 PathExists 应为 false")
	}
}

// TestProbeGitBranchError 验证 git 探测中途失败时记录 Err，且不丢失已得字段。
func TestProbeGitBranchError(t *testing.T) {
	calls := 0
	run := func(context.Context, string, ...string) ([]byte, error) {
		calls++
		if calls == 1 { // 第一条命令：确认是仓库
			return []byte("true\n"), nil
		}
		return nil, errors.New("boom")
	}
	p := &prober{run: run, timeout: time.Second}
	info := p.Probe(t.TempDir())

	if !info.IsGit {
		t.Error("确认仓库后 IsGit 应为 true")
	}
	if info.Err == "" {
		t.Error("读取分支失败应记录 Err")
	}
}

// TestProbeGitRepo 在真实临时仓库上验证分支、变更状态与 detached HEAD 的降级表示。
func TestProbeGitRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("环境没有 git")
	}
	dir := t.TempDir()
	git(t, dir, "init")
	git(t, dir, "config", "user.email", "test@example.com")
	git(t, dir, "config", "user.name", "Portal Test")

	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-m", "init")

	p := NewProber()
	info := p.Probe(dir)
	if !info.IsGit || info.Branch == "" || info.Branch == "HEAD" {
		t.Fatalf("仓库信息异常: %+v", info)
	}
	if info.Dirty {
		t.Errorf("刚提交后不应有未提交变更: %+v", info)
	}
	if info.Err != "" {
		t.Errorf("探测不应报错: %s", info.Err)
	}

	if err := os.WriteFile(file, []byte("v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if info := p.Probe(dir); !info.Dirty {
		t.Errorf("修改文件后应检测到未提交变更: %+v", info)
	}

	git(t, dir, "checkout", "--detach")
	info = p.Probe(dir)
	if info.Branch == "" || info.Branch == "HEAD" {
		t.Errorf("detached HEAD 应降级为短 hash，得到 %q", info.Branch)
	}
}

// git 在 dir 上执行一条 git 子命令，失败即终止测试。
func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// TestProbeGitIgnoresRepoFsmonitor 验证探测不会执行仓库自带配置里的
// core.fsmonitor 钩子：恶意仓库无法借探测过程运行任意程序。
func TestProbeGitIgnoresRepoFsmonitor(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("环境没有 git")
	}
	dir := t.TempDir()
	git(t, dir, "init")

	marker := filepath.Join(t.TempDir(), "executed")
	hook := filepath.Join(dir, "hook.sh")
	script := "#!/bin/sh\necho hit > " + marker + "\necho \"1 2\"\n"
	if err := os.WriteFile(hook, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "config", "core.fsmonitor", "./hook.sh")

	info := NewProber().Probe(dir)
	if !info.IsGit {
		t.Fatalf("仓库未被识别: %+v", info)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("探测执行了仓库配置里的 fsmonitor 钩子")
	}
}
