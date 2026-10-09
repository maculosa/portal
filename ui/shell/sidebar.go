package shell

import (
	"slices"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"portal/store"
)

// untagged 是无标签项目所在分组的标题。
const untagged = "未分组"

// group 是侧边栏里的一个项目分组。
type group struct {
	title    string          // 分组标题（标签名、「未分组」或「搜索结果」）
	projects []store.Project // 组内项目，保持清单顺序
}

// sidebar 构建左侧栏：搜索框、按标签分组的项目列表、全局服务器分区，以及底部的添加按钮。
func (a *App) sidebar(c *ui.Context) {
	t := c.Theme()
	side := ui.Column(c).Width(sidebarWidth).Padding(12).Gap(10).Background(t.Surface).Shrink(0)
	side.Children(func() {
		ui.TextInput(c, &a.query).Placeholder("搜索项目").Label("搜索项目")

		selected := a.sidebarSelection()
		if ui.Sidebar(c, &selected, func() {
			groups := a.projectGroups()
			if len(groups) == 0 {
				ui.Text(c, "没有匹配的项目").FontSize(12).TextColor(t.TextMuted).Padding(4, 8)
			}
			for _, g := range groups {
				ui.SidebarSection(c, g.title, nil, func() {
					for _, p := range g.projects {
						a.sidebarItem(c, p)
					}
				})
			}
			a.sidebarServers(c)
		}).Grow(1).Label("导航").Changed() {
			a.openSidebarPath(selected)
		}

		if ui.PrimaryButton(c, "添加项目").Clicked() {
			a.AddProjectByPicker()
		}
	})
}

// sidebarServers 构建「服务器」分区：全局库里的全部服务器与新建入口。
func (a *App) sidebarServers(c *ui.Context) {
	ui.SidebarSection(c, "服务器", nil, func() {
		for _, srv := range a.store.Servers() {
			ui.SidebarItem(c, serverRoute(srv.ID), nil, srv.Name)
		}
		ui.SidebarItem(c, serverNewRoute, nil, "＋ 新建服务器")
	})
}

// sidebarItem 构建一个项目项；已探测出目录失效的项目带「!」标记。
func (a *App) sidebarItem(c *ui.Context, p store.Project) {
	item := ui.SidebarItem(c, projectRoute(p.ID, tabNames[0]), nil, p.Name)
	if info, found, _ := a.probeState(p.ID); found && !info.PathExists {
		item.Children(func() { ui.Badge(c, "!") })
	}
}

// sidebarSelection 返回侧边栏应高亮的项：当前项目对应的概览路径，或服务器页路径。
func (a *App) sidebarSelection() string {
	if id := a.currentProjectID(); id != "" {
		return projectRoute(id, tabNames[0])
	}
	if id := a.currentServerID(); id != "" {
		return serverRoute(id)
	}
	return ""
}

// openSidebarPath 处理侧边栏选择：项目路径交给导航，服务器路径直接入栈。
func (a *App) openSidebarPath(path string) {
	if strings.HasPrefix(path, "/p/") {
		id, _, _ := strings.Cut(strings.TrimPrefix(path, "/p/"), "/")
		a.openProject(id)
		return
	}
	if strings.HasPrefix(path, "/s/") {
		a.router.Push(path)
		a.invalidate()
	}
}

// projectGroups 返回按标签分组的项目列表。
// 有搜索词时平铺为「搜索结果」一组；否则按项目的第一个标签分组，无标签归入「未分组」。
func (a *App) projectGroups() []group {
	query := strings.ToLower(strings.TrimSpace(a.query))
	var matched []store.Project
	for _, p := range a.store.Projects() {
		if query == "" || matchesQuery(p, query) {
			matched = append(matched, p)
		}
	}
	if len(matched) == 0 {
		return nil
	}
	if query != "" {
		return []group{{title: "搜索结果", projects: matched}}
	}

	byTag := make(map[string][]store.Project)
	for _, p := range matched {
		tag := untagged
		if len(p.Tags) > 0 {
			tag = p.Tags[0]
		}
		byTag[tag] = append(byTag[tag], p)
	}
	titles := make([]string, 0, len(byTag))
	for tag := range byTag {
		titles = append(titles, tag)
	}
	sort.Strings(titles)
	// 「未分组」固定排在最后。
	if i := slices.Index(titles, untagged); i >= 0 {
		titles = append(slices.Delete(titles, i, i+1), untagged)
	}
	groups := make([]group, 0, len(titles))
	for _, tag := range titles {
		groups = append(groups, group{title: tag, projects: byTag[tag]})
	}
	return groups
}

// matchesQuery 判断项目是否命中搜索词（名称或路径，大小写不敏感）。
func matchesQuery(p store.Project, query string) bool {
	return strings.Contains(strings.ToLower(p.Name), query) ||
		strings.Contains(strings.ToLower(p.Path), query)
}
