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

// accountDetailPane 构建右侧面板：编辑态显示表单，否则显示账号详情；
// 没有选中账号时给出引导。
func (a *App) accountDetailPane(c *ui.Context, p *storage.Project, s *accountState) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(10).Padding(4, 10).Children(func() {
		if s.edit != nil {
			a.accountEditForm(c, p, s)
			return
		}
		acc, ref, ok := a.projectAccount(p, s.selected)
		if !ok {
			if ref, hasRef := projectAccountRef(p, s.selected); hasRef {
				// 账号已被删除（手改文件等）：给出移除失效引用的入口（收在行尾 ⋯ 里）。
				ui.Text(c, "这个引用指向的账号已不存在").FontSize(13).TextColor(t.Danger)
				ui.Text(c, "移除引用即可清掉这条失效条目，账号本身在「账号管理」里维护").FontSize(11).TextColor(t.TextMuted)
				ui.Row(c).Children(func() {
					overflowMenu(c, "更多失效引用操作", "更多失效引用操作", func(m *ui.Menu) {
						if m.Item("移除引用").Chosen() {
							a.removeAccountRef(p.ID, ref.AccountID, "已移除的账号")
						}
					})
					ui.Spacer(c)
				})
				return
			}
			if len(p.Accounts) == 0 {
				// 列表侧已经给了创建入口，这里只交代「引用之后能看到什么」。
				ui.Text(c, "引用账号后，这里显示服务、域名与凭据").FontSize(12).TextColor(t.TextMuted)
				return
			}
			ui.Text(c, "点左侧选择账号，查看详情").FontSize(12).TextColor(t.TextMuted)
			return
		}
		a.projectAccountDetail(c, p, acc, ref)
	})
}

// projectAccount 把项目里的一个引用解析成账号与引用本身；账号已移除时返回 false。
func (a *App) projectAccount(p *storage.Project, accountID string) (storage.Account, storage.ProjectAccount, bool) {
	ref, ok := projectAccountRef(p, accountID)
	if !ok {
		return storage.Account{}, storage.ProjectAccount{}, false
	}
	acc, ok := a.store.AccountByID(accountID)
	if !ok {
		return storage.Account{}, storage.ProjectAccount{}, false
	}
	return *acc, ref, true
}

// projectAccountRef 返回项目里指定账号的引用；未引用时返回 false。
func projectAccountRef(p *storage.Project, accountID string) (storage.ProjectAccount, bool) {
	for _, ref := range p.Accounts {
		if ref.AccountID == accountID {
			return ref, true
		}
	}
	return storage.ProjectAccount{}, false
}

// projectAccountDetail 构建项目里的账号详情：名称、定义式清单（含本项目的子目录）、
// 凭据清单与动作行；动作是「打开域名」「编辑」，移除引用收进行尾 ⋯，
// 删除账号只在账号管理页。
func (a *App) projectAccountDetail(c *ui.Context, p *storage.Project, acc storage.Account, ref storage.ProjectAccount) {
	ui.Column(c).Gap(10).Children(func() {
		ui.Text(c, acc.Name).FontSize(15).Bold().SingleLine()
		ui.Column(c).Gap(6).Children(func() {
			accountField(c, "域名", acc.URL, "未填域名")
			a.accountServerRow(c, acc)
			a.accountRefDirRow(c, p.ID, acc.ID)
		})
		a.accountCredentialsBlock(c, acc)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: externalIcon, text: "打开域名", meaning: "在浏览器中打开账号对应的域名",
			}).Disabled(strings.TrimSpace(acc.URL) == "").Clicked() {
				a.openIn(platform.KindURL, normalizeAddr(acc.URL))
			}
			if a.iconButton(c, buttonSpec{
				icon: editIcon, action: actAccountEdit, text: "编辑", meaning: "编辑这个账号",
			}).Clicked() {
				a.beginEditAccount(p.ID, acc.ID)
			}
			ui.Spacer(c)
			overflowMenu(c, "更多账号操作", "更多账号操作", func(m *ui.Menu) {
				if m.Item("移除引用").Chosen() {
					a.askRemoveAccountRef(p.ID, acc, ref)
				}
			})
		})
	})
}

