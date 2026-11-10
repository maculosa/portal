// 文件：serverpage.go
// 功能：服务器页的路由、页签、草稿状态与页面骨架。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"time"

	"github.com/egoist/mygo/ui"

	serverpkg "cc.banmao.portal/portal/internal/ui/shell/server"
)

// serverNewRoute 是「新建服务器」的路由路径（与 /s/{id} 共用处理分支）。
const serverNewRoute = "/s/new"

// 服务器页页签：状态驱动（页签状态在服务器模块里、按服务器 ID 记），
// 点击页签原地换内容、不走路由过场；切换服务器再回来仍落在原页签。
const (
	serverTabDetail = serverpkg.TabDetail // 详情：连接 / 凭据 / 归属 / 配置 / 备注
	serverTabPanels = serverpkg.TabPanels // 管理面板：面板卡片单独成页，明细页不再被卡片撑长
)

// serverRoute 返回全局服务器页的路由路径（两个页签共用同一路由）。
func serverRoute(id string) string { return "/s/" + id }

// serverPageSelected 报告 path 是否落在某台服务器页，供侧栏高亮。
func serverPageSelected(path, id string) bool {
	return path == serverRoute(id)
}

// serverPage 构建全局服务器页（/s/{id} 与 /s/new，详情 / 管理面板两个页签）：
// 常驻顶区（页头、状态徽章、页签栏）+ 当前页签的滚动内容 + 常驻底部动作条；
// 删除服务器放在动作条最左，与右侧的保存 / 取消同条但分区。
func (a *App) serverPage(c *ui.Context, r *ui.Route, id string) {
	draft := a.serverCtl.DraftFor(id)
	if draft == nil {
		a.missingServer(c, r)
		return
	}
	tab := a.serverCtl.TabFor(id) // 页签状态在服务器模块里，切换不推路由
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
			a.serverCtl.SetTab(id, serverTabPanels)
		} else {
			a.serverCtl.SetTab(id, serverTabDetail)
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
		if d := a.serverCtl.DraftFor(id); d != nil {
			a.serverCtl.Save(d)
		}
	case cancel:
		a.serverCtl.Cancel(creating)
	case !creating && terminal:
		a.serverCtl.OpenTerminal(id)
	case !creating && testConn:
		a.serverCtl.TestConnection(id)
	case !creating && pin:
		a.serverCtl.TogglePin(id)
	case !creating && del:
		a.serverCtl.AskRemove(id)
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
func (a *App) serverHeader(c *ui.Context, d *serverpkg.Draft, creating bool) {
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
			a.serverCtl.TestConnection(d.ForID)
		}
		if a.iconOnlyButton(c, terminalIcon, actServerTerminal, "在终端中打开",
			"为这台服务器打开系统终端").Clicked() {
			a.serverCtl.OpenTerminal(d.ForID)
		}
		overflowMenu(c, "更多服务器操作", "更多服务器操作："+a.serverCtl.RemoveHint(d.ForID), func(m *ui.Menu) {
			if m.Item("删除服务器").Shortcut(a.menuShortcut(actServerRemove)).Chosen() {
				a.serverCtl.AskRemove(d.ForID)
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
