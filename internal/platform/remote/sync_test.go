//go:build unix

package remote

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	execpkg "cc.banmao.portal/portal/internal/platform/exec"
)

// TestSyncArgv 验证 rsync 参数构造：选项、排除、ssh 串与路径补尾斜杠。
func TestSyncArgv(t *testing.T) {
	const defaultSSH = "ssh -o BatchMode=yes -o ConnectTimeout=10 -o ServerAliveInterval=30"
	cases := []struct {
		name   string
		target RemoteTarget
		local  string
		opts   SyncOptions
		want   []string
	}{
		{
			name:   "基本",
			target: RemoteTarget{Host: "dev-box", Dir: "/srv/app"},
			local:  "/tmp/dist",
			want:   []string{"rsync", "-avz", "--human-readable", "-e", defaultSSH, "/tmp/dist/", "dev-box:/srv/app/"},
		},
		{
			name:   "端口用户与删除排除",
			target: RemoteTarget{Host: "10.0.0.8", Port: 2222, User: "deploy", Dir: "~/apps/portal"},
			local:  "/p/dist",
			opts:   SyncOptions{Excludes: []string{"node_modules", "*.log"}, DeleteExtraneous: true},
			want: []string{"rsync", "-avz", "--human-readable", "--delete",
				"--exclude", "node_modules", "--exclude", "*.log", "-e",
				"ssh -p 2222 -o BatchMode=yes -o ConnectTimeout=10 -o ServerAliveInterval=30",
				"/p/dist/", "deploy@10.0.0.8:~/apps/portal/"},
		},
		{
			name:   "已有尾斜杠不重复",
			target: RemoteTarget{Host: "dev-box", Dir: "/srv/app/"},
			local:  "/tmp/dist/",
			want:   []string{"rsync", "-avz", "--human-readable", "-e", defaultSSH, "/tmp/dist/", "dev-box:/srv/app/"},
		},
		{
			name:   "空白排除项被忽略",
			target: RemoteTarget{Host: "dev-box", Dir: "/srv"},
			local:  "/tmp/dist",
			opts:   SyncOptions{Excludes: []string{"", "  "}},
			want:   []string{"rsync", "-avz", "--human-readable", "-e", defaultSSH, "/tmp/dist/", "dev-box:/srv/"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := syncArgv("rsync", tc.target, tc.local, tc.opts)
			if !slices.Equal(got, tc.want) {
				t.Errorf("argv 为 %q\n期望 %q", got, tc.want)
			}
		})
	}
}

// writeFakeSync 在临时目录写入一个可执行的假 rsync 脚本，返回其路径。
func writeFakeSync(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rsync")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// startSync 用 runner 启动一次上传，返回会话与「等待结果」的函数。
func startSync(t *testing.T, runner *syncRunner, target RemoteTarget, local string,
	opts SyncOptions) (execpkg.Session, func(time.Duration) (taskResult, bool)) {

	t.Helper()
	var mu sync.Mutex
	var res taskResult
	done := make(chan struct{})
	session, err := runner.Start(target, local, opts,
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

// TestSyncRunsFakeRSync 验证参数原样传给 rsync、输出清洗与退出码。
func TestSyncRunsFakeRSync(t *testing.T) {
	fake := writeFakeSync(t, `
for a in "$@"; do echo "arg:$a"; done
printf '\033[32msending incremental file list\033[0m\n'
printf 'progress 10%%\rprogress 100%%\r\n'
echo "rsync: [receiver] write failed" 1>&2
exit 23
`)
	runner := &syncRunner{bin: fake}
	_, wait := startSync(t, runner, RemoteTarget{Host: "dev-box", Dir: "/srv/app"}, "/tmp/dist", SyncOptions{})
	res, ok := wait(10 * time.Second)
	if !ok {
		t.Fatal("假 rsync 未在 10 秒内结束")
	}
	if res.code != 23 || res.stopped {
		t.Errorf("退出结果异常：code=%d stopped=%v", res.code, res.stopped)
	}
	want := []string{
		"arg:-avz", "arg:--human-readable", "arg:-e",
		"arg:ssh -o BatchMode=yes -o ConnectTimeout=10 -o ServerAliveInterval=30",
		"arg:/tmp/dist/", "arg:dev-box:/srv/app/",
		"sending incremental file list", "progress 100%", "rsync: [receiver] write failed",
	}
	if !slices.Equal(res.lines, want) {
		t.Errorf("输出为 %q\n期望 %q", res.lines, want)
	}
}

// TestSyncStopKillsGroup 验证停止会终止本地 rsync 进程组（含后台子进程）。
func TestSyncStopKillsGroup(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	fake := writeFakeSync(t, fmt.Sprintf("sleep 30 &\necho $! > %q\nwait\n", pidFile))

	runner := &syncRunner{bin: fake}
	session, wait := startSync(t, runner, RemoteTarget{Host: "dev-box", Dir: "/srv/x"}, "/tmp/dist", SyncOptions{})
	// 全量并发跑测试时进程创建可能明显变慢，这里用充裕上限避免偶发超时。
	childPID := waitForPid(t, pidFile, 15*time.Second)

	session.Stop()
	res, ok := wait(10 * time.Second)
	if !ok {
		t.Fatal("停止后假 rsync 未在 10 秒内结束")
	}
	if !res.stopped || res.code != -1 {
		t.Errorf("停止结果异常：code=%d stopped=%v", res.code, res.stopped)
	}
	if err := waitProcessExit(childPID, 10*time.Second); err != nil {
		t.Errorf("后台子进程 %d 仍存活，说明没有终止整个进程组", childPID)
	}
}

// TestSyncStartError 验证 rsync 无法启动时错误向上传递。
func TestSyncStartError(t *testing.T) {
	runner := &syncRunner{bin: filepath.Join(t.TempDir(), "不存在的-rsync")}
	_, err := runner.Start(RemoteTarget{Host: "dev-box", Dir: "/srv"}, "/tmp/dist",
		SyncOptions{}, func(string) {}, func(int, bool) {})
	if err == nil {
		t.Fatal("rsync 不存在时应返回错误")
	}
	if !strings.Contains(err.Error(), "不存在的-rsync") {
		t.Errorf("错误应指向具体路径，得到 %v", err)
	}
}
