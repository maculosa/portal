package shell

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
	"portal/internal/storage"
	"portal/internal/ui/widget"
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

// accountRefsBlock 构建「关联项目」块：每个引用一行——项目名、子目录（改动即落盘）与
// 移除关联；「＋ 关联项目」展开候选面板（未被引用的项目，点击即关联）。
func (a *App) accountRefsBlock(c *ui.Context, acc storage.Account) {
	t := c.Theme()
	refs := a.accountRefViews(acc.ID)
	ui.Column(c).Gap(6).Children(func() {
		ui.Text(c, "关联项目").FontSize(12).TextColor(t.TextMuted)
		if len(refs) == 0 {
			ui.Text(c, "未被任何项目引用").FontSize(13).TextColor(t.TextMuted)
		}
		for _, v := range refs {
			ref, ok := a.store.AccountRef(v.project.ID, acc.ID)
			if !ok {
				continue
			}
			ui.Row(c).Key(v.project.ID).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, v.project.Name).FontSize(13).SingleLine().Width(180)
				// 绑定引用上的子目录：与项目页的「子目录」是同一份数据，改动即落盘。
				input := ui.TextInput(c, &ref.Dir).Placeholder("子目录，留空为项目根").
					Label("关联项目子目录 " + v.project.Name).Font("monospace").Width(240)
				if input.Changed() {
					a.persist()
				}
				ui.Spacer(c)
				overflowMenu(c, "更多关联操作 "+v.project.Name, "更多关联操作", func(m *ui.Menu) {
					if m.Item("移除关联").Chosen() {
						a.askRemoveAccountRef(v.project.ID, acc, v.ref)
					}
				})
			})
		}
		// 按钮包在 Row 里：Column 的按钮会被拉成整宽，这里保持自然宽度、左对齐。
		ui.Row(c).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: plusIcon, text: "关联项目", label: "添加关联项目",
				meaning: "把账号关联到一个项目",
			}).Clicked() {
				a.accountLib.refAdding = !a.accountLib.refAdding
			}
		})
		if a.accountLib.refAdding {
			a.accountRefCandidates(c, acc)
		}
	})
}

// accountRefViews 返回引用了某账号的项目与引用，保持项目清单顺序。
func (a *App) accountRefViews(accountID string) []accountRefView {
	var out []accountRefView
	for _, p := range a.store.Projects() {
		for _, ref := range p.Accounts {
			if ref.AccountID == accountID {
				out = append(out, accountRefView{project: p, ref: ref})
			}
		}
	}
	return out
}

// accountRefCandidates 构建候选项目面板：点击即把账号关联到该项目。
func (a *App) accountRefCandidates(c *ui.Context, acc storage.Account) {
	t := c.Theme()
	cands := a.projectsWithoutRef(acc.ID)
	widget.Card(ui.Column(c).Gap(4).Padding(8), t).Children(func() {
		if len(a.store.Projects()) == 0 {
			ui.Text(c, "还没有项目，先到「项目」模块添加").FontSize(12).TextColor(t.TextMuted)
			return
		}
		if len(cands) == 0 {
			ui.Text(c, "所有项目都已关联").FontSize(12).TextColor(t.TextMuted)
			return
		}
		ui.Text(c, "选择要关联的项目").FontSize(12).TextColor(t.TextMuted)
		for _, p := range cands {
			if a.iconButton(c, buttonSpec{
				icon: folderIcon, text: p.Name, label: "关联 " + p.Name,
				meaning: "把账号关联到项目 " + p.Name,
			}).Clicked() {
				if a.addAccountRef(p.ID, acc.ID) != "" {
					a.accountLib.refAdding = false
				}
			}
		}
	})
}

// projectsWithoutRef 返回还没有引用某账号的项目。
func (a *App) projectsWithoutRef(accountID string) []storage.Project {
	var out []storage.Project
	for _, p := range a.store.Projects() {
		if !slices.ContainsFunc(p.Accounts, func(r storage.ProjectAccount) bool { return r.AccountID == accountID }) {
			out = append(out, p)
		}
	}
	return out
}

