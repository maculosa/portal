//go:build unix

package exec

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// TestCleanLine 验证输出清洗：ANSI 剥离与 \r 覆盖。
func TestCleanLine(t *testing.T) {
	cases := []struct{ in, want string }{
		{"\x1b[32mok\x1b[0m\n", "ok"},
		{"progress 10%\rprogress 100%\r\n", "progress 100%"},
		{"plain text\n", "plain text"},
		{"\x1b]8;;https://example.com\x07link\x1b]8;;\x07\n", "link"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := cleanLine(tc.in); got != tc.want {
			t.Errorf("cleanLine(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

// taskResult 是一次运行收集到的输出与退出结果。
type taskResult struct {
	lines   []string
	code    int
	stopped bool
}

// startTask 启动一条命令，返回会话与「等待结果」的函数。
func startTask(t *testing.T, dir, command string, env []string) (Session, func(timeout time.Duration) (taskResult, bool)) {
	t.Helper()
	return startTaskWith(t, NewRunner(), dir, command, env)
}

// startTaskWith 用指定的 Runner 启动一条命令；注入同一个 Runner 便于断言
// 它解析出的 PATH 等环境细节。
func startTaskWith(t *testing.T, runner Runner, dir, command string,
	env []string) (Session, func(timeout time.Duration) (taskResult, bool)) {
	t.Helper()
	var mu sync.Mutex
	var res taskResult
	done := make(chan struct{})
	session, err := runner.Start(dir, command, env,
		func(line string) {
			mu.Lock()
			res.lines = append(res.lines, line)
			mu.Unlock()
		},
		func(code int, stopped bool) {
			mu.Lock()
			res.code, res.stopped = code, stopped
			mu.Unlock()
			close(done)
		})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	wait := func(timeout time.Duration) (taskResult, bool) {
		select {
		case <-done:
		case <-time.After(timeout):
			return taskResult{}, false
		}
		mu.Lock()
		defer mu.Unlock()
		out := res
		out.lines = slices.Clone(res.lines)
		return out, true
	}
	return session, wait
}

// TestRunnerOutputAndExitCode 验证输出逐行回调与退出码，stderr 与 stdout 合并。
func TestRunnerOutputAndExitCode(t *testing.T) {
	_, wait := startTask(t, t.TempDir(), "echo one; echo two 1>&2; exit 3", nil)
	res, ok := wait(10 * time.Second)
	if !ok {
		t.Fatal("命令未在 10 秒内结束")
	}
	if res.code != 3 || res.stopped {
		t.Errorf("退出结果异常：code=%d stopped=%v", res.code, res.stopped)
	}
	if want := []string{"one", "two"}; !slices.Equal(res.lines, want) {
		t.Errorf("输出为 %q，期望 %q", res.lines, want)
	}
}

// TestRunnerWorkDirAndEnv 验证工作目录与追加的环境变量。
func TestRunnerWorkDirAndEnv(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "marker.txt"), []byte("here\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 用读文件而不是 pwd：不受符号链接解析差异影响。
	_, wait := startTask(t, dir, "cat marker.txt; echo $PORT", []string{"PORT=3000"})
	res, ok := wait(10 * time.Second)
	if !ok {
		t.Fatal("命令未在 10 秒内结束")
	}
	if want := []string{"here", "3000"}; !slices.Equal(res.lines, want) {
		t.Errorf("输出为 %q，期望 %q", res.lines, want)
	}
	if res.code != 0 {
		t.Errorf("退出码为 %d，期望 0", res.code)
	}
}

// TestRunnerUsesLoginPATH 验证任务用的是登录 shell 的 PATH（而非应用自身），
// 且该 PATH 来自用户默认 shell 的交互式配置（.zshrc 里追加的 pnpm 等目录也能被带上）。
func TestRunnerUsesLoginPATH(t *testing.T) {
	runner := NewRunner()
	want := runner.(*shellRunner).loginPATH()
	if want == "" {
		t.Skip("无法解析登录 PATH")
	}

	_, wait := startTaskWith(t, runner, t.TempDir(), "echo $PATH", nil)
	res, ok := wait(10 * time.Second)
	if !ok {
		t.Fatal("命令未在 10 秒内结束")
	}
	if len(res.lines) != 1 || res.lines[0] != want {
		t.Errorf("任务的 PATH 与登录 PATH 不一致：%q vs %q", res.lines, want)
	}
}

// TestPathBetween 验证只取标记之间的 PATH，profile 打印的横幅不会混入。
func TestPathBetween(t *testing.T) {
	cases := []struct{ in, want string }{
		{"banner\n" + pathMarkBegin + "/usr/bin:/bin" + pathMarkEnd + "\n", "/usr/bin:/bin"},
		{pathMarkBegin + " /opt/homebrew/bin " + pathMarkEnd, "/opt/homebrew/bin"},
		{"no marker", ""},
		{pathMarkBegin + "/usr/bin", ""},
	}
	for _, tc := range cases {
		if got := pathBetween(tc.in); got != tc.want {
			t.Errorf("pathBetween(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

// TestRunnerStopKillsGroup 验证停止会终止整个进程组（含后台子进程）。
func TestRunnerStopKillsGroup(t *testing.T) {
	dir := t.TempDir()
	// 后台子进程是「只杀 shell 会留下」的典型：先记下它的 PID 再等待。
	session, wait := startTask(t, dir, "sleep 30 & echo $! > child.pid; wait", nil)
	// 全量并发跑测试时进程创建可能明显变慢，这里用充裕上限避免偶发超时。
	childPID := waitForPid(t, filepath.Join(dir, "child.pid"), 15*time.Second)

	session.Stop()
	res, ok := wait(10 * time.Second)
	if !ok {
		t.Fatal("停止后进程未在 10 秒内结束")
	}
	if !res.stopped || res.code != -1 {
		t.Errorf("停止结果异常：code=%d stopped=%v", res.code, res.stopped)
	}
	if err := waitProcessExit(childPID, 10*time.Second); err != nil {
		t.Errorf("后台子进程 %d 仍存活，说明没有终止整个进程组", childPID)
	}
}

// TestRunnerStopTwice 验证重复停止是空操作，不影响退出结果。
func TestRunnerStopTwice(t *testing.T) {
	session, wait := startTask(t, t.TempDir(), "sleep 30", nil)
	session.Stop()
	session.Stop()
	if _, ok := wait(3 * time.Second); !ok {
		t.Fatal("重复停止后进程未结束")
	}
}

// waitForPid 等待进程号文件出现并解析其中的 PID。
func waitForPid(t *testing.T, path string, timeout time.Duration) int {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(path); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && pid > 0 {
				return pid
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("未等到 %s 中的进程号", path)
	return 0
}

// waitProcessExit 等待进程消失；超时返回最后观测到的存活状态。
func waitProcessExit(pid int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !processAlive(pid) {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return syscall.ESRCH
}

// processAlive 报告进程是否仍以非僵尸状态存在。
func processAlive(pid int) bool {
	if err := syscall.Kill(pid, 0); err != nil {
		return false // ESRCH：已消失
	}
	// 还留着僵尸进程时视作已结束（父进程已死，等待系统回收）。
	out, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return true
	}
	return !strings.Contains(strings.ToUpper(strings.TrimSpace(string(out))), "Z")
}