// accountRefDirRow 构建「子目录」行：直接绑定项目引用上的字段，改动即落盘
// （与服务器页的「项目远端目录」同一做法）。
func (a *App) accountRefDirRow(c *ui.Context, projectID, accountID string) {
	ref, ok := a.store.AccountRef(projectID, accountID)
	if !ok {
		accountField(c, "子目录", "", "项目根")
		return
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "子目录").FontSize(12).TextColor(c.Theme().TextMuted).Width(accountLabelWidth).Shrink(0)
		input := ui.TextInput(c, &ref.Dir).Placeholder("如 apps/admin").
			Label("账号子目录").Font("monospace").Width(300)
		if input.Changed() {
			a.persist()
		}
		fieldHint(c, "相对项目根，留空为项目根")
	})
}

// askRemoveAccountRef 移除项目对账号的引用；引用上带子目录时先确认。
func (a *App) askRemoveAccountRef(projectID string, acc storage.Account, ref storage.ProjectAccount) {
	if strings.TrimSpace(ref.Dir) != "" {
		a.askConfirm("移除引用", "「"+acc.Name+"」在本项目还有子目录配置（"+ref.Dir+"），移除引用会一并丢弃。", "移除", func() {
			a.removeAccountRef(projectID, acc.ID, acc.Name)
		})
		return
	}
	a.removeAccountRef(projectID, acc.ID, acc.Name)
}

// removeAccountRef 去掉项目对账号的引用并复位相关状态；name 用于提示文案。
func (a *App) removeAccountRef(projectID, accountID, name string) {
	if !a.store.RemoveAccountRef(projectID, accountID) {
		return
	}
	a.persist()
	s := a.accountStateOf(projectID)
	if s.selected == accountID {
		s.selected = ""
	}
	if s.edit != nil && s.edit.ID == accountID {
		s.edit = nil
	}
	a.notifySuccess("已移除引用：" + name)
}

// accountCredentialsBlock 构建详情里的凭据清单：每行账号、（可选）灰色备注与
// 「复制账号 / 复制密码」；没有任何凭据时显示灰字占位。
func (a *App) accountCredentialsBlock(c *ui.Context, acc storage.Account) {
	t := c.Theme()
	ui.Column(c).Gap(6).Children(func() {
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, "凭据").FontSize(12).TextColor(t.TextMuted)
			ui.Text(c, "密码保存在 macOS 钥匙串").FontSize(11).TextColor(t.TextMuted)
		})
		if len(acc.Credentials) == 0 {
			ui.Text(c, "未填账号").FontSize(13).TextColor(t.TextMuted)
			return
		}
		for i, cred := range acc.Credentials {
			name := accountCredentialName(cred.Account, i)
			value, missing := accountValue(cred.Account, "未填账号")
			ui.Row(c).Key(cred.ID).Gap(8).AlignItems(ui.Center).Children(func() {
				text := ui.Text(c, value).Font("monospace").FontSize(13).Width(160).SingleLine()
				if missing {
					text.TextColor(t.TextMuted)
				}
				if notes := strings.TrimSpace(cred.Notes); notes != "" {
					ui.Text(c, notes).FontSize(12).TextColor(t.TextMuted).SingleLine().Width(accountNotesWidth)
				} else {
					ui.Text(c, "").Width(accountNotesWidth) // 占位：无备注的行按钮仍与其它行对齐
				}
				if a.iconButton(c, buttonSpec{
					icon: copyIcon, text: "复制账号", label: "复制账号 " + name,
					meaning: "把 " + name + " 的账号复制到剪贴板",
				}).Disabled(strings.TrimSpace(cred.Account) == "").Clicked() {
					c.WriteClipboard(cred.Account)
					a.notifySuccess("「" + acc.Name + "」" + name + "的账号已复制到剪贴板")
				}
				// 复制密码：锁定态也可点（点击后解锁），解锁后只在密码存在时可用。
				ref := cred.SecretRefName()
				if a.iconButton(c, buttonSpec{
					icon: copyIcon, text: "复制密码", label: "复制密码 " + name,
					meaning: "把 " + name + " 的密码复制到剪贴板",
				}).Disabled(!a.secretCopyable(ref)).Clicked() {
					a.copySecret(vaultOriginMain, ref, accountCredentialWhat(acc.Name, cred.Account, i))
				}
			})
		}
	})
}

