// 文件：sidebarproject.go
// 功能：项目侧栏：分组列表、项目卡片、右键菜单与拖拽入口。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"

	"cc.banmao.portal/portal/internal/domain"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// projectSidebar 构建项目模块侧栏：标题与计数、搜索框、置顶区与标签分组，
// 底部是项目数与运行中任务数的小结。结构对齐 Graphite 原型。
func (a *App) projectSidebar(c *ui.Context) {
	projects := a.store.Projects()
	widget.SidebarShell(c).Children(func() {
		// 标题行：项目 + 两位计数 + 添加按钮。
		widget.SidebarHeader(c, "项目", len(projects), func() {
			if a.iconOnlyButton(c, plusIcon, "", "添加项目", "选择一个本地文件夹作为项目").Clicked() {
				a.AddProjectByPicker()
			}
		})

		// 搜索行：内凹槽里是放大镜、输入框与快捷键提示。
		a.sidebarSearchField(c, &a.navCtl.Project, "搜索项目", "⌘F")

		selected := a.sidebarSelection()
		var list ui.Element
		widget.WithNeutralSelection(c, func() {
			list = ui.Sidebar(c, &selected, func() {
				if len(a.store.Projects()) == 0 {
					// 空态自己带主按钮：此时底部的「添加项目」不再重复渲染。
					widget.EmptyState(c, widget.EmptyOptions{
						Title:   "还没有项目",
						Detail:  "把" + dock.FileManagerName() + "里的文件夹拖进窗口，或点下面的按钮选择目录。",
						Primary: widget.StateAction{Label: "选择文件夹", OnClick: a.AddProjectByPicker},
						Compact: true,
					})
					return
				}
				pinned, groups := a.projectDisplay()
				if len(pinned) == 0 && len(groups) == 0 {
					widget.EmptyState(c, widget.EmptyOptions{
						Title:   "没有匹配的项目",
						Detail:  "换个关键词试试。",
						Compact: true,
					})
					return
				}
				duplicated := duplicatedNames(pinned, groups)
				if len(pinned) > 0 { // 置顶区：分组标题 + “_”计数，可折叠
					open := !a.navCtl.Collapsed("置顶")
					widget.SidebarSectionHeader(c, "置顶", len(pinned), &open)
					a.navCtl.SetCollapsed("置顶", !open)
					if open {
						for _, p := range pinned {
							a.sidebarItem(c, p, duplicated[p.Name])
						}
					}
				}
				a.projectGroupList(c, groups, duplicated)
			})
		})
		if list.Background(design.GraphiteBase()).Grow(1).Radius(widget.SidebarListRadius).Label("导航").Changed() {
			a.openSidebarPath(selected)
		}

		// 底部小结：项目总数与正在运行的任务数，右侧标出命令面板快捷键。
		summary := fmt.Sprintf("%d 个项目", len(projects))
		if n := a.taskCtl.RunningTotal(); n > 0 {
			summary += fmt.Sprintf(" · %d 个运行中", n)
		}
		ui.Row(c).FillWidth().Height(design.SidebarFootHeight).AlignItems(ui.Center).
			Padding(0, design.SpaceXS).BorderWidth(1, 0, 0, 0).BorderColor(design.GraphiteLine()).Children(func() {
			ui.Text(c, summary).FontSize(design.FontCaption).TextColor(design.GraphiteText3()).
				SingleLine().Ellipsis("…")
			ui.Spacer(c)
			ui.Text(c, "⌘K").FontSize(design.FontCaption).TextColor(design.GraphiteDisabled()).Shrink(0)
		})
	})
}

// projectGroupList 渲染项目分组：搜索态平铺为「搜索结果」（始终展开）；
// 平时分组都显示标题（可折叠），只有「未分组」的孤项拆出来平铺——
// 标签是用户显式设置的分类，哪怕只有一个项目也应看得见；
// 「未分组」不是分类，不值得为单个项目显示一个孤零零的标题。
func (a *App) projectGroupList(c *ui.Context, groups []group, duplicated map[string]bool) {
	if strings.TrimSpace(a.navCtl.Project) != "" {
		for _, g := range groups { // 搜索时只有「搜索结果」一组
			widget.SidebarSectionHeader(c, g.title, len(g.projects), nil)
			for _, p := range g.projects {
				a.sidebarItem(c, p, duplicated[p.Name])
			}
		}
		return
	}
	for _, g := range groups {
		if g.title == unowned && len(g.projects) == 1 {
			a.sidebarItem(c, g.projects[0], duplicated[g.projects[0].Name])
			continue
		}
		a.projectGroupSection(c, g, duplicated)
	}
}

// duplicatedNames 返回出现多次的项目名集合：同名项目在侧栏补一行父目录名以便区分。
// 置顶区与各归属组一起统计，跨区同名也能区分。
func duplicatedNames(pinned []domain.Project, groups []group) map[string]bool {
	counts := map[string]int{}
	for _, p := range pinned {
		counts[p.Name]++
	}
	for _, g := range groups {
		for _, p := range g.projects {
			counts[p.Name]++
		}
	}
	out := map[string]bool{}
	for name, n := range counts {
		if n > 1 {
			out[name] = true
		}
	}
	return out
}

