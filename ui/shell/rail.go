package shell

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// 模块标识：与 modulePaths 的键、navModules 的 id 一致。
const (
	moduleProjects = "projects"
	moduleServers  = "servers"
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
)

// navModules 是图标栏的模块表：新增模块在这里加一项，并配一个侧栏构建函数与路由分支。
var navModules = []navModule{
	{id: moduleProjects, label: "项目", icon: folderIcon},
	{id: moduleServers, label: "服务器", icon: serverIcon},
}

// moduleOf 返回路由所属的模块；不属于任何模块（欢迎页、未知路径）时返回空串。
func moduleOf(path string) string {
	switch {
	case strings.HasPrefix(path, "/p/"):
		return moduleProjects
	case strings.HasPrefix(path, "/s/"):
		return moduleServers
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
// 项目去最近打开的项目（没有项目回欢迎页），服务器去第一台服务器（没有服务器去新建页）。
func (a *App) defaultModulePath(id string) string {
	if id == moduleServers {
		if servers := a.store.Servers(); len(servers) > 0 {
			return serverRoute(servers[0].ID)
		}
		return serverNewRoute
	}
	return startPath(a.store)
}

// moduleRail 构建模块图标栏：自上而下排列模块项，点击切换模块。
// 底色比侧栏深一档（层次：模块栏 → 侧栏 → 内容，越靠内容越亮），
// 右侧 1px 分隔线与侧栏分开。
func (a *App) moduleRail(c *ui.Context) {
	t := c.Theme()
	cur := a.currentModule()
	ui.Column(c).Width(railWidth).Padding(12, 8).Gap(6).
		Background(t.SurfaceHover).BorderWidth(0, 1, 0, 0).BorderColor(t.Border).Shrink(0).
		Children(func() {
			for _, m := range navModules {
				a.moduleRailItem(c, m, m.id == cur)
			}
		})
}

// moduleRailItem 构建一个模块项：图标 + 10px 小字上下居中，三态显式着色——
// 选中是强调色实心块（图标与文字反白），悬停一档加深，默认只用灰色文字。
func (a *App) moduleRailItem(c *ui.Context, m navModule, selected bool) {
	t := c.Theme()
	iconColor, textColor := t.TextMuted, t.TextMuted
	item := ui.ButtonBase(c).Column().Center().Padding(6, 4).Gap(4).Radius(10).
		Label("切换到" + m.label)
	switch {
	case selected:
		iconColor, textColor = t.AccentText, t.AccentText
		item.Background(t.Accent)
	case item.Hovered():
		iconColor, textColor = t.Text, t.Text
		item.Background(t.SurfacePressed)
	}
	item.Children(func() {
		ui.Icon(c, m.icon).FontSize(18).TextColor(iconColor)
		ui.Text(c, m.label).FontSize(10).TextColor(textColor).SingleLine()
	})
	if item.Clicked() {
		a.switchModule(m.id)
	}
}
