package shell

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"portal/core"
	"portal/store"
)

// defaultAccountPaneWidth 是账号页列表的默认宽度（DIP），可拖拽调整。
const defaultAccountPaneWidth = 240

// accountLabelWidth 是详情清单里标签列的宽度（DIP）。
const accountLabelWidth = 64

// accountNotesWidth 是详情里凭据备注列的宽度（DIP）：固定宽度让各行的动作按钮纵向对齐。
const accountNotesWidth = 220

// accountServerNone 是服务器下拉里「不指定」选项的文本。
const accountServerNone = "不指定"

// accountState 是一个项目在「账号」页签的状态。
type accountState struct {
	selected string        // 当前选中的账号 ID
	edit     *accountDraft // 编辑态草稿；nil 表示详情态
	list     ui.ListState  // 账号列表
	listRow  int           // 列表选中行（每帧由 selected 推出）
}

// accountDraft 是账号表单的编辑草稿。
// 账号 ID 在新建时就生成（服务器 / 子目录等字段随「保存」落盘）；
// 凭据的密码只在内存里，随「保存」写入钥匙串。
type accountDraft struct {
	ID   string // 稳定标识
	Name string // 服务名（必填），如「前台」「宝塔」
	URL  string // 域名或地址（可含协议）
	// Credentials 是登录凭据草稿：凭据 ID 新建时就生成（钥匙串引用与它绑定）。
	Credentials []credentialDraft
	// ServerID 是账号指向的项目引用服务器；空表示未指定。
	ServerID string
	// ServerLabel 是服务器下拉当前显示的选项文本（与 ServerID 联动）。
	ServerLabel string
	Dir         string // monorepo 子目录（相对项目根，空为项目根）
	// serverMissing 记录进入编辑时指向的服务器已被移除（只用于提示，不落盘）；
	// 此时 ServerID 已回落为空，保存即清掉这条悬空引用。
	serverMissing bool
}

// credentialDraft 是一条登录凭据的编辑草稿。
type credentialDraft struct {
	ID       string // 稳定标识（钥匙串引用名按它组成）
	Account  string // 登录账号，可空
	Notes    string // 一句话备注，如「仅后台使用」；可空，明文字段
	Password string // 密码草稿：非空时随「保存」写入钥匙串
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
func accountPaneWidth(s *store.Store) float32 {
	if w := s.Settings().AccountPaneWidth; w > 0 {
		return w
	}
	return defaultAccountPaneWidth
}

// accountPage 构建项目页的「账号」页签：左侧账号列表，右侧详情或编辑表单。
// 与任务页一样自管滚动，外层不再套 Scroll。
func (a *App) accountPage(c *ui.Context, p *store.Project) {
	s := a.accountStateOf(p.ID)
	a.accountShortcuts(c, p, s)
	if s.selected == "" && len(p.Accounts) > 0 {
		s.selected = p.Accounts[0].ID // 首次进入选中第一个账号，右侧直接可用
	}
	ui.Split(c, &a.accountPaneW,
		func() { a.accountListPane(c, p, s) },
		func() { a.accountDetailPane(c, p, s) },
	).Fill()
}

// accountShortcuts 处理账号页的键盘快捷键：⌘N 新建、⌘E 编辑选中、⌘S 保存、Esc 取消编辑。
// 只在账号页签构建时注册，离开页签自然失效。
//
// 四个快捷键每帧都注册、只对动作设条件：注册发生在上一次构建里、按键在下一次构建时投递，
// 若把注册也放进条件里，状态刚变化后的第一次按键会被吞掉。
func (a *App) accountShortcuts(c *ui.Context, p *store.Project, s *accountState) {
	newAccount := c.Shortcut(ui.Cmd, ui.KeyN)
	editAccount := c.Shortcut(ui.Cmd, ui.KeyE)
	save := c.Shortcut(ui.Cmd, ui.KeyS)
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

// accountListPane 构建左侧面板：账号列表与「＋ 新建账号」入口。
func (a *App) accountListPane(c *ui.Context, p *store.Project, s *accountState) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Padding(4, 10).Children(func() {
		ui.Text(c, "本项目登记的账号").FontSize(12).TextColor(t.TextMuted)
		a.accountList(c, p, s)
		ui.Row(c).Children(func() {
			if ui.Button(c, "＋ 新建账号").Clicked() {
				a.beginCreateAccount(p.ID)
			}
		})
		ui.Text(c, "⌘N 新建 · ⌘E 编辑").FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, "⌘S 保存 · Esc 取消").FontSize(11).TextColor(t.TextMuted)
	})
}

