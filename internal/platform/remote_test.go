//go:build unix

package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestSSHArgv 验证 ssh 参数构造：端口、用户、`--` 终止符与目录前置。
func TestSSHArgv(t *testing.T) {
	cases := []struct {
		name    string
		target  RemoteTarget
		command string
		want    []string
	}{
		{
			name:    "别名",
			target:  RemoteTarget{Host: "dev-box"},
			command: "uname -a",
			want: []string{"ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10",
				"-o", "ServerAliveInterval=30", "--", "dev-box", "uname -a"},
		},
		{
			name:    "user@host 加端口",
			target:  RemoteTarget{Host: "10.0.0.8", Port: 2222, User: "deploy"},
			command: "uptime",
			want: []string{"ssh", "-p", "2222", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10",
				"-o", "ServerAliveInterval=30", "--", "deploy@10.0.0.8", "uptime"},
		},
		{
			name:    "家目录目录",
			target:  RemoteTarget{Host: "dev-box", Dir: "~/apps/portal"},
			command: "ls -la",
			want: []string{"ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10",
				"-o", "ServerAliveInterval=30", "--", "dev-box", "cd ~/'apps/portal' && ls -la"},
		},
		{
			name:    "裸 ~ 目录",
			target:  RemoteTarget{Host: "dev-box", Dir: "~"},
			command: "pwd",
			want: []string{"ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10",
				"-o", "ServerAliveInterval=30", "--", "dev-box", "cd ~ && pwd"},
		},
		{
			name:    "目录含空格与单引号",
			target:  RemoteTarget{Host: "dev-box", Dir: `/srv/my app's dir`},
			command: "ls",
			want: []string{"ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10",
				"-o", "ServerAliveInterval=30", "--", "dev-box", `cd '/srv/my app'\''s dir' && ls`},
		},
		{
			name:    "无目录",
			target:  RemoteTarget{Host: "dev-box"},
			command: "echo hi && echo bye",
			want: []string{"ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10",
				"-o", "ServerAliveInterval=30", "--", "dev-box", "echo hi && echo bye"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := sshArgv("ssh", tc.target, tc.command)
			if !slices.Equal(got, tc.want) {
				t.Errorf("argv 为 %q\n期望 %q", got, tc.want)
			}
		})
	}
}

// writeFakeSSH 在临时目录写入一个可执行的假 ssh 脚本，返回其路径。
func writeFakeSSH(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ssh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// startRemote 用 runner 启动一次远端执行，返回会话与「等待结果」的函数。
func startRemote(t *testing.T, runner RemoteRunner, target RemoteTarget, command string) (Session, func(time.Duration) (taskResult, bool)) {
	t.Helper()
	var mu sync.Mutex
	var res taskResult
	done := make(chan struct{})
	session, err := runner.Start(target, command,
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

// TestRemoteRunsFakeSSH 验证参数原样传给 ssh、输出清洗与退出码。
func TestRemoteRunsFakeSSH(t *testing.T) {
	fake := writeFakeSSH(t, `
for a in "$@"; do echo "arg:$a"; done
printf '\033[32mcolored\033[0m\n'
printf 'progress 10%%\rprogress 100%%\r\n'
echo "oops" 1>&2
exit 7
`)
	runner := &remoteRunner{sshPath: fake}
	_, wait := startRemote(t, runner, RemoteTarget{Host: "dev-box", Dir: "~/apps/portal"}, "uname -a")
	res, ok := wait(10 * time.Second)
	if !ok {
		t.Fatal("假 ssh 未在 10 秒内结束")
	}
	if res.code != 7 || res.stopped {
		t.Errorf("退出结果异常：code=%d stopped=%v", res.code, res.stopped)
	}
	want := []string{
		"arg:-o", "arg:BatchMode=yes",
		"arg:-o", "arg:ConnectTimeout=10",
		"arg:-o", "arg:ServerAliveInterval=30",
		"arg:--", "arg:dev-box",
		"arg:cd ~/'apps/portal' && uname -a", // 整条远程命令是单个参数
		"colored", "progress 100%", "oops",
	}
	if !slices.Equal(res.lines, want) {
		t.Errorf("输出为 %q\n期望 %q", res.lines, want)
	}
}

// TestRemoteStopKillsGroup 验证停止会终止本地 ssh 进程组（含后台子进程）。
func TestRemoteStopKillsGroup(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	fake := writeFakeSSH(t, fmt.Sprintf("sleep 30 &\necho $! > %q\nwait\n", pidFile))

	runner := &remoteRunner{sshPath: fake}
	session, wait := startRemote(t, runner, RemoteTarget{Host: "dev-box"}, "sleep 30")
	childPID := waitForPid(t, pidFile, 5*time.Second)

	session.Stop()
	res, ok := wait(3 * time.Second)
	if !ok {
		t.Fatal("停止后假 ssh 未在 3 秒内结束")
	}
	if !res.stopped || res.code != -1 {
		t.Errorf("停止结果异常：code=%d stopped=%v", res.code, res.stopped)
	}
	if err := waitProcessExit(childPID, 3*time.Second); err != nil {
		t.Errorf("后台子进程 %d 仍存活，说明没有终止整个进程组", childPID)
	}
}

// TestSSHTerminalArgv 验证「在终端中打开」按当前终端选择构造命令。
func TestSSHTerminalArgv(t *testing.T) {
	var got []string
	term := &sshTerminal{
		chooser: chooserOf(AppChoice{ID: "wezterm", bin: "wezterm"}, AppChoice{}),
		launch: func(name string, args ...string) error {
			got = append([]string{name}, args...)
			return nil
		},
	}
	if err := term.OpenSSH(RemoteTarget{Host: "10.0.0.8", Port: 2222, User: "deploy"}); err != nil {
		t.Fatalf("OpenSSH: %v", err)
	}
	want := []string{"wezterm", "start", "--", "ssh", "-p", "2222", "deploy@10.0.0.8"}
	if !slices.Equal(got, want) {
		t.Errorf("参数为 %q，期望 %q", got, want)
	}
}

// TestSSHTerminalSwitched 验证切换到系统终端后经 osascript 打开 ssh。
func TestSSHTerminalSwitched(t *testing.T) {
	var got []string
	term := &sshTerminal{
		chooser: chooserOf(AppChoice{ID: "terminal", app: "Terminal"}, AppChoice{}),
		launch: func(name string, args ...string) error {
			got = append([]string{name}, args...)
			return nil
		},
	}
	if err := term.OpenSSH(RemoteTarget{Host: "web-1"}); err != nil {
		t.Fatalf("OpenSSH: %v", err)
	}
	if len(got) != 3 || got[0] != "osascript" || got[1] != "-e" {
		t.Fatalf("应经 osascript 打开，得到 %q", got)
	}
	if !strings.Contains(got[2], `do script "ssh 'web-1'"`) {
		t.Errorf("脚本应包含 do script 与 ssh 行，得到 %q", got[2])
	}
}

// TestRemoteStartError 验证 ssh 无法启动时错误向上传递。
func TestRemoteStartError(t *testing.T) {
	runner := &remoteRunner{sshPath: filepath.Join(t.TempDir(), "不存在的-ssh")}
	_, err := runner.Start(RemoteTarget{Host: "dev-box"}, "true", func(string) {}, func(int, bool) {})
	if err == nil {
		t.Fatal("ssh 不存在时应返回错误")
	}
	if !strings.Contains(err.Error(), "不存在的-ssh") {
		t.Errorf("错误应指向具体路径，得到 %v", err)
	}
}