// projectGroupSection 渲染一个可折叠的项目分组；折叠状态记在 App 的会话级 map 里，
// open 指针每帧由 map 推出，点击翻转后在帧末写回。
func (a *App) projectGroupSection(c *ui.Context, g group, duplicated map[string]bool) {
	open := !a.navCtl.Collapsed(g.title)
	widget.SidebarSectionHeader(c, g.title, len(g.projects), &open)
	a.navCtl.SetCollapsed(g.title, !open)
	if !open {
		return
	}
	for _, p := range g.projects {
		a.sidebarItem(c, p, duplicated[p.Name])
	}
}

// sidebarItem 构建一个项目项：第一行是状态圆点与项目名，第二行是缩短后的路径
// 与右侧分支名。路径前的小圆点表示目录是否仍然存在，选中项铺柔和强调底并在左侧
// 画 2px 强调条。项目项带右键菜单与同组拖拽排序。
func (a *App) sidebarItem(c *ui.Context, p domain.Project, _ bool) {
	t := c.Theme()
	route := projectRoute(p.ID, tabNames[0])
	chosen := a.sidebarSelection() == route
	item := ui.SidebarItem(c, route, nil, "")
	item.Label(p.Name).Tooltip(p.Path)
	// SidebarItem 自带一个 label 文本；这里传空串，但空文本仍占一行行高。
	// 不启用 Wrap，空 label 就不会独占第一行、把下面的两行内容顶下去；
	// Gap 归零避免空 label 与内容之间留下多余的水平间距。
	item.MinHeight(design.SidebarRowHeight).Gap(0).Padding(design.SpaceXS, design.SpaceSM)
	widget.FocusRing(item, design.RadiusMD)
	styleSelectedSidebarItem(item, chosen, t)
	if bg := pinnedCardBackground(t, !p.PinnedAt.IsZero(), chosen); bg != ui.Transparent {
		item.Background(bg)
	}
	info, found, _ := a.probeCtl.State(p.ID)
	nameColor := design.GraphiteText2()
	if chosen {
		nameColor = t.Text
	}
	dotColor := design.GraphiteText3()
	switch {
	case found && !info.PathExists:
		dotColor = t.Danger
	case found:
		dotColor = t.Success
	}
	item.Children(func() {
		ui.Column(c).WidthPercent(100).Padding(8, 0).Gap(4).Children(func() {
			// 第一行：状态点 + 名称，分支贴在最右侧（原型 .p-branch）。
			ui.Row(c).FillWidth().Gap(design.SpaceSM).Children(func() {
				ui.Box(c).Size(6, 6).Radius(3).Shrink(0).Background(dotColor)
				ui.Text(c, p.Name).FontSize(12.5).FontWeight(500).TextColor(nameColor).
					SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
				if found && info.IsGit && info.Branch != "" {
					ui.Text(c, info.Branch).FontSize(design.FontMicro).TextColor(design.GraphiteDisabled()).
						SingleLine().Shrink(0)
				}
			})
			// 第二行：缩短后的路径（原型 .p-meta）；目录失效时前置感叹号。
			pathRow := ui.Row(c).FillWidth().Gap(design.SpaceXXS).AlignItems(ui.Center)
			pathRow.Children(func() {
				if found && !info.PathExists {
					ui.Text(c, "!").FontSize(design.FontMicro).FontWeight(600).
						TextColor(t.Danger).Shrink(0)
				}
				ui.Text(c, shortenProjectPath(p.Path)).FontSize(design.FontMicro).
					TextColor(design.GraphiteText3()).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			})
		})
	})
	item.ContextMenu(func(m *ui.Menu) { a.projectMenu(c, m, p) })
	a.projectCardDrag(item, p)
}

// shortenProjectPath 把项目路径的主目录前缀替换成 ~，避免侧栏被长路径撑开。
func shortenProjectPath(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if path == home {
		return "~"
	}
	if strings.HasPrefix(path, home+string('/')) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}

// projectMenu 构建项目项的右键菜单：菜单项与项目模块快捷键一一对应
// （在文件管理器中显示、在终端中打开、用编辑器打开、复制路径、置顶 / 取消置顶、从清单中移除；
// 键位见 keymap.go，可在设置里自定义）。
func (a *App) projectMenu(c *ui.Context, m *ui.Menu, p domain.Project) {
	if m.Item(dock.RevealInFileManagerLabel()).Shortcut(a.menuShortcut(actProjectFinder)).Chosen() {
		a.openIn(dock.KindFinder, p.Path)
	}
	if m.Item("在终端中打开").Shortcut(a.menuShortcut(actProjectTerminal)).Chosen() {
		a.openIn(dock.KindTerminal, p.Path)
	}
	if m.Item("用编辑器打开").Shortcut(a.menuShortcut(actProjectEditor)).Chosen() {
		a.openIn(dock.KindEditor, p.Path)
	}
	if m.Item("复制路径").Shortcut(a.menuShortcut(actProjectCopyPath)).Chosen() {
		a.copyProjectPath(c, p)
	}
	m.Separator()
	pinLabel := "置顶"
	if !p.PinnedAt.IsZero() {
		pinLabel = "取消置顶"
	}
	if m.Item(pinLabel).Shortcut(a.menuShortcut(actProjectPin)).Chosen() {
		a.toggleProjectPin(p.ID)
	}
	m.Separator()
	if m.Item("从清单中移除").Shortcut(a.menuShortcut(actProjectRemove)).Chosen() {
		a.askRemove(&p)
	}
}

