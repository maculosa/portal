package shell

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
	"cc.banmao.portal/portal/internal/ui/workstate"
)

// 模块标识：与 modulePaths 的键、navModules 的 id 一致。
const (
	moduleWorkbench = "workbench"
	moduleProjects  = "projects"
	moduleServers   = "servers"
	moduleAccounts  = "accounts"
	moduleBookmarks = "bookmarks"
	moduleSettings  = "settings"
)

// 工作台四页的路由。
const (
	pathToday  = "/w/today"  // 今日
	pathInbox  = "/w/inbox"  // 收件箱
	pathNotes  = "/w/notes"  // 笔记
	pathReview = "/w/review" // 回顾
)

// navModule 是图标栏里的一个模块项。
type navModule struct {
	id     string  // 模块标识
	label  string  // 模块名，同时用于无障碍名（「切换到项目」）
	icon   *ui.SVG // 图标（装饰，名称由标签承担）
	action string  // 对应的快捷键动作 ID，空表示没有快捷键
	path   string  // 该模块项的落地页；空表示走 defaultModulePath(id)
}

// workbenchModules 是图标栏上段的个人工作台四项（今日 → 收件箱 → 笔记 → 回顾）。
// 四项都属于 moduleWorkbench 模块，路由不同；徽标只挂在收件箱一项上。
var workbenchModules = []navModule{
	{id: moduleWorkbench, label: "今日", icon: sunIcon, action: actWbToday, path: pathToday},
	{id: moduleWorkbench, label: "收件箱", icon: inboxIcon, action: actWbInbox, path: pathInbox},
	{id: moduleWorkbench, label: "笔记", icon: notebookIcon, action: actWbNotes, path: pathNotes},
	{id: moduleWorkbench, label: "回顾", icon: chartIcon, action: actWbReview, path: pathReview},
}

// navModules 是图标栏分隔线之下的工具箱四项：项目、服务器、账号、书签。
// 前三项的 id / label / 行为与工作台引入之前逐字一致（大量既有测试按「切换到项目」等定位）；
// 书签排在账号之后，路由前缀 /b/。
var navModules = []navModule{
	{id: moduleProjects, label: "项目", icon: folderIcon},
	{id: moduleServers, label: "服务器", icon: serverIcon},
	{id: moduleAccounts, label: "账号", icon: keyIcon},
	{id: moduleBookmarks, label: "书签", icon: bookmarkIcon},
	// {id: moduleSettings, label: "设置", icon: gearIcon, action: actAppSettings},
}

// moduleOf 返回路由所属的模块；不属于任何模块（欢迎页、设置弹窗背后、未知路径）时返回空串。
func moduleOf(path string) string {
	switch {
	case strings.HasPrefix(path, "/w/"):
		return moduleWorkbench
	case strings.HasPrefix(path, "/p/"):
		return moduleProjects
	case strings.HasPrefix(path, "/s/"):
		return moduleServers
	case strings.HasPrefix(path, pathAccounts):
		return moduleAccounts
	case strings.HasPrefix(path, "/b/"):
		return moduleBookmarks
	}
	return ""
}

// currentModule 返回当前模块：路由属于某个模块时以路由为准并更新粘性值，
// 否则沿用粘性值（打开欢迎页后侧栏不跳回项目）。
func (a *App) currentModule() string {
	if m := moduleOf(a.router.Path()); m != "" {
		a.navCtl.SetModule(m)
	}
	if m := a.navCtl.Module(); m != "" {
		return m
	}
	return moduleProjects
}

// rememberModulePath 把当前路由记入所属模块，供切换模块时回到上次的页面。
func (a *App) rememberModulePath() {
	if m := moduleOf(a.router.Path()); m != "" {
		a.navCtl.RememberPath(m, a.router.Path())
	}
}

// switchModule 切换到指定模块：同模块空操作；否则跳到该模块上次停留的路由，
// 没有记忆时用默认落地页。模块切换是横向移动，用 Replace 不进入前进后退历史。
func (a *App) switchModule(id string) {
	if id == a.currentModule() {
		return
	}
	path := a.navCtl.Path(id)
	if path == "" {
		path = a.defaultModulePath(id)
	}
	a.navCtl.SetModule(id)
	a.router.Replace(path)
	a.invalidate()
}

