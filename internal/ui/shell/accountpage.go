// 文件：accountpage.go
// 功能：项目内账号页的骨架、列表与引用入口（视图层，状态与处理器在 account 子包）。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"github.com/egoist/mygo/ui"

	accpkg "cc.banmao.portal/portal/internal/ui/shell/account"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// accountLabelWidth 是详情清单里标签列的宽度（DIP）。
const accountLabelWidth = 64

// accountNotesWidth 是详情里凭据备注列的宽度（DIP）：固定宽度让各行的动作按钮纵向对齐，
// 又要让整行（账号 + 备注 + 两个复制按钮）在窄的详情面板里放得下。
const accountNotesWidth = 180

// accountPage 构建项目页的「账号」页签：左侧本项目引用的账号列表，右侧详情或编辑表单。
// 与任务页一样自管滚动，外层不再套 Scroll。
func (a *App) accountPage(c *ui.Context, p *domain.Project) {
	s := a.accountCtl.StateOf(p.ID)
	a.accountShortcuts(c, p, s)
	if s.Selected == "" && len(p.Accounts) > 0 {
		s.Selected = p.Accounts[0].AccountID // 首次进入选中第一个账号，右侧直接可用
	}
	ui.Split(c, &a.layoutCtl.Account,
		func() { a.accountListPane(c, p, s) },
		func() { a.accountDetailPane(c, p, s) },
	).Fill()
}

// accountShortcuts 处理账号页的键盘快捷键：新建、编辑选中、保存、Esc 取消编辑
// （键位见 keymap.go，可在设置里自定义）。
// 只在账号页签构建时注册，离开页签自然失效。
//
// 四个快捷键每帧都注册、只对动作设条件：注册发生在上一次构建里、按键在下一次构建时投递，
// 若把注册也放进条件里，状态刚变化后的第一次按键会被吞掉。
func (a *App) accountShortcuts(c *ui.Context, p *domain.Project, s *accpkg.State) {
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

// accountListPane 构建左侧面板：本项目引用的账号列表、新建与引用入口。
// 快捷键提示统一显示在页签行右侧（见 shortcutHint），这里不再占两行。
func (a *App) accountListPane(c *ui.Context, p *domain.Project, s *accpkg.State) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Padding(4, 10).Children(func() {
		ui.Text(c, "本项目引用的账号").FontSize(12).TextColor(t.TextMuted)
		a.accountList(c, p, s)
		ui.Row(c).Gap(8).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: plusIcon, action: actAccountNew, text: "新建账号",
				meaning: "新建一个账号条目",
			}).Clicked() {
				a.accountCtl.BeginCreate(p.ID)
			}
			if a.iconButton(c, buttonSpec{
				icon: personIcon, text: "引用已有账号", meaning: "从全局账号库里引用一个账号",
			}).Clicked() {
				s.RefCand = !s.RefCand
			}
		})
		if s.RefCand {
			a.accountCandidates(c, p, s)
		}
	})
}

// accountList 构建引用列表：解析全局账号库显示服务名 + 域名，点选查看详情。
func (a *App) accountList(c *ui.Context, p *domain.Project, s *accpkg.State) {
	t := c.Theme()
	s.ListRow = accpkg.RefRowIndex(p.Accounts, s.Selected)
	s.List.Selected = &s.ListRow
	s.List.Key = func(i int) any { return p.Accounts[i].AccountID }
	s.List.Label = func(i int) string { return a.refAccountName(p, i) }

	var list *ui.Element
	widget.WithNeutralSelection(c, func() {
		list = ui.List(c, &s.List, len(p.Accounts), func(i int) {
			a.accountRefRow(c, p.Accounts[i])
		})
	})
	list.Grow(1).Label("账号列表")
	list.Children(func() {
		if len(p.Accounts) == 0 {
			ui.Text(c, "还没有引用账号，点「新建账号」或「引用已有账号」添加").FontSize(12).TextColor(t.TextMuted).Padding(10)
		}
	})
	if list.Changed() && s.ListRow >= 0 && s.ListRow < len(p.Accounts) {
		s.Selected = p.Accounts[s.ListRow].AccountID
	}
}

// accountRefRow 构建列表里的一行：服务名与域名（域名留空时显示灰色占位）；
// 账号已不存在（手改文件等）时显示危险占位行，可移除引用。
func (a *App) accountRefRow(c *ui.Context, ref domain.ProjectAccount) {
	t := c.Theme()
	acc, ok := a.store.AccountByID(ref.AccountID)
	if !ok {
		ui.Column(c).Gap(2).Padding(6, 8).Children(func() {
			ui.Text(c, "已移除的账号").TextColor(t.Danger).SingleLine()
			ui.Text(c, "引用已失效，可移除引用").FontSize(11).TextColor(t.TextMuted).SingleLine()
		})
		return
	}
	ui.Column(c).Gap(2).Padding(6, 8).Children(func() {
		ui.Text(c, acc.Name).SingleLine()
		value, missing := accpkg.AccountValue(acc.URL, "未填域名")
		text := ui.Text(c, value).FontSize(11).SingleLine()
		if missing {
			text.TextColor(t.TextMuted)
		}
	})
}

// refAccountName 返回引用在列表里的无障碍名：账号名；账号已移除时为占位名。
func (a *App) refAccountName(p *domain.Project, i int) string {
	if acc, ok := a.store.AccountByID(p.Accounts[i].AccountID); ok {
		return acc.Name
	}
	return "已移除的账号"
}

// accountCandidates 构建可引用的账号清单（全局库里未被本项目引用的），点击即加入引用。
func (a *App) accountCandidates(c *ui.Context, p *domain.Project, s *accpkg.State) {
	t := c.Theme()
	cands := a.accountCtl.UnreferencedAccounts(p)
	widget.Card(ui.Column(c).Gap(4).Padding(8), t).Children(func() {
		if len(cands) == 0 {
			ui.Text(c, "全局账号库里没有更多可引用的账号").FontSize(12).TextColor(t.TextMuted)
			return
		}
		ui.Text(c, "选择要引用的账号").FontSize(12).TextColor(t.TextMuted)
		for _, acc := range cands {
			if a.iconButton(c, buttonSpec{
				icon: personIcon, text: acc.Name, label: "引用 " + acc.Name,
				meaning: "把 " + acc.Name + " 引用到本项目",
			}).Clicked() {
				a.accountCtl.AddRef(p.ID, acc.ID)
				s.Selected, s.RefCand = acc.ID, false
			}
		}
	})
}
