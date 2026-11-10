// 文件：ssh_test.go
// 功能：验证「在终端中打开 ssh 会话」按当前终端选择构造命令。
// 作者：Portal
// 日期：2026-11-10

package dock

import (
	"slices"
	"strings"
	"testing"

	"cc.banmao.portal/portal/internal/platform/remote"
)

// TestSSHTerminalArgv 验证 CLI 型终端（wezterm）构造的命令。
func TestSSHTerminalArgv(t *testing.T) {
	var got []string
	term := &sshTerminal{
		chooser: chooserOf(AppChoice{ID: "wezterm", bin: "wezterm"}, AppChoice{}),
		launch: func(name string, args ...string) error {
			got = append([]string{name}, args...)
			return nil
		},
	}
	if err := term.OpenSSH(remote.RemoteTarget{Host: "10.0.0.8", Port: 2222, User: "deploy"}); err != nil {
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
	if err := term.OpenSSH(remote.RemoteTarget{Host: "web-1"}); err != nil {
		t.Fatalf("OpenSSH: %v", err)
	}
	if len(got) != 3 || got[0] != "osascript" || got[1] != "-e" {
		t.Fatalf("应经 osascript 打开，得到 %q", got)
	}
	if !strings.Contains(got[2], `do script "ssh 'web-1'"`) {
		t.Errorf("脚本应包含 do script 与 ssh 行，得到 %q", got[2])
	}
}
