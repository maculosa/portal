//go:build linux

// 文件：ssh_linux_test.go
// 功能：验证 Linux 上探测为空时经 x-terminal-emulator 打开 ssh。
// 作者：Portal
// 日期：2026-11-15

package dock

import (
	"slices"
	"testing"

	"cc.banmao.portal/portal/internal/platform/remote"
)

// TestSSHTerminalFallbackLinux 验证探测为空时用 x-terminal-emulator 打开 ssh。
func TestSSHTerminalFallbackLinux(t *testing.T) {
	var got []string
	term := &sshTerminal{
		chooser: chooserOf(AppChoice{}, AppChoice{}),
		launch: func(name string, args ...string) error {
			got = append([]string{name}, args...)
			return nil
		},
	}
	if err := term.OpenSSH(remote.RemoteTarget{Host: "web-1", Port: 2222}); err != nil {
		t.Fatalf("OpenSSH: %v", err)
	}
	want := []string{"x-terminal-emulator", "-e", "ssh", "-p", "2222", "web-1"}
	if !slices.Equal(got, want) {
		t.Errorf("参数为 %q，期望 %q", got, want)
	}
}
