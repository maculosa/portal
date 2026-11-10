package shell

import (
	"strings"

	"cc.banmao.portal/portal/internal/ui/widget"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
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
	label  string  // 图标下的小字标签，同时用于无障碍名（「切换到项目」）
	icon   *ui.SVG // 图标（装饰，名称由标签承担）
	action string  // 对应的快捷键动作 ID，空表示没有快捷键
}

// navModules 是图标栏的模块表：新增模块在这里加一项，并配一个侧栏构建函数与路由分支。
var navModules = []navModule{
	{id: moduleProjects, label: "项目", icon: folderIcon},
	{id: moduleServers, label: "服务器", icon: serverIcon},
	{id: moduleAccounts, label: "账号", icon: personIcon},
	{id: moduleSettings, label: "设置", icon: gearIcon, action: actAppSettings},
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

// moduleRail 构建模块图标栏：自上而下排列模块项，点击切换模块。
// 液态玻璃布局里它是一块独立的悬浮面板，与侧栏、内容区之间留缝。
// 条目按紧凑尺寸排布：整栏高度只由模块数决定，剩余高度留给拖拽区。
func (a *App) moduleRail(c *ui.Context) {
	t := c.Theme()
	cur := a.currentModule()
	// 这条栏同时是窗口的拖拽区：隐藏标题栏后只有拖它才能移动窗口（点按仍是切换模块）。
	ui.Column(c).Width(railWidthFor(c)).Padding(railPanelPadY, railPanelPadX).Gap(railItemGap).
		AlignItems(ui.Center).
		Radius(railPanelRadius).Material(glass.Glass{}).
		Border(1, widget.GlassHairline(t)).Shrink(0).
		DragWindow().Children(func() {
		for _, m := range navModules {
			selected := m.id == cur
			if m.id == moduleSettings {
				selected = a.settingsOpen // 设置是独立窗口：开着时点亮这一项
			}
			a.moduleRailItem(c, m, selected)
		}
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

// 图标栏的紧凑尺寸（DIP / px）：栏宽、面板内边距与条目间距。
const (
	railWidth        = 46 // 基准栏宽；见 railWidthFor 的例外
	railPanelPadY    = 9  // 面板上下内边距
	railPanelPadX    = 6  // 面板左右内边距
	railItemGap      = 2  // 条目之间的间距
	railPanelRadius  = 14 // 窄面板用小圆角，与 20 的大玻璃面板区分
	railIconTile     = 28 // 图标方块（选中高亮块）的边长
	railIconTileRad  = 9  // 图标方块圆角
	railIconFontSize = 17 // 图标字号
	railLabelSize    = 9  // 图标下小字标签的字号
)

// moduleRailItem 构建一个模块项：小图标方块 + 9px 小字，三态显式着色——
// 选中是中性选中底 + 强调色图标（不再用整块实心蓝），悬停一档加深，默认只用灰色。
// 高亮只铺在图标块上（保持正方形），文字不参与高亮。
func (a *App) moduleRailItem(c *ui.Context, m navModule, selected bool) {
	t := c.Theme()
	iconColor, textColor, weight := t.TextMuted, t.TextMuted, 400
	item := ui.ButtonBase(c).Column().Center().Padding(3, 2).Gap(2).Radius(8).
		Label("切换到" + m.label).
		Tooltip(a.buttonTip(m.action, "切换到"+m.label))
	hovered := item.Hovered()
	switch {
	case selected:
		iconColor, textColor, weight = t.Accent, t.Text, 600
	case hovered:
		iconColor, textColor = t.Text, t.Text
	}
	item.Children(func() {
		tile := ui.Row(c).Size(railIconTile, railIconTile).Center().Radius(railIconTileRad)
		switch {
		case selected:
			// 小方块上的中性选中：底色浅一档，靠描边把边界交代清楚。
			tile.Background(t.Selection).Border(1, t.Accent.Alpha(0.45))
		case hovered:
			tile.Background(t.SurfaceHover)
		}
		tile.Children(func() {
			ui.Icon(c, m.icon).FontSize(railIconFontSize).TextColor(iconColor)
		})
		ui.Text(c, m.label).FontSize(railLabelSize).FontWeight(weight).TextColor(textColor).SingleLine()
	})
	if item.Clicked() {
		if m.id == moduleSettings {
			a.openSettingsWindow() // 设置以独立窗口打开，不切模块
			return
		}
		a.switchModule(m.id)
	}
}