// defaultModulePath 返回模块没有记忆时的落地页：
// 工作台去今日页；书签去书签落地页；项目去最近打开的项目（没有项目回欢迎页），
// 服务器去第一台服务器（没有服务器去新建页），账号去第一个账号（没有账号去新建页）。
// 设置是弹窗、不是路由模块，不在此列。
func (a *App) defaultModulePath(id string) string {
	if id == moduleWorkbench {
		return pathToday
	}
	if id == moduleBookmarks {
		return pathBookmarks
	}
	if id == moduleServers {
		if servers := a.store.Servers(); len(servers) > 0 {
			return serverRoute(servers[0].ID)
		}
		return serverNewRoute
	}
	if id == moduleAccounts {
		if accounts := accountsInListOrder(a.store.Accounts()); len(accounts) > 0 {
			return accountRoute(accounts[0].ID)
		}
		return accountNewRoute
	}
	return projectsLanding(a.store)
}

// openWorkbench 跳到工作台的某一页：把模块记为 workbench（切换模块时能回到上次的
// 工作台页面），同页时不做无用跳转。横向移动用 Replace，不进前进后退历史。
//
// 参数：
//   - path：工作台页面路径（pathToday / pathInbox / pathNotes / pathReview）。
func (a *App) openWorkbench(path string) {
	a.navCtl.SetModule(moduleWorkbench)
	if a.router.Path() == path {
		a.invalidate()
		return
	}
	a.router.Replace(path)
	a.invalidate()
}

// moduleRail 构建模块图标栏：自上而下是品牌标记、工作台四项、分隔块、工具箱三项，
// 底部固定使用搜索入口、帮助与设置。整条栏是一块玻璃（WBRailGlass），
// 条目仍是 40×40 的图标方块。
func (a *App) moduleRail(c *ui.Context) {
	cur := a.currentModule()
	path := a.router.Path()
	// 这条栏同时是窗口的拖拽区：隐藏标题栏后只有拖它才能移动窗口（点按仍是切换模块）。
	rail := ui.Column(c).Width(railWidthFor(c)).Padding(railPanelPadY, 0, railPanelPadBottom, 0).
		Gap(railItemGap).AlignItems(ui.Center).DragWindow()
	rail = widget.WBRailGlass(c, rail)
	rail.Children(func() {
		a.railLogo(c)
		ui.Box(c).Height(railLogoGap).Shrink(0)
		for _, m := range workbenchModules {
			m := m
			label := "切换到" + m.label
			badge := 0
			if m.path == pathInbox {
				badge = len(workstate.InboxItems(a.store.Items(), false))
			}
			a.railButton(c, m.icon, label, a.buttonTip(m.action, label), path == m.path, badge,
				func() { a.openWorkbench(m.path) })
		}
		railDivider(c)
		for _, m := range navModules {
			m := m
			label := "切换到" + m.label
			a.railButton(c, m.icon, label, a.buttonTip(m.action, label), m.id == cur, 0,
				func() { a.switchModule(m.id) })
		}
		a.railButton(c, searchIcon, "打开命令面板", a.buttonTip(actAppPalette, "命令面板"),
			false, 0, func() { a.paletteCtl.Open() })
		ui.Spacer(c)
		help := a.router.Path() == pathHelp
		a.railButton(c, helpIcon, "使用帮助", "使用帮助", help, 0, func() {
			a.router.Push(pathHelp)
		})
		a.railButton(c, slidersIcon, "打开设置", a.buttonTip(actAppSettings, "打开设置"),
			a.settingsOpen, 0, func() { a.openSettingsWindow() })
	})
}

// railDivider 构建图标栏两段之间的分隔块：40×17 的装饰块，中间一条 1 DIP 发丝线。
// 它只是视觉分段，不参与焦点顺序，也不带无障碍名。
func railDivider(c *ui.Context) {
	ui.Box(c).Width(design.WBRailDividerWidth).Height(design.WBRailDividerHeight).Shrink(0).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Box(c).Width(design.WBRailDividerWidth).Height(design.WBRailDividerLine).
			Background(design.GraphiteLine())
	})
}

// railBadge 构建图标栏条目右上角的计数徽标：16 高、圆角胶囊、强调色底反白字。
// 徽标自己的无障碍名是「待整理 N 条」，按钮的无障碍名仍由按钮的 Label 承担；
// 徽标不拦截指针（PassThrough），点它等于点所属的条目。
//
// 参数：
//   - c：当前帧上下文；
//   - n：计数（>0 时才调用）。
func railBadge(c *ui.Context, n int) {
	t := c.Theme()
	box := ui.Box(c).Absolute().Top(design.WBRailBadgeInset).Right(design.WBRailBadgeInset).
		Height(design.WBRailBadgeSize).MinWidth(design.WBRailBadgeSize).
		Padding(0, design.WBRailBadgePadX).Radius(design.RadiusFull).
		Background(design.WBInboxBadgeBackdrop(t)).
		AlignItems(ui.Center).Justify(ui.Center).PassThrough().
		Label("待整理 " + strconv.Itoa(n) + " 条")
	box.Children(func() {
		ui.Text(c, railBadgeText(n)).FontSize(design.FontMicro).FontWeight(600).
			TextColor(design.WBInboxBadgeText(t)).SingleLine()
	})
}

