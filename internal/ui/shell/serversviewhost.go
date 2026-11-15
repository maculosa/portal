// 文件：serversviewhost.go
// 功能：把 App 的内部能力适配成服务器库页视图需要的宿主接口（serverspage.Host），
//       并承接 /s/{id} 的页面入口与标题计算。
//       视图包只依赖接口，因此 ui/pages/servers 不会反向引用外壳。
// 作者：Portal
// 日期：2026-11-15

package shell

import (
	"slices"

	"github.com/egoist/mygo/ui"

	serverspage "cc.banmao.portal/portal/internal/ui/pages/servers"
	"cc.banmao.portal/portal/internal/ui/serverstate"
)

// 编译期断言：App 实现了服务器库页视图的宿主接口。
var _ serverspage.Host = (*App)(nil)

// serverPage 构建全局服务器页（/s/{id} 与 /s/new，详情 / 管理面板两个页签）。
//
// 参数：
//   - c：界面上下文；
//   - r：当前路由；
//   - id：服务器 ID；"new" 表示新建。
func (a *App) serverPage(c *ui.Context, r *ui.Route, id string) {
	if a.serverCtl.DraftFor(id) == nil {
		a.setPageTitle(r, "服务器不存在")
		serverspage.Missing(c, a)
		return
	}
	a.setPageTitle(r, a.serverPageTitle(id))
	serverspage.Page(c, a, id)
}

// serverPageTitle 返回服务器页的窗口标题：新建或服务器名，管理面板页签追加说明。
//
// 参数：
//   - id：服务器 ID；"new" 表示新建。
//
// 返回：用于窗口标题的文案。
func (a *App) serverPageTitle(id string) string {
	title := "新建服务器"
	if id != "new" {
		if srv, ok := a.store.ServerByID(id); ok {
			title = srv.Name
		}
	}
	if a.serverCtl.TabFor(id) == serverstate.TabPanels {
		title += " · 管理面板"
	}
	return title
}

// ServerShortcuts 处理全局服务器模块的键盘快捷键：
// 新建、保存、Esc 取消（三种场景都可用），以及仅在已有服务器详情页生效的
// 在终端中打开、测试连接、置顶 / 取消置顶、删除。
// 与右键菜单一一对应；每帧无条件注册、只对动作设条件（既有教训）。
//
// 参数：
//   - c：界面上下文；
//   - id：服务器 ID；
//   - creating：是否处于新建页。
func (a *App) ServerShortcuts(c *ui.Context, id string, creating bool) {
	newSrv := a.shortcut(c, actServerNew)
	save := a.shortcut(c, actServerSave)
	cancel := c.Shortcut(0, ui.KeyEscape)
	terminal := a.shortcut(c, actServerTerminal)
	testConn := a.shortcut(c, actServerTest)
	pin := a.shortcut(c, actServerPin)
	del := a.shortcut(c, actServerRemove)

	switch {
	case newSrv && id != "new":
		a.router.Push(serverNewRoute)
	case save:
		if d := a.serverCtl.DraftFor(id); d != nil {
			a.serverCtl.Save(d)
		}
	case cancel:
		a.serverCtl.Cancel(creating)
	case !creating && terminal:
		a.serverCtl.OpenTerminal(id)
	case !creating && testConn:
		a.serverCtl.TestConnection(id)
	case !creating && pin:
		a.serverCtl.TogglePin(id)
	case !creating && del:
		a.serverCtl.AskRemove(id)
	}
}

// LibraryButton 构建服务器库页上的「图标 + 文字」按钮。
//
// 参数：
//   - c：界面上下文；
//   - b：按钮描述。
//
// 返回：可链式判断点击的按钮。
func (a *App) LibraryButton(c *ui.Context, b serverspage.Button) *ui.Element {
	return a.iconButton(c, buttonSpec{
		icon: b.Icon, action: b.Action, text: b.Text,
		label: b.Label, meaning: b.Meaning, primary: b.Primary,
	})
}

// LibraryIconButton 构建服务器库页上的纯图标按钮。
//
// 参数：
//   - c：界面上下文；
//   - ic：按钮图标；
//   - action：快捷键动作 ID，空字符串表示没有快捷键；
//   - label：无障碍名；
//   - meaning：气泡说明。
//
// 返回：可链式判断点击的按钮。
func (a *App) LibraryIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) *ui.Element {
	return a.iconOnlyButton(c, ic, action, label, meaning)
}

// LibraryPrimaryIconButton 构建服务器库页上的主色纯图标按钮。
//
// 参数：
//   - c：界面上下文；
//   - ic：按钮图标；
//   - action：快捷键动作 ID，空字符串表示没有快捷键；
//   - label：无障碍名；
//   - meaning：气泡说明。
//
// 返回：可链式判断点击的按钮。
func (a *App) LibraryPrimaryIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) *ui.Element {
	return a.primaryIconOnlyButton(c, ic, action, label, meaning)
}

// LibraryOverflowMenu 构建服务器库页上的「⋯」溢出菜单按钮。
//
// 参数：
//   - c：界面上下文；
//   - label：无障碍名；
//   - tooltip：悬浮提示；
//   - build：向菜单里添加条目。
func (a *App) LibraryOverflowMenu(c *ui.Context, label, tooltip string, build func(m *ui.Menu)) {
	overflowMenu(c, label, tooltip, build)
}

// MenuShortcut 返回动作在菜单里展示的快捷键（修饰键 + 按键）。
//
// 参数：
//   - action：快捷键动作 ID。
//
// 返回：修饰键与按键。
func (a *App) MenuShortcut(action string) (ui.Modifiers, ui.Key) {
	return a.menuShortcut(action)
}

// ServerTagSuggestions 返回全部服务器已用过的标签（去重、保持出现顺序），供标签输入建议。
//
// 返回：标签建议列表。
func (a *App) ServerTagSuggestions() []string {
	var out []string
	for _, srv := range a.store.Servers() {
		for _, tag := range srv.Tags {
			if !slices.Contains(out, tag) {
				out = append(out, tag)
			}
		}
	}
	return out
}

// OwnerOptions 返回归属下拉的选项（含空值占位与当前值）。
//
// 参数：
//   - current：当前归属值。
//
// 返回：下拉选项。
func (a *App) OwnerOptions(current string) []string {
	return ownerOptions(a.store.Owners(), current)
}

// SecretAvailable 报告系统钥匙串是否可用。
//
// 返回：可用时为 true。
func (a *App) SecretAvailable() bool {
	return a.secrets.Available()
}

// SecretCopyable 报告某个钥匙串引用是否存在且可复制。
//
// 参数：
//   - ref：钥匙串引用名。
//
// 返回：可复制时为 true。
func (a *App) SecretCopyable(ref string) bool {
	return a.secretCopyable(ref)
}

// PasswordRow 构建一行密码编辑（输入框 + 复制 + ⋯ 清除）。
//
// 参数：
//   - c：界面上下文；
//   - draft：密码草稿的可写指针；
//   - ref：钥匙串引用名，空串表示尚未落盘；
//   - what：提示用的名字。
func (a *App) PasswordRow(c *ui.Context, draft *string, ref, what string) {
	a.passwordRow(c, draft, ref, what)
}

// CopySecret 复制一个钥匙串条目（锁定态先解锁）。
//
// 参数：
//   - ref：钥匙串引用名；
//   - what：提示用的名字。
func (a *App) CopySecret(ref, what string) {
	a.copySecret(vaultOriginMain, ref, what)
}

// ShowNewServer 跳转到新建服务器页。
func (a *App) ShowNewServer() {
	a.router.Replace(serverNewRoute)
}
