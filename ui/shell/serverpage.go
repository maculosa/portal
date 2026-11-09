package shell

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
	"portal/internal/storage"
	"portal/internal/ui/widget"
)

// serverNewRoute 是「新建服务器」的路由路径（与 /s/{id} 共用处理分支）。
const serverNewRoute = "/s/new"

// 服务器页页签：状态驱动（页签状态存在 App 内存里、按服务器 ID 记），
// 点击页签原地换内容、不走路由过场；切换服务器再回来仍落在原页签。
const (
	serverTabDetail = "detail" // 详情：连接 / 凭据 / 归属 / 配置 / 备注
	serverTabPanels = "panels" // 管理面板：面板卡片单独成页，明细页不再被卡片撑长
)

// serverRoute 返回全局服务器页的路由路径（两个页签共用同一路由）。
func serverRoute(id string) string { return "/s/" + id }

// serverPageSelected 报告 path 是否落在某台服务器页，供侧栏高亮。
func serverPageSelected(path, id string) bool {
	return path == serverRoute(id)
}

// serverTabFor 返回指定服务器页当前停留的页签（默认「详情」）。
func (a *App) serverTabFor(id string) string {
	if tab, ok := a.serverTab[id]; ok {
		return tab
	}
	return serverTabDetail
}

// setServerTab 记录指定服务器页停留的页签：页签切换只改这份状态，不推路由。
func (a *App) setServerTab(id, tab string) {
	if a.serverTab == nil {
		a.serverTab = map[string]string{}
	}
	a.serverTab[id] = tab
}

// serverDraft 是全局服务器页的表单草稿。
// 端口与密码保持字符串便于输入：端口保存时解析，密码只在内存里、随「保存」写入钥匙串。
type serverDraft struct {
	forID string // 草稿所属：服务器 ID 或 "new"
	Name  string
	Host  string
	Port  string
	User  string
	Dir   string
	// Notes 是备注草稿（Markdown），随「保存」落盘。
	Notes string
	// SSHPassword 是 SSH 密码草稿：非空时随「保存」写入钥匙串。
	SSHPassword string
	// Panels 是面板草稿；面板的增删改（含删除）都随「保存」生效。
	Panels []panelDraft
	// showRefs 是引用清单的展开状态；只存在草稿里，不落盘。
	showRefs bool

	// 以下为资产信息草稿，随「保存」落盘。

	// Vendor / Region / Company 是云厂商 / 地区 / 所属公司，可空。
	Vendor  string
	Region  string
	Company string
	// Tags 是标签草稿；新增与移除都随「保存」生效。
	Tags []string
	// Spec 是配置规格草稿（CPU / 内存 / 磁盘 / 带宽 / 系统 / 到期时间）。
	Spec storage.ServerSpec
	// Status 是状态草稿（下拉的显示名），保存时转回存储代码。
	Status string
}

// panelDraft 是面板卡片的编辑草稿；密码只在内存里，不进数据文件。
type panelDraft struct {
	ID      string // 稳定标识：与钥匙串引用名绑定，不再变化
	Kind    string // 类型：下拉的显示名（保存时转回代码）
	Label   string // 显示名（可空，界面按类型取默认名）
	URL     string
	Account string
	// Password 是密码草稿：非空时随「保存」写入钥匙串。
	Password string
	// expanded 是字段区的展开状态；只存在草稿里，不落盘（重进页面恢复折叠）。
	expanded bool
}

// serverDraftFor 返回指定服务器的表单草稿，必要时按已存数据装载。
// 服务器不存在时返回 nil（新建除外）。
func (a *App) serverDraftFor(id string) *serverDraft {
	if d := a.serverDraft; d != nil && d.forID == id {
		return d
	}
	d := &serverDraft{forID: id}
	if id != "new" {
		srv, ok := a.store.ServerByID(id)
		if !ok {
			return nil
		}
		d.Name, d.Host, d.User, d.Dir = srv.Name, srv.Host, srv.User, srv.Dir
		d.Notes = srv.Notes
		d.Vendor, d.Region, d.Company = srv.Vendor, srv.Region, srv.Company
		d.Tags = slices.Clone(srv.Tags) // 克隆一份：标签编辑不应直接改到已存数据
		d.Spec = srv.Spec
		d.Status = serverStatusName(srv.Status) // 空与未知代码按「运行中」显示
		if srv.Port > 0 {
			d.Port = strconv.Itoa(srv.Port)
		}
		for _, p := range srv.Panels {
			d.Panels = append(d.Panels, panelDraft{
				ID: p.ID, Kind: panelKindName(p.Kind), Label: p.Label, URL: p.URL, Account: p.Account,
			})
		}
	}
	a.serverDraft = d
	return d
}

// 面板类型的下拉显示名与存储代码一一对应。
var (
	panelKindNames = []string{"宝塔", "1Panel", "其他"}
	panelKindCodes = []string{storage.PanelKindBT, storage.PanelKind1Panel, storage.PanelKindOther}
)

// panelKindName 返回类型代码在界面上的显示名；未知代码回落为「其他」。
func panelKindName(kind string) string {
	if i := slices.Index(panelKindCodes, kind); i >= 0 {
		return panelKindNames[i]
	}
	return panelKindNames[len(panelKindNames)-1]
}

// panelKindCode 返回显示名对应的类型代码；未知显示名回落为「其他」。
func panelKindCode(name string) string {
	if i := slices.Index(panelKindNames, name); i >= 0 {
		return panelKindCodes[i]
	}
	return storage.PanelKindOther
}

// panelKindDefaultName 返回类型代码的默认显示名（显示名留空时使用）。
func panelKindDefaultName(kind string) string {
	switch kind {
	case storage.PanelKindBT:
		return "宝塔面板"
	case storage.PanelKind1Panel:
		return "1Panel"
	default:
		return "面板"
	}
}

// panelName 返回面板草稿的显示名：留空时按类型取默认名。
func panelName(p panelDraft) string {
	if p.Label != "" {
		return p.Label
	}
	return panelKindDefaultName(panelKindCode(p.Kind))
}

