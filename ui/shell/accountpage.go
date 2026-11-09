// 文件：accountpage.go
// 功能：项目内账号页的骨架、列表与引用入口。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"portal/internal/storage"
	"portal/internal/ui/widget"
)

// defaultAccountPaneWidth 是账号页列表的默认宽度（DIP），可拖拽调整。
const defaultAccountPaneWidth = 240

// accountLabelWidth 是详情清单里标签列的宽度（DIP）。
const accountLabelWidth = 64

// accountNotesWidth 是详情里凭据备注列的宽度（DIP）：固定宽度让各行的动作按钮纵向对齐，
// 又要让整行（账号 + 备注 + 两个复制按钮）在窄的详情面板里放得下。
const accountNotesWidth = 180

// accountServerNone 是服务器下拉里「不指定」选项的文本。
const accountServerNone = "不指定"

// accountState 是一个项目在「账号」页签的状态。
type accountState struct {
	selected string        // 当前选中的账号 ID
	edit     *accountDraft // 编辑态草稿；nil 表示详情态
	refCand  bool          // 「引用已有账号」候选面板是否展开
	list     ui.ListState  // 账号列表
	listRow  int           // 列表选中行（每帧由 selected 推出）
}

// accountDraft 是账号表单的编辑草稿（「账号管理」全局页与项目页签共用）。
// 账号 ID 在新建时就生成；凭据的密码只在内存里，随「保存」写入钥匙串。
type accountDraft struct {
	ID   string // 稳定标识
	Name string // 服务名（必填），如「前台」「宝塔」
	URL  string // 域名或地址（可含协议）
	// Credentials 是登录凭据草稿：凭据 ID 新建时就生成（钥匙串引用与它绑定）；
	// SecretRef 为迁移数据的旧引用名，原样保留。
	Credentials []credentialDraft
	// ServerID 是账号指向的全局服务器库服务器；空表示未指定。
	ServerID string
	// ServerLabel 是服务器下拉当前显示的选项文本（与 ServerID 联动）。
	ServerLabel string
	// serverMissing 记录进入编辑时指向的服务器已被移除（只用于提示，不落盘）；
	// 此时 ServerID 已回落为空，保存即清掉这条悬空引用。
	serverMissing bool
}

// credentialDraft 是一条登录凭据的编辑草稿。
type credentialDraft struct {
	ID        string // 稳定标识（钥匙串引用名按它组成）
	Account   string // 登录账号，可空
	Notes     string // 一句话备注，如「仅后台使用」；可空，明文字段
	Password  string // 密码草稿：非空时随「保存」写入钥匙串
	SecretRef string // 迁移数据的旧钥匙串引用名；新凭据为空
}

// accountStateOf 返回项目的账号页状态，必要时创建。
func (a *App) accountStateOf(id string) *accountState {
	if s := a.accountStates[id]; s != nil {
		return s
	}
	s := &accountState{}
	a.accountStates[id] = s
	return s
}

// accountPaneWidth 返回设置里保存的账号列表宽度，未设置时用默认值。
func accountPaneWidth(s *storage.Store) float32 {
	if w := s.Settings().AccountPaneWidth; w > 0 {
		return w
	}
	return defaultAccountPaneWidth
}

// accountPage 构建项目页的「账号」页签：左侧本项目引用的账号列表，右侧详情或编辑表单。
// 与任务页一样自管滚动，外层不再套 Scroll。
func (a *App) accountPage(c *ui.Context, p *storage.Project) {
	s := a.accountStateOf(p.ID)
	a.accountShortcuts(c, p, s)
	if s.selected == "" && len(p.Accounts) > 0 {
		s.selected = p.Accounts[0].AccountID // 首次进入选中第一个账号，右侧直接可用
	}
	ui.Split(c, &a.accountPaneW,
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
func (a *App) accountShortcuts(c *ui.Context, p *storage.Project, s *accountState) {
	newAccount := a.shortcut(c, actAccountNew)
	editAccount := a.shortcut(c, actAccountEdit)
	save := a.shortcut(c, actAccountSave)
	cancel := c.Shortcut(0, ui.KeyEscape)

	switch {
	case s.edit == nil && newAccount:
		a.beginCreateAccount(p.ID)
	case s.edit == nil && editAccount && s.selected != "":
		a.beginEditAccount(p.ID, s.selected)
	case s.edit != nil && save:
		a.saveAccount(p.ID)
	case s.edit != nil && cancel:
		a.cancelAccountEdit(p.ID)
	}
}

// accountListPane 构建左侧面板：本项目引用的账号列表、新建与引用入口。
// 快捷键提示统一显示在页签行右侧（见 shortcutHint），这里不再占两行。
func (a *App) accountListPane(c *ui.Context, p *storage.Project, s *accountState) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Padding(4, 10).Children(func() {
		ui.Text(c, "本项目引用的账号").FontSize(12).TextColor(t.TextMuted)
		a.accountList(c, p, s)
		ui.Row(c).Gap(8).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: plusIcon, action: actAccountNew, text: "新建账号",
				meaning: "新建一个账号条目",
			}).Clicked() {
				a.beginCreateAccount(p.ID)
			}
			if a.iconButton(c, buttonSpec{
				icon: personIcon, text: "引用已有账号", meaning: "从全局账号库里引用一个账号",
			}).Clicked() {
				s.refCand = !s.refCand
			}
		})
		if s.refCand {
			a.accountCandidates(c, p, s)
		}
	})
}

