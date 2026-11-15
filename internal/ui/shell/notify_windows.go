//go:build windows

// 文件：ui/shell/notify_windows.go
// 功能：Windows 系统通知，使用 MyGo 自带的桌面通知能力（通知中心 / 托盘气泡）。
// 作者：Portal
// 日期：2026-11-15

package shell

import "github.com/egoist/mygo"

// systemNotify 发送一条系统通知。
//
// 参数：
//   - title：通知标题；
//   - body：通知正文。
//
// 返回发送失败的原因；调用方通常只忽略错误，不打断运行状态更新。
func systemNotify(title, body string) error {
	notification := mygo.NewNotification(mygo.NotificationOptions{Title: title, Body: body})
	return notification.Show()
}