// normalizeAddr 归一化地址：去掉首尾空白，无 scheme 时补 http://。
// 面板地址与项目账号的域名共用。
func normalizeAddr(url string) string {
	url = strings.TrimSpace(url)
	if url == "" || strings.Contains(url, "://") {
		return url
	}
	return "http://" + url
}

// serverPage 构建全局服务器页（/s/{id} 与 /s/new，详情 / 管理面板两个页签）：
// 常驻顶区（页头、状态徽章、页签栏）+ 当前页签的滚动内容 + 常驻底部动作条；
// 删除服务器放在动作条最左，与右侧的保存 / 取消同条但分区。
func (a *App) serverPage(c *ui.Context, r *ui.Route, id string) {
	draft := a.serverDraftFor(id)
	if draft == nil {
		a.missingServer(c, r)
		return
	}
	tab := a.serverTabFor(id) // 页签状态在 App 内存里，切换不推路由
	creating := id == "new"
	a.serverShortcuts(c, id, creating)
	title := "新建服务器"
	if !creating {
		if srv, ok := a.store.ServerByID(id); ok {
			title = srv.Name
		}
	}
	if tab == serverTabPanels {
		title += " · 管理面板"
	}
	a.setPageTitle(r, title)
	// 页面分三部分：常驻顶区、当前页签的滚动内容、常驻底部动作条。
	// 页签栏不随内容滚走，长表单滚到中部也能直接切页签；
	// 「保存 / 取消」不随内容滚走：长表单改完顶部字段也能直接落盘。
	// 顶区与滚动区各自限宽居中且同宽（FillWidth + 同一 MaxWidth），页头与表单左缘对齐；
	// 滚动区铺满窗宽，滚动条贴窗口右缘，宽窗口下留白变成均匀的页边距。
	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Shrink(0).AlignItems(ui.Center).Padding(20, 28, 0).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(pageWidth).Gap(12).Children(func() {
				a.serverHeader(c, draft, creating)
				if !creating {
					a.serverBadges(c, draft)
				}
				a.serverTabBar(c, id, tab)
			})
		})
		ui.Scroll(c).Grow(1).FillWidth().Padding(16, 28, 20).Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Column(c).FillWidth().MaxWidth(pageWidth).Gap(20).Children(func() {
					if tab == serverTabPanels {
						a.serverPanels(c, draft)
					} else {
						a.serverForm(c, draft)
						a.serverCredential(c, draft)
						a.serverAsset(c, draft)
						a.serverSpec(c, draft)
						a.serverNotes(c, draft)
					}
				})
			})
		})
		a.serverActions(c, draft, creating)
	})
}

// serverTabBar 构建服务器页的页签栏：详情 / 管理面板。
// 点击只改页签状态、原地换内容，不推路由——页签切换不该有整页过场动画。
func (a *App) serverTabBar(c *ui.Context, id, tab string) {
	index := 0
	if tab == serverTabPanels {
		index = 1
	}
	if ui.Tabs(c, &index, "详情", "管理面板").Label("服务器页签").Changed() {
		if index == 1 {
			a.setServerTab(id, serverTabPanels)
		} else {
			a.setServerTab(id, serverTabDetail)
		}
	}
}

// serverShortcuts 处理全局服务器模块的键盘快捷键：
// 新建、保存、Esc 取消（三种场景都可用），以及仅在已有服务器详情页生效的
// 在终端中打开、测试连接、置顶 / 取消置顶、删除。
// 与右键菜单一一对应；每帧无条件注册、只对动作设条件（既有教训）。
func (a *App) serverShortcuts(c *ui.Context, id string, creating bool) {
	newSrv := a.shortcut(c, actServerNew)
	save := a.shortcut(c, actServerSave)
	cancel := c.Shortcut(0, ui.KeyEscape)
	terminal := a.shortcut(c, actServerTerminal)
	testConn := a.shortcut(c, actServerTest)
	pin := a.shortcut(c, actServerPin)
	del := a.shortcut(c, actServerRemove)

	switch {
	case newSrv && id != "new":
		a.router.Push(serverNewRoute)
	case save:
		if d := a.serverDraftFor(id); d != nil {
			a.saveServer(d)
		}
	case cancel:
		a.cancelServerEdit(creating)
	case !creating && terminal:
		a.openServerTerminal(id)
	case !creating && testConn:
		a.testConnection(id)
	case !creating && pin:
		a.toggleServerPin(id)
	case !creating && del:
		a.askRemoveServer(id)
	}
}

// missingServer 构建「服务器不存在」页，用于路由指向已删除的服务器。
func (a *App) missingServer(c *ui.Context, r *ui.Route) {
	a.setPageTitle(r, "服务器不存在")
	ui.Column(c).Grow(1).Center().Gap(12).Children(func() {
		ui.Text(c, "服务器不存在或已被移除").FontSize(18).Bold()
		ui.Row(c).Gap(8).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: plusIcon, action: actServerNew, text: "新建服务器",
				meaning: "新建一台服务器", primary: true,
			}).Clicked() {
				a.router.Replace(serverNewRoute)
			}
			if a.iconButton(c, buttonSpec{
				icon: arrowLeftIcon, text: "返回首页", meaning: "回到项目欢迎页",
			}).Clicked() {
				a.router.Replace(pathWelcome)
			}
		})
	})
}

// serverHeader 构建标题行：名称、「测试连接」「在终端中打开」与 ⋯ 溢出菜单
// （删除服务器收进 ⋯，悬浮提示里带后果说明）。
func (a *App) serverHeader(c *ui.Context, d *serverDraft, creating bool) {
	title := "新建服务器"
	if !creating {
		title = d.Name
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(20).Bold().Grow(1)
		if creating {
			return
		}
		if a.iconOnlyButton(c, plugIcon, actServerTest, "测试连接",
			"测试与这台服务器的 SSH 连接").Clicked() {
			a.testConnection(d.forID)
		}
		if a.iconOnlyButton(c, terminalIcon, actServerTerminal, "在终端中打开",
			"为这台服务器打开系统终端").Clicked() {
			a.openServerTerminal(d.forID)
		}
		overflowMenu(c, "更多服务器操作", "更多服务器操作："+a.removeServerHint(d.forID), func(m *ui.Menu) {
			if m.Item("删除服务器").Shortcut(a.menuShortcut(actServerRemove)).Chosen() {
				a.askRemoveServer(d.forID)
			}
		})
	})
}