// accountLibForm 构建全局页的编辑/新建表单：共用字段 + 保存 / 取消。
// 删除账号收进页头 ⋯，编辑态不再出现删除，避免同一动作在两处。
func (a *App) accountLibForm(c *ui.Context, editing bool, id string) {
	draft := a.accountLib.draft
	if draft == nil {
		return
	}
	title := "新建账号"
	if editing {
		title = "编辑账号"
	}
	ui.Column(c).Gap(12).Children(func() {
		ui.Text(c, title).FontSize(15).Bold()
		ui.Divider(c)
		a.accountFormFields(c, draft, editing)
		ui.Row(c).Gap(8).Children(func() {
			// 动作行加固定 Key：条件按钮（保存）与邻帧布局变化不应让点击身份漂移。
			// 与项目页签一致：只有存在未保存改动时才出现「保存」，取消始终可点。
			if a.accountDraftDirty(draft) && a.primaryIconOnlyButton(c, saveIcon, actAccountSave,
				"保存", "保存这个账号的改动").Key("lib-save").Clicked() {
				a.saveLibAccount(id)
			}
			if a.iconOnlyButton(c, closeIcon, "", "取消", "放弃修改并退出编辑（Esc）").
				Key("lib-cancel").Clicked() {
				a.cancelLibEdit(id)
			}
		})
	})
}

// beginEditLibAccount 进入全局页的编辑态（草稿是副本，取消即丢弃）。
func (a *App) beginEditLibAccount(accountID string) {
	acc, ok := a.store.AccountByID(accountID)
	if !ok {
		return
	}
	a.accountLib.draft = a.draftOfAccount(*acc)
	a.accountLib.refAdding = false
}

// cancelLibEdit 退出编辑态，丢弃草稿；在新建页取消时回到第一个账号
// （没有任何账号时留在空表单上，等价于清空重填）。
func (a *App) cancelLibEdit(id string) {
	a.accountLib.draft = nil
	a.accountLib.refAdding = false
	if id == "new" {
		if accounts := a.store.Accounts(); len(accounts) > 0 {
			a.router.Replace(accountRoute(accounts[0].ID))
		}
	}
}

// saveLibAccount 保存全局页的编辑草稿；新建保存后切到该账号的详情页。
func (a *App) saveLibAccount(id string) {
	if a.accountLib.draft == nil {
		return
	}
	if a.vaultLocked() && accountDraftHasPassword(*a.accountLib.draft) {
		a.withUnlocked(vaultOriginMain, "保存账号密码", func() { a.saveLibAccount(id) })
		return
	}
	acc, ok := a.saveAccountDraft(*a.accountLib.draft, "")
	if !ok {
		return
	}
	a.accountLib.draft, a.accountLib.refAdding = nil, false
	if id == "new" {
		a.router.Replace(accountRoute(acc.ID))
	}
}

// askDeleteLibAccount 二次确认后删除账号；文案说明被引用的项目数与钥匙串清理。
func (a *App) askDeleteLibAccount(accountID string) {
	acc, ok := a.store.AccountByID(accountID)
	if !ok {
		return
	}
	message := "确定删除账号「" + acc.Name + "」吗？"
	if n := a.store.AccountRefCount(accountID); n > 0 {
		message += fmt.Sprintf("它被 %d 个项目引用，这些引用会一并移除。", n)
	}
	if n := len(acc.Credentials); n > 0 {
		message += fmt.Sprintf("它的 %d 条凭据密码会一并从钥匙串删除。", n)
	}
	a.askConfirm("删除账号", message, "删除", func() {
		a.deleteLibAccount(accountID)
	})
}

// deleteLibAccount 从全局库删除账号（所有项目里的引用由 store 一并清理），
// 同步清理凭据的钥匙串项；正在查看这个账号时回到账号模块的落地页。
func (a *App) deleteLibAccount(accountID string) {
	acc, ok := a.store.AccountByID(accountID)
	if !ok {
		return
	}
	name, creds := acc.Name, slices.Clone(acc.Credentials)
	if !a.store.RemoveAccount(accountID) {
		return
	}
	if a.accountLib.draft != nil && a.accountLib.draft.ID == accountID {
		a.accountLib.draft = nil
	}
	a.persist()
	refs := make([]string, 0, len(creds))
	for _, cred := range creds {
		refs = append(refs, cred.SecretRefName())
	}
	a.deleteSecrets(refs)
	a.notifySuccess("已删除账号：" + name)
	if a.currentAccountID() == accountID {
		a.router.Replace(a.defaultModulePath(moduleAccounts))
	}
}
