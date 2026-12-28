// 文件：page.go
// 功能：项目「账号」页签的展示层结构：左侧引用列表，右侧账号详情或编辑表单。
//       只描述「长什么样」并读取传入的状态，不持有会话状态、不读写存储；
//       宿主能力（按钮、菜单、剪贴板、钥匙串、路由）通过 Host 接口注入。
// 作者：Portal
// 日期：2026-11-15

package accounts

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/accountstate"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/icon"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// 账号页用到的图标（随二进制发布的静态资源，包初始化时解析一次）。
var (
	plusIcon      = icon.Must("plus")
	personIcon    = icon.Must("person")
	externalIcon  = icon.Must("external")
	editIcon      = icon.Must("edit")
	copyIcon      = icon.Must("copy")
	closeIcon     = icon.Must("close")
	saveIcon      = icon.Must("save")
	arrowLeftIcon = icon.Must("arrow-left")
	folderIcon    = icon.Must("folder")
)

// Button 描述账号页上的一个「图标 + 文字」按钮。
type Button struct {
	Icon    *ui.SVG // 左侧图标，必填
	Action  string  // 快捷键动作 ID，空字符串表示没有快捷键
	Text    string  // 可见文字（不含快捷键）
	Label   string  // 无障碍名，空时用 Text
	Meaning string  // 气泡里的含义说明，空时用 Text
	Primary bool    // 是否主色按钮
}

// Host 是账号页视图依赖的宿主能力，由应用外壳（*App）实现。
type Host interface {
	// AccountController 返回账号模块的控制器。
	AccountController() *accountstate.Controller
	// AccountByID 返回账号的只读视图。
	AccountByID(id string) (*domain.Account, bool)
	// AccountRef 返回项目引用上的账号记录（含子目录），可直接改写后落盘。
	AccountRef(projectID, accountID string) (*domain.ProjectAccount, bool)
	// ServerByID 返回服务器的只读视图。
	ServerByID(id string) (*domain.Server, bool)
	// AccountPaneWidth 返回账号列表宽度的可写指针，拖拽结果由外壳持久化。
	AccountPaneWidth() *float32
	// ProjectShortcuts 注册项目账号页签的快捷键（新建 / 编辑 / 保存 / 取消）。
	ProjectShortcuts(c *ui.Context, p *domain.Project, s *accountstate.State)
	// LibraryShortcuts 注册账号管理页的快捷键。
	LibraryShortcuts(c *ui.Context, id string)
	// AccountButton 构建「图标 + 文字」按钮（含快捷键与气泡）。
	AccountButton(c *ui.Context, b Button) ui.Element
	// AccountIconButton 构建纯图标按钮。
	AccountIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) ui.Element
	// AccountPrimaryIconButton 构建主色纯图标按钮。
	AccountPrimaryIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) ui.Element
	// AccountOverflowMenu 构建「⋯」溢出菜单按钮。
	AccountOverflowMenu(c *ui.Context, label, tooltip string, build func(m *ui.Menu))
	// AccountMenuShortcut 返回动作在菜单里展示的快捷键（修饰键 + 按键）。
	AccountMenuShortcut(action string) (ui.Modifiers, ui.Key)
	// PasswordRow 构建一行密码编辑（输入框 + 复制 + ⋯ 清除）。
	PasswordRow(c *ui.Context, draft *string, ref, what string)
	// SecretCopyable 报告某个钥匙串引用是否存在且可复制。
	SecretCopyable(ref string) bool
	// CopySecret 复制一个钥匙串条目（锁定态先解锁）。
	CopySecret(ref, what string)
	// CopyAccountURL 把账号域名复制到剪贴板并提示。
	CopyAccountURL(c *ui.Context, id string)
	// AutoFillAllowed 报告是否允许「打开并登录」自动填充账号密码。
	AutoFillAllowed() bool
	// OpenAccountLogin 在应用内打开账号域名并填入指定凭据的账号密码。
	OpenAccountLogin(accountID, credentialID string)
	// Persist 把内存里的项目改动写入磁盘。
	Persist() bool
	// NotifySuccess 以成功样式提示一条消息。
	NotifySuccess(msg string)
	// AccountShowNew 打开账号管理里的新建账号表单。
	AccountShowNew()
	// AccountLibraryStats 汇总账号库顶部的四个指标。
	AccountLibraryStats() LibraryStats
	// Projects 返回全部项目的只读快照（用于判断是否已有项目）。
	Projects() []domain.Project
	// ShowLibrary 跳转到账号管理的落地页。
	ShowLibrary()
}

