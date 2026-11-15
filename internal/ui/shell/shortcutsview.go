// 文件：shortcutsview.go
// 功能：快捷键录制与重置动作；设置页的分组行展示在 ui/pages/settings。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"github.com/egoist/mygo/ui"
)

// captureShortcut 处理录制中的一次输入：Esc 取消，其余按键尝试落成新键位。
// 返回是否吃掉了事件（吃掉后不会再传给快捷键与其它处理）。
//
// 参数：
//   - ev：输入事件。
//
// 返回：true 表示事件已被录制逻辑消费。
func (a *App) captureShortcut(ev ui.InputEvent) bool {
	if a.shortcutCtl.Recording() == "" || ev.Kind != ui.InputKeyDown {
		return false
	}
	id := a.shortcutCtl.Recording()
	if ev.Key == ui.KeyEscape && ev.Mods&acceptableMods == 0 {
		a.shortcutCtl.StopRecord()
		a.notifySettingsSuccess("已取消录制")
		return true
	}
	if why := a.recordShortcut(id, ev.Mods, ev.Key); why != "" {
		a.notifySettingsError(why) // 不合法：保持录制，等下一个键
		return true
	}
	act, _ := shortcutActionOf(id)
	mods, key, _ := a.binding(id)
	a.shortcutCtl.StopRecord()
	a.notifySettingsSuccess("「" + act.label + "」已改为 " + bindingLabel(mods, key))
	return true
}

// resetShortcut 把单个动作恢复默认键位并提示。
//
// 参数：
//   - id：动作 ID。
func (a *App) resetShortcut(id string) {
	act, ok := shortcutActionOf(id)
	if !ok {
		return
	}
	a.store.SetShortcut(id, "")
	a.shortcutCtl.Invalidate()
	a.notifySettingsSuccess("「" + act.label + "」已恢复默认：" + bindingLabel(act.mods, act.key))
}
