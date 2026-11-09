// 文件：serverpage.go
// 功能：服务器页的路由、页签、草稿状态与页面骨架。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"portal/internal/storage"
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

// panelFold 是面板字段区的展开 / 收起动效：高度收起的同时淡入淡出。
// 键按面板 ID 取，多张面板同时展开时仍是各自独立的动画。
var panelFold = ui.ElementTransition{
	Duration: 160 * time.Millisecond,
	Enter:    &ui.Motion{Collapse: true},
	Exit:     &ui.Motion{Collapse: true},
}
