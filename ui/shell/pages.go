package shell

import (
	"sort"

	"github.com/egoist/mygo/ui"

	"portal/store"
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
						a.serverPage(c, r, r.Param("id")) // 含 /s/new：id 为 "new" 时是新建；页签状态在 App 内存里
					case r.Match("/accounts/{id}"):
						a.accountLibPage(c, r, r.Param("id")) // 含 /accounts/new：id 为 "new" 时是新建
					default:
						a.welcome(c, r)
					}
				})
			})
		})
	})
	// 敏感操作（复制 / 保存 / 清除）在锁定态触发的解锁弹层挂在主窗口最上层。
	a.vaultUnlockModal(c, vaultOriginMain)
	// 设置是独立窗口（图标栏「设置」与快捷键打开），主窗口只显示入口高亮。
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
		if hint := a.hint(current); hint != "" {
			ui.Spacer(c)
			ui.Text(c, hint).FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
	})
}

// welcome 构建欢迎页：空库时展示引导介绍与功能卡片，已有项目时提示从左侧选择。
func (a *App) welcome(c *ui.Context, r *ui.Route) {
	t := c.Theme()
	a.setPageTitle(r, "Portal")
	n := len(a.store.Projects())
	if n == 0 {
		a.welcomeEmpty(c, t)
		return
	}
	a.welcomeWithProjects(c, t, n)
}

// welcomeEmpty 构建空库引导页：Logo / 一句话定位 / 四张功能卡片 / CTA 行。
func (a *App) welcomeEmpty(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Grow(1).Center().Padding(24).Gap(24).Children(func() {
		// 顶部：应用名 + 一句话定位。
		ui.Column(c).Gap(6).Center().Children(func() {
			ui.Text(c, "Portal").FontSize(24).Bold()
			ui.Text(c, "项目 · 服务器 · 账号资产管理工具").FontSize(14).TextColor(t.TextMuted)
		})
		// 中间：四张功能卡片，两行两列。
		ui.Column(c).Gap(12).Children(func() {
			ui.Row(c).Gap(12).Children(func() {
				welcomeCard(c, t, folderIcon, "本地项目", "管理代码库、运行任务、查看 Git 历史")
				welcomeCard(c, t, serverIcon, "远端服务器", "SSH 执行命令、一键部署到线上")
			})
			ui.Row(c).Gap(12).Children(func() {
				welcomeCard(c, t, personIcon, "账号凭据", "集中管理域名与登录凭据，密码存本地加密库")
				welcomeCard(c, t, backupIcon, "云端备份", "一键备份数据到坚果云，密码以密文上传")
			})
		})
		// 底部：主 CTA + 次要提示。
		ui.Column(c).Gap(8).Center().Children(func() {
			if ui.PrimaryButton(c, "添加项目").Clicked() {
				a.AddProjectByPicker()
			}
			ui.Text(c, "也可以把 Finder 里的文件夹直接拖进窗口").FontSize(12).TextColor(t.TextMuted)
		})
	})
}

// welcomeCard 构建欢迎页里的一张功能卡片：图标 + 标题 + 描述。
func welcomeCard(c *ui.Context, t *ui.Theme, icon *ui.SVG, title, desc string) {
	ui.Column(c).Width(220).Gap(8).Padding(16).Radius(t.Radius).
		Background(t.Surface).BorderWidth(1).BorderColor(t.Border).Children(func() {
		ui.Icon(c, icon).FontSize(20).TextColor(t.Accent)
		ui.Text(c, title).FontSize(14).Bold()
		ui.Text(c, desc).FontSize(12).TextColor(t.TextMuted).Wrap()
	})
}

// welcomeWithProjects 构建已有项目时的欢迎页：标题 + 最近打开的项目快捷入口 + 提示。
func (a *App) welcomeWithProjects(c *ui.Context, t *ui.Theme, n int) {
	ui.Column(c).Grow(1).Center().Gap(20).Padding(24).Children(func() {
		ui.Column(c).Gap(6).Center().Children(func() {
			ui.Text(c, "Portal").FontSize(24).Bold()
			ui.Textf(c, "共 %d 个项目，从左侧选择一个查看", n).FontSize(13).TextColor(t.TextMuted)
		})
		a.recentProjects(c, t)
	})
}

// recentProjects 构建最近打开的项目快捷入口（最多 5 个），点击直接跳转。
func (a *App) recentProjects(c *ui.Context, t *ui.Theme) {
	recent := a.recentProjectsList(5)
	if len(recent) == 0 {
		return
	}
	ui.Column(c).Gap(10).Center().Children(func() {
		ui.Text(c, "最近打开").FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Gap(6).Children(func() {
			for _, p := range recent {
				if ui.Button(c, p.Name).Label("打开项目 "+p.Name).
					FillWidth().Padding(8, 12).Clicked() {
					a.openProject(p.ID)
				}
			}
		})
	})
}

// recentProjectsList 返回最近打开的至多 max 个项目（按 LastOpenedAt 降序，跳过零值）。
func (a *App) recentProjectsList(max int) []store.Project {
	projects := a.store.Projects()
	var opened []store.Project
	for _, p := range projects {
		if !p.LastOpenedAt.IsZero() {
			opened = append(opened, p)
		}
	}
	sort.Slice(opened, func(i, j int) bool {
		return opened[i].LastOpenedAt.After(opened[j].LastOpenedAt)
	})
	if len(opened) > max {
		opened = opened[:max]
	}
	return opened
}