// accountServerRow 构建详情里的服务器行：未指定为灰字占位，已移除为危险色，
// 其余显示「名称 · 目标文本」。
func (a *App) accountServerRow(c *ui.Context, acc storage.Account) {
	if acc.ServerID == "" {
		accountField(c, "服务器", "", "未指定")
		return
	}
	srv, ok := a.store.ServerByID(acc.ServerID)
	if !ok {
		accountFieldColor(c, "服务器", "已移除的服务器", c.Theme().Danger)
		return
	}
	accountField(c, "服务器", srv.Name+" · "+remoteTargetText(srv), "")
}

// accountField 构建详情清单里的一行：标签 + 值；空值显示灰字占位（placeholder 为空则原样显示）。
func accountField(c *ui.Context, label, value, placeholder string) {
	t := c.Theme()
	color := t.Text
	if strings.TrimSpace(value) == "" {
		value, color = placeholder, t.TextMuted
	}
	accountFieldColor(c, label, value, color)
}

// accountFieldColor 构建详情清单里的一行：标签 + 指定颜色的值。
func accountFieldColor(c *ui.Context, label, value string, color ui.Color) {
	t := c.Theme()
	ui.Row(c).Gap(10).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(t.TextMuted).Width(accountLabelWidth).Shrink(0)
		ui.Text(c, value).FontSize(13).TextColor(color).SingleLine()
	})
}

// accountValue 返回字段的展示值与缺失标记：空值返回灰字占位文案。
func accountValue(value, placeholder string) (string, bool) {
	if strings.TrimSpace(value) == "" {
		return placeholder, true
	}
	return value, false
}

// accountEditForm 构建项目页签的编辑表单：共用字段 + 保存 / 取消。
// 删除账号只在「账号管理」页；这里从草稿去掉引用用详情里的「移除引用」。
func (a *App) accountEditForm(c *ui.Context, p *storage.Project, s *accountState) {
	draft := s.edit
	_, editing := a.store.AccountByID(draft.ID)
	title := "新建账号"
	if editing {
		title = "编辑账号"
	}
	ui.Column(c).Fill().Gap(12).Children(func() {
		ui.Text(c, title).FontSize(15).Bold()
		a.accountFormFields(c, draft, editing)
		ui.Row(c).Gap(8).Children(func() {
			// 动作行加固定 Key：邻帧布局/字号测量的微小变化不应让点击身份漂移。
			// 只有存在未保存改动时才出现「保存」；取消入口始终保留，方便退出编辑态。
			if a.accountDraftDirty(draft) && a.primaryIconOnlyButton(c, saveIcon, actAccountSave,
				"保存", "保存这个账号的改动").Key("account-save").Clicked() {
				a.saveAccount(p.ID)
			}
			if a.iconOnlyButton(c, closeIcon, "", "取消", "放弃修改并退出编辑（Esc）").
				Key("account-cancel").Clicked() {
				a.cancelAccountEdit(p.ID)
			}
		})
	})
}

