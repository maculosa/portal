// 文件：sidebarproject.go
// 功能：项目侧栏：分组列表、项目卡片、右键菜单与拖拽入口。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"slices"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// projectSidebar 构建项目模块侧栏：搜索框、置顶区与标签分组、底部「添加项目」。
func (a *App) projectSidebar(c *ui.Context) {
	sidebarShell(c).Children(func() {
		search := ui.TextInput(c, &a.navCtl.Project).Placeholder("搜索项目").Label("搜索项目")
		a.takeSidebarSearchFocus(search)

		selected := a.sidebarSelection()
		var list *ui.Element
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
				for _, p := range pinned { // 置顶区：平铺在整个列表最前（不带分组标题）
					a.sidebarItem(c, p, duplicated[p.Name])
				}
				a.projectGroupList(c, groups, duplicated)
			})
		})
		if list.Grow(1).Radius(sidebarListRadius).Label("导航").Changed() {
			a.openSidebarPath(selected)
		}

		if a.iconButton(c, buttonSpec{
			icon: plusIcon, text: "添加项目", meaning: "选择一个本地文件夹作为项目", primary: true,
		}).Clicked() {
			a.AddProjectByPicker()
		}
	})
}

// projectGroupList 渲染项目分组：搜索态平铺为「搜索结果」（始终展开）；
// 平时分组都显示标题（可折叠），只有「未分组」的孤项拆出来平铺——
// 标签是用户显式设置的分类，哪怕只有一个项目也应看得见；
// 「未分组」不是分类，不值得为单个项目显示一个孤零零的标题。
func (a *App) projectGroupList(c *ui.Context, groups []group, duplicated map[string]bool) {
	if strings.TrimSpace(a.navCtl.Project) != "" {
		for _, g := range groups { // 搜索时只有「搜索结果」一组
			ui.SidebarSection(c, g.title, nil, func() {
				for _, p := range g.projects {
					a.sidebarItem(c, p, duplicated[p.Name])
				}
			})
		}
		return
	}
	var singles []domain.Project
	for _, g := range groups {
		if len(g.projects) == 1 && g.title == unowned {
			singles = append(singles, g.projects[0])
			continue
		}
		a.projectGroupSection(c, g, duplicated)
	}
	for _, p := range singles {
		a.sidebarItem(c, p, duplicated[p.Name])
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
	before := !a.navCtl.Collapsed(g.title)
	open := before
	ui.SidebarSection(c, g.title, &open, func() {
		for _, p := range g.projects {
			a.sidebarItem(c, p, duplicated[p.Name])
		}
	})
	if open != before {
		a.navCtl.SetCollapsed(g.title, !open)
	}
}

// sidebarItem 构建一个项目项；已探测出目录失效的项目带「!」标记；
// duplicate 为真（同名项目）时在其下方补一行父目录名，便于区分。
// 两行做法与服务器侧栏卡片一致：保留行布局 + Wrap()，第二行整宽自然换行。
// 项目项带右键菜单（打开三件套 / 复制路径 / 置顶 / 移除）与同组拖拽排序；
// 置顶且未选中的项铺强调色淡底做区隔。
func (a *App) sidebarItem(c *ui.Context, p domain.Project, duplicate bool) {
	t := c.Theme()
	item := ui.SidebarItem(c, projectRoute(p.ID, tabNames[0]), nil, p.Name)
	item.MinHeight(design.RowComfortable) // 侧栏普通行：与账号项同一档行高
	widget.FocusRing(item, design.RadiusMD)
	if duplicate {
		item.Wrap().GapY(4)
	}
	chosen := a.sidebarSelection() == projectRoute(p.ID, tabNames[0])
	if bg := pinnedCardBackground(t, !p.PinnedAt.IsZero(), chosen); bg != ui.Transparent {
		item.Background(bg)
	}
	if info, found, _ := a.probeCtl.State(p.ID); found && !info.PathExists {
		item.Children(func() { ui.Badge(c, "!") })
	}
	if duplicate {
		item.Children(func() {
			ui.Row(c).WidthPercent(100).Children(func() {
				ui.Text(c, parentDirName(p.Path)).FontSize(design.FontCaption).TextColor(t.TextMuted).SingleLine()
			})
		})
	}
	item.ContextMenu(func(m *ui.Menu) { a.projectMenu(c, m, p) })
	a.projectCardDrag(item, p)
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
func (a *App) projectCardDrag(item *ui.Element, p domain.Project) {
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
