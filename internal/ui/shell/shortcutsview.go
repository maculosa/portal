// 文件：shortcutsview.go
// 功能：快捷键录制与重置的 shell 提示适配；设置页的分组行展示在 ui/pages/settings。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"github.com/egoist/mygo/ui"
)

// captureShortcut 把录制中的输入交给快捷键控制器，并把结果写入设置窗口提示。
// 返回是否吃掉了事件（吃掉后不会再传给快捷键与其它处理）。
//
// 参数：
//   - ev：输入事件。
//
// 返回：true 表示事件已被录制逻辑消费。
func (a *App) captureShortcut(ev ui.InputEvent) bool {
	result := a.shortcutCtl.Capture(ev)
	if !result.Handled {
		return false
	}
	if result.Message != "" {
		if result.Error {
			a.notifySettingsError(result.Message)
		} else {
			a.notifySettingsSuccess(result.Message)
		}
	}
	return true
}

// resetShortcut 请求控制器恢复单个动作默认键位，并显示成功或冲突提示。
//
// 参数：
//   - id：动作 ID。
func (a *App) resetShortcut(id string) {
	message, failure, unknown := a.shortcutCtl.ResetAction(id)
	if unknown {
		return
	}
	if failure != "" {
		a.notifySettingsError(failure)
		return
	}
	a.notifySettingsSuccess(message)
}
