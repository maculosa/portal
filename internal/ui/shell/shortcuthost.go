// 文件：shortcuthost.go
// 功能：把 App 的键位持久化能力适配成快捷键控制器需要的 Host 小接口。
//       动作注册、解析、冲突与录制规则均在 shell/shortcut 内。
// 作者：Portal
// 日期：2026-11-10

package shell

import (
	"cc.banmao.portal/portal/internal/ui/shell/shortcut"
)

// 编译期断言：App 实现了快捷键控制器的持久化宿主接口。
var _ shortcut.Host = (*App)(nil)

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