// pageWidth 是明细内容列的限宽（滚动区另有左右 28 内边距）：超过它的窗宽只增加页边距。
// 字段宽度不再用固定像素，改由 widget.FormGrid 的 12 列按比例分配。
const pageWidth float32 = 880

// serverForm 构建「连接」分区：名称、IP、端口、用户与远端目录。
// 字段按 12 列栅格排：名称与 IP、端口与用户各成一对，远端目录整行；
// 说明写在控件下方的小字里，不再塞进占位符。
func (a *App) serverForm(c *ui.Context, d *serverDraft) {
	t := c.Theme()
	sectionHead(c, "连接", "这台机器怎么连", t.TextMuted)
	widget.FormGrid(c,
		widget.FormField{Label: "名称", Span: 5, Input: true, Build: func() {
			input := ui.TextInput(c, &d.Name).Placeholder("如「生产 web 1」").Label("服务器名称").FillWidth()
			// 只有新建页（草稿 forID 为 new）在出现时抢焦点：
			// 从侧边栏点开已有服务器时，焦点留在页面上，避免误改名称。
			if d.forID == "new" {
				input.AutoFocus()
			}
			fieldHint(c, "留空保存时以 IP 为名")
		}},
		widget.FormField{Label: "IP", Span: 5, Input: true, Build: func() {
			ui.TextInput(c, &d.Host).Placeholder("~/.ssh/config 别名或 user@host").
				Label("服务器 IP").FillWidth()
			fieldHint(c, "支持 ~/.ssh/config 别名")
		}},
		// 端口是纯数字，只给它两列：拉成和名称一样宽会让人误以为要填长内容。
		widget.FormField{Label: "端口", Span: 2, Input: true, Build: func() {
			ui.TextInput(c, &d.Port).Placeholder("22").Label("服务器端口").FillWidth()
			fieldHint(c, "留空用 ssh 默认")
		}},
		widget.FormField{Label: "用户", Span: 3, Input: true, Build: func() {
			ui.TextInput(c, &d.User).Placeholder("deploy").Label("服务器用户").FillWidth()
			fieldHint(c, "留空用 IP 里的用户")
		}},
		widget.FormField{Label: "远端目录", Span: 7, Input: true, Build: func() {
			ui.TextInput(c, &d.Dir).Placeholder("~/apps/portal").Label("远端目录").
				Font("monospace").FillWidth()
			fieldHint(c, "留空用登录目录")
		}},
	)
}

// serverCredential 构建「凭据」分区：SSH 密码行；钥匙串状态写进分区说明。
func (a *App) serverCredential(c *ui.Context, d *serverDraft) {
	t := c.Theme()
	hint, color := "密码保存在 macOS 钥匙串，portal.json 里不落盘", t.TextMuted
	if !a.secrets.Available() {
		hint, color = "当前平台不支持系统钥匙串，密码请用系统工具管理", t.Warning
	}
	sectionHead(c, "凭据", hint, color)
	widget.FormGrid(c,
		// 这一行带两个动作按钮，整行摆放，说明垫到控件下而不是挤在右边。
		widget.FormField{Label: "SSH 密码", Span: 12, Input: true, Build: func() {
			a.passwordRow(c, &d.SSHPassword, a.sshRefFor(d), sshSecretWhat)
			fieldHint(c, "输入后随「保存」生效")
		}},
	)
}

// serverAsset 构建「归属」分区：状态、所属公司、云厂商、地区与标签；
// 状态与公司从清单里选，厂商与地区给输入建议但允许自由填写；改动都随「保存」生效。
// 四个短字段两两成行（各占 5 列），标签独占整行：省下的纵向高度让页面少滚一屏。
func (a *App) serverAsset(c *ui.Context, d *serverDraft) {
	t := c.Theme()
	sectionHead(c, "归属", "所属公司、云厂商与地区，便于按来源区分", t.TextMuted)
	widget.FormGrid(c,
		widget.FormField{Label: "状态", Span: 5, Input: true, Build: func() {
			ui.Select(c, &d.Status, serverStatusNames).Label("服务器状态").FillWidth()
		}},
		widget.FormField{Label: "所属公司", Span: 5, Input: true, Build: func() {
			// 取值来自设置页维护的归属清单；旧值不在清单时并入选项，不丢数据。
			choice := ownerChoiceLabel(d.Company)
			ui.Combobox(c, &choice, ownerOptions(a.store.Owners(), d.Company)).FillWidth()
			d.Company = ownerChoiceValue(choice) // 选中即同步进草稿；保存才生效
		}},
		// 厂商与地区同属「开放取值 + 建议」：都用建议输入框，空时显示灰色示例。
		widget.FormField{Label: "云厂商", Span: 5, Input: true, Build: func() {
			ui.Autocomplete(c, &d.Vendor, cloudVendors).Placeholder("如「阿里云」").FillWidth()
		}},
		widget.FormField{Label: "地区", Span: 5, Input: true, Build: func() {
			ui.Autocomplete(c, &d.Region, commonRegions).
				Placeholder("如「华东1（杭州）」").FillWidth()
		}},
		widget.FormField{Label: "标签", Span: 12, Input: true, Build: func() {
			ui.TokenField(c, &d.Tags, a.serverTagSuggestions()).Label("服务器标签").FillWidth()
			fieldHint(c, "输入后回车添加，点标签上的 × 移除")
		}},
	)
}