// railBadgeText 返回徽标上的数字文本：超过上限显示「上限+」。
//
// 参数：
//   - n：计数。
//
// 返回：徽标文本（1–99 原样，>99 显示「99+」）。
func railBadgeText(n int) string {
	if n > design.WBRailBadgeMax {
		return strconv.Itoa(design.WBRailBadgeMax) + "+"
	}
	return strconv.Itoa(n)
}

// railLogo 构建图标栏顶部的品牌标记：40×40 的强调色渐变方块，中间是一枚火箭。
// 它只是标识，不承担点击行为，因此不参与焦点顺序。
func (a *App) railLogo(c *ui.Context) {
	mark := ui.Box(c).Size(railLogoSize, railLogoSize).Shrink(0).Radius(railLogoRadius).
		Label("Portal")
	mark.Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(r, ui.LinearGradient{
			Angle: 135,
			From:  ui.RGBA(53, 214, 168, 0.34),
			To:    ui.RGBA(53, 214, 168, 0.08),
		}, railLogoRadius)
	})
	mark.Background(ui.Transparent).Border(1, design.GraphiteAccentLine())
	mark.Justify(ui.Center).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, logoIcon).FontSize(railLogoSize)
	})
}

// railWidthFor 返回模块图标栏的宽度（DIP）。
// 隐藏标题栏的窗口里，平台上报标题栏高度时图标栏保持基准宽度；
// 只有上报高度为零且控件超出基准宽度时，图标栏才加宽把红绿灯包在栏内。
func railWidthFor(c *ui.Context) float32 {
	bar := c.TitleBar()
	w := float32(railWidth)
	if bar.Height <= 0 && bar.Left+12 > w {
		w = bar.Left + 12
	}
	return w
}

// 图标栏尺寸（DIP）：栏宽、上下内边距、条目间距与图标方块。
const (
	railWidth           = 80 // 基准栏宽；见 railWidthFor 的例外
	railPanelPadY       = 32 // 面板上内边距
	railPanelPadBottom  = 14 // 面板下内边距
	railItemGap         = 4  // 条目之间的间距
	railIconTile        = 40 // 图标方块（点按区域）的边长
	railIconTileRad     = 10 // 图标方块圆角
	railIconFontSize    = 18 // 图标字号
	railAccentBarWidth  = 2  // 选中项左侧强调条宽度
	railAccentBarInset  = 10 // 强调条距离方块上下边缘的距离
	railAccentBarOffset = 12 // 强调条相对方块左缘的偏移（贴住栏内左缘）
	railLogoSize        = 40 // 品牌标记的边长
	railLogoRadius      = 11 // 品牌标记的圆角
	railLogoIcon        = 19 // 品牌标记里的火箭图标字号
	railLogoGap         = 14 // 品牌标记与第一个模块之间的间距
)

// railButton 构建一个图标栏条目：40×40 方块，三态显式着色——
// 选中是柔和强调底 + 左侧 2px 强调条 + 强调色图标；悬停一档提亮；默认只用弱灰色。
// 强调条按原型贴在方块左侧外侧（栏内左缘），因此用 Draw 画在方块矩形之外。
// 图标是装饰，无障碍名由 label 承担；提示文案随快捷键变化，tooltip 每帧可不同。
// badge > 0 时在右上角叠一枚计数徽标（只有收件箱用它）。
func (a *App) railButton(c *ui.Context, icon *ui.SVG, label, tip string, selected bool, badge int, run func()) {
	iconColor := design.GraphiteText3()
	b := ui.ButtonBase(c).Size(railIconTile, railIconTile).Center().Radius(railIconTileRad).
		Label(label).Tooltip(tip)
	switch {
	case selected:
		b.Background(design.GraphiteAccentSoft())
		iconColor = c.Theme().Accent
	case b.Hovered():
		b.Background(design.GraphiteRaised())
		iconColor = design.GraphiteText()
	}
	// if selected {
	// 	b.Draw(func(p *ui.Painter, r ui.Rect) {
	// 		p.Fill(ui.Rect{
	// 			X: r.X - railAccentBarOffset,
	// 			Y: r.Y + railAccentBarInset,
	// 			W: railAccentBarWidth,
	// 			H: r.H - railAccentBarInset*2,
	// 		}, c.Theme().Accent, railAccentBarWidth/2)
	// 	})
	// }
	b.Children(func() {
		ui.Icon(c, icon).FontSize(railIconFontSize).TextColor(iconColor)
		if badge > 0 {
			railBadge(c, badge)
		}
	})
	if run != nil && b.Clicked() {
		run()
	}
}