// ProjectPage 构建项目页的「账号」页签：左侧本项目引用的账号列表，右侧详情或编辑表单。
// 与任务页一样自管滚动，外层不再套 Scroll。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现；
//   - p：当前项目。
func ProjectPage(c *ui.Context, h Host, p *domain.Project) {
	s := h.AccountController().StateOf(p.ID)
	h.ProjectShortcuts(c, p, s)
	if s.Selected == "" && len(p.Accounts) > 0 {
		s.Selected = p.Accounts[0].AccountID // 首次进入选中第一个账号，右侧直接可用
	}
	ui.Split(c, h.AccountPaneWidth(),
		func() { listPane(c, h, p, s) },
		func() { detailPane(c, h, p, s) },
	).Fill()
}

// listPane 构建左侧面板：本项目引用的账号列表、新建与引用入口。
func listPane(c *ui.Context, h Host, p *domain.Project, s *accountstate.State) {
	t := c.Theme()
	ctl := h.AccountController()
	panel := ui.Column(c).Fill()
	widget.Panel(panel, t).Children(func() {
		ui.Column(c).Fill().MinHeight(0).Clip().Children(func() {
			widget.PanelHead(c, "账号", "本项目引用的账号", func() {
				if h.AccountButton(c, Button{
					Icon: plusIcon, Action: accountstate.ActionNew, Text: "新建账号",
					Meaning: "新建一个账号条目",
				}).Clicked() {
					ctl.BeginCreate(p.ID)
				}
			})
			refList(c, h, p, s)
			ui.Row(c).FillWidth().Shrink(0).Padding(design.SpaceSM, design.SpaceMD).
				Gap(design.SpaceSM).Children(func() {
				if h.AccountButton(c, Button{
					Icon: personIcon, Text: "引用已有账号", Meaning: "从全局账号库里引用一个账号",
				}).Clicked() {
					s.RefCand = !s.RefCand
				}
			})
			if s.RefCand {
				ui.Row(c).FillWidth().Shrink(0).Padding(0, design.SpaceMD, design.SpaceSM, design.SpaceMD).
					Children(func() { candidates(c, h, p, s) })
			}
			widget.PanelFoot(c, "密码保存在钥匙串或密码库，不写入 portal.json", nil)
		})
	})
}

// refList 构建引用列表：解析全局账号库显示服务名 + 域名，点选查看详情。
func refList(c *ui.Context, h Host, p *domain.Project, s *accountstate.State) {
	t := c.Theme()
	s.ListRow = accountstate.RefRowIndex(p.Accounts, s.Selected)
	s.List.Selected = &s.ListRow
	s.List.Key = func(i int) any { return p.Accounts[i].AccountID }
	s.List.Label = func(i int) string { return refName(h, p, i) }

	var list ui.Element
	widget.WithNeutralSelection(c, func() {
		list = ui.List(c, &s.List, len(p.Accounts), func(i int) {
			refRow(c, h, p.Accounts[i])
		})
	})
	list.Grow(1).Label("账号列表")
	list.Children(func() {
		if len(p.Accounts) == 0 {
			ui.Text(c, "还没有引用账号，点「新建账号」或「引用已有账号」添加").
				FontSize(12).TextColor(t.TextMuted).Padding(10)
		}
	})
	if list.Changed() && s.ListRow >= 0 && s.ListRow < len(p.Accounts) {
		s.Selected = p.Accounts[s.ListRow].AccountID
	}
}

// refName 返回引用在列表里的无障碍名：账号名；账号已移除时为占位名。
func refName(h Host, p *domain.Project, i int) string {
	if acc, ok := h.AccountByID(p.Accounts[i].AccountID); ok {
		return acc.Name
	}
	return "已移除的账号"
}

// refRow 构建列表里的一行：服务名与域名（域名留空时显示灰色占位）；
// 账号已不存在（手改文件等）时显示危险占位行，可移除引用。
func refRow(c *ui.Context, h Host, ref domain.ProjectAccount) {
	t := c.Theme()
	acc, ok := h.AccountByID(ref.AccountID)
	if !ok {
		ui.Column(c).Gap(2).Padding(6, 8).Children(func() {
			ui.Text(c, "已移除的账号").TextColor(t.Danger).SingleLine()
			ui.Text(c, "引用已失效，可移除引用").FontSize(11).TextColor(t.TextMuted).SingleLine()
		})
		return
	}
	ui.Column(c).Gap(2).Padding(6, 8).Children(func() {
		ui.Text(c, acc.Name).SingleLine()
		value, missing := accountstate.AccountValue(acc.URL, "未填域名")
		text := ui.Text(c, value).FontSize(11).SingleLine()
		if missing {
			text.TextColor(t.TextMuted)
		}
		if group := domain.NormalizeProjectGroup(ref.Group); group != "" {
			ui.Text(c, "分组："+group).FontSize(design.FontMicro).
				TextColor(design.GraphiteText3()).SingleLine().Ellipsis("…")
		}
	})
}