// accountList 构建引用列表：解析全局账号库显示服务名 + 域名，点选查看详情。
func (a *App) accountList(c *ui.Context, p *storage.Project, s *accountState) {
	t := c.Theme()
	s.listRow = refRowIndex(p.Accounts, s.selected)
	s.list.Selected = &s.listRow
	s.list.Key = func(i int) any { return p.Accounts[i].AccountID }
	s.list.Label = func(i int) string { return a.refAccountName(p, i) }

	var list *ui.Element
	widget.WithNeutralSelection(c, func() {
		list = ui.List(c, &s.list, len(p.Accounts), func(i int) {
			a.accountRefRow(c, p.Accounts[i])
		})
	})
	list.Grow(1).Label("账号列表")
	list.Children(func() {
		if len(p.Accounts) == 0 {
			ui.Text(c, "还没有引用账号，点「新建账号」或「引用已有账号」添加").FontSize(12).TextColor(t.TextMuted).Padding(10)
		}
	})
	if list.Changed() && s.listRow >= 0 && s.listRow < len(p.Accounts) {
		s.selected = p.Accounts[s.listRow].AccountID
	}
}

// accountRefRow 构建列表里的一行：服务名与域名（域名留空时显示灰色占位）；
// 账号已不存在（手改文件等）时显示危险占位行，可移除引用。
func (a *App) accountRefRow(c *ui.Context, ref storage.ProjectAccount) {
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
		value, missing := accountValue(acc.URL, "未填域名")
		text := ui.Text(c, value).FontSize(11).SingleLine()
		if missing {
			text.TextColor(t.TextMuted)
		}
	})
}

// refAccountName 返回引用在列表里的无障碍名：账号名；账号已移除时为占位名。
func (a *App) refAccountName(p *storage.Project, i int) string {
	if acc, ok := a.store.AccountByID(p.Accounts[i].AccountID); ok {
		return acc.Name
	}
	return "已移除的账号"
}

// refRowIndex 返回账号引用在列表里的行号；不在列表里时返回 -1。
func refRowIndex(refs []storage.ProjectAccount, accountID string) int {
	if accountID == "" {
		return -1
	}
	for i, ref := range refs {
		if ref.AccountID == accountID {
			return i
		}
	}
	return -1
}

// accountCandidates 构建可引用的账号清单（全局库里未被本项目引用的），点击即加入引用。
func (a *App) accountCandidates(c *ui.Context, p *storage.Project, s *accountState) {
	t := c.Theme()
	cands := a.unreferencedAccounts(p)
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
				a.addAccountRef(p.ID, acc.ID)
				s.selected, s.refCand = acc.ID, false
			}
		}
	})
}

// unreferencedAccounts 返回全局库里还没有被本项目引用的账号。
func (a *App) unreferencedAccounts(p *storage.Project) []storage.Account {
	var out []storage.Account
	for _, acc := range a.store.Accounts() {
		if !slices.ContainsFunc(p.Accounts, func(r storage.ProjectAccount) bool { return r.AccountID == acc.ID }) {
			out = append(out, acc)
		}
	}
	return out
}

// addAccountRef 让项目引用一个账号，成功后落盘并提示；失败返回空串。
func (a *App) addAccountRef(projectID, accountID string) string {
	name := accountID
	if acc, ok := a.store.AccountByID(accountID); ok {
		name = acc.Name
	}
	if !a.store.AddAccountRef(projectID, accountID) {
		return ""
	}
	a.persist()
	a.notifySuccess("已引用账号：" + name)
	return name
}
