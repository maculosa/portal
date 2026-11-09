package shell

import (
	"sort"
	"time"

	"github.com/egoist/mygo/ui"

	"portal/internal/storage"
	"portal/internal/ui/design"
	"portal/internal/ui/widget"
)

// View 构建窗口界面：可拖拽的顶部窗口条（隐藏标题栏时） + 模块图标栏 + 「侧栏 + 页面」合并卡片。
// 液态玻璃布局：极光背景上浮着图标栏这一块玻璃，侧栏与内容区同处一张卡片，
// 中间的分栏线可拖动；卡片与图标栏之间留缝，让背景的光透上来。
func (a *App) View(c *ui.Context) {
	applyGlassTheme(c)
	a.flushPending(c)
	a.rememberModulePath()
	a.appShortcuts(c)
	widget.GlassBackdrop(c).Children(func() {
		a.titleBarStrip(c)
		ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Padding(4, 8, 8, 8).Gap(8).Children(func() {
			a.moduleRail(c)
			a.shellCard(c)
		})
	})
	// 提示落在顶部，不压住页面底部的动作条。
	widget.GlassToastViewport(c)
	// 命令面板（⌘K）盖在页面之上、解锁弹层之下。
	a.commandPalette(c)
	// 敏感操作（复制 / 保存 / 清除）在锁定态触发的解锁弹层挂在主窗口最上层。
	a.vaultUnlockModal(c, vaultOriginMain)
	// 设置是独立窗口（图标栏「设置」与快捷键打开），主窗口只显示入口高亮。
	// 概览页已不在前台时，立刻把备注草稿落盘。
	a.flushNotesIfHidden()
}

// shellCard 把模块侧栏与内容区合进同一张卡片：外框只有一次圆角、底色与描边，
// 中间是一条可按住拖动的分栏线。
func (a *App) shellCard(c *ui.Context) {
	widget.ContentPane(ui.Column(c).Grow(1).MinWidth(0).MinHeight(0), c.Theme()).Children(func() {
		a.sideSplit(c, func() { a.sidebar(c) }, func() { a.contentPage(c) })
	})
}

// 分栏线的尺寸与上下限（DIP）。
const (
	minSidebarWidth  = 160 // 侧栏最窄：搜索框与列表仍可读
	minContentWidth  = 360 // 内容区最窄：正文不被侧栏吃掉
	sidebarGrip      = 7   // 分栏线的可拖动命中区（画出来只有 1 DIP 宽）
	sidebarNudge     = 12  // Tab 到分栏线后，方向键每步的宽度
	sidebarSplitLine = 1   // 分栏线的可见宽度
)

// sideSplit 把卡片左右分栏：first 占 a.sidebarW 宽，中间的分栏线可按住拖动，
// Tab 到它之后用左右方向键微调；拖动结果写进 a.sidebarW，退出时持久化（见 Flush）。
// 没有直接用 ui.Split：它的上下限是「离两边各 40 DIP」，把 208 DIP 的列表压到 40 也算合法，
// 这里按本应用的可用性给上下限，并给分栏线一个中文无障碍名（页面里的分栏线仍叫 Divider）。
func (a *App) sideSplit(c *ui.Context, first, second func()) {
	t := c.Theme()
	row := ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch)

	// 上限按上一帧量到的整行宽度给；首帧还没量到（宽为 0）时只夹下限，
	// 免得把设置里恢复的宽度在第一帧就压掉。
	lo := float32(minSidebarWidth)
	hi := float32(0)
	if w := row.Bounds().W; w > 0 {
		hi = max(lo, w-sidebarSplitLine-minContentWidth)
	}
	clamp := func(v float32) float32 {
		v = max(v, lo)
		if hi > 0 {
			v = min(v, hi)
		}
		return v
	}
	a.sidebarW = clamp(a.sidebarW)

	row.Children(func() {
		ui.Box(c).Width(a.sidebarW).Shrink(0).Clip().Children(first)

		// 分栏线本身：1 DIP 宽，夹在两栏之间，Tab 得到它后可用方向键微调。
		div := ui.Box(c).Width(sidebarSplitLine).Shrink(0).Focusable().
			Role(ui.RoleSplitter).Label("调整侧栏宽度").
			Range(float64(lo), float64(max(hi, lo)), float64(a.sidebarW))
		if div.Shortcut(0, ui.KeyLeft) {
			a.sidebarW = clamp(a.sidebarW - sidebarNudge)
		}
		if div.Shortcut(0, ui.KeyRight) {
			a.sidebarW = clamp(a.sidebarW + sidebarNudge)
		}

		ui.Box(c).Grow(1).Shrink(1).MinWidth(0).Clip().Children(second)

		// 命中区盖在分栏线上、左右各让出一半：指针落在旁边几 DIP 也能拖。
		handle := ui.Box(c).Absolute().Top(0).Bottom(0).
			Left(a.sidebarW - (sidebarGrip-sidebarSplitLine)/2).Width(sidebarGrip).
			Cursor(ui.CursorResizeEW)
		hovered := handle.Hovered()
		dx, _, held := handle.Dragged()
		if held {
			div.Focus()
			a.sidebarW = clamp(a.sidebarW + dx)
		}
		div.Draw(func(p *ui.Painter, r ui.Rect) {
			line := t.Border
			if held || hovered {
				line = t.Accent
			}
			p.Fill(r, line, 0)
		})
		handle.Draw(func(p *ui.Painter, r ui.Rect) {
			if div.FocusVisible() {
				p.FocusRing(r, [4]float32{})
			}
		})
	})
}

