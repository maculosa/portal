package shell

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"portal/store"
)

// defaultAccountPaneWidth 是账号页列表的默认宽度（DIP），可拖拽调整。
const defaultAccountPaneWidth = 240

// accountLabelWidth 是详情清单里标签列的宽度（DIP）。
const accountLabelWidth = 64

// accountState 是一个项目在「账号」页签的状态。
type accountState struct {
	selected string        // 当前选中的账号 ID
	edit     *accountDraft // 编辑态草稿；nil 表示详情态
	list     ui.ListState  // 账号列表
	listRow  int           // 列表选中行（每帧由 selected 推出）
}

// accountDraft 是账号表单的编辑草稿。
// ID 在新建时就生成（钥匙串引用名与它绑定），其余字段随「保存」落盘。
type accountDraft struct {
	ID      string // 稳定标识
	Name    string // 服务名（必填），如「前台」「宝塔」
	URL     string // 域名或地址（可含协议）
	Account string // 登录账号
	Dir     string // monorepo 子目录（相对项目根，空为项目根）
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
	if s.selected == "" && len(p.Accounts) > 0 {
		s.selected = p.Accounts[0].ID // 首次进入选中第一个账号，右侧直接可用
	}
	ui.Split(c, &a.accountPaneW,
		func() { a.accountListPane(c, p, s) },
		func() { a.accountDetailPane(c, p, s) },
	).Fill()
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
			ui.Text(c, "还没有选中账号，点左侧的账号查看详情").FontSize(12).TextColor(t.TextMuted)
			return
		}
		a.accountDetail(c, p, acc)
	})
}

// accountDetail 构建账号详情：名称、定义式清单与动作行。
func (a *App) accountDetail(c *ui.Context, p *store.Project, acc store.Account) {
	ui.Column(c).Gap(10).Children(func() {
		ui.Text(c, acc.Name).FontSize(15).Bold().SingleLine()
		ui.Column(c).Gap(6).Children(func() {
			accountField(c, "域名", acc.URL, "未填域名")
			accountField(c, "登录账号", acc.Account, "未填账号")
			accountField(c, "子目录", acc.Dir, "项目根")
			accountField(c, "密码", "保存在 macOS 钥匙串", "")
		})
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, "编辑").Clicked() {
				a.beginEditAccount(p.ID, acc.ID)
			}
		})
	})
}

// accountField 构建详情清单里的一行：标签 + 值；空值显示灰字占位（placeholder 为空则原样显示）。
func accountField(c *ui.Context, label, value, placeholder string) {
	t := c.Theme()
	color := t.Text
	if strings.TrimSpace(value) == "" {
		value, color = placeholder, t.TextMuted
	}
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

// accountEditForm 构建编辑表单：服务名、域名、登录账号与子目录，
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
			ui.Field(c, "登录账号", func() {
				ui.TextInput(c, &draft.Account).Placeholder("可空").
					Label("账号登录账号").Width(240)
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
			if editing && ui.Button(c, "删除").TextColor(t.Danger).Clicked() {
				a.deleteAccount(p.ID, draft.ID)
			}
			if ui.Button(c, "取消").Clicked() {
				a.cancelAccountEdit(p.ID)
			}
		})
	})
}

// beginCreateAccount 进入新建账号的编辑态。
func (a *App) beginCreateAccount(projectID string) {
	s := a.accountStateOf(projectID)
	s.edit = &accountDraft{ID: store.NewID()}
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
	s.edit = &accountDraft{ID: acc.ID, Name: acc.Name, URL: acc.URL, Account: acc.Account, Dir: acc.Dir}
}

// cancelAccountEdit 退出编辑态，丢弃草稿。
func (a *App) cancelAccountEdit(projectID string) {
	a.accountStateOf(projectID).edit = nil
}

// saveAccount 保存编辑草稿（新建或更新）；服务名为空时拒绝。
func (a *App) saveAccount(projectID string) {
	s := a.accountStateOf(projectID)
	if s.edit == nil {
		return
	}
	draft := *s.edit
	draft.Name = strings.TrimSpace(draft.Name)
	draft.URL = strings.TrimSpace(draft.URL)
	draft.Account = strings.TrimSpace(draft.Account)
	draft.Dir = strings.TrimSpace(draft.Dir)
	if draft.Name == "" {
		a.notify("服务名不能为空")
		return
	}
	acc := store.Account{ID: draft.ID, Name: draft.Name, URL: draft.URL, Account: draft.Account, Dir: draft.Dir}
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
	a.notify("已保存账号：" + acc.Name)
}

// deleteAccount 删除账号并复位相关状态；钥匙串项的清理在后续步骤接入。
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
