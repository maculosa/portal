package shell

import (
	"github.com/egoist/mygo/ui"
)

// View 构建窗口界面：可拖拽的顶部窗口条（隐藏标题栏时） + 模块图标栏 + 模块侧栏 + 当前页面。
func (a *App) View(c *ui.Context) {
	a.flushPending(c)
	a.rememberModulePath()
	a.appShortcuts(c)
	ui.Column(c).Fill().Children(func() {
		a.titleBarStrip(c)
		ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			a.moduleRail(c)
			a.sidebar(c)
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				a.router.View(c, func(r *ui.Route) {
					switch {
					case r.Match("/p/{id}/{tab}"):
						a.projectPage(c, r, r.Param("id"), r.Param("tab"))
					case r.Match("/p/{id}"):
						a.projectPage(c, r, r.Param("id"), tabNames[0])
					case r.Match("/s/{id}"):
						a.serverPage(c, r, r.Param("id")) // 含 /s/new：id 为 "new" 时是新建
					case r.Match("/accounts/{id}"):
						a.accountLibPage(c, r, r.Param("id")) // 含 /accounts/new：id 为 "new" 时是新建
					case r.Match(pathSettings):
						a.settingsPage(c, r)
					default:
						a.welcome(c, r)
					}
				})
			})
		})
	})
	// 概览页已不在前台时，立刻把备注草稿落盘。
	a.flushNotesIfHidden()
}

// titleBarStrip 在隐藏标题栏的窗口（TitleBarStyle: TitleBarHidden）顶部铺一条与窗口控件
// 同高的窗口条：按三栏配色续接（与下面的图标栏 / 侧栏连成一片），红绿灯落在图标栏那一段内。
// 只有图标栏这一段（以及图标栏本身）能拖动窗口，其余部分不响应拖拽。
// 全屏或平台不上报标题栏高度（c.TitleBar() 为零）时不占位。
func (a *App) titleBarStrip(c *ui.Context) {
	bar := c.TitleBar()
	if bar.Height <= 0 {
		return
	}
	t := c.Theme()
	ui.Row(c).FillWidth().Height(bar.Height).Shrink(0).AlignItems(ui.Stretch).Children(func() {
		ui.Row(c).Width(railWidthFor(c)).Shrink(0).DragWindow().
			Background(t.SurfaceHover).BorderWidth(0, 1, 0, 0).BorderColor(t.Border)
		ui.Row(c).Width(sidebarWidth).Shrink(0).
			Background(t.Surface).BorderWidth(0, 1, 0, 0).BorderColor(t.Border)
		ui.Spacer(c) // 内容段随根背景
	})
}

// projectPage 构建项目内的一页：页签栏 + 页面内容。
func (a *App) projectPage(c *ui.Context, r *ui.Route, id, tab string) {
	p, ok := a.store.ByID(id)
	if !ok {
		a.missingProject(c, r)
		return
	}
	a.setPageTitle(r, p.Name+" · "+tabLabel(tab))
	a.pageShortcuts(c, p, tab)
	a.projectShortcuts(c, p)
	a.tabBar(c, p.ID, tab)
	switch tab {
	case tabNames[1]:
		a.taskPage(c, p) // 任务页自己管理滚动：任务列表与输出面板各自滚动
	case tabNames[2]:
		a.gitPage(c, p) // Git 页自己管理滚动：分支面板与提交表各自滚动
	case tabNames[docTabIndex]:
		a.docPage(c, p) // 文档页自己管理滚动：文件列表与预览各自滚动
	case tabNames[4]:
		a.serverTabPage(c, p) // 服务器页自己管理滚动：引用列表与输出面板各自滚动
	case tabNames[accountTabIndex]:
		a.accountPage(c, p) // 账号页自己管理滚动：账号列表与详情各自滚动
	default:
		ui.Scroll(c).Grow(1).Padding(20, 28, 24).Gap(16).Children(func() { a.overview(c, p) })
	}
}

// missingProject 构建「项目不存在」页，用于路由指向已移除项目的情况。
func (a *App) missingProject(c *ui.Context, r *ui.Route) {
	a.setPageTitle(r, "项目不存在")
	ui.Column(c).Grow(1).Center().Gap(12).Children(func() {
		ui.Text(c, "项目不存在或已被移除").FontSize(18).Bold()
		if ui.Button(c, "返回首页").Clicked() {
			a.router.Replace(pathWelcome)
		}
	})
}

// tabBar 构建项目页顶部的页签栏：点击切换页面，右侧显示当前页的快捷键提示。
func (a *App) tabBar(c *ui.Context, id, current string) {
	t := c.Theme()
	index := tabIndex(current)
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		if ui.Tabs(c, &index, tabLabels...).Label("页面").Changed() {
			a.router.Push(projectRoute(id, tabName(index)))
		}
		if hint := shortcutHint(current); hint != "" {
			ui.Spacer(c)
			ui.Text(c, hint).FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
	})
}

// welcome 构建欢迎页：空库时引导添加项目，已有项目时提示从左侧选择。
func (a *App) welcome(c *ui.Context, r *ui.Route) {
	t := c.Theme()
	a.setPageTitle(r, "Portal")
	ui.Column(c).Grow(1).Center().Gap(12).Children(func() {
		ui.Text(c, "Portal").FontSize(28).Bold()
		n := len(a.store.Projects())
		if n == 0 {
			ui.Text(c, "还没有项目，添加一个本地项目开始吧").TextColor(t.TextMuted)
			if ui.PrimaryButton(c, "添加项目").Clicked() {
				a.AddProjectByPicker()
			}
			ui.Text(c, "也可以把 Finder 里的文件夹直接拖进窗口").FontSize(12).TextColor(t.TextMuted)
			return
		}
		ui.Textf(c, "共 %d 个项目，从左侧选择一个查看", n).TextColor(t.TextMuted)
	})
}
