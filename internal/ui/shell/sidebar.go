// 文件：sidebar.go
// 功能：模块侧栏骨架：分派、宽度、搜索聚焦与当前选中项。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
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
	defer func() { a.sidebarSearchFocus = false }()
	switch a.currentModule() {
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
func (a *App) takeSidebarSearchFocus(input *ui.Element) {
	if !a.sidebarSearchFocus || input == nil {
		return
	}
	input.Focus()
	a.sidebarSearchFocus = false
}

// sidebarPaneWidth 返回设置里保存的模块侧栏宽度，未设置时用默认值。
func sidebarPaneWidth(s *storage.Store) float32 {
	if w := s.Settings().SidebarWidth; w > 0 {
		return w
	}
	return defaultSidebarWidth
}

// 侧栏留白与列表底圆角：列表底嵌在卡片里，圆角要按「卡片圆角 - 这层留白」收缩，
// 两圈圆角才同心；留白与内容区其他卡片的内边距一致。
const (
	sidebarPadding    float32 = design.SpaceMD
	sidebarListRadius float32 = widget.GlassPaneRadius - sidebarPadding
)

// sidebarShell 构建模块侧栏的外壳：它不再是独立的悬浮面板，而是合并卡片里分栏线左侧那一栏。
// 宽度由 sideSplit 给出（可拖动调整），这里只填充分栏、留出与内容区一致的呼吸感；
// 底色交给列表自己的 Surface，卡片底 + 一层列表底，比再叠一层弱底色更干净。
// 列表底色必须自带圆角（见 sidebarListRadius），否则会像在卡片里贴了一张方纸。
func sidebarShell(c *ui.Context) *ui.Element {
	return ui.Column(c).Fill().Padding(sidebarPadding).Gap(10)
}

// sidebarSubtext 给侧栏卡片的次要行上色：选中项现在是中性选中底，
// 次要信息仍用给定的灰色 / 语义色，不必再为蓝底反白让路。
func sidebarSubtext(chosen bool, text *ui.Element, secondary ui.Color) {
	text.TextColor(secondary)
}

// serverGroup 是服务器侧栏里的一个公司分组。
type serverGroup struct {
	title   string          // 分组标题（公司名、「未填公司」或「搜索结果」）
	servers []domain.Server // 组内服务器，保持清单顺序
}

// noCompany 是所属公司为空时的分组标题。
const noCompany = "未填公司"

// parentDirName 返回项目路径的父目录名，用于同名项目在侧栏的区分。
func parentDirName(path string) string {
	return filepath.Base(filepath.Dir(path))
}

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
	return ""
}

// openSidebarPath 处理侧边栏选择：项目路径交给导航，服务器与账号路径直接入栈。
func (a *App) openSidebarPath(path string) {
	if strings.HasPrefix(path, "/p/") {
		id, _, _ := strings.Cut(strings.TrimPrefix(path, "/p/"), "/")
		a.openProject(id)
		return
	}
	if strings.HasPrefix(path, "/s/") || strings.HasPrefix(path, pathAccounts) {
		a.router.Push(path)
		a.invalidate()
	}
}
