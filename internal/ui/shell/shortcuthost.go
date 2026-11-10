// 文件：shortcuthost.go
// 功能：把 App 的内部能力适配成快捷键模块需要的宿主接口（shortcut.Host）。
//       模块只依赖接口，避免子包反向引用 shell。
// 作者：Portal
// 日期：2026-11-10

package shell

import (
	"cc.banmao.portal/portal/internal/ui/shell/shortcut"
)

// 编译期断言：App 实现了快捷键模块的宿主接口。
var _ shortcut.Host = (*App)(nil)

// ShortcutDefaults 返回全部动作的默认键位（动作 ID → 键位）。
//
// 返回：默认键位表。
func (a *App) ShortcutDefaults() map[string]shortcut.Binding {
	acts := shortcutActions()
	m := make(map[string]shortcut.Binding, len(acts))
	for _, act := range acts {
		m[act.id] = shortcut.Binding{Mods: act.mods, Key: act.key}
	}
	return m
}

// ParseShortcut 把持久化文本解析成键位，修饰键按可接受范围裁剪。
//
// 参数：
//   - text：持久化文本（如 "cmd+shift+k"）。
//
// 返回：
//   - 解析出的键位；
//   - 是否解析成功。
func (a *App) ParseShortcut(text string) (shortcut.Binding, bool) {
	mods, key, ok := parseBinding(text)
	if !ok {
		return shortcut.Binding{}, false
	}
	return shortcut.Binding{Mods: mods & acceptableMods, Key: key}, true
}

// ShortcutOf 返回动作的自定义键位文本；空表示沿用默认。
//
// 参数：
//   - id：动作 ID。
//
// 返回：自定义键位文本。
func (a *App) ShortcutOf(id string) string {
	return a.store.ShortcutOf(id)
}

// SetShortcut 写入动作的自定义键位文本（空表示清除自定义）。
//
// 参数：
//   - id：动作 ID；
//   - value：持久化文本。
func (a *App) SetShortcut(id, value string) {
	a.store.SetShortcut(id, value)
}