// accountFormFields 构建账号表单字段：服务名、域名、服务器与凭据；两个入口共用。
// 字段按 12 列栅格排：服务名与域名成对（域名给更多列），服务器独占一行，凭据整行；
// editing 为真表示编辑已有账号（复制密码 / 清除可用，空行丢弃规则一致）。
func (a *App) accountFormFields(c *ui.Context, d *accountDraft, editing bool) {
	widget.FormGrid(c,
		widget.FormField{Label: "服务名", Span: 5, Input: true, Build: func() {
			// 新建 / 编辑账号时表单刚出现，焦点落在服务名上便于直接输入。
			ui.TextInput(c, &d.Name).Placeholder("如「前台」「宝塔」").
				Label("账号服务名").FillWidth().AutoFocus()
		}},
		widget.FormField{Label: "域名", Span: 7, Input: true, Build: func() {
			ui.TextInput(c, &d.URL).Placeholder("如 https://admin.example.com").
				Label("账号域名").Font("monospace").FillWidth()
		}},
		widget.FormField{Label: "服务器", Span: 5, Input: true, Build: func() {
			a.accountServerSelect(c, d)
		}},
		widget.FormField{Label: "凭据", Span: 12, Input: true, Build: func() {
			a.accountCredentialsEditor(c, d, editing)
		}},
	)
}

// accountCredentialsEditor 构建「凭据」编辑器：每条凭据两行——「账号 + 密码 + ⋯」
// 与「备注」；底部是「＋ 添加凭据」。移除只改草稿，「保存」后生效。
func (a *App) accountCredentialsEditor(c *ui.Context, d *accountDraft, editing bool) {
	multi := len(d.Credentials) > 1 // 多条凭据时显示序号，区分「备注行」与下一条的「账号行」
	remove := -1
	ui.Column(c).Gap(6).Children(func() {
		for i := range d.Credentials {
			cred := &d.Credentials[i]
			index := i // 闭包捕获当帧的序号，供提示名与无障碍名使用
			ui.Column(c).Key(cred.ID).Gap(4).Children(func() {
				if multi {
					ui.Text(c, fmt.Sprintf("凭据 %d", index+1)).FontSize(11).TextColor(c.Theme().TextMuted)
				}
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c, &cred.Account).Placeholder("账号").
						Label(fmt.Sprintf("凭据账号 %d", index+1)).Width(160)
					// 新建尚未落盘时引用留空：钥匙串项要等首次保存后才存在，复制 / 清除不可用。
					ref := ""
					if editing {
						ref = storage.Credential{ID: cred.ID, SecretRef: cred.SecretRef}.SecretRefName()
					}
					a.passwordRow(c, &cred.Password, ref, accountCredentialWhat(d.Name, cred.Account, index))
					overflowMenu(c, fmt.Sprintf("更多凭据操作 %d", index+1), "更多凭据操作", func(m *ui.Menu) {
						if m.Item(fmt.Sprintf("移除凭据 %d", index+1)).Chosen() {
							remove = index // 遍历结束后再确认与删除，避免遍历中途改切片
						}
					})
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c, &cred.Notes).Placeholder("备注，如「仅后台使用」，可空").
						Label(fmt.Sprintf("凭据备注 %d", index+1)).Width(400)
				})
			})
		}
		ui.Row(c).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: plusIcon, text: "添加凭据", meaning: "为这个账号再加一组凭据",
			}).Clicked() {
				d.Credentials = append(d.Credentials, credentialDraft{ID: storage.NewID()})
			}
		})
	})
	if remove >= 0 {
		a.askRemoveCredential(d, remove)
	}
}

// askRemoveCredential 从表单移除一条凭据前二次确认；保存后才真正生效。
//
// 参数：
//   - d：当前账号草稿；
//   - index：要移除的凭据下标。
func (a *App) askRemoveCredential(d *accountDraft, index int) {
	a.askConfirm("移除凭据", fmt.Sprintf("确定从表单移除凭据 %d 吗？保存后生效。", index+1), "移除", func() {
		if index < 0 || index >= len(d.Credentials) {
			return
		}
		d.Credentials = slices.Delete(d.Credentials, index, index+1)
		a.notifySuccess("已从表单移除，保存后生效")
	})
}

// accountServerSelect 构建服务器下拉：从全局服务器库里选（首项「不指定」）。
func (a *App) accountServerSelect(c *ui.Context, d *accountDraft) {
	t := c.Theme()
	labels, ids := a.accountServerOptions()
	sel := ui.Select(c, &d.ServerLabel, labels).Label("账号服务器").FillWidth()
	if sel.Changed() {
		if i := slices.Index(labels, d.ServerLabel); i >= 0 {
			d.ServerID = ids[i]
		}
	}
	fieldHint(c, "指向全局服务器库里的服务器")
	if d.serverMissing {
		ui.Text(c, "原服务器已移除，已重置为「不指定」").FontSize(11).TextColor(t.Warning)
	}
}