// serverSpec 构建「配置」分区：CPU / 内存 / 磁盘 / 带宽 / 操作系统 / 到期时间。
// 四个数字字段各占 3 列排成一行，系统与到期时间各占 6 列；
// 都是宽松短文本（不校验数字），全部可空，单位写在控件下的小字里。
func (a *App) serverSpec(c *ui.Context, d *serverDraft) {
	sectionHead(c, "配置", "规格与到期时间，留空即不记录", c.Theme().TextMuted)
	num := func(label string, value *string, example, unit string) widget.FormField {
		return widget.FormField{Label: label, Span: 3, Input: true, Build: func() {
			ui.TextInput(c, value).Placeholder(example).FillWidth()
			fieldHint(c, unit)
		}}
	}
	widget.FormGrid(c,
		num("CPU", &d.Spec.CPU, "2", "核"),
		num("内存", &d.Spec.Memory, "4", "GB"),
		num("磁盘", &d.Spec.Disk, "80", "GB"),
		num("带宽", &d.Spec.Bandwidth, "5", "Mbps"),
		widget.FormField{Label: "操作系统", Span: 6, Input: true, Build: func() {
			ui.TextInput(c, &d.Spec.OS).Placeholder("CentOS 7.9").FillWidth()
		}},
		widget.FormField{Label: "到期时间", Span: 6, Input: true, Build: func() {
			ui.TextInput(c, &d.Spec.Expiry).Placeholder("2026-12-31").FillWidth()
		}},
	)
}

// serverPanels 构建「管理面板」分区：分区标题右侧是「＋ 添加面板」，下方是面板列表。
func (a *App) serverPanels(c *ui.Context, d *serverDraft) {
	head := sectionHead(c, "管理面板", "", c.Theme().TextMuted)
	head.Children(func() {
		if a.iconButton(c, buttonSpec{
			icon: plusIcon, text: "添加面板", meaning: "添加一个管理面板入口",
		}).Clicked() {
			a.addPanelDraft(d)
		}
	})
	a.panelCards(c, d)
}

// serverNotes 构建「备注」分区：Markdown 文本区随「保存」落盘。
func (a *App) serverNotes(c *ui.Context, d *serverDraft) {
	sectionHead(c, "备注", "", c.Theme().TextMuted)
	ui.TextArea(c, &d.Notes).Placeholder("面板入口、到期时间、维护要点（支持 Markdown）").
		Label("服务器备注").Font("monospace").FillWidth().Height(140)
}

// sectionHead 构建分区标题行：14px 半粗标题与紧随的灰色用途说明（hintColor 着色）；
// 说明为空时留出弹性空白，供右侧动作（如「＋ 添加面板」）靠右。
func sectionHead(c *ui.Context, title, hint string, hintColor ui.Color) *ui.Element {
	return ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(14).FontWeight(600).Shrink(0)
		if hint == "" {
			ui.Spacer(c)
			return
		}
		ui.Text(c, hint).FontSize(12).TextColor(hintColor).SingleLine().Grow(1)
	})
}

// fieldHint 在控件旁追加一行 12px 灰色说明，紧随它描述的控件。
func fieldHint(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(12).TextColor(c.Theme().TextMuted).SingleLine().Shrink(0)
}

// sshRefFor 返回草稿 SSH 密码的钥匙串引用名；新建服务器尚未落盘时返回空串。
func (a *App) sshRefFor(d *serverDraft) string {
	if d.forID == "new" {
		return ""
	}
	return storage.SSHSecretRef(d.forID)
}

// panelRefFor 返回面板草稿密码的钥匙串引用名；新建服务器尚未落盘时返回空串。
func (a *App) panelRefFor(d *serverDraft, p panelDraft) string {
	if d.forID == "new" {
		return ""
	}
	return storage.PanelSecretRef(d.forID, p.ID)
}

// passwordRow 构建一行密码编辑：输入框 + 复制密码 + ⋯（清除密码收在 ⋯ 里，清除前二次确认）。
// ref 为空（新建尚未落盘）或钥匙串不可用或钥匙串里没有这一项时，复制与 ⋯ 都不出现。
func (a *App) passwordRow(c *ui.Context, draft *string, ref, what string) {
	// 复制与清除在密码功能可用且引用非空时出现；锁定态也能点，点击后先解锁。
	// 没有可复制的内容时不放失效按钮，行里只留输入框。
	copyable := a.secretCopyable(ref)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c, draft).Password().Placeholder("输入新密码，留空不改").
			Label("输入 " + what).Font("monospace").Grow(1).MinWidth(0).Disabled(!a.secrets.Available())
		if !copyable {
			return
		}
		if a.iconButton(c, buttonSpec{
			icon: copyIcon, text: "复制密码", label: "复制 " + what,
			meaning: "把" + secretQuoted(what) + "复制到剪贴板",
		}).Clicked() {
			a.copySecret(vaultOriginMain, ref, what)
		}
		overflowMenu(c, "更多密码操作 "+what, "更多密码操作", func(m *ui.Menu) {
			if m.Item("清除 " + what).Chosen() {
				a.askConfirm("清除密码", "确定清除"+secretQuoted(what)+"吗？清除后需重新保存才能恢复。", "清除", func() {
					a.clearSecret(ref, what)
				})
			}
		})
	})
}

// secretQuoted 给密码的名字加「」；名字本身已以「开头（如「前台」admin的密码）时原样返回。
func secretQuoted(what string) string {
	if strings.HasPrefix(what, "「") {
		return what
	}
	return "「" + what + "」"
}

// panelFold 是面板字段区的展开 / 收起动效：高度收起的同时淡入淡出。
// 键按面板 ID 取，多张面板同时展开时仍是各自独立的动画。
var panelFold = ui.ElementTransition{
	Duration: 160 * time.Millisecond,
	Enter:    &ui.Motion{Collapse: true},
	Exit:     &ui.Motion{Collapse: true},
}

