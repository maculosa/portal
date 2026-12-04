package shell

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
)

// 模块标识：与 modulePaths 的键、navModules 的 id 一致。
const (
	moduleProjects = "projects"
	moduleServers  = "servers"
	moduleAccounts = "accounts"
	moduleSettings = "settings"
)

// navModule 是图标栏里的一个模块项。
type navModule struct {
	id     string  // 模块标识
	label  string  // 模块名，同时用于无障碍名（「切换到项目」）
	icon   *ui.SVG // 图标（装饰，名称由标签承担）
	action string  // 对应的快捷键动作 ID，空表示没有快捷键
}

// navModules 是图标栏的模块表：新增模块在这里加一项，并配一个侧栏构建函数与路由分支。
// 顺序对齐 Graphite 原型：项目、服务器、账号，之后是搜索入口。
var navModules = []navModule{
	{id: moduleProjects, label: "项目", icon: folderIcon},
	{id: moduleServers, label: "服务器", icon: serverIcon},
	{id: moduleAccounts, label: "账号", icon: keyIcon},
	// {id: moduleSettings, label: "设置", icon: gearIcon, action: actAppSettings},
}

// moduleOf 返回路由所属的模块；不属于任何模块（欢迎页、设置弹窗背后、未知路径）时返回空串。
func moduleOf(path string) string {
	switch {
	case strings.HasPrefix(path, "/p/"):
		return moduleProjects
	case strings.HasPrefix(path, "/s/"):
		return moduleServers
	case strings.HasPrefix(path, pathAccounts):
		return moduleAccounts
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
// 项目去最近打开的项目（没有项目回欢迎页），服务器去第一台服务器（没有服务器去新建页），
// 账号去第一个账号（没有账号去新建页）。设置是弹窗、不是路由模块，不在此列。
func (a *App) defaultModulePath(id string) string {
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
	return startPath(a.store)
}

// moduleRail 构建模块图标栏：自上而下是品牌标记、模块图标、搜索入口，
// 底部固定使用帮助与设置入口。Graphite 布局里它是一条贴住窗口左缘的实底栏
// （base + 右侧 1px 分栏线），与合并卡片之间留 8 DIP 缝；条目是 40×40 的图标方块。
func (a *App) moduleRail(c *ui.Context) {
	cur := a.currentModule()
	// 这条栏同时是窗口的拖拽区：隐藏标题栏后只有拖它才能移动窗口（点按仍是切换模块）。
	ui.Column(c).Width(railWidthFor(c)).Padding(railPanelPadY, 0, railPanelPadBottom, 0).
		Gap(railItemGap).AlignItems(ui.Center).
		Background(design.GraphiteBase()).BorderWidth(0, 1, 0, 0).BorderColor(c.Theme().Border).
		DragWindow().Children(func() {
		a.railLogo(c)
		ui.Box(c).Height(railLogoGap).Shrink(0)
		for _, m := range navModules {
			m := m
			a.railButton(c, m.icon, "切换到"+m.label, a.buttonTip(m.action, "切换到"+m.label),
				m.id == cur, func() { a.switchModule(m.id) })
		}
		a.railButton(c, searchIcon, "打开命令面板", a.buttonTip(actAppPalette, "命令面板"),
			false, func() { a.paletteCtl.Open() })
		ui.Spacer(c)
		help := a.router.Path() == pathHelp
		a.railButton(c, helpIcon, "使用帮助", "使用帮助", help, func() {
			a.router.Push(pathHelp)
		})
		a.railButton(c, slidersIcon, "打开设置", a.buttonTip(actAppSettings, "打开设置"),
			a.settingsOpen, func() { a.openSettingsWindow() })
	})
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
// 隐藏标题栏的窗口里，红绿灯由顶部窗口条（见 titleBarStrip）让出整条高度，
// 图标栏从窗口条下方开始，不需要为红绿灯加宽；只有窗口条不占位时（平台上报高度为零）
// 图标栏才顶到窗口上沿，此时按控件宽度加宽，把红绿灯包在栏内。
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
	railWidth           = 64 // 基准栏宽；见 railWidthFor 的例外
	railPanelPadY       = 12 // 面板上内边距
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
func (a *App) railButton(c *ui.Context, icon *ui.SVG, label, tip string, selected bool, run func()) {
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
	if selected {
		b.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{
				X: r.X - railAccentBarOffset,
				Y: r.Y + railAccentBarInset,
				W: railAccentBarWidth,
				H: r.H - railAccentBarInset*2,
			}, c.Theme().Accent, railAccentBarWidth/2)
		})
	}
	b.Children(func() {
		ui.Icon(c, icon).FontSize(railIconFontSize).TextColor(iconColor)
	})
	if run != nil && b.Clicked() {
		run()
	}
}
