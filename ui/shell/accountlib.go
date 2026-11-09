// 文件：accountlib.go
// 功能：账号管理页的骨架、菜单、快捷键与详情。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
	"portal/internal/storage"
)

// accountLibState 是「账号管理」模块的会话状态。
type accountLibState struct {
	draft     *accountDraft // 编辑草稿；nil 表示按已存数据展示详情
	refAdding bool          // 「＋ 关联项目」候选面板是否展开
	// duplicateFrom 是「复制为新账号」待接管的来源账号 ID：
	// 快捷键在页面构建中途触发，直接落 draft 会被本帧的过期草稿清理误删，
	// 因此先登记来源、跳新建页，由那里的分支接成预填草稿（见 takeDuplicateDraft）。
	duplicateFrom string
}

// accountLibPage 构建「账号管理」模块的一页：新建表单、编辑表单或账号详情。
func (a *App) accountLibPage(c *ui.Context, r *ui.Route, id string) {
	a.libShortcuts(c, id)
	if id == "new" {
		a.setPageTitle(r, "新建账号")
		// 草稿为空（或残留着某个已存账号的草稿）时换一份新的，避免把旧内容当成新建；
		// 「复制为新账号」的来源在这里接管成预填草稿。
		if d := a.accountLib.draft; d == nil || a.accountExists(d.ID) {
			a.accountLib.draft = a.takeDuplicateDraft()
		}
		ui.Scroll(c).Grow(1).Padding(20, 28, 24).Gap(16).Children(func() {
			a.accountLibForm(c, false, id)
		})
		return
	}
	acc, ok := a.store.AccountByID(id)
	if !ok {
		a.accountLib.draft = nil
		a.missingAccount(c, r)
		return
	}
	a.setPageTitle(r, "账号管理 · "+acc.Name)
	if d := a.accountLib.draft; d != nil && d.ID != acc.ID {
		a.accountLib.draft = nil // 切到别的账号：丢弃过期草稿
	}
	ui.Scroll(c).Grow(1).Padding(20, 28, 24).Gap(16).Children(func() {
		a.accountLibHeader(c, *acc)
		if a.accountLib.draft != nil {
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
func (a *App) accountLibHeader(c *ui.Context, acc storage.Account) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Text(c, acc.Name).FontSize(20).Bold().SingleLine().Grow(1)
		overflowMenu(c, "更多账号操作", "更多账号操作", func(m *ui.Menu) {
			if m.Item("删除账号").Shortcut(a.menuShortcut(actAccountRemove)).Chosen() {
				a.askDeleteLibAccount(acc.ID)
			}
		})
	})
}

// accountExists 报告这个 ID 是否已经是库里的账号（用于区分新建草稿与编辑草稿）。
func (a *App) accountExists(id string) bool {
	_, ok := a.store.AccountByID(id)
	return ok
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

	d := a.accountLib.draft
	selected := a.currentAccountID() != ""
	switch {
	case d == nil && newAcc && id != "new":
		a.router.Push(accountNewRoute)
	case d == nil && editAcc && selected:
		a.beginEditLibAccount(id)
	case d == nil && dupAcc && selected:
		a.duplicateAccount(id)
	case d == nil && pin && selected:
		a.toggleAccountPin(id)
	case d == nil && del && selected:
		a.askDeleteLibAccount(id)
	case d == nil && openURL && selected:
		a.openAccountURL(id)
	case d == nil && copyURL && selected:
		a.copyAccountURL(c, id)
	case d != nil && save:
		a.saveLibAccount(id)
	case d != nil && cancel:
		a.cancelLibEdit(id)
	}
}

// accountMenu 构建账号列表项的右键菜单：菜单项与页面快捷键一一对应
// （打开域名、复制域名、编辑、复制为新账号、置顶 / 取消置顶、删除账号）。
func (a *App) accountMenu(c *ui.Context, m *ui.Menu, acc storage.Account) {
	empty := strings.TrimSpace(acc.URL) == ""
	if m.Item("打开域名").Shortcut(a.menuShortcut(actAccountOpenURL)).Disabled(empty).Chosen() {
		a.openAccountURL(acc.ID)
	}
	if m.Item("复制域名").Shortcut(a.menuShortcut(actAccountCopyURL)).Disabled(empty).Chosen() {
		a.copyAccountURL(c, acc.ID)
	}
	if m.Item("编辑").Shortcut(a.menuShortcut(actAccountEdit)).Chosen() {
		a.editAccount(acc.ID)
	}
	if m.Item("复制为新账号").Shortcut(a.menuShortcut(actAccountDuplicate)).Chosen() {
		a.duplicateAccount(acc.ID)
	}
	m.Separator()
	pinLabel := "置顶"
	if !acc.PinnedAt.IsZero() {
		pinLabel = "取消置顶"
	}
	if m.Item(pinLabel).Shortcut(a.menuShortcut(actAccountPin)).Chosen() {
		a.toggleAccountPin(acc.ID)
	}
	m.Separator()
	if m.Item("删除账号").Shortcut(a.menuShortcut(actAccountRemove)).Chosen() {
		a.askDeleteLibAccount(acc.ID)
	}
}

// openAccountURL 在浏览器打开账号的域名；没有域名时忽略（菜单项与按钮同时禁用）。
func (a *App) openAccountURL(id string) {
	acc, ok := a.store.AccountByID(id)
	if !ok || strings.TrimSpace(acc.URL) == "" {
		return
	}
	a.openIn(platform.KindURL, normalizeAddr(acc.URL))
}

// copyAccountURL 把账号域名写入剪贴板并提示；没有域名时忽略。
func (a *App) copyAccountURL(c *ui.Context, id string) {
	acc, ok := a.store.AccountByID(id)
	if !ok || strings.TrimSpace(acc.URL) == "" {
		return
	}
	c.WriteClipboard(acc.URL)
	a.notifySuccess("「" + acc.Name + "」的域名已复制到剪贴板")
}

// editAccount 切到该账号并进入编辑态（右键菜单里编辑的未必是当前选中的账号）。
func (a *App) editAccount(id string) {
	if a.currentAccountID() != id {
		a.router.Push(accountRoute(id))
	}
	a.beginEditLibAccount(id)
}

// duplicateAccount 以某个账号为模板复制为新账号：登记来源并跳到「新建账号」页，
// 由该页接成预填草稿（见 takeDuplicateDraft）；按保存才落库，Esc 取消等于放弃复制。
//
// 不在这里直接把草稿落进 accountLib.draft：快捷键是在页面构建中途触发的，
// 本帧随后的「切到别的账号丢弃过期草稿」会把这份新 ID 的草稿一起清掉。
func (a *App) duplicateAccount(id string) {
	if _, ok := a.store.AccountByID(id); !ok {
		return
	}
	a.accountLib.duplicateFrom = id
	a.accountLib.draft = nil
	a.accountLib.refAdding = false
	a.router.Push(accountNewRoute)
}

// takeDuplicateDraft 返回新建分支要用的草稿：有「复制为新账号」的待办来源时按它
// 预填（并消费来源），来源已不存在或本来就没有时返回一份空白草稿。
func (a *App) takeDuplicateDraft() *accountDraft {
	from := a.accountLib.duplicateFrom
	a.accountLib.duplicateFrom = ""
	acc, ok := a.store.AccountByID(from)
	if from == "" || !ok {
		return newAccountDraft()
	}
	return a.duplicateDraft(*acc)
}

// duplicateDraft 把账号投影成「复制为新账号」的草稿：服务名（保持原名）、域名、
// 关联服务器、凭据的登录账号与备注；账号 ID 与凭据 ID 全部换新、密码留空、
// SecretRef 清空——钥匙串引用按凭据 ID 推导，沿用旧值会让两个账号共用同一条钥匙串条目。
func (a *App) duplicateDraft(acc storage.Account) *accountDraft {
	d := &accountDraft{ID: storage.NewID(), Name: acc.Name, URL: acc.URL}
	d.ServerID, d.ServerLabel, d.serverMissing = a.resolveAccountServer(acc.ServerID)
	for _, cred := range acc.Credentials {
		d.Credentials = append(d.Credentials, credentialDraft{
			ID: storage.NewID(), Account: cred.Account, Notes: cred.Notes,
		})
	}
	return d
}

// toggleAccountPin 切换账号的置顶状态并提示；置顶会把它排到列表最前（置顶区首位）。
//
// 名字先取好：PinAccount 会把账号移到库首，切片一变 AccountByID 拿到的指针就失效了。
func (a *App) toggleAccountPin(id string) {
	acc, ok := a.store.AccountByID(id)
	if !ok {
		return
	}
	name, pinned := acc.Name, !acc.PinnedAt.IsZero()
	if !pinned {
		if a.store.PinAccount(id) {
			a.persist()
			a.notifySuccess("已置顶：" + name)
		}
		return
	}
	if a.store.UnpinAccount(id) {
		a.persist()
		a.notifySuccess("已取消置顶：" + name)
	}
}

// accountLibDetail 构建账号详情：定义式清单、关联项目、凭据清单与动作行。
// 账号名与删除入口在页头（见 accountLibHeader），这里不再重复。
func (a *App) accountLibDetail(c *ui.Context, acc storage.Account) {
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
				a.openIn(platform.KindURL, normalizeAddr(acc.URL))
			}
			if a.iconButton(c, buttonSpec{
				icon: editIcon, action: actAccountEdit, text: "编辑", meaning: "编辑这个账号",
			}).Clicked() {
				a.beginEditLibAccount(acc.ID)
			}
		})
	})
}

// accountRefView 是「关联项目」块里的一行：项目与它的引用（含子目录）。
type accountRefView struct {
	project storage.Project
	ref     storage.ProjectAccount
}