// panelCards 构建管理面板列表：默认折叠成一行摘要，点「编辑」展开字段；
// 「移除面板」收在卡片行尾的 ⋯ 里，只从草稿移除，「保存」后生效。
func (a *App) panelCards(c *ui.Context, d *serverDraft) {
	t := c.Theme()
	remove := -1
	for i := range d.Panels {
		p := &d.Panels[i]
		index := i // 闭包捕获当帧的下标
		widget.Card(ui.Column(c).Key(p.ID).Gap(8).Padding(10), t).Children(func() {
			a.panelSummary(c, d, p)
			if !p.expanded {
				return
			}
			ui.Column(c).Key("fields-" + p.ID).Gap(8).Transition(panelFold).Children(func() {
				a.panelFields(c, d, p)
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Spacer(c)
					overflowMenu(c, "更多面板操作 "+panelName(*p), "更多面板操作", func(m *ui.Menu) {
						if m.Item("移除面板").Chosen() {
							remove = index // 遍历结束后再确认与删除，避免遍历中途改切片
						}
					})
				})
			})
		})
	}
	if remove >= 0 {
		a.askRemovePanel(d, remove)
	}
}

// askRemovePanel 从草稿移除面板前二次确认；「保存」后才真正生效。
//
// 参数：
//   - d：当前服务器草稿；
//   - index：要移除的面板下标。
func (a *App) askRemovePanel(d *serverDraft, index int) {
	name := "面板"
	if index >= 0 && index < len(d.Panels) {
		name = panelName(d.Panels[index])
	}
	a.askConfirm("移除面板", "确定从表单移除面板「"+name+"」吗？保存后生效。", "移除", func() {
		a.removePanelDraft(d, index)
	})
}

// panelSummary 构建面板摘要行：折叠时是「类型 · 地址 · 账号」一行加摘要动作，
// 展开时动作末位换成「收起」；缺地址 / 缺账号显示灰色占位。
func (a *App) panelSummary(c *ui.Context, d *serverDraft, p *panelDraft) {
	t := c.Theme()
	name := panelName(*p)
	toggle := "编辑"
	if p.expanded {
		toggle = "收起"
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, p.Kind).FontSize(12).SingleLine().Shrink(0)
		ui.Text(c, "·").FontSize(12).TextColor(t.TextMuted)
		if url := strings.TrimSpace(p.URL); url == "" {
			ui.Text(c, "未填地址").FontSize(12).TextColor(t.TextMuted).SingleLine()
		} else {
			ui.Text(c, url).FontSize(12).SingleLine()
		}
		ui.Text(c, "·").FontSize(12).TextColor(t.TextMuted)
		if account := strings.TrimSpace(p.Account); account == "" {
			ui.Text(c, "未填账号").FontSize(12).TextColor(t.TextMuted).SingleLine()
		} else {
			ui.Text(c, "账号 "+account).FontSize(12).SingleLine()
		}
		ui.Spacer(c)
		// 动作按钮只在能用时出现：缺地址 / 缺账号 / 钥匙串没密码时不收进一排失效按钮。
		if strings.TrimSpace(p.URL) != "" {
			if a.iconButton(c, buttonSpec{
				icon: externalIcon, text: "打开面板", label: "打开面板 " + name,
				meaning: "在浏览器中打开 " + name,
			}).Clicked() {
				a.openIn(platform.KindURL, normalizeAddr(p.URL))
			}
		}
		if strings.TrimSpace(p.Account) != "" {
			if a.iconButton(c, buttonSpec{
				icon: copyIcon, text: "复制账号", label: "复制账号 " + name,
				meaning: "把 " + name + " 的账号复制到剪贴板",
			}).Clicked() {
				c.WriteClipboard(p.Account)
				a.notifySuccess(name + "的账号已复制到剪贴板")
			}
		}
		// 复制密码沿用密码行的可用性规则：密码功能可用、服务器已落盘；
		// 锁定态也可点，点击后先解锁再判断条目是否存在。
		if ref := a.panelRefFor(d, *p); a.secretCopyable(ref) {
			if a.iconButton(c, buttonSpec{
				icon: copyIcon, text: "复制密码", label: "复制密码 " + name,
				meaning: "把 " + name + " 的密码复制到剪贴板",
			}).Clicked() {
				a.copySecret(vaultOriginMain, ref, panelSecretWhat(*p))
			}
		}
		toggleIcon := chevronDownIcon
		if p.expanded {
			toggleIcon = chevronUpIcon
		}
		if a.iconButton(c, buttonSpec{
			icon: toggleIcon, text: toggle, label: toggle + " " + name,
			meaning: toggle + name + " 的字段",
		}).Clicked() {
			p.expanded = !p.expanded
		}
	})
}

// panelFields 构建展开的字段表单：类型、显示名、地址、账号与密码行。
// 面板卡片比服务器页窄，字段按 12 列栅格两两成行，地址整行。
func (a *App) panelFields(c *ui.Context, d *serverDraft, p *panelDraft) {
	name := panelName(*p)
	widget.FormGrid(c,
		widget.FormField{Label: "类型", Span: 4, Input: true, Build: func() {
			ui.Select(c, &p.Kind, panelKindNames).Label("面板类型 " + name).FillWidth()
		}},
		widget.FormField{Label: "显示名", Span: 8, Input: true, Build: func() {
			ui.TextInput(c, &p.Label).Placeholder("留空用类型默认名").
				Label("面板显示名 " + name).FillWidth()
		}},
		widget.FormField{Label: "地址", Span: 12, Input: true, Build: func() {
			ui.TextInput(c, &p.URL).Placeholder("如 1.2.3.4:8888/abc").
				Label("面板地址 " + name).Font("monospace").FillWidth()
		}},
		widget.FormField{Label: "账号", Span: 5, Input: true, Build: func() {
			ui.TextInput(c, &p.Account).Placeholder("可空").Label("面板账号 " + name).FillWidth()
		}},
		widget.FormField{Label: "密码", Span: 7, Input: true, Build: func() {
			a.passwordRow(c, &p.Password, a.panelRefFor(d, *p), panelSecretWhat(*p))
		}},
	)
}

// addPanelDraft 追加一张空面板卡片（类型默认宝塔，ID 生成后固定）；新建的面板默认展开。
func (a *App) addPanelDraft(d *serverDraft) {
	d.Panels = append(d.Panels, panelDraft{ID: storage.NewID(), Kind: panelKindNames[0], expanded: true})
}