// accountList 构建账号列表：服务名 + 域名，点选查看详情。
func (a *App) accountList(c *ui.Context, p *store.Project, s *accountState) {
	t := c.Theme()
	s.listRow = accountRowIndex(p.Accounts, s.selected)
	s.list.Selected = &s.listRow
	s.list.Key = func(i int) any { return p.Accounts[i].ID }
	s.list.Label = func(i int) string { return p.Accounts[i].Name }

	list := ui.List(c, &s.list, len(p.Accounts), func(i int) {
		a.accountRow(c, p.Accounts[i])
	}).Grow(1).Label("账号列表")
	list.Children(func() {
		if len(p.Accounts) == 0 {
			ui.Text(c, "还没有登记账号，点「＋ 新建账号」添加").FontSize(12).TextColor(t.TextMuted).Padding(10)
		}
	})
	if list.Changed() && s.listRow >= 0 && s.listRow < len(p.Accounts) {
		s.selected = p.Accounts[s.listRow].ID
	}
}

// accountRow 构建列表里的一行：服务名与域名（域名留空时显示灰色占位）。
func (a *App) accountRow(c *ui.Context, acc store.Account) {
	t := c.Theme()
	ui.Column(c).Gap(2).Padding(6, 8).Children(func() {
		ui.Text(c, acc.Name).SingleLine()
		value, missing := accountValue(acc.URL, "未填域名")
		text := ui.Text(c, value).FontSize(11).SingleLine()
		if missing {
			text.TextColor(t.TextMuted)
		}
	})
}

// accountDetailPane 构建右侧面板：编辑态显示表单，否则显示账号详情；
// 没有选中账号时给出引导。
func (a *App) accountDetailPane(c *ui.Context, p *store.Project, s *accountState) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(10).Padding(4, 10).Children(func() {
		if s.edit != nil {
			a.accountEditForm(c, p, s)
			return
		}
		acc, ok := accountByID(p, s.selected)
		if !ok {
			ui.Text(c, "点左侧选择账号，查看详情").FontSize(12).TextColor(t.TextMuted)
			return
		}
		a.accountDetail(c, p, acc)
	})
}

// accountDetail 构建账号详情：名称、定义式清单、凭据清单与动作行。
func (a *App) accountDetail(c *ui.Context, p *store.Project, acc store.Account) {
	ui.Column(c).Gap(10).Children(func() {
		ui.Text(c, acc.Name).FontSize(15).Bold().SingleLine()
		ui.Column(c).Gap(6).Children(func() {
			accountField(c, "域名", acc.URL, "未填域名")
			a.accountServerRow(c, acc)
			accountField(c, "子目录", acc.Dir, "项目根")
		})
		a.accountCredentialsBlock(c, p, acc)
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, "打开域名").Disabled(strings.TrimSpace(acc.URL) == "").Clicked() {
				a.openIn(core.KindURL, normalizeAddr(acc.URL))
			}
			if ui.Button(c, "编辑").Clicked() {
				a.beginEditAccount(p.ID, acc.ID)
			}
			if ui.Button(c, "删除账号…").TextColor(c.Theme().Danger).Clicked() {
				a.askDeleteAccount(p.ID, acc.ID)
			}
		})
	})
}

