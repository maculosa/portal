package shell

import (
	"path/filepath"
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

// sidebarShell 构建模块侧栏的共用外壳：底色比模块栏亮一档、比内容深一档，
// 右侧 1px 分隔线与内容区分开。
func sidebarShell(c *ui.Context) *ui.Element {
	t := c.Theme()
	return ui.Column(c).Width(sidebarWidth).Padding(12).Gap(10).
		Background(t.Surface).BorderWidth(0, 1, 0, 0).BorderColor(t.Border).Shrink(0)
}

// projectSidebar 构建项目模块侧栏：搜索框、项目列表与底部「添加项目」。
func (a *App) projectSidebar(c *ui.Context) {
	t := c.Theme()
	sidebarShell(c).Children(func() {
		ui.TextInput(c, &a.query).Placeholder("搜索项目").Label("搜索项目")

		selected := a.sidebarSelection()
		if ui.Sidebar(c, &selected, func() {
			groups := a.projectGroups()
			if len(groups) == 0 {
				ui.Text(c, "没有匹配的项目").FontSize(12).TextColor(t.TextMuted).Padding(4, 8)
				return
			}
			a.projectGroupList(c, groups)
		}).Grow(1).Label("导航").Changed() {
			a.openSidebarPath(selected)
		}

		if ui.PrimaryButton(c, "添加项目").Clicked() {
			a.AddProjectByPicker()
		}
	})
}

// projectGroupList 渲染项目分组：搜索态平铺为「搜索结果」（始终展开）；
// 平时只有多项目分组显示标题（可折叠），单项目分组拆出来平铺——
// 避免只有一个项目的分组标题把列表变成一排「标题 + 单项」的噪音。
func (a *App) projectGroupList(c *ui.Context, groups []group) {
	duplicated := duplicatedNames(groups)
	if strings.TrimSpace(a.query) != "" {
		for _, g := range groups { // 搜索时只有「搜索结果」一组
			ui.SidebarSection(c, g.title, nil, func() {
				for _, p := range g.projects {
					a.sidebarItem(c, p, duplicated[p.Name])
				}
			})
		}
		return
	}
	var singles []store.Project
	for _, g := range groups {
		if len(g.projects) == 1 {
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
func duplicatedNames(groups []group) map[string]bool {
	counts := map[string]int{}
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
	before := !a.collapsedGroups[g.title]
	open := before
	ui.SidebarSection(c, g.title, &open, func() {
		for _, p := range g.projects {
			a.sidebarItem(c, p, duplicated[p.Name])
		}
	})
	if open != before {
		if open {
			delete(a.collapsedGroups, g.title)
		} else {
			a.collapsedGroups[g.title] = true
		}
	}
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
			groups := a.serverGroups()
			if len(groups) == 0 {
				ui.Text(c, "没有匹配的服务器").FontSize(12).TextColor(t.TextMuted).Padding(4, 8)
				return
			}
			for _, g := range groups {
				ui.SidebarSection(c, g.title, nil, func() {
					for _, srv := range g.servers {
						serverSidebarCard(c, srv)
					}
				})
			}
		}).Grow(1).Label("导航").Changed() {
			a.openSidebarPath(selected)
		}

		if ui.PrimaryButton(c, "＋ 新建服务器").Label("新建服务器").Clicked() {
			a.router.Push(serverNewRoute)
			a.invalidate()
		}
	})
}

// serverSidebarCard 构建服务器列表卡片：第一行名称（超长省略号），
// 第二行是 IP（灰，为空则跳过）与状态（小圆点 + 文字，语义色）。
func serverSidebarCard(c *ui.Context, srv store.Server) {
	t := c.Theme()
	item := ui.SidebarItem(c, serverRoute(srv.ID), nil, srv.Name)
	// 名称占满第一行（框架给它的 Grow），第二行整宽内容换行到下一行：
	// 名称为行内第一个元素，整宽的第二行放不下，自然换行。
	item.Wrap().GapY(4)
	item.Children(func() {
		ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
			if host := strings.TrimSpace(srv.Host); host != "" {
				ui.Text(c, host).FontSize(11).TextColor(t.TextMuted).SingleLine().Shrink(0)
			}
			status := serverStatusName(srv.Status)
			ui.Text(c, "●").FontSize(8).TextColor(serverStatusColor(t, status)).Shrink(0)
			ui.Text(c, status).FontSize(11).TextColor(serverStatusColor(t, status)).SingleLine().Shrink(0)
		})
	})
}

// serverGroup 是服务器侧栏里的一个公司分组。
type serverGroup struct {
	title   string         // 分组标题（公司名、「未填公司」或「搜索结果」）
	servers []store.Server // 组内服务器，保持清单顺序
}

// noCompany 是所属公司为空时的分组标题。
const noCompany = "未填公司"

// serverGroups 返回按公司分组的服务器：有搜索词时平铺为「搜索结果」一组；
// 否则按所属公司分组（公司名排序，「未填公司」固定最后）——与项目按标签分组同一做法。
func (a *App) serverGroups() []serverGroup {
	matched := a.matchedServers()
	if len(matched) == 0 {
		return nil
	}
	if strings.TrimSpace(a.serverQuery) != "" {
		return []serverGroup{{title: "搜索结果", servers: matched}}
	}
	byCompany := map[string][]store.Server{}
	for _, srv := range matched {
		company := strings.TrimSpace(srv.Company)
		if company == "" {
			company = noCompany
		}
		byCompany[company] = append(byCompany[company], srv)
	}
	titles := make([]string, 0, len(byCompany))
	for title := range byCompany {
		titles = append(titles, title)
	}
	sort.Strings(titles)
	if i := slices.Index(titles, noCompany); i >= 0 {
		titles = append(slices.Delete(titles, i, i+1), noCompany)
	}
	groups := make([]serverGroup, 0, len(titles))
	for _, title := range titles {
		groups = append(groups, serverGroup{title: title, servers: byCompany[title]})
	}
	return groups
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

// sidebarItem 构建一个项目项；已探测出目录失效的项目带「!」标记；
// duplicate 为真（同名项目）时在其下方补一行父目录名，便于区分。
// 两行做法与服务器侧栏卡片一致：保留行布局 + Wrap()，第二行整宽自然换行。
func (a *App) sidebarItem(c *ui.Context, p store.Project, duplicate bool) {
	item := ui.SidebarItem(c, projectRoute(p.ID, tabNames[0]), nil, p.Name)
	if duplicate {
		item.Wrap().GapY(4)
	}
	if info, found, _ := a.probeState(p.ID); found && !info.PathExists {
		item.Children(func() { ui.Badge(c, "!") })
	}
	if duplicate {
		item.Children(func() {
			ui.Row(c).WidthPercent(100).Children(func() {
				ui.Text(c, parentDirName(p.Path)).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine()
			})
		})
	}
}

// parentDirName 返回项目路径的父目录名，用于同名项目在侧栏的区分。
func parentDirName(path string) string {
	return filepath.Base(filepath.Dir(path))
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