// candidates 构建可引用的账号清单（全局库里未被本项目引用的），点击即加入引用。
func candidates(c *ui.Context, h Host, p *domain.Project, s *accountstate.State) {
	t := c.Theme()
	ctl := h.AccountController()
	cands := ctl.UnreferencedAccounts(p)
	widget.Card(ui.Column(c).Gap(4).Padding(8), t).Children(func() {
		if len(cands) == 0 {
			ui.Text(c, "全局账号库里没有更多可引用的账号").FontSize(12).TextColor(t.TextMuted)
			return
		}
		ui.Text(c, "选择要引用的账号").FontSize(12).TextColor(t.TextMuted)
		for _, acc := range cands {
			if h.AccountButton(c, Button{
				Icon: personIcon, Text: acc.Name, Label: "引用 " + acc.Name,
				Meaning: "把 " + acc.Name + " 引用到本项目",
			}).Clicked() {
				ctl.AddRef(p.ID, acc.ID)
				s.Selected, s.RefCand = acc.ID, false
			}
		}
	})
}

// detailPane 构建右侧面板：编辑态显示表单，否则显示账号详情；
// 没有选中账号时给出引导。
func detailPane(c *ui.Context, h Host, p *domain.Project, s *accountstate.State) {
	t := c.Theme()
	ctl := h.AccountController()
	panel := ui.Column(c).Fill()
	widget.Panel(panel, t).Children(func() {
		ui.Column(c).Fill().MinHeight(0).Clip().Padding(design.SpaceMD, design.PanelPadX).
			Children(func() {
				if s.Edit != nil {
					editForm(c, h, p, s)
					return
				}
				acc, ref, ok := ctl.ProjectAccount(p, s.Selected)
				if !ok {
					if ref, hasRef := accountstate.ProjectAccountRef(p, s.Selected); hasRef {
						// 账号已被删除（手改文件等）：给出移除失效引用的入口（收在行尾 ⋯ 里）。
						ui.Text(c, "这个引用指向的账号已不存在").FontSize(13).TextColor(t.Danger)
						ui.Text(c, "移除引用即可清掉这条失效条目，账号本身在「账号管理」里维护").
							FontSize(11).TextColor(t.TextMuted)
						ui.Row(c).Children(func() {
							h.AccountOverflowMenu(c, "更多失效引用操作", "更多失效引用操作", func(m *ui.Menu) {
								if m.Item("移除引用").Chosen() {
									ctl.RemoveRef(p.ID, ref.AccountID, "已移除的账号")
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
				projectDetail(c, h, p, acc, ref)
			})
	})
}

// projectDetail 构建项目里的账号详情：名称、定义式清单（含本项目的子目录）、
// 凭据清单与动作行；动作是「打开域名」「编辑」，移除引用收进行尾 ⋯，
// 删除账号只在账号管理页。
func projectDetail(c *ui.Context, h Host, p *domain.Project, acc domain.Account, ref domain.ProjectAccount) {
	ctl := h.AccountController()
	ui.Column(c).Gap(10).Children(func() {
		ui.Text(c, acc.Name).FontSize(15).Bold().SingleLine()
		ui.Column(c).Gap(6).Children(func() {
			field(c, "域名", acc.URL, "未填域名")
			serverRow(c, h, acc)
			refDirRow(c, h, p.ID, acc.ID)
		})
		credentialsBlock(c, h, acc)
		autoFillBlock(c, h)
		refProjectsBlock(c, h, acc.ID)
		securityNote(c, h)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if h.AccountButton(c, Button{
				Icon: externalIcon, Text: "打开域名", Meaning: "打开账号对应的域名",
			}).Disabled(strings.TrimSpace(acc.URL) == "").Clicked() {
				ctl.OpenURL(acc.ID)
			}
			if h.AccountButton(c, Button{
				Icon: editIcon, Action: accountstate.ActionEdit, Text: "编辑",
				Meaning: "编辑这个账号",
			}).Clicked() {
				ctl.BeginEdit(p.ID, acc.ID)
			}
			ui.Spacer(c)
			h.AccountOverflowMenu(c, "更多账号操作", "更多账号操作", func(m *ui.Menu) {
				if m.Item("移除引用").Chosen() {
					ctl.AskRemoveRef(p.ID, acc, ref)
				}
			})
		})
	})
}

// refDirRow 构建「子目录」行：直接绑定项目引用上的字段，改动即落盘
// （与服务器页的「项目远端目录」同一做法）。
func refDirRow(c *ui.Context, h Host, projectID, accountID string) {
	ref, ok := h.AccountRef(projectID, accountID)
	if !ok {
		field(c, "子目录", "", "项目根")
		return
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "子目录").FontSize(12).TextColor(c.Theme().TextMuted).
			Width(accountLabelWidth).Shrink(0)
		input := ui.TextInput(c, &ref.Dir).Placeholder("如 apps/admin").
			Label("账号子目录").Font("monospace").Width(300)
		if input.Changed() {
			h.Persist()
		}
		widget.FieldHint(c, "相对项目根，留空为项目根")
	})
}
