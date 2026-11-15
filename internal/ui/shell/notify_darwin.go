//go:build darwin

// 文件：ui/shell/notify_darwin.go
// 功能：macOS 系统通知，调用系统自带的 osascript。
// 作者：Portal
// 日期：2026-11-15

package shell

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// systemNotify 用系统自带的 osascript 发一条通知。
// 任务名与输出走 argv 传入，避免拼进 AppleScript 源码造成转义问题。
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

// notifyArgv 构造 macOS 通知命令：osascript -e <script> <body> <title>。
//
// 参数：
//   - title：通知标题；
//   - body：通知正文。
//
// 返回：命令名与参数。
func notifyArgv(title, body string) (string, []string) {
	const script = "on run argv\ndisplay notification (item 1 of argv) with title (item 2 of argv)\nend run"
	return "/usr/bin/osascript", []string{"-e", script, body, title}
}
