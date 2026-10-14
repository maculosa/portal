package shell

import (
	"strings"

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
	id    string  // 模块标识
	label string  // 图标下的小字标签，同时用于无障碍名（「切换到项目」）
	icon  *ui.SVG // 图标（装饰，名称由标签承担）
}

// 模块图标：内联 SVG 常量（仅描边 / 圆点，颜色由 Icon 按文字色渲染）。
var (
	folderIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24">` +
		`<path d="M3.4 7.2A2 2 0 0 1 5.4 5.2h3.6l2.1 2.4h7.5a2 2 0 0 1 2 2v7.2a2 2 0 0 1-2 2H5.4a2 2 0 0 1-2-2Z" fill="none" stroke="currentColor" stroke-width="1.7"/>` +
		`</svg>`))
	serverIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24">` +
		`<rect x="3.6" y="4.6" width="16.8" height="6.6" rx="1.9" fill="none" stroke="currentColor" stroke-width="1.7"/>` +
		`<rect x="3.6" y="12.8" width="16.8" height="6.6" rx="1.9" fill="none" stroke="currentColor" stroke-width="1.7"/>` +
		`<circle cx="7.3" cy="7.9" r="1" fill="currentColor"/><circle cx="7.3" cy="16.1" r="1" fill="currentColor"/>` +
		`</svg>`))
	personIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24">` +
		`<circle cx="12" cy="8.4" r="3.6" fill="none" stroke="currentColor" stroke-width="1.7"/>` +
		`<path d="M5.2 19.6c1.2-3.2 3.7-5 6.8-5s5.6 1.8 6.8 5" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"/>` +
		`</svg>`))
	// 齿轮：8 齿（齿根圆弧相连）+ 中心圆环；齿形轮廓坐标由脚本按齿数算出。
	gearIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24">` +
		`<path d="M 9.98 5.19 L 10.20 2.27 L 13.80 2.27 L 14.02 5.19 A 7.1 7.1 0 0 1 15.39 5.76` +
		` L 17.61 3.84 L 20.16 6.39 L 18.24 8.61 A 7.1 7.1 0 0 1 18.81 9.98` +
		` L 21.73 10.20 L 21.73 13.80 L 18.81 14.02 A 7.1 7.1 0 0 1 18.24 15.39` +
		` L 20.16 17.61 L 17.61 20.16 L 15.39 18.24 A 7.1 7.1 0 0 1 14.02 18.81` +
		` L 13.80 21.73 L 10.20 21.73 L 9.98 18.81 A 7.1 7.1 0 0 1 8.61 18.24` +
		` L 6.39 20.16 L 3.84 17.61 L 5.76 15.39 A 7.1 7.1 0 0 1 5.19 14.02` +
		` L 2.27 13.80 L 2.27 10.20 L 5.19 9.98 A 7.1 7.1 0 0 1 5.76 8.61` +
		` L 3.84 6.39 L 6.39 3.84 L 8.61 5.76 A 7.1 7.1 0 0 1 9.98 5.19 Z" fill="none" stroke="currentColor" stroke-width="1.7"/>` +
		`<circle cx="12" cy="12" r="3.1" fill="none" stroke="currentColor" stroke-width="1.7"/>` +
		`</svg>`))
)

// navModules 是图标栏的模块表：新增模块在这里加一项，并配一个侧栏构建函数与路由分支。
var navModules = []navModule{
	{id: moduleProjects, label: "项目", icon: folderIcon},
	{id: moduleServers, label: "服务器", icon: serverIcon},
	{id: moduleAccounts, label: "账号", icon: personIcon},
	{id: moduleSettings, label: "设置", icon: gearIcon},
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
		a.module = m
	}
	if a.module == "" {
		return moduleProjects
	}
	return a.module
}

// rememberModulePath 把当前路由记入所属模块，供切换模块时回到上次的页面。
func (a *App) rememberModulePath() {
	if m := moduleOf(a.router.Path()); m != "" {
		a.modulePaths[m] = a.router.Path()
	}
}

// switchModule 切换到指定模块：同模块空操作；否则跳到该模块上次停留的路由，
// 没有记忆时用默认落地页。模块切换是横向移动，用 Replace 不进入前进后退历史。
func (a *App) switchModule(id string) {
	if id == a.currentModule() {
		return
	}
	path := a.modulePaths[id]
	if path == "" {
		path = a.defaultModulePath(id)
	}
	a.module = id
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
// 底色比侧栏深一档（层次：模块栏 → 侧栏 → 内容，越靠内容越亮），
// 右侧 1px 分隔线与侧栏分开。
func (a *App) moduleRail(c *ui.Context) {
	t := c.Theme()
	cur := a.currentModule()
	// 这条栏同时是窗口的拖拽区：隐藏标题栏后只有拖它才能移动窗口（点按仍是切换模块）。
	ui.Column(c).Width(railWidthFor(c)).Padding(12, 8).Gap(6).AlignItems(ui.Center).
		Background(t.SurfaceHover).BorderWidth(0, 1, 0, 0).BorderColor(t.Border).Shrink(0).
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

// railWidthFor 返回模块图标栏的宽度：至少 railWidth；隐藏标题栏的窗口里还要放得下
// 窗口控件（红绿灯）——红绿灯固定在窗口左上角，只有加宽这条栏才能把它们包在栏内。
func railWidthFor(c *ui.Context) float32 {
	w := float32(railWidth)
	if left := c.TitleBar().Left; left+12 > w {
		w = left + 12
	}
	return w
}

// railIconTile 是模块项里图标方块（选中高亮块）的边长（DIP）。
const railIconTile = 38

// moduleRailItem 构建一个模块项：方形图标块 + 10px 小字上下居中，三态显式着色——
// 选中是强调色实心方块（图标反白、文字强调色），悬停一档加深，默认只用灰色。
// 高亮只铺在图标块上（保持正方形），文字不参与高亮。
func (a *App) moduleRailItem(c *ui.Context, m navModule, selected bool) {
	t := c.Theme()
	iconColor, textColor := t.TextMuted, t.TextMuted
	item := ui.ButtonBase(c).Column().Center().Padding(4).Gap(4).Radius(10).
		Label("切换到" + m.label)
	hovered := item.Hovered()
	switch {
	case selected:
		iconColor, textColor = t.AccentText, t.Accent
	case hovered:
		iconColor, textColor = t.Text, t.Text
	}
	item.Children(func() {
		tile := ui.Row(c).Size(railIconTile, railIconTile).Center().Radius(10)
		switch {
		case selected:
			tile.Background(t.Accent)
		case hovered:
			tile.Background(t.SurfacePressed)
		}
		tile.Children(func() {
			ui.Icon(c, m.icon).FontSize(24).TextColor(iconColor)
		})
		ui.Text(c, m.label).FontSize(10).TextColor(textColor).SingleLine()
	})
	if item.Clicked() {
		if m.id == moduleSettings {
			a.openSettingsWindow() // 设置以独立窗口打开，不切模块
			return
		}
		a.switchModule(m.id)
	}
}
