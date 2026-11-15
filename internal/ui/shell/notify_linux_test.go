//go:build linux

// 文件：notify_linux_test.go
// 功能：验证 Linux 通知命令的构造。
// 作者：Portal
// 日期：2026-11-15

package shell

import (
	"slices"
	"testing"
)

// TestNotifyArgvLinux 验证 notify-send 的命令与参数。
func TestNotifyArgvLinux(t *testing.T) {
	name, argv := notifyArgv("任务完成：构建", "退出 0")
	if name != "notify-send" {
		t.Errorf("命令为 %q，期望 notify-send", name)
	}
	want := []string{"--app-name=Portal", "任务完成：构建", "退出 0"}
	if !slices.Equal(argv, want) {
		t.Errorf("参数为 %q，期望 %q", argv, want)
	}
}