// removePanelDraft 从草稿里移除一张面板卡片；保存时才会清理它的钥匙串项。
func (a *App) removePanelDraft(d *serverDraft, index int) {
	if index < 0 || index >= len(d.Panels) {
		return
	}
	name := panelName(d.Panels[index])
	d.Panels = slices.Delete(d.Panels, index, index+1)
	a.notifySuccess("已移除" + name + "，点「保存」后生效")
}

// serverBadges 构建页头常驻徽章：连接状态 pill 与引用 pill；
// 引用 pill 点击就地展开被引用的项目清单（默认折叠）。
func (a *App) serverBadges(c *ui.Context, d *serverDraft) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		a.connectionBadge(c, d.forID)
		a.refsBadge(c, d)
		// 连接串摘要：明细里最常被找的事实，放在页头一眼可见，不必逐行读表单。
		if conn := serverConnString(d); conn != "" {
			ui.Text(c, conn).Font("monospace").FontSize(12).TextColor(t.Text).SingleLine()
		}
		// 资产摘要（公司 · 厂商 · 地区）：都为空时不占位
		if summary := serverAssetSummary(d); summary != "" {
			ui.Text(c, summary).FontSize(12).TextColor(t.TextMuted).SingleLine()
		}
	})
	if d.showRefs {
		a.refsList(c, d.forID)
	}
}

// serverConnString 组合页头的连接串摘要：user@host:port，
// 用户与端口留空时对应段落省略；host 为空返回空串。
func serverConnString(d *serverDraft) string {
	host := strings.TrimSpace(d.Host)
	if host == "" {
		return ""
	}
	conn := host
	if user := strings.TrimSpace(d.User); user != "" {
		conn = user + "@" + host
	}
	if port, err := parsePort(d.Port); err == nil && port > 0 {
		conn = fmt.Sprintf("%s:%d", conn, port)
	}
	return conn
}

// connectionBadge 构建连接状态徽章：未测试 / 正在测试 / 正常（含耗时）/ 失败（含原因）。
func (a *App) connectionBadge(c *ui.Context, serverID string) {
	t := c.Theme()
	dot, dotColor, text, textColor := "●", t.TextMuted, "未测试", t.TextMuted
	switch r := a.remoteTests[serverID]; {
	case r == nil:
	case r.running:
		text = "正在测试…"
	case r.err != "":
		dot, dotColor, text, textColor = "✗", t.Danger, "失败："+r.err, t.Danger
	default:
		dotColor, textColor = t.Success, t.Text
		text = "连接正常 · " + remoteElapsedText(r.elapsed)
	}
	statusPill(c, dot, dotColor, text, textColor)
}

// refsBadge 构建引用徽章：显示被引用数，点击展开 / 收回项目清单；
// 没有引用时显示灰色提示，不可点击。
func (a *App) refsBadge(c *ui.Context, d *serverDraft) {
	t := c.Theme()
	refs := len(a.referringProjects(d.forID))
	if refs == 0 {
		statusPill(c, "", t.TextMuted, "暂无项目引用", t.TextMuted)
		return
	}
	text := fmt.Sprintf("被 %d 个项目引用", refs)
	marker := arrowRightIcon
	tip := "展开被引用的项目清单"
	if d.showRefs {
		marker = chevronDownIcon
		tip = "收起被引用的项目清单"
	}
	b := badgeButton(c, text, func() {
		ui.Icon(c, marker).FontSize(12).TextColor(t.TextMuted).Shrink(0)
		ui.Text(c, text).FontSize(12).TextColor(t.Text).SingleLine()
	})
	b.Tooltip(tip)
	if b.Clicked() {
		d.showRefs = !d.showRefs
	}
}

// refsList 构建被引用项目清单：项目名与它在这台服务器上的远端目录，点击进入该项目。
func (a *App) refsList(c *ui.Context, serverID string) {
	refs := a.referringProjects(serverID)
	if len(refs) == 0 {
		return
	}
	ui.Column(c).Gap(4).AlignItems(ui.Start).Children(func() {
		for _, p := range refs {
			ref, _ := projectRefOf(&p, serverID)
			label := p.Name
			if ref.Dir != "" {
				label += "（" + ref.Dir + "）"
			}
			if a.iconButton(c, buttonSpec{
				icon: folderOpenIcon, text: label, label: "进入项目 " + p.Name,
				meaning: "打开引用了这台服务器的项目",
			}).Clicked() {
				a.openProject(p.ID)
			}
		}
	})
}

// statusPill 构建状态徽章：小圆点 + 文案，圆角底让它在形状上区别于表单标签；仅作展示。
func statusPill(c *ui.Context, dot string, dotColor ui.Color, text string, textColor ui.Color) {
	t := c.Theme()
	ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(2, 8).Radius(t.Radius + 2).
		Background(t.Surface).Shrink(0).Children(func() {
		if dot != "" {
			ui.Text(c, dot).FontSize(10).TextColor(dotColor)
		}
		ui.Text(c, text).FontSize(12).TextColor(textColor).SingleLine()
	})
}

// badgeButton 构建可点击的 pill 徽章；children 绘制内容，Label 供无障碍与测试定位。
func badgeButton(c *ui.Context, label string, children func()) *ui.Element {
	b := ui.ButtonBase(c).Padding(2, 8).Gap(6).Radius(c.Theme().Radius + 2).
		Background(c.Theme().Surface).Label(label)
	b.Children(children)
	return b
}

// remoteElapsedText 把往返耗时格式化为毫秒或秒。
func remoteElapsedText(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return elapsedText(d)
}