// accountServerOptions 返回服务器下拉的选项与对应 ID：首项是「不指定」，
// 之后是全局服务器库里的全部服务器（含未被任何项目引用的）。
// 同名服务器在回映射时取先出现的匹配（显示名与代码互为映射，与面板类型同一做法）。
func (a *App) accountServerOptions() (labels, ids []string) {
	labels, ids = []string{accountServerNone}, []string{""}
	for _, srv := range a.store.Servers() {
		labels = append(labels, srv.Name)
		ids = append(ids, srv.ID)
	}
	return labels, ids
}

// resolveAccountServer 把已存账号的服务器 ID 解析成草稿初值：
// 未指定与已移除都回落为「不指定」，已移除时置提示标记（保存即清掉悬空引用）。
func (a *App) resolveAccountServer(serverID string) (id, label string, missing bool) {
	if serverID == "" {
		return "", accountServerNone, false
	}
	if srv, ok := a.store.ServerByID(serverID); ok {
		return serverID, srv.Name, false
	}
	return "", accountServerNone, true
}

// newAccountDraft 返回一份新的账号草稿：新 ID 与一行空白凭据。
func newAccountDraft() *accountDraft {
	return &accountDraft{
		ID: storage.NewID(), ServerLabel: accountServerNone,
		Credentials: []credentialDraft{{ID: storage.NewID()}},
	}
}

// draftOfAccount 把已存账号转成编辑草稿（含迁移凭据的旧钥匙串引用名）。
func (a *App) draftOfAccount(acc storage.Account) *accountDraft {
	d := &accountDraft{ID: acc.ID, Name: acc.Name, URL: acc.URL}
	d.ServerID, d.ServerLabel, d.serverMissing = a.resolveAccountServer(acc.ServerID)
	for _, cred := range acc.Credentials {
		d.Credentials = append(d.Credentials, credentialDraft{
			ID: cred.ID, Account: cred.Account, Notes: cred.Notes, SecretRef: cred.SecretRef,
		})
	}
	return d
}

// beginCreateAccount 进入新建账号的编辑态（保存时自动引用本项目）。
func (a *App) beginCreateAccount(projectID string) {
	a.accountStateOf(projectID).edit = newAccountDraft()
}

// beginEditAccount 进入已有账号的编辑态（草稿是副本，取消即丢弃）。
func (a *App) beginEditAccount(projectID, accountID string) {
	acc, ok := a.store.AccountByID(accountID)
	if !ok {
		return
	}
	a.accountStateOf(projectID).edit = a.draftOfAccount(*acc)
}

// cancelAccountEdit 退出编辑态，丢弃草稿。
func (a *App) cancelAccountEdit(projectID string) {
	a.accountStateOf(projectID).edit = nil
}

// saveAccount 保存项目页签的编辑草稿到全局账号库；新建的账号自动被本项目引用。
func (a *App) saveAccount(projectID string) {
	s := a.accountStateOf(projectID)
	if s.edit == nil {
		return
	}
	if a.vaultLocked() && accountDraftHasPassword(*s.edit) {
		a.withUnlocked(vaultOriginMain, "保存账号密码", func() { a.saveAccount(projectID) })
		return
	}
	acc, ok := a.saveAccountDraft(*s.edit, projectID)
	if !ok {
		return
	}
	s.selected, s.edit = acc.ID, nil
}

// accountDraftHasPassword 报告账号草稿里是否有待写入的密码。
func accountDraftHasPassword(d accountDraft) bool {
	for _, cred := range d.Credentials {
		if cred.Password != "" {
			return true
		}
	}
	return false
}

