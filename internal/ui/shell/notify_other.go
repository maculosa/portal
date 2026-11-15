//go:build !darwin && !linux && !windows

// 文件：ui/shell/notify_other.go
// 功能：尚未适配的平台上给出明确的「不支持」错误，保证可编译。
// 作者：Portal
// 日期：2026-11-15

package shell

import "errors"

// systemNotify 在未适配的平台上返回错误；调用方会忽略，不影响任务状态。
func systemNotify(string, string) error { return errors.New("当前平台不支持系统通知") }