// serverActions 构建常驻底部的动作条：右侧未保存指示与保存 / 取消；
// 顶部细分线铺满窗宽，把它与限宽居中的滚动内容分隔开。删除服务器已收进页头 ⋯，
// 底栏不再放破坏性按钮。只有存在未保存改动（或正在新建）时才出现「未保存指示 + 保存」
// 这一簇：干净状态下不占位、不暗示「还有东西没保存」，取消入口始终保留。
func (a *App) serverActions(c *ui.Context, d *serverDraft, creating bool) {
	t := c.Theme()
	dirty := creating || a.serverDraftDirty(d)
	ui.Row(c).FillWidth().Padding(12, 28).Gap(8).AlignItems(ui.Center).Shrink(0).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Background(t.Surface).Children(func() {
		ui.Spacer(c)
		if dirty {
			if !creating {
				ui.Text(c, "● 有未保存的更改").FontSize(12).TextColor(t.Danger).Shrink(0)
			}
			if a.primaryIconOnlyButton(c, saveIcon, actServerSave, "保存",
				"保存这台服务器的配置").Key("server-save").Clicked() {
				a.saveServer(d)
			}
		}
		if a.iconOnlyButton(c, closeIcon, "", "取消", "放弃修改并返回服务器列表").
			Key("server-cancel").Clicked() {
			a.cancelServerEdit(creating)
		}
	})
}

// serverDraftDirty 报告编辑中的草稿是否与已存数据不一致；仅编辑已有服务器时判定。
// 比较名称 / IP / 端口 / 用户 / 远端目录 / 备注与面板集合；密码草稿非空也算改动
// （它随「保存」写入钥匙串，未保存就丢弃）。
func (a *App) serverDraftDirty(d *serverDraft) bool {
	if d.forID == "new" {
		return false
	}
	srv, ok := a.store.ServerByID(d.forID)
	if !ok {
		return false
	}
	if d.SSHPassword != "" {
		return true
	}
	for i := range d.Panels {
		if d.Panels[i].Password != "" {
			return true
		}
	}
	if strings.TrimSpace(d.Name) != srv.Name || strings.TrimSpace(d.Host) != srv.Host ||
		strings.TrimSpace(d.User) != srv.User || strings.TrimSpace(d.Dir) != srv.Dir ||
		strings.TrimSpace(d.Notes) != srv.Notes {
		return true
	}
	if port, err := parsePort(d.Port); err != nil || port != srv.Port {
		return true
	}
	if strings.TrimSpace(d.Vendor) != srv.Vendor || strings.TrimSpace(d.Region) != srv.Region ||
		strings.TrimSpace(d.Company) != srv.Company {
		return true
	}
	if !slices.Equal(normalizeServerTags(d.Tags), srv.Tags) ||
		normalizeServerSpec(d.Spec) != srv.Spec {
		return true
	}
	if serverStatusCode(d.Status) != normalizeServerStatus(srv.Status) {
		return true
	}
	return !samePanelDrafts(d.Panels, srv.Panels)
}

// samePanelDrafts 报告面板草稿与已存面板是否一致：逐项比较 ID、类型代码、
// 去空白的显示名与账号，以及规范化后的地址（顺序与保存时一致，按位比较）。
func samePanelDrafts(drafts []panelDraft, saved []storage.Panel) bool {
	if len(drafts) != len(saved) {
		return false
	}
	for i := range drafts {
		d, p := drafts[i], saved[i]
		if d.ID != p.ID || panelKindCode(d.Kind) != p.Kind ||
			strings.TrimSpace(d.Label) != p.Label ||
			normalizeAddr(d.URL) != p.URL ||
			strings.TrimSpace(d.Account) != p.Account {
			return false
		}
	}
	return true
}

// removeServerHint 返回删除服务器的后果说明：没有引用时只说明钥匙串。
func (a *App) removeServerHint(serverID string) string {
	refs := len(a.referringProjects(serverID))
	if refs == 0 {
		return "会清理钥匙串里的密码"
	}
	return fmt.Sprintf("会清理 %d 个项目的引用与钥匙串里的密码", refs)
}

// saveServer 校验并把草稿写入全局库，随后把非空的密码写入钥匙串；
// 新建成功后跳到该服务器的页面，被删掉的面板会同步清理它的钥匙串项。
func (a *App) saveServer(d *serverDraft) {
	d.Name = strings.TrimSpace(d.Name)
	d.Host = strings.TrimSpace(d.Host)
	d.User = strings.TrimSpace(d.User)
	d.Dir = strings.TrimSpace(d.Dir)
	d.Notes = strings.TrimSpace(d.Notes)
	d.Vendor = strings.TrimSpace(d.Vendor)
	d.Region = strings.TrimSpace(d.Region)
	d.Company = strings.TrimSpace(d.Company)
	d.Tags = normalizeServerTags(d.Tags)
	d.Spec = normalizeServerSpec(d.Spec)
	d.Status = serverStatusName(serverStatusCode(d.Status)) // 显示名规范化后再转代码
	if d.Host == "" {
		a.notifyError("IP 不能为空")
		return
	}
	port, err := parsePort(d.Port)
	if err != nil {
		a.notifyError(err.Error())
		return
	}
	if d.Name == "" {
		d.Name = d.Host
	}
	panels := normalizePanels(d)

	// 带密码保存时受解锁门禁保护：锁定态先弹层，解锁后重新走一遍保存。
	if a.vaultLocked() && serverDraftHasPassword(d) {
		a.withUnlocked(vaultOriginMain, "保存服务器密码", func() { a.saveServer(d) })
		return
	}

	if d.forID == "new" {
		srv := a.store.AddServer(storage.Server{
			Name: d.Name, Host: d.Host, Port: port, User: d.User, Dir: d.Dir,
			Notes: d.Notes, Panels: panels,
			Vendor: d.Vendor, Region: d.Region, Company: d.Company,
			Tags: d.Tags, Spec: d.Spec, Status: serverStatusCode(d.Status),
		})
		id := srv.ID
		a.persist()
		a.serverDraft = nil // 按已存数据重新装载，草稿归属新 ID
		a.router.Replace(serverRoute(id))
		a.writeSecretUpdates(d, id, nil)
		return
	}

	removed := a.removedPanelIDs(d)
	a.store.UpdateServer(d.forID, func(srv *storage.Server) {
		srv.Name, srv.Host, srv.Port, srv.User, srv.Dir = d.Name, d.Host, port, d.User, d.Dir
		srv.Notes, srv.Panels = d.Notes, panels
		srv.Vendor, srv.Region, srv.Company = d.Vendor, d.Region, d.Company
		srv.Tags, srv.Spec, srv.Status = d.Tags, d.Spec, serverStatusCode(d.Status)
	})
	a.persist()
	a.writeSecretUpdates(d, d.forID, removed)
}

