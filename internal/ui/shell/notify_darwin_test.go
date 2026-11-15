//go:build darwin

// 文件：notify_darwin_test.go
// 功能：验证 macOS 通知命令的构造。
// 作者：Portal
// 日期：2026-11-15

package shell

import (
	"testing"
)

// TestNotifyArgvDarwin 验证 osascript 的命令与参数顺序。
func TestNotifyArgvDarwin(t *testing.T) {
	name, argv := notifyArgv("任务完成：构建", "退出 0")
	if name != "/usr/bin/osascript" {
		t.Errorf("命令为 %q，期望 osascript", name)
	}
	if len(argv) != 4 || argv[0] != "-e" {
		t.Fatalf("参数为 %q，期望 -e <script> <body> <title>", argv)
	}
	if argv[2] != "退出 0" || argv[3] != "任务完成：构建" {
		t.Errorf("正文与标题顺序不对：%q", argv)
	}
}
