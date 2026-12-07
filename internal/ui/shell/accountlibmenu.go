// 文件：accountlibmenu.go
// 功能：账号管理模块的快捷键、右键菜单与域名复制（外壳交互，视图在 ui/pages/accounts）。
// 作者：Portal
// 日期：2026-11-15

package shell

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/accountstate"
)

// accountShortcuts 处理项目「账号」页签的键盘快捷键：新建、编辑、保存与 Esc 取消。
// 每帧无条件注册、只对动作设条件（既有教训）。
//
// 参数：
//   - c：界面上下文；
//   - p：当前项目；
//   - s：账号页签状态。
func (a *App) accountShortcuts(c *ui.Context, p *domain.Project, s *accountstate.State) {
	newAccount := a.shortcut(c, actAccountNew)
	editAccount := a.shortcut(c, actAccountEdit)
	save := a.shortcut(c, actAccountSave)
	cancel := c.Shortcut(0, ui.KeyEscape)

	switch {
	case s.Edit == nil && newAccount:
		a.accountCtl.BeginCreate(p.ID)
	case s.Edit == nil && editAccount && s.Selected != "":
		a.accountCtl.BeginEdit(p.ID, s.Selected)
	case s.Edit != nil && save:
		a.accountCtl.Save(p.ID)
	case s.Edit != nil && cancel:
		a.accountCtl.CancelEdit(p.ID)
	}
}

// libShortcuts 处理「账号管理」页的键盘快捷键：新建、编辑、复制为新账号、
// 保存、Esc 取消，以及列表操作打开域名、复制域名、置顶 / 取消置顶、删除
// （键位见 keymap.go，可在设置里自定义）。
// 与右键菜单一一对应（菜单项里显示同一组键）；编辑态优先，除取消与保存外都忽略。
// 所有键每帧都注册、只对动作设条件（既有教训）。
func (a *App) libShortcuts(c *ui.Context, id string) {
	newAcc := a.shortcut(c, actAccountNew)
	editAcc := a.shortcut(c, actAccountEdit)
	dupAcc := a.shortcut(c, actAccountDuplicate)
	save := a.shortcut(c, actAccountSave)
	cancel := c.Shortcut(0, ui.KeyEscape)
	pin := a.shortcut(c, actAccountPin)
	del := a.shortcut(c, actAccountRemove)
	openURL := a.shortcut(c, actAccountOpenURL)
	copyURL := a.shortcut(c, actAccountCopyURL)

	d := a.accountCtl.Lib().Draft
	selected := a.currentAccountID() != ""
	// 分组命名弹层打开时，底层列表的快捷键只注册、不执行，避免 Esc 同时取消账号编辑。
	if a.accountCtl.Lib().GroupPrompt.Open {
		return
	}
	switch {
	case d == nil && newAcc && id != "new":
		a.router.Push(accountNewRoute)
	case d == nil && editAcc && selected:
		a.accountCtl.BeginLibEdit(id)
	case d == nil && dupAcc && selected:
		a.accountCtl.Duplicate(id)
	case d == nil && pin && selected:
		a.accountCtl.TogglePin(id)
	case d == nil && del && selected:
		a.accountCtl.AskDeleteLib(id)
	case d == nil && openURL && selected:
		a.accountCtl.OpenURL(id)
	case d == nil && copyURL && selected:
		a.copyAccountURL(c, id)
	case d != nil && save:
		a.accountCtl.SaveLib(id)
	case d != nil && cancel:
		a.accountCtl.CancelLibEdit(id)
	}
}

// accountMenu 构建账号列表项的右键菜单：菜单项与页面快捷键一一对应
// （打开域名、复制域名、编辑、复制为新账号、置顶 / 取消置顶、删除账号）。
func (a *App) accountMenu(c *ui.Context, m *ui.Menu, acc domain.Account) {
	empty := strings.TrimSpace(acc.URL) == ""
	if m.Item("打开域名").Shortcut(a.menuShortcut(actAccountOpenURL)).Disabled(empty).Chosen() {
		a.accountCtl.OpenURL(acc.ID)
	}
	if m.Item("复制域名").Shortcut(a.menuShortcut(actAccountCopyURL)).Disabled(empty).Chosen() {
		a.copyAccountURL(c, acc.ID)
	}
	if m.Item("编辑").Shortcut(a.menuShortcut(actAccountEdit)).Chosen() {
		a.accountCtl.Edit(acc.ID)
	}
	if m.Item("复制为新账号").Shortcut(a.menuShortcut(actAccountDuplicate)).Chosen() {
		a.accountCtl.Duplicate(acc.ID)
	}
	m.Submenu("移动到分组", func(m *ui.Menu) {
		a.accountGroupMenu(m, acc)
	})
	m.Separator()
	pinLabel := "置顶"
	if !acc.PinnedAt.IsZero() {
		pinLabel = "取消置顶"
	}
	if m.Item(pinLabel).Shortcut(a.menuShortcut(actAccountPin)).Chosen() {
		a.accountCtl.TogglePin(acc.ID)
	}
	m.Separator()
	if m.Item("删除账号").Shortcut(a.menuShortcut(actAccountRemove)).Chosen() {
		a.accountCtl.AskDeleteLib(acc.ID)
	}
}

// accountGroupMenu 构建账号右键的「移动到分组」子菜单。
// 已有分组按名称列出，当前分组禁用；另提供新建分组与移出分组入口。
// 置顶账号移动后会取消置顶，以便立即在目标分组中看到。
//
// 参数：
//   - m：子菜单构建器；
//   - acc：被操作的账号。
func (a *App) accountGroupMenu(m *ui.Menu, acc domain.Account) {
	current := domain.NormalizeAccountGroup(acc.Group)
	if current != "" {
		m.Item("当前：" + current).Disabled(true)
	}
	names := domain.AccountGroupNames(a.store.Accounts())
	for _, name := range names {
		if name == current {
			continue
		}
		if m.Item(name).Chosen() {
			a.accountCtl.MoveToGroup(acc.ID, name)
		}
	}
	if len(names) > 0 {
		m.Separator()
	}
	if m.Item("新建分组…").Chosen() {
		a.accountCtl.BeginNewGroup(acc.ID)
	}
	if current != "" || !acc.PinnedAt.IsZero() {
		if m.Item(domain.AccountUngroupedTitle).Chosen() {
			a.accountCtl.MoveToGroup(acc.ID, "")
		}
	}
}

// copyAccountURL 把账号域名写入剪贴板并提示；没有域名时忽略。
// 复制动作走 ui.Context 的 WriteClipboard（UI 测试器的捕获点），留在视图层。
func (a *App) copyAccountURL(c *ui.Context, id string) {
	acc, ok := a.store.AccountByID(id)
	if !ok || strings.TrimSpace(acc.URL) == "" {
		return
	}
	c.WriteClipboard(acc.URL)
	a.notifySuccess("「" + acc.Name + "」的域名已复制到剪贴板")
}