// normalizePanels 把面板草稿整理成存储结构：去空白、地址补 scheme、类型转回代码。
func normalizePanels(d *serverDraft) []storage.Panel {
	if len(d.Panels) == 0 {
		return nil
	}
	panels := make([]storage.Panel, 0, len(d.Panels))
	for i := range d.Panels {
		p := &d.Panels[i]
		p.Label = strings.TrimSpace(p.Label)
		p.URL = normalizeAddr(p.URL)
		p.Account = strings.TrimSpace(p.Account)
		panels = append(panels, storage.Panel{
			ID: p.ID, Kind: panelKindCode(p.Kind), Label: p.Label, URL: p.URL, Account: p.Account,
		})
	}
	return panels
}

// removedPanelIDs 返回已存面板里在草稿中消失的 ID（保存后要清理它们的钥匙串项）。
func (a *App) removedPanelIDs(d *serverDraft) []string {
	srv, ok := a.store.ServerByID(d.forID)
	if !ok {
		return nil
	}
	var removed []string
	for _, p := range srv.Panels {
		if !slices.ContainsFunc(d.Panels, func(pd panelDraft) bool { return pd.ID == p.ID }) {
			removed = append(removed, p.ID)
		}
	}
	return removed
}

// writeSecretUpdates 组装本次保存要写入的密码（SSH 与各面板），
// 并清理被删面板的钥匙串项；落盘已完成，失败只提示。
func (a *App) writeSecretUpdates(d *serverDraft, serverID string, removedPanels []string) {
	writes := make([]secretWrite, 0, len(d.Panels)+1)
	if d.SSHPassword != "" {
		writes = append(writes, secretWrite{
			ref: storage.SSHSecretRef(serverID), password: d.SSHPassword, what: sshSecretWhat,
			clear: func() { d.SSHPassword = "" },
		})
	}
	for i := range d.Panels {
		p := &d.Panels[i]
		if p.Password == "" {
			continue
		}
		writes = append(writes, secretWrite{
			ref: storage.PanelSecretRef(serverID, p.ID), password: p.Password,
			what:  panelSecretWhat(*p),
			clear: func() { p.Password = "" },
		})
	}
	if len(removedPanels) > 0 {
		refs := make([]string, 0, len(removedPanels))
		for _, id := range removedPanels {
			refs = append(refs, storage.PanelSecretRef(serverID, id))
		}
		a.deleteSecrets(refs)
	}
	a.saveSecrets(d, writes)
}

// serverDraftHasPassword 报告服务器草稿里是否有待写入的密码。
func serverDraftHasPassword(d *serverDraft) bool {
	if d.SSHPassword != "" {
		return true
	}
	for _, p := range d.Panels {
		if p.Password != "" {
			return true
		}
	}
	return false
}

// parsePort 解析端口输入：空表示由 ssh 决定，非法或越界返回可读错误。
func parsePort(text string) (int, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, nil
	}
	port, err := strconv.Atoi(text)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("端口需为 1-65535 的数字")
	}
	return port, nil
}

// cancelServerEdit 放弃草稿：新建时回到上一页（或欢迎页），
// 编辑已有服务器时重新装载已存数据。
func (a *App) cancelServerEdit(creating bool) {
	a.serverDraft = nil
	if creating {
		if a.router.CanGoBack() {
			a.router.Back()
		} else {
			a.router.Replace(pathWelcome)
		}
		return
	}
	a.invalidate()
}

// referringProjects 返回引用了该服务器的项目。
func (a *App) referringProjects(serverID string) []storage.Project {
	var out []storage.Project
	projects := a.store.Projects()
	for i := range projects {
		if _, ok := projectRefOf(&projects[i], serverID); ok {
			out = append(out, projects[i])
		}
	}
	return out
}

// askRemoveServer 二次确认后删除服务器；确认框提示引用它的项目数。
func (a *App) askRemoveServer(id string) {
	srv, ok := a.store.ServerByID(id)
	if !ok {
		return
	}
	name := srv.Name
	refs := len(a.referringProjects(id))
	message := "确定删除服务器「" + name + "」吗？"
	if refs > 0 {
		message = fmt.Sprintf("有 %d 个项目正在引用「%s」，删除后这些引用会被清理。", refs, name)
	}
	a.askConfirm("删除服务器", message, "删除", func() {
		a.removeServer(id)
	})
}

// removeServer 删除服务器及其连接测试结果，并清理它的钥匙串密码；
// 项目引用由 store 同步清理。
func (a *App) removeServer(id string) {
	srv, ok := a.store.ServerByID(id)
	if !ok {
		return
	}
	// 删除记录前收集钥匙串引用：记录删掉后就找不到它的面板了。
	refs := []string{storage.SSHSecretRef(id)}
	for _, p := range srv.Panels {
		refs = append(refs, storage.PanelSecretRef(id, p.ID))
	}
	if !a.store.RemoveServer(id) {
		return
	}
	if a.store.RemoveServerDeploys(id) > 0 {
		a.saveDeployHistory() // 一并清理这台服务器的部署记录，避免留下孤儿数据
	}
	delete(a.remoteTests, id)
	if a.serverDraft != nil && a.serverDraft.forID == id {
		a.serverDraft = nil
	}
	a.persist()
	a.deleteSecrets(refs)
	a.router.Replace(pathWelcome)
	a.notifySuccess("已删除服务器")
}

// toggleServerPin 切换服务器的置顶状态并提示；置顶会把它排到列表最前（置顶区首位）。
func (a *App) toggleServerPin(id string) {
	srv, ok := a.store.ServerByID(id)
	if !ok {
		return
	}
	name := srv.Name
	if !srv.PinnedAt.IsZero() {
		if a.store.UnpinServer(id) {
			a.persist()
			a.notifySuccess("已取消置顶：" + name)
		}
		return
	}
	if a.store.PinServer(id) {
		a.persist()
		a.notifySuccess("已置顶：" + name)
	}
}
