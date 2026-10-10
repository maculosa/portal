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

// sidebar 构建模块侧栏：按当前模块分派到项目列表或服务器列表。
func (a *App) sidebar(c *ui.Context) {
	if a.currentModule() == moduleServers {
		a.serverSidebar(c)
		return
	}
	a.projectSidebar(c)
}

// sidebarShell 构建模块侧栏的共用外壳：与图标栏同底色、同宽度与内边距。
func sidebarShell(c *ui.Context) *ui.Element {
	return ui.Column(c).Width(sidebarWidth).Padding(12).Gap(10).
		Background(c.Theme().Surface).Shrink(0)
}

// projectSidebar 构建项目模块侧栏：搜索框、按标签分组的项目列表与底部「添加项目」。
func (a *App) projectSidebar(c *ui.Context) {
	t := c.Theme()
	sidebarShell(c).Children(func() {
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
		}).Grow(1).Label("导航").Changed() {
			a.openSidebarPath(selected)
		}

		if ui.PrimaryButton(c, "添加项目").Clicked() {
			a.AddProjectByPicker()
		}
	})
}

// serverSidebar 构建服务器模块侧栏：搜索框、服务器列表与底部「＋ 新建服务器」。
func (a *App) serverSidebar(c *ui.Context) {
	t := c.Theme()
	sidebarShell(c).Children(func() {
		ui.TextInput(c, &a.serverQuery).Placeholder("搜索服务器").Label("搜索服务器")

		selected := a.sidebarSelection()
		if ui.Sidebar(c, &selected, func() {
			if len(a.store.Servers()) == 0 {
				ui.Text(c, "还没有服务器，点下方新建").FontSize(12).TextColor(t.TextMuted).Padding(4, 8)
				return
			}
			servers := a.matchedServers()
			if len(servers) == 0 {
				ui.Text(c, "没有匹配的服务器").FontSize(12).TextColor(t.TextMuted).Padding(4, 8)
				return
			}
			ui.SidebarSection(c, "服务器", nil, func() {
				for _, srv := range servers {
					a.serverSidebarItem(c, srv)
				}
			})
		}).Grow(1).Label("导航").Changed() {
			a.openSidebarPath(selected)
		}

		if ui.PrimaryButton(c, "＋ 新建服务器").Label("新建服务器").Clicked() {
			a.router.Push(serverNewRoute)
			a.invalidate()
		}
	})
}

// serverSidebarItem 构建一个服务器项：名称后跟灰色 IP（Host 为空时不显示）。
func (a *App) serverSidebarItem(c *ui.Context, srv store.Server) {
	item := ui.SidebarItem(c, serverRoute(srv.ID), nil, srv.Name)
	if host := strings.TrimSpace(srv.Host); host != "" {
		item.Children(func() {
			ui.Text(c, host).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Shrink(0)
		})
	}
}

// matchedServers 返回命中搜索词的服务器；匹配 名称 / IP / 公司 / 厂商 / 地区 / 标签
// （大小写不敏感），搜索词为空时返回全部。
func (a *App) matchedServers() []store.Server {
	query := strings.ToLower(strings.TrimSpace(a.serverQuery))
	servers := a.store.Servers()
	if query == "" {
		return servers
	}
	var out []store.Server
	for _, srv := range servers {
		if serverMatches(srv, query) {
			out = append(out, srv)
		}
	}
	return out
}

// serverMatches 报告服务器是否命中（已转小写的）搜索词。
func serverMatches(srv store.Server, query string) bool {
	fields := append([]string{srv.Name, srv.Host, srv.Company, srv.Vendor, srv.Region}, srv.Tags...)
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), query) {
			return true
		}
	}
	return false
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
