// 文件：sidebar.go
// 功能：模块侧栏骨架：分派、宽度、搜索聚焦与当前选中项。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/design"
)

// unowned 是没有归属（Owner 为空）的项目所在分组的标题。
const unowned = "未归属"

// group 是侧边栏里的一个项目分组。
type group struct {
	title    string           // 分组标题（归属名、「未归属」或「搜索结果」）
	projects []domain.Project // 组内项目，保持清单顺序
}

// sidebar 构建模块侧栏：按当前模块分派到项目列表、服务器列表或账号列表；
// 设置是窗内模态（不属于任何模块），打开时背后仍是当前模块的侧栏。
func (a *App) sidebar(c *ui.Context) {
	// ⌘F 的聚焦请求只在本帧有效：侧栏构建完就作废，避免带到下一个页面。
	defer a.navCtl.ClearSearchFocus()
	if a.router.Path() == pathHelp {
		a.helpSidebar(c)
		return
	}
	switch a.currentModule() {
	case moduleWorkbench:
		a.workbenchSidebar(c)
		return
	case moduleBookmarks:
		a.bookmarkSidebar(c)
		return
	case moduleServers:
		a.serverSidebar(c)
		return
	case moduleAccounts:
		a.accountSidebar(c)
		return
	}
	a.projectSidebar(c)
}

// takeSidebarSearchFocus 在收到 ⌘F 后把焦点交给侧栏过滤框。
// 请求由 appShortcuts 置位，侧栏构建时消费一次（元素引用不能跨帧保存）。
//
// 参数：
//   - input：当前模块侧栏的搜索框。
func (a *App) takeSidebarSearchFocus(input ui.Element) {
	if !a.navCtl.SearchFocusPending() || !input.Valid() {
		return
	}
	input.Focus()
	a.navCtl.ClearSearchFocus()
}

// sidebarPaneWidth 返回设置里保存的模块侧栏宽度，未设置时用默认值。
func sidebarPaneWidth(s *storage.Store) float32 {
	if w := s.Settings().SidebarWidth; w > 0 {
		return w
	}
	return defaultSidebarWidth
}

// sidebarSearchField 构建侧栏搜索框：左侧放大镜、中间无框输入、右侧快捷键提示，
// 整体是一枚 32 高的内凹圆角槽（原型 .side-search）。
//
// 参数：
//   - c：当前帧上下文；
//   - value：过滤词绑定；
//   - label：输入框的无障碍名（也是测试定位名）；
//   - keyHint：右侧的快捷键提示，空表示不显示。
//
// 返回：搜索框元素（调用方可继续 Focus）。
func (a *App) sidebarSearchField(c *ui.Context, value *string, label, keyHint string) ui.Element {
	row := ui.Row(c).FillWidth().Shrink(0).AlignItems(ui.Center).Gap(design.SpaceXS)
	row.Children(func() {
		field := ui.SearchField(c, value).Placeholder(label).Label(label).Grow(1).
			Height(design.SidebarSearchH).Radius(design.RadiusMD).
			Background(design.GraphiteInset()).Border(1, design.GraphiteLine())
		a.takeSidebarSearchFocus(field)
		if keyHint != "" {
			ui.Text(c, keyHint).FontSize(design.FontMicro).TextColor(design.GraphiteDisabled()).Shrink(0)
		}
	})
	return row
}

// sidebarSubtext 给侧栏卡片的次要行上色：选中项现在是中性选中底，
// 次要信息仍用给定的灰色 / 语义色，不必再为蓝底反白让路。
func sidebarSubtext(chosen bool, text ui.Element, secondary ui.Color) {
	text.TextColor(secondary)
}

// styleSelectedSidebarItem 把框架默认的选中实色（聚焦时强调实底、
// 未聚焦时灰色实底）统一改成 Graphite 的「柔和强调底 + 左侧 2px 强调条」，
// 文字回到主文本色；两行卡片的第一行也随之提亮。
func styleSelectedSidebarItem(item ui.Element, chosen bool, t *ui.Theme) {
	if !chosen {
		return
	}
	item.Background(design.GraphiteAccentSoft()).
		BorderWidth(0, 0, 0, 2).BorderColor(t.Accent).
		TextColor(t.Text)
}

// serverGroup 是服务器侧栏里的一个公司分组。
type serverGroup struct {
	title   string          // 分组标题（公司名、「未填公司」或「搜索结果」）
	servers []domain.Server // 组内服务器，保持清单顺序
}

// noCompany 是所属公司为空时的分组标题。
const noCompany = "未填公司"

// sidebarSelection 返回侧边栏应高亮的项：当前项目对应的概览路径、服务器页路径
// 或账号详情路径。
func (a *App) sidebarSelection() string {
	if id := a.currentProjectID(); id != "" {
		return projectRoute(id, tabNames[0])
	}
	if id := a.currentServerID(); id != "" {
		return serverRoute(id)
	}
	if id := a.currentAccountID(); id != "" {
		return accountRoute(id)
	}
	if id := a.currentBookmarkID(); id != "" {
		return bookmarkRoute(id)
	}
	if a.currentModule() == moduleBookmarks {
		return bookmarkViewRoute(a.bookmarkCtl.List.View)
	}
	return ""
}

// openSidebarPath 处理侧边栏选择：项目路径交给导航，服务器与账号路径直接入栈。
// 书签分类（bookmarkCategoryPrefix 前缀）在本机切换筛选，其余书签视图直接入栈。
func (a *App) openSidebarPath(path string) {
	if strings.HasPrefix(path, "/p/") {
		id, _, _ := strings.Cut(strings.TrimPrefix(path, "/p/"), "/")
		a.openProject(id)
		return
	}
	if strings.HasPrefix(path, bookmarkCategoryPrefix) {
		a.selectBookmarkCategory(strings.TrimPrefix(path, bookmarkCategoryPrefix))
		return
	}
	if strings.HasPrefix(path, "/s/") || strings.HasPrefix(path, pathAccounts) || strings.HasPrefix(path, "/b/") {
		a.router.Push(path)
		a.invalidate()
	}
}