// accountDraftDirty 报告账号草稿是否与库里已存的账号不一致。
// 库里没有这个 ID（新建）永远视为有改动；已存账号按「保存后的形态」比较
// 服务名 / 域名 / 服务器与凭据集合，另外待写入的密码也算改动（它随保存进钥匙串）。
func (a *App) accountDraftDirty(d *accountDraft) bool {
	acc, ok := a.store.AccountByID(d.ID)
	if !ok {
		return true
	}
	if accountDraftHasPassword(*d) {
		return true
	}
	if strings.TrimSpace(d.Name) != acc.Name || strings.TrimSpace(d.URL) != acc.URL ||
		d.ServerID != acc.ServerID {
		return true
	}
	return !sameCredentials(buildAccountFromDraft(*d).Credentials, acc.Credentials)
}

// sameCredentials 报告两组凭据是否等价：逐项比较 ID、账号、备注与旧钥匙串引用名。
// 顺序与保存时一致，按位比较即可。
func sameCredentials(a, b []storage.Credential) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Account != b[i].Account ||
			a[i].Notes != b[i].Notes || a[i].SecretRef != b[i].SecretRef {
			return false
		}
	}
	return true
}

// buildAccountFromDraft 把编辑草稿转成待落盘的账号：行内账号与密码都为空即丢弃
// （只填备注的空白行同样不保存）；凭据的 SecretRef 原样保留（迁移数据的旧引用名）。
func buildAccountFromDraft(d accountDraft) storage.Account {
	acc := storage.Account{ID: d.ID, Name: d.Name, URL: d.URL, ServerID: d.ServerID}
	for _, cred := range d.Credentials {
		account, notes := strings.TrimSpace(cred.Account), strings.TrimSpace(cred.Notes)
		if account == "" && cred.Password == "" {
			continue
		}
		acc.Credentials = append(acc.Credentials, storage.Credential{
			ID: cred.ID, Account: account, Notes: notes, SecretRef: cred.SecretRef,
		})
	}
	return acc
}

// saveAccountDraft 把草稿落盘到全局账号库，并处理钥匙串写入与清理；服务名为空时拒绝。
// ensureRefProject 非空时保证该项目引用这个账号（项目页新建时自动引用本项目）。
// 返回保存后的账号与是否成功；失败不回滚字段，只给可读提示。
func (a *App) saveAccountDraft(d accountDraft, ensureRefProject string) (storage.Account, bool) {
	d.Name = strings.TrimSpace(d.Name)
	d.URL = strings.TrimSpace(d.URL)
	if d.Name == "" {
		a.notifyError("服务名不能为空")
		return storage.Account{}, false
	}
	acc := buildAccountFromDraft(d)

	var old storage.Account
	existed := false
	if cur, ok := a.store.AccountByID(acc.ID); ok {
		old, existed = *cur, true // 先留一份旧值，供清理被移除凭据的钥匙串项
		a.store.UpdateAccount(acc.ID, func(x *storage.Account) { *x = acc })
	} else {
		a.store.AddAccount(acc)
	}
	if ensureRefProject != "" {
		a.store.AddAccountRef(ensureRefProject, acc.ID)
	}
	a.persist()

	// 被移除的凭据：钥匙串项一并清理（失败只提示，不阻断保存）。
	if existed {
		var removed []string
		for _, cred := range old.Credentials {
			if !slices.ContainsFunc(acc.Credentials, func(n storage.Credential) bool { return n.ID == cred.ID }) {
				removed = append(removed, cred.SecretRefName())
			}
		}
		a.deleteSecrets(removed)
	}

	// 逐条写入非空密码（草稿已随保存丢弃，clear 为 nil）；失败时提示重新编辑保存。
	var writes []secretWrite
	for i, cred := range d.Credentials {
		if cred.Password == "" {
			continue
		}
		writes = append(writes, secretWrite{
			ref:      storage.Credential{ID: cred.ID, SecretRef: cred.SecretRef}.SecretRefName(),
			password: cred.Password,
			what:     accountCredentialWhat(acc.Name, cred.Account, i),
		})
	}
	a.writeSecrets(writes, "已保存账号："+acc.Name, "；密码未保存，请重新编辑并保存")
	return acc, true
}
