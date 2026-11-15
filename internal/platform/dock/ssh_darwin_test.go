//go:build darwin

// 文件：ssh_darwin_test.go
// 功能：验证 macOS 上切换到系统终端后经 osascript 打开 ssh。
// 作者：Portal
// 日期：2026-11-15

package dock

import (
	"strings"
	"testing"

	"cc.banmao.portal/portal/internal/platform/remote"
)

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
