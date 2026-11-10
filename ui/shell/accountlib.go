// 文件：accountlib.go
// 功能：账号管理页的骨架、菜单、快捷键与详情（视图层，状态与处理器在 account 子包）。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"strings"

	"github.com/egoist/mygo/ui"
)

// accountLibPage 构建「账号管理」模块的一页：新建表单、编辑表单或账号详情。
func (a *App) accountLibPage(c *ui.Context, r *ui.Route, id string) {
	a.libShortcuts(c, id)
	lib := a.accountCtl.Lib()
	if id == "new" {
		a.setPageTitle(r, "新建账号")
		// 草稿为空（或残留着某个已存账号的草稿）时换一份新的，避免把旧内容当成新建；
		// 「复制为新账号」的来源在这里接管成预填草稿。
		if d := lib.Draft; d == nil || a.accountCtl.Exists(d.ID) {
			lib.Draft = a.accountCtl.TakeDuplicateDraft()
		}
		ui.Scroll(c).Grow(1).Padding(20, 28, 24).Gap(16).Children(func() {
			a.accountLibForm(c, false, id)
		})
		return
	}
	acc, ok := a.store.AccountByID(id)
	if !ok {
		lib.Draft = nil
		a.missingAccount(c, r)
		return
	}
	a.setPageTitle(r, "账号管理 · "+acc.Name)
	if d := lib.Draft; d != nil && d.ID != acc.ID {
		lib.Draft = nil // 切到别的账号：丢弃过期草稿
	}
	ui.Scroll(c).Grow(1).Padding(20, 28, 24).Gap(16).Children(func() {
		a.accountLibHeader(c, *acc)
		if lib.Draft != nil {
			a.accountLibForm(c, true, id)
			return
		}
		a.accountLibDetail(c, *acc)
	})
}

// accountLibHeader 构建账号模块的标题行：账号名与 ⋯ 溢出菜单。
// 删除账号是该模块唯一的破坏性动作，固定放在 ⋯ 里的最后一段。
//
// 参数：
//   - c：当前帧上下文；
//   - acc：当前账号。
func (a *App) accountLibHeader(c *ui.Context, acc domain.Account) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Text(c, acc.Name).FontSize(20).Bold().SingleLine().Grow(1)
		overflowMenu(c, "更多账号操作", "更多账号操作", func(m *ui.Menu) {
			if m.Item("删除账号").Shortcut(a.menuShortcut(actAccountRemove)).Chosen() {
				a.accountCtl.AskDeleteLib(acc.ID)
			}
		})
	})
}

// missingAccount 构建「账号不存在」页，用于路由指向已删除的账号。
func (a *App) missingAccount(c *ui.Context, r *ui.Route) {
	a.setPageTitle(r, "账号不存在")
	ui.Column(c).Grow(1).Center().Gap(12).Children(func() {
		ui.Text(c, "账号不存在或已被删除").FontSize(18).Bold()
		if a.iconButton(c, buttonSpec{
			icon: arrowLeftIcon, text: "返回账号管理", meaning: "回到账号管理列表",
		}).Clicked() {
			a.router.Replace(a.defaultModulePath(moduleAccounts))
		}
	})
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

// accountLibDetail 构建账号详情：定义式清单、关联项目、凭据清单与动作行。
// 账号名与删除入口在页头（见 accountLibHeader），这里不再重复。
func (a *App) accountLibDetail(c *ui.Context, acc domain.Account) {
	ui.Column(c).Gap(10).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			accountField(c, "域名", acc.URL, "未填域名")
			a.accountServerRow(c, acc)
		})
		a.accountRefsBlock(c, acc)
		a.accountCredentialsBlock(c, acc)
		ui.Row(c).Gap(8).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: externalIcon, text: "打开域名", meaning: "在浏览器中打开账号对应的域名",
			}).Disabled(strings.TrimSpace(acc.URL) == "").Clicked() {
				a.accountCtl.OpenURL(acc.ID)
			}
			if a.iconButton(c, buttonSpec{
				icon: editIcon, action: actAccountEdit, text: "编辑", meaning: "编辑这个账号",
			}).Clicked() {
				a.accountCtl.BeginLibEdit(acc.ID)
			}
		})
	})
}
