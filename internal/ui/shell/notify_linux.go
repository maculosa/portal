//go:build linux

// 文件：ui/shell/notify_linux.go
// 功能：Linux 系统通知，调用 libnotify 的 notify-send。
// 作者：Portal
// 日期：2026-11-15

package shell

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// systemNotify 用 notify-send 发一条通知（Debian/Ubuntu 包名 libnotify-bin）。
//
// 参数：
//   - title：通知标题；
//   - body：通知正文。
//
// 返回发送失败的原因；调用方通常只忽略错误，不打断运行状态更新。
func systemNotify(title, body string) error {
	name, argv := notifyArgv(title, body)
	var stderr bytes.Buffer
	cmd := exec.Command(name, argv...)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			return fmt.Errorf("发送系统通知失败：%w", err)
		}
		return fmt.Errorf("发送系统通知失败：%w（%s）", err, msg)
	}
	return nil
}

// notifyArgv 构造 Linux 通知命令：notify-send --app-name=Portal <title> <body>。
//
// 参数：
//   - title：通知标题；
//   - body：通知正文。
//
// 返回：命令名与参数。
func notifyArgv(title, body string) (string, []string) {
	return "notify-send", []string{"--app-name=Portal", title, body}
}