// accountCredentialsBlock 构建详情里的凭据清单：每行账号、（可选）灰色备注与
// 「复制账号 / 复制密码」；没有任何凭据时显示灰字占位。
func (a *App) accountCredentialsBlock(c *ui.Context, p *store.Project, acc store.Account) {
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
				if ui.Button(c, "复制账号").Label("复制账号 " + name).
					Disabled(strings.TrimSpace(cred.Account) == "").Clicked() {
					c.WriteClipboard(cred.Account)
					a.notify("「" + acc.Name + "」" + name + "的账号已复制到剪贴板")
				}
				if ui.Button(c, "复制密码").Label("复制密码 " + name).
					Disabled(!a.secrets.Available()).Clicked() {
					a.copySecret(c, credentialSecretRef(p.ID, cred.ID), accountCredentialWhat(acc.Name, cred.Account, i))
				}
			})
		}
	})
}

// accountServerRow 构建详情里的服务器行：未指定为灰字占位，已移除为危险色，
// 其余显示「名称 · 目标文本」。
func (a *App) accountServerRow(c *ui.Context, acc store.Account) {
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

// accountEditForm 构建编辑表单：服务名、域名、凭据、服务器与子目录，
// 以及保存 / 删除 / 取消；新建的草稿没有删除。
func (a *App) accountEditForm(c *ui.Context, p *store.Project, s *accountState) {
	t := c.Theme()
	draft := s.edit
	_, editing := accountByID(p, draft.ID)
	ui.Column(c).Fill().Gap(12).Children(func() {
		title := "新建账号"
		if editing {
			title = "编辑账号"
		}
		ui.Text(c, title).FontSize(15).Bold()
		ui.Form(c, func() {
			ui.Field(c, "服务名", func() {
				ui.TextInput(c, &draft.Name).Placeholder("如「前台」「宝塔」").
					Label("账号服务名").Width(360)
			})
			ui.Field(c, "域名", func() {
				ui.TextInput(c, &draft.URL).Placeholder("如 https://admin.example.com").
					Label("账号域名").Font("monospace").Width(420)
			})
			ui.Field(c, "凭据", func() {
				a.accountCredentialsEditor(c, p, draft, editing)
			})
			ui.Field(c, "服务器", func() {
				a.accountServerSelect(c, p, draft)
			})
			ui.Field(c, "子目录", func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c, &draft.Dir).Placeholder("如 apps/admin").
						Label("账号子目录").Font("monospace").Width(360)
					fieldHint(c, "monorepo 子目录，相对项目根，留空为项目根")
				})
			})
		})
		ui.Row(c).Gap(8).Children(func() {
			if ui.PrimaryButton(c, "保存").Clicked() {
				a.saveAccount(p.ID)
			}
			if editing && ui.Button(c, "删除账号…").TextColor(t.Danger).Clicked() {
				a.askDeleteAccount(p.ID, draft.ID)
			}
			if ui.Button(c, "取消").Clicked() {
				a.cancelAccountEdit(p.ID)
			}
		})
	})
}

// accountCredentialsEditor 构建「凭据」编辑器：每条凭据两行——「账号 + 密码 + 移除」
// 与「备注」；底部是「＋ 添加凭据」。移除只改草稿，「保存」后生效。
func (a *App) accountCredentialsEditor(c *ui.Context, p *store.Project, d *accountDraft, editing bool) {
	remove := -1
	multi := len(d.Credentials) > 1 // 多条凭据时显示序号，区分「备注行」与下一条的「账号行」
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
						ref = credentialSecretRef(p.ID, cred.ID)
					}
					a.passwordRow(c, &cred.Password, ref, accountCredentialWhat(d.Name, cred.Account, index))
					if ui.Button(c, "移除").Label(fmt.Sprintf("移除凭据 %d", index+1)).Clicked() {
						remove = index
					}
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c, &cred.Notes).Placeholder("备注，如「仅后台使用」，可空").
						Label(fmt.Sprintf("凭据备注 %d", index+1)).Width(400)
				})
			})
		}
		if remove >= 0 {
			d.Credentials = slices.Delete(d.Credentials, remove, remove+1)
			a.notify("已从表单移除，保存后生效")
		}
		ui.Row(c).Children(func() {
			if ui.Button(c, "＋ 添加凭据").Clicked() {
				d.Credentials = append(d.Credentials, credentialDraft{ID: store.NewID()})
			}
		})
	})
}

