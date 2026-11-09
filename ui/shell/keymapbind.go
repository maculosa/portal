// 文件：keymapbind.go
// 功能：快捷键绑定查询、提示、录制与重置。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"github.com/egoist/mygo/ui"
)

// keymap 返回生效键位表：注册表默认值叠加 store 里的自定义项（无法解析的自定义项回落默认）。
// 结果缓存在 App 上（自定义改动后由 invalidateKeymap 失效），避免每帧重算。
func (a *App) keymap() map[string]keyBinding {
	if a.keymapCache != nil {
		return a.keymapCache
	}
	acts := shortcutActions()
	m := make(map[string]keyBinding, len(acts))
	for _, act := range acts {
		b := keyBinding{mods: act.mods, key: act.key}
		if s := a.store.ShortcutOf(act.id); s != "" {
			if mods, key, ok := parseBinding(s); ok {
				b = keyBinding{mods: mods & acceptableMods, key: key}
			}
		}
		m[act.id] = b
	}
	a.keymapCache = m
	return m
}

// invalidateKeymap 丢弃生效键位缓存，让下一次 keymap() 重算（自定义改动后调用）。
func (a *App) invalidateKeymap() { a.keymapCache = nil }

// binding 返回某动作当前生效的键位；未知动作返回 false。
func (a *App) binding(id string) (ui.Modifiers, ui.Key, bool) {
	b, ok := a.keymap()[id]
	if !ok {
		return 0, 0, false
	}
	return b.mods, b.key, true
}

// menuShortcut 返回右键菜单项要显示的键位（未知动作时为零值 = 不显示键位）。
func (a *App) menuShortcut(id string) (ui.Modifiers, ui.Key) {
	mods, key, _ := a.binding(id)
	return mods, key
}

// shortcut 是快捷键注册点的唯一入口：按该动作当前生效的键位注册。
// 录制期间一律返回 false——录到一个已有键位时，不能让旧动作先被触发。
func (a *App) shortcut(c *ui.Context, id string) bool {
	if a.shortcutRecord != "" {
		return false
	}
	b, ok := a.keymap()[id]
	if !ok {
		return false
	}
	return c.Shortcut(b.mods, b.key)
}

// withKey 在文案尾部补上当前键位（如「运行 ⌘R」），用于按钮文案；
// 动作未知时原样返回。恢复默认后与改动前写死的文案一致。
func (a *App) withKey(id, text string) string {
	b, ok := a.keymap()[id]
	if !ok {
		return text
	}
	return text + " " + bindingLabel(b.mods, b.key)
}

// keyHint 生成「<键位> <说明>」的提示（页签行右侧用）。
func (a *App) keyHint(id, text string) string {
	b, ok := a.keymap()[id]
	if !ok {
		return text
	}
	return bindingLabel(b.mods, b.key) + " " + text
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

// recordShortcut 把一次录制的按键落到某动作：校验通过时写入并返回空串，
// 否则返回不能采用的原因（调用方保持录制态并提示）。
//
// 校验：主键在键表里、修饰键含 ⌘/⌥/⌃ 之一、不与系统键位冲突、同组内不与其它的冲突。
// 与默认键位一致时视为恢复默认（清掉自定义项）。
func (a *App) recordShortcut(id string, mods ui.Modifiers, key ui.Key) string {
	act, ok := shortcutActionOf(id)
	if !ok {
		return "未知的快捷键动作"
	}
	if _, ok := keyNames[key]; !ok {
		return "这个键不能作为快捷键"
	}
	mods &= acceptableMods
	if mods&(ui.Cmd|ui.Alt|ui.Ctrl) == 0 {
		return "请用 ⌘、⌥ 或 ⌃ 加一个键"
	}
	if why, reserved := reservedBindings[formatBinding(mods, key)]; reserved {
		return "与系统快捷键冲突：" + why
	}
	for _, other := range shortcutActions() {
		if other.id == id || other.group != act.group {
			continue
		}
		b := a.keymap()[other.id]
		if b.mods == mods && b.key == key {
			return "与「" + other.label + "」冲突"
		}
	}
	if mods == act.mods && key == act.key {
		a.store.SetShortcut(id, "") // 与默认一致：不留覆盖项
	} else {
		a.store.SetShortcut(id, formatBinding(mods, key))
	}
	a.invalidateKeymap()
	return ""
}

// customShortcut 返回该动作是否被自定义过（用于显示「重置」按钮与顶部「全部恢复默认」）。
func (a *App) customShortcut(id string) bool { return a.store.ShortcutOf(id) != "" }

// hasCustomShortcuts 返回是否存在任何自定义键位。
func (a *App) hasCustomShortcuts() bool {
	for _, act := range shortcutActions() {
		if a.store.ShortcutOf(act.id) != "" {
			return true
		}
	}
	return false
}

// resetAllShortcuts 清空全部自定义键位（恢复默认）。
func (a *App) resetAllShortcuts() {
	for _, act := range shortcutActions() {
		a.store.SetShortcut(act.id, "")
	}
	a.invalidateKeymap()
}