// pageEnter 是切换路由时新页面的入场动效：从下方 8 DIP 淡入。
// 只做入场、不做退场——退场是对旧页面做一份副本盖在新页面上，
// 列表、输入框这类页面重影明显，反而更乱。
var pageEnter = ui.ElementTransition{
	Duration: 180 * time.Millisecond,
	Enter:    &ui.Motion{Y: 8},
}

// contentPage 构建卡片右栏：按当前路由渲染一页。键取完整路由，
// 换项目、切页签、进设置都按新页面淡入；系统开启「减弱动态效果」时自动不动。
func (a *App) contentPage(c *ui.Context) {
	a.router.View(c, func(r *ui.Route) {
		ui.Box(c).Key(r.Path()).Fill().Transition(pageEnter).Children(func() {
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
}

// titleBarActionsWidth 是窗口条右侧留给后续控件（搜索入口等）的宽度。
const titleBarActionsWidth float32 = 88

// titleBarStrip 在隐藏标题栏的窗口（TitleBarStyle: TitleBarHidden）顶部留一条与窗口控件
// 同高的透明窗口条。红绿灯所在的最左侧区域不设拖拽（否则红绿灯点不动），
// 中间整段可以拖动窗口，右侧留出固定宽度给后续放进来的控件。
// 全屏或平台不上报标题栏高度（c.TitleBar() 为零）时不占位。
func (a *App) titleBarStrip(c *ui.Context) {
	bar := c.TitleBar()
	if bar.Height <= 0 {
		return
	}
	ui.Row(c).FillWidth().Height(bar.Height).Shrink(0).Children(func() {
		// 红绿灯区：不设 DragWindow，让系统按钮保持可点。
		ui.Box(c).Width(bar.Left).Height(bar.Height).Shrink(0)
		// 中间空白：整段可拖动，双击可最大化。
		ui.Box(c).Grow(1).Height(bar.Height).DragWindow()
		// 右侧动作区：目前留空，等命令面板入口落位后再放控件。
		ui.Box(c).Width(titleBarActionsWidth).Height(bar.Height).Shrink(0)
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
	a.projectShortcuts(c, p, tab)
	a.pageHeader(c, p, tab)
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
		ui.Scroll(c).Grow(1).Padding(18, 24, 28).Gap(20).Children(func() { a.overview(c, p) })
	}
}

// missingProject 构建「项目不存在」页，用于路由指向已移除项目的情况。
func (a *App) missingProject(c *ui.Context, r *ui.Route) {
	a.setPageTitle(r, "项目不存在")
	ui.Column(c).Grow(1).Center().Gap(12).Children(func() {
		ui.Text(c, "项目不存在或已被移除").FontSize(18).Bold()
		if a.iconButton(c, buttonSpec{
			icon: arrowLeftIcon, text: "返回首页", meaning: "回到项目欢迎页",
		}).Clicked() {
			a.router.Replace(pathWelcome)
		}
	})
}

// pageHeader 构建项目页头部：左侧项目名与页签，右侧本页动作，底部一条细分线。
// 原来「页签栏 + 页内大标题」两层信息合并成一行工具条高度的头部，项目名只在这里出现一次；
// 页签右侧原先常驻的快捷键提示改为悬浮查看，把横向空间还给页签。
//
// 参数：
//   - c：当前帧上下文；
//   - p：当前项目；
//   - tab：当前页签名。
func (a *App) pageHeader(c *ui.Context, p *storage.Project, tab string) {
	t := c.Theme()
	index := tabIndex(tab)
	hint := a.hint(tab)
	ui.Row(c).FillWidth().Height(design.RowToolbar).Shrink(0).
		Gap(design.SpaceLG).AlignItems(ui.Center).Padding(0, design.SpaceMD, 0, design.SpaceSM).Children(func() {
		// 项目名：过长省略，悬浮看全名；只读，改名在概览页的「项目信息」编辑态里。
		// 名字先让位：窄窗下先压缩它（最少 140），页签不能被挤掉。
		ui.Text(c, p.Name).FontSize(design.FontDisplay).FontWeight(600).
			SingleLine().Ellipsis("…").MaxWidth(240).MinWidth(140).Shrink(1).Tooltip(p.Name)
		tabs := ui.Tabs(c, &index, tabLabels...).Label("页面")
		if hint != "" {
			tabs.Tooltip(hint)
		}
		if tabs.Changed() {
			a.router.Push(projectRoute(p.ID, tabName(index)))
		}
		ui.Spacer(c)
		a.pageActions(c, p)
	})
	ui.Box(c).FillWidth().Height(1).Shrink(0).Background(t.Border)
}

// pageActions 构建头部右侧的动作区：按「最多 1 个主按钮 + 2 个次按钮 + 1 个⋯溢出菜单」摆放，
// 没有主操作时整段留空（不放灰按钮）。当前各页的主操作仍在页内工具条上，
// 这里只承载跨页通用的项目动作，避免同一操作在头部与页内各出现一次。
//
// 参数：
//   - c：当前帧上下文；
//   - p：当前项目。
func (a *App) pageActions(c *ui.Context, p *storage.Project) {
	overflowMenu(c, "更多项目操作", "更多项目操作", func(m *ui.Menu) {
		if m.Item("复制项目路径").Chosen() {
			c.WriteClipboard(p.Path)
			a.notifySuccess("路径已复制到剪贴板")
		}
		m.Separator()
		for _, action := range openActions {
			action := action
			if m.Item(action.label).Chosen() {
				a.openIn(action.kind, p.Path)
			}
		}
		// 破坏性动作固定放在最后一段：平台菜单没有颜色，只用分隔线区隔；
		// 标出快捷键，让页头里唯一看不到的入口（⌘⌫）在菜单上可见。
		m.Separator()
		if m.Item("从清单中移除").Shortcut(a.menuShortcut(actProjectRemove)).Chosen() {
			a.askRemove(p)
		}
	})
}

// overflowMenu 构建一处统一的「⋯」溢出菜单按钮：外观与项目页头的 ⋯ 一致，
// 条目由 build 填入（危险动作放在最后，并用 Separator 与普通条目隔开）。
//
// 参数：
//   - c：当前帧上下文；
//   - label：无障碍名（菜单按钮必须有可朗读的名字，测试也按它定位）；
//   - tooltip：悬浮提示；
//   - build：向菜单里添加条目。
func overflowMenu(c *ui.Context, label, tooltip string, build func(m *ui.Menu)) {
	t := c.Theme()
	more := ui.ButtonBase(c).Label(label).Tooltip(tooltip).
		Padding(design.SpaceXS, design.SpaceSM).Radius(design.RadiusMD)
	more.Children(func() {
		ui.Icon(c, ellipsisIcon).FontSize(design.FontTitle).TextColor(t.TextMuted)
	})
	more.Menu(build)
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
			if a.iconButton(c, buttonSpec{
				icon: folderOpenIcon, text: "添加项目", meaning: "选择一个本地文件夹作为项目",
				primary: true,
			}).Clicked() {
				a.AddProjectByPicker()
			}
			ui.Text(c, "也可以把 Finder 里的文件夹直接拖进窗口").FontSize(12).TextColor(t.TextMuted)
		})
	})
}

// welcomeCard 构建欢迎页里的一张功能卡片：图标 + 标题 + 描述。
func welcomeCard(c *ui.Context, t *ui.Theme, icon *ui.SVG, title, desc string) {
	widget.Card(ui.Column(c).Width(220).Gap(8).Padding(16), t).Children(func() {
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
				if a.iconButton(c, buttonSpec{
					icon: folderIcon, text: p.Name, label: "打开项目 " + p.Name,
					meaning: "打开项目 " + p.Name,
				}).FillWidth().Padding(8, 12).Clicked() {
					a.openProject(p.ID)
				}
			}
		})
	})
}

// recentProjectsList 返回最近打开的至多 max 个项目（按 LastOpenedAt 降序，跳过零值）。
func (a *App) recentProjectsList(max int) []storage.Project {
	projects := a.store.Projects()
	var opened []storage.Project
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
