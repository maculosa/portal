// 文件：keymapbind.go
// 功能：快捷键绑定查询、提示、录制与重置。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"github.com/egoist/mygo/ui"
)

// binding 返回某动作当前生效的键位；未知动作返回 false。
func (a *App) binding(id string) (ui.Modifiers, ui.Key, bool) {
	b, ok := a.shortcutCtl.Binding(id)
	if !ok {
		return 0, 0, false
	}
	return b.Mods, b.Key, true
}

// menuShortcut 返回右键菜单项要显示的键位（未知动作时为零值 = 不显示键位）。
func (a *App) menuShortcut(id string) (ui.Modifiers, ui.Key) {
	mods, key, _ := a.binding(id)
	return mods, key
}

// shortcut 是快捷键注册点的唯一入口：按该动作当前生效的键位注册。
// 录制期间一律返回 false——录到一个已有键位时，不能让旧动作先被触发。
func (a *App) shortcut(c *ui.Context, id string) bool {
	if a.shortcutCtl.Recording() != "" {
		return false
	}
	b, ok := a.shortcutCtl.Binding(id)
	if !ok {
		return false
	}
	return c.Shortcut(b.Mods, b.Key)
}

// withKey 在文案尾部补上当前键位（如「运行 ⌘R」），用于按钮文案；
// 动作未知时原样返回。恢复默认后与改动前写死的文案一致。
func (a *App) withKey(id, text string) string {
	b, ok := a.shortcutCtl.Binding(id)
	if !ok {
		return text
	}
	return text + " " + bindingLabel(b.Mods, b.Key)
}

// keyHint 生成「<键位> <说明>」的提示（页签行右侧用）。
func (a *App) keyHint(id, text string) string {
	b, ok := a.shortcutCtl.Binding(id)
	if !ok {
		return text
	}
	return bindingLabel(b.Mods, b.Key) + " " + text
}

// hint 返回页签行右侧的快捷键提示；该页没有提示时返回空串。
// 有按钮承载的键已直接标在按钮文案里，这里只显示没有按钮可挂的键。
func (a *App) hint(tab string) string {
	switch tab {
	case tabNames[2]:
		return a.keyHint(actGitSearch, "搜索")
	case tabNames[docTabIndex]:
		return a.keyHint(actDocToggle, "编辑 / 预览")
	}
	return ""
}

// recordShortcut 把一次录制的按键交给控制器校验并保存；失败时返回可读原因。
func (a *App) recordShortcut(id string, mods ui.Modifiers, key ui.Key) string {
	_, why := a.shortcutCtl.Record(id, mods, key)
	return why
}

// hasCustomShortcuts 返回是否存在任何自定义键位。
func (a *App) hasCustomShortcuts() bool { return a.shortcutCtl.HasCustom() }

// resetAllShortcuts 清空全部自定义键位（恢复默认）。
func (a *App) resetAllShortcuts() { a.shortcutCtl.ResetAll() }