// copyProjectPath 把项目路径写入剪贴板并提示。
func (a *App) copyProjectPath(c *ui.Context, p domain.Project) {
	c.WriteClipboard(p.Path)
	a.notifySuccess("「" + p.Name + "」的路径已复制到剪贴板")
}

// toggleProjectPin 切换项目的置顶状态并提示；置顶会把它排到列表最前（置顶区首位）。
//
// 名字先取好：PinProject 会把项目移到清单最前，清单一变 ByID 拿到的指针就失效了。
func (a *App) toggleProjectPin(id string) {
	p, ok := a.store.ByID(id)
	if !ok {
		return
	}
	name, pinned := p.Name, !p.PinnedAt.IsZero()
	if !pinned {
		if a.store.PinProject(id) {
			a.persist()
			a.notifySuccess("已置顶：" + name)
		}
		return
	}
	if a.store.UnpinProject(id) {
		a.persist()
		a.notifySuccess("已取消置顶：" + name)
	}
}

// projectCardDrag 给项目卡片挂拖拽排序：同组内落到别的卡片上换位置。
// 跨组 / 跨置顶段（含与置顶项互拖）无效；搜索过滤时完全不挂；
// 拖到列表空白不生效（项目的「段」是标签组，组末有明确的卡片落点）。
func (a *App) projectCardDrag(item ui.Element, p domain.Project) {
	if strings.TrimSpace(a.navCtl.Project) != "" {
		return
	}
	item.Drag(p.ID)
	if dragged, ok := ui.Drop[string](item); ok {
		a.moveProjectTo(dragged, p.ID)
	}
}

// projectDisplay 返回项目侧栏的显示内容：置顶区（平铺在最前）与归属分组。
// 置顶的排在置顶区（库内顺序）；平时它们从归属组里摘出来，搜索时并入
// 「搜索结果」一组并排在最前。
func (a *App) projectDisplay() (pinned []domain.Project, groups []group) {
	query := strings.ToLower(strings.TrimSpace(a.navCtl.Project))
	var matched []domain.Project
	for _, p := range a.store.Projects() {
		if query == "" || matchesQuery(p, query) {
			matched = append(matched, p)
		}
	}
	if len(matched) == 0 {
		return nil, nil
	}
	var rest []domain.Project
	for _, p := range matched {
		if p.PinnedAt.IsZero() {
			rest = append(rest, p)
		} else {
			pinned = append(pinned, p)
		}
	}
	if query != "" {
		// 搜索态平铺为一组：置顶的仍在最前（库内顺序）。
		return nil, []group{{title: "搜索结果", projects: append(slices.Clone(pinned), rest...)}}
	}
	return pinned, groupByOwner(rest)
}

// groupByOwner 把项目按归属分组：归属名排序，「未归属」固定排在最后；
// 组内保持传入顺序（即库内顺序）。
func groupByOwner(projects []domain.Project) []group {
	byOwner := make(map[string][]domain.Project)
	for _, p := range projects {
		owner := projectOwner(p)
		byOwner[owner] = append(byOwner[owner], p)
	}
	titles := make([]string, 0, len(byOwner))
	for owner := range byOwner {
		titles = append(titles, owner)
	}
	sort.Strings(titles)
	if i := slices.Index(titles, unowned); i >= 0 {
		titles = append(slices.Delete(titles, i, i+1), unowned)
	}
	groups := make([]group, 0, len(titles))
	for _, owner := range titles {
		groups = append(groups, group{title: owner, projects: byOwner[owner]})
	}
	return groups
}

// projectOwner 返回项目分组用的归属；没有归属时归入「未归属」。
func projectOwner(p domain.Project) string {
	if strings.TrimSpace(p.Owner) != "" {
		return p.Owner
	}
	return unowned
}

// matchesQuery 判断项目是否命中搜索词（名称 / 路径 / 归属 / 标签，大小写不敏感）。
func matchesQuery(p domain.Project, query string) bool {
	if strings.Contains(strings.ToLower(p.Name), query) ||
		strings.Contains(strings.ToLower(p.Path), query) ||
		strings.Contains(strings.ToLower(p.Owner), query) {
		return true
	}
	for _, tag := range p.Tags {
		if strings.Contains(strings.ToLower(tag), query) {
			return true
		}
	}
	return false
}
