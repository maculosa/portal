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
	defer a.navCtl.ClearSearchFocus()
	if a.router.Path() == pathHelp {
		a.helpSidebar(c)
		return
	}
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

// 侧栏留白与列表底圆角：列表底嵌在卡片里，圆角要按「卡片圆角 - 这层留白」收缩，
// 两圈圆角才同心；留白与内容区其他卡片的内边距一致。顶部留 14 给标题行、左右 12
// 给搜索框与列表项，对齐原型的 .sidebar。
const (
	sidebarPadding    float32 = design.SpaceMD
	sidebarListRadius float32 = widget.GlassPaneRadius - sidebarPadding
	sidebarPadTop     float32 = 14
)

// sidebarShell 构建模块侧栏的外壳：它不再是独立的悬浮面板，而是合并卡片里分栏线左侧那一栏。
// 宽度由 sideSplit 给出（可拖动调整），这里只填充分栏、留出与内容区一致的呼吸感；
// 底色交给列表自己的 Surface，卡片底 + 一层列表底，比再叠一层弱底色更干净。
// 列表底色必须自带圆角（见 sidebarListRadius），否则会像在卡片里贴了一张方纸。
func sidebarShell(c *ui.Context) ui.Element {
	return ui.Column(c).Fill().Padding(sidebarPadTop, sidebarPadding, sidebarPadding, sidebarPadding).Gap(design.SpaceSM)
}

// sidebarHeader 构建侧栏标题行：模块名 + 两位计数 + 右侧动作（一般是「+」）。
// 原型 .side-head 把计数紧跟在标题后面，用小号等宽字。
//
// 参数：
//   - c：当前帧上下文；
//   - title：模块名；
//   - count：计数（负数表示不显示）；
//   - actions：右侧动作的构建函数。
func sidebarHeader(c *ui.Context, title string, count int, actions func()) {
	t := c.Theme()
	ui.Row(c).FillWidth().Height(design.SidebarHeadHeight).AlignItems(ui.Center).Gap(design.SpaceXS).Children(func() {
		ui.Text(c, title).FontSize(design.FontBody).FontWeight(600).TextColor(t.Text)
		if count >= 0 {
			ui.Textf(c, "%02d", count).FontSize(design.FontMicro).FontWeight(500).
				TextColor(design.GraphiteText3())
		}
		ui.Spacer(c)
		if actions != nil {
			actions()
		}
	})
}

// sidebarSectionHeader 构建分组标题：可点击折叠，右侧是两位计数。
// 原型 .side-group 的标签是 10px / 600 / text3，上间距 11、下方 5。
//
// 参数：
//   - c：当前帧上下文；
//   - title：分组标题；
//   - count：组内条目数；
//   - open：折叠状态指针，nil 表示不可折叠。
func sidebarSectionHeader(c *ui.Context, title string, count int, open *bool) {
	head := ui.ButtonBase(c).FillWidth().Height(design.SidebarGroupHeight).
		AlignItems(ui.Center).Gap(design.SpaceSM).Padding(0, design.SpaceSM).
		Radius(design.RadiusMD).Label(title)
	if head.Hovered() {
		head.Background(design.GraphiteRaised())
	}
	head.Children(func() {
		ui.Text(c, title).FontSize(design.SidebarGroupFont).FontWeight(600).
			TextColor(design.GraphiteText3()).LetterSpacing(0.4).SingleLine()
		ui.Spacer(c)
		ui.Textf(c, "%02d", count).FontSize(design.FontMicro).FontWeight(500).
			TextColor(design.GraphiteDisabled())
	})
	if open != nil && head.Clicked() {
		*open = !*open
	}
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