// accountServerSelect 构建服务器下拉：从本项目已引用的服务器里选（首项「不指定」）；
// 项目没有引用时改为提示与前往「服务器」页签的入口。
func (a *App) accountServerSelect(c *ui.Context, p *store.Project, d *accountDraft) {
	t := c.Theme()
	labels, ids := a.accountServerOptions(p)
	if len(labels) == 1 {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "本项目还没有引用服务器，先到「服务器」页签引用一台").FontSize(12).TextColor(t.TextMuted)
			if ui.Button(c, "去「服务器」页签").Clicked() {
				a.router.Push(projectRoute(p.ID, tabNames[4]))
			}
		})
		return
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		sel := ui.Select(c, &d.ServerLabel, labels).Label("账号服务器").Width(240)
		if sel.Changed() {
			if i := slices.Index(labels, d.ServerLabel); i >= 0 {
				d.ServerID = ids[i]
			}
		}
		fieldHint(c, "指向本项目引用的服务器")
	})
	if d.serverMissing {
		ui.Text(c, "原服务器已移除，已重置为「不指定」").FontSize(11).TextColor(t.Warning)
	}
}

// accountServerOptions 返回服务器下拉的选项与对应 ID：首项是「不指定」，
// 之后是本项目已引用的服务器（引用已失效的服务器不进选项）。
// 同名服务器在回映射时取先出现的匹配（显示名与代码互为映射，与面板类型同一做法）。
func (a *App) accountServerOptions(p *store.Project) (labels, ids []string) {
	labels, ids = []string{accountServerNone}, []string{""}
	for _, ref := range p.Servers {
		srv, ok := a.store.ServerByID(ref.ServerID)
		if !ok {
			continue
		}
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

// beginCreateAccount 进入新建账号的编辑态：预置一行空白凭据。
func (a *App) beginCreateAccount(projectID string) {
	s := a.accountStateOf(projectID)
	s.edit = &accountDraft{
		ID: store.NewID(), ServerLabel: accountServerNone,
		Credentials: []credentialDraft{{ID: store.NewID()}},
	}
}

// beginEditAccount 进入已有账号的编辑态（草稿是副本，取消即丢弃）。
func (a *App) beginEditAccount(projectID, accountID string) {
	p, ok := a.store.ByID(projectID)
	if !ok {
		return
	}
	acc, ok := accountByID(p, accountID)
	if !ok {
		return
	}
	s := a.accountStateOf(projectID)
	d := &accountDraft{ID: acc.ID, Name: acc.Name, URL: acc.URL, Dir: acc.Dir}
	d.ServerID, d.ServerLabel, d.serverMissing = a.resolveAccountServer(acc.ServerID)
	for _, cred := range acc.Credentials {
		d.Credentials = append(d.Credentials, credentialDraft{ID: cred.ID, Account: cred.Account, Notes: cred.Notes})
	}
	s.edit = d
}

// cancelAccountEdit 退出编辑态，丢弃草稿。
func (a *App) cancelAccountEdit(projectID string) {
	a.accountStateOf(projectID).edit = nil
}

// saveAccount 保存编辑草稿（新建或更新）；服务名为空时拒绝。
// 空白凭据行（账号与密码都为空）被丢弃；落盘后逐条把非空密码写入钥匙串，
// 并从已存数据里消失的凭据一并清理其钥匙串项。失败不回滚字段，只给可读提示。
func (a *App) saveAccount(projectID string) {
	s := a.accountStateOf(projectID)
	if s.edit == nil {
		return
	}
	draft := *s.edit
	draft.Name = strings.TrimSpace(draft.Name)
	draft.URL = strings.TrimSpace(draft.URL)
	draft.Dir = strings.TrimSpace(draft.Dir)
	if draft.Name == "" {
		a.notify("服务名不能为空")
		return
	}
	p, ok := a.store.ByID(projectID)
	if !ok {
		return
	}
	old, existed := accountByID(p, draft.ID)
	acc := store.Account{ID: draft.ID, Name: draft.Name, URL: draft.URL, ServerID: draft.ServerID, Dir: draft.Dir}
	for _, cred := range draft.Credentials {
		account := strings.TrimSpace(cred.Account)
		notes := strings.TrimSpace(cred.Notes)
		// 行内账号与密码都为空即丢弃：只填了备注的空白行同样不保存。
		if account == "" && cred.Password == "" {
			continue
		}
		acc.Credentials = append(acc.Credentials, store.Credential{ID: cred.ID, Account: account, Notes: notes})
	}
	saved := a.store.Update(projectID, func(p *store.Project) {
		for i := range p.Accounts {
			if p.Accounts[i].ID == acc.ID {
				p.Accounts[i] = acc
				return
			}
		}
		p.Accounts = append(p.Accounts, acc)
	})
	if !saved {
		return
	}
	a.persist()
	s.selected, s.edit = acc.ID, nil

	// 被移除的凭据：钥匙串项一并清理（失败只提示，不阻断保存）。
	if existed {
		var removed []string
		for _, cred := range old.Credentials {
			if !slices.ContainsFunc(acc.Credentials, func(n store.Credential) bool { return n.ID == cred.ID }) {
				removed = append(removed, credentialSecretRef(projectID, cred.ID))
			}
		}
		a.deleteSecrets(removed)
	}

	// 逐条写入非空密码（草稿已随保存丢弃，clear 为 nil）；失败时提示重新编辑保存。
	var writes []secretWrite
	for i, cred := range draft.Credentials {
		if cred.Password == "" {
			continue
		}
		writes = append(writes, secretWrite{
			ref:      credentialSecretRef(projectID, cred.ID),
			password: cred.Password,
			what:     accountCredentialWhat(acc.Name, cred.Account, i),
		})
	}
	a.writeSecrets(writes, "已保存账号："+acc.Name, "；密码未保存，请重新编辑并保存")
}

// askDeleteAccount 二次确认后删除账号；文案说明凭据密码会一并从钥匙串清理。
func (a *App) askDeleteAccount(projectID, accountID string) {
	p, ok := a.store.ByID(projectID)
	if !ok {
		return
	}
	acc, ok := accountByID(p, accountID)
	if !ok {
		return
	}
	message := "确定删除账号「" + acc.Name + "」吗？"
	if n := len(acc.Credentials); n > 0 {
		message += fmt.Sprintf("它的 %d 条凭据密码会一并从钥匙串删除。", n)
	}
	a.askConfirm("删除账号", message, "删除", func() {
		a.deleteAccount(projectID, accountID)
	})
}

// deleteAccount 删除账号并复位相关状态；它全部凭据的钥匙串项一并清理（失败只提示）。
func (a *App) deleteAccount(projectID, accountID string) {
	p, ok := a.store.ByID(projectID)
	if !ok {
		return
	}
	acc, ok := accountByID(p, accountID)
	if !ok {
		return
	}
	removed := a.store.Update(projectID, func(p *store.Project) {
		for i := range p.Accounts {
			if p.Accounts[i].ID == accountID {
				p.Accounts = append(p.Accounts[:i], p.Accounts[i+1:]...)
				return
			}
		}
	})
	if !removed {
		return
	}
	s := a.accountStateOf(projectID)
	if s.selected == accountID {
		s.selected = ""
	}
	if s.edit != nil && s.edit.ID == accountID {
		s.edit = nil
	}
	a.persist()
	refs := make([]string, 0, len(acc.Credentials))
	for _, cred := range acc.Credentials {
		refs = append(refs, credentialSecretRef(projectID, cred.ID))
	}
	a.deleteSecrets(refs)
	a.notify("已删除账号：" + acc.Name)
}

// accountByID 返回项目里指定 ID 的账号。
func accountByID(p *store.Project, id string) (store.Account, bool) {
	for _, acc := range p.Accounts {
		if acc.ID == id {
			return acc, true
		}
	}
	return store.Account{}, false
}

// accountRowIndex 返回选中账号在列表里的行号；不在列表里时返回 -1。
func accountRowIndex(accounts []store.Account, id string) int {
	if id == "" {
		return -1
	}
	for i, acc := range accounts {
		if acc.ID == id {
			return i
		}
	}
	return -1
}
