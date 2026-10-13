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

// sidebar 构建模块侧栏：按当前模块分派到项目列表、服务器列表或账号列表；
// 设置页通栏显示，不渲染侧栏。
func (a *App) sidebar(c *ui.Context) {
	switch a.currentModule() {
	case moduleSettings:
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
						serverSidebarCard(c, srv, selected == serverRoute(srv.ID))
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

// sidebarSubtext 给侧栏卡片的次要行上色：未选中时用给定的次要色（如灰色、语义色），
// 选中时不上色、继承框架给选中项设的前景色——选中项是强调色底 + AccentText 前景，
// 灰字在蓝底上看不清；侧栏失焦时选中项是灰底，继承的深色前景同样可读。
func sidebarSubtext(chosen bool, text *ui.Element, secondary ui.Color) {
	if !chosen {
		text.TextColor(secondary)
	}
}

// serverSidebarCard 构建服务器列表卡片：第一行名称（超长省略号），
// 第二行是 IP（灰，为空则跳过）与状态（小圆点 + 文字，语义色）；
// 选中时两行都随选中项前景色，次要色只在未选中时使用。
func serverSidebarCard(c *ui.Context, srv store.Server, chosen bool) {
	t := c.Theme()
	item := ui.SidebarItem(c, serverRoute(srv.ID), nil, srv.Name)
	// 名称占满第一行（框架给它的 Grow），第二行整宽内容换行到下一行：
	// 名称为行内第一个元素，整宽的第二行放不下，自然换行。
	item.Wrap().GapY(4)
	item.Children(func() {
		ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
			if host := strings.TrimSpace(srv.Host); host != "" {
				sidebarSubtext(chosen, ui.Text(c, host).FontSize(11).SingleLine().Shrink(0), t.TextMuted)
			}
			status := serverStatusName(srv.Status)
			sidebarSubtext(chosen, ui.Text(c, "●").FontSize(8).Shrink(0), serverStatusColor(t, status))
			sidebarSubtext(chosen, ui.Text(c, status).FontSize(11).SingleLine().Shrink(0), serverStatusColor(t, status))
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

// accountSidebar 构建账号模块侧栏：搜索框、账号列表与底部「＋ 新建账号」。
func (a *App) accountSidebar(c *ui.Context) {
	t := c.Theme()
	sidebarShell(c).Children(func() {
		ui.TextInput(c, &a.accountQuery).Placeholder("搜索账号").Label("搜索账号")

		selected := a.sidebarSelection()
		list := ui.Sidebar(c, &selected, func() {
			if len(a.store.Accounts()) == 0 {
				ui.Text(c, "还没有账号，点下方新建").FontSize(12).TextColor(t.TextMuted).Padding(4, 8)
				return
			}
			accounts := a.matchedAccounts()
			if len(accounts) == 0 {
				ui.Text(c, "没有匹配的账号").FontSize(12).TextColor(t.TextMuted).Padding(4, 8)
				return
			}
			for _, acc := range accounts {
				a.accountSidebarCard(c, acc)
			}
		}).Grow(1).Label("导航")
		// 拖到列表空白（卡片之外）：把账号移到所在段末尾；搜索态不挂（与卡片一致）。
		if strings.TrimSpace(a.accountQuery) == "" {
			if dragged, ok := ui.Drop[string](list); ok {
				a.moveAccountToSectionEnd(dragged)
			}
		}
		if list.Changed() {
			a.openSidebarPath(selected)
		}

		if ui.PrimaryButton(c, "＋ 新建账号 ⌘N").Label("新建账号").Clicked() {
			a.router.Push(accountNewRoute)
			a.invalidate()
		}
	})
}

// accountSidebarCard 构建账号列表卡片：第一行服务名（超长省略号），
// 第二行域名（灰，空显示「未填域名」占位）；做法与服务器卡片一致。
// 卡片带右键菜单：打开域名 / 复制域名 / 编辑 / 置顶 / 删除，菜单项显示对应快捷键；
// 置顶且未选中的卡片铺强调色淡底做区隔。
func (a *App) accountSidebarCard(c *ui.Context, acc store.Account) {
	t := c.Theme()
	item := ui.SidebarItem(c, accountRoute(acc.ID), nil, acc.Name)
	item.Wrap().GapY(4)
	chosen := a.sidebarSelection() == accountRoute(acc.ID)
	if bg := accountCardBackground(t, !acc.PinnedAt.IsZero(), chosen); bg != ui.Transparent {
		item.Background(bg)
	}
	item.Children(func() {
		value, _ := accountValue(acc.URL, "未填域名")
		ui.Row(c).WidthPercent(100).Children(func() {
			sidebarSubtext(chosen, ui.Text(c, value).FontSize(11).SingleLine(), t.TextMuted)
		})
	})
	item.ContextMenu(func(m *ui.Menu) { a.accountMenu(c, m, acc) })
	a.accountCardDrag(item, acc)
}

// accountCardBackground 返回账号卡片的区隔底色：置顶且未选中时铺强调色淡底，
// 其余情况透明（选中态用框架的实色高亮，两种底色不叠加）。
func accountCardBackground(t *ui.Theme, pinned, chosen bool) ui.Color {
	if !pinned || chosen {
		return ui.Transparent
	}
	return t.Accent.Alpha(0.08)
}

// accountCardDrag 给账号卡片挂拖拽排序：按住拖动、落到别的卡片上换位置。
// 不额外画落点指示：框架的拖拽副本（半透明、跟随指针）本身画在最上层，
// 目标卡片会被它盖住，描边或指示条都看不到；副本停在哪就落在哪。
// 搜索过滤时完全不挂（过滤视图里的顺序没有明确语义）。
func (a *App) accountCardDrag(item *ui.Element, acc store.Account) {
	if strings.TrimSpace(a.accountQuery) != "" {
		return
	}
	item.Drag(acc.ID)
	if dragged, ok := ui.Drop[string](item); ok {
		a.moveAccountTo(dragged, acc.ID)
	}
}

// moveAccountTo 处理拖拽落到某张卡片上：把拖拽的账号移到目标账号的位置（同段才生效）。
func (a *App) moveAccountTo(draggedID, targetID string) {
	a.applyAccountOrder(accountMoveOrder(a.store.Accounts(), draggedID, targetID))
}

// moveAccountToSectionEnd 处理拖拽落到列表空白：把账号移到所在段的末尾。
func (a *App) moveAccountToSectionEnd(draggedID string) {
	a.applyAccountOrder(accountMoveToSectionEnd(a.store.Accounts(), draggedID))
}

// applyAccountOrder 把新的显示顺序写回账号库并落盘；nil（无效拖拽）时什么都不做。
func (a *App) applyAccountOrder(ids []string) {
	if ids == nil || !a.store.SetAccountOrder(ids) {
		return
	}
	a.persist()
}

// accountMoveOrder 计算把 draggedID 移到 targetID 位置后的显示顺序。
// 两个账号必须同段（都置顶或都未置顶），跨段、找不到或落到自己身上返回 nil；
// 返回完整的显示顺序，可直接交给 Store.SetAccountOrder 回写。
func accountMoveOrder(accounts []store.Account, draggedID, targetID string) []string {
	display := accountsInListOrder(accounts)
	from, to := accountIndex(display, draggedID), accountIndex(display, targetID)
	if from < 0 || to < 0 || from == to {
		return nil
	}
	if display[from].PinnedAt.IsZero() != display[to].PinnedAt.IsZero() {
		return nil // 跨段拖拽无效：置顶与否仍由菜单 / ⌘P 决定
	}
	return accountIDs(moveAccountInDisplay(display, from, to))
}

// accountMoveToSectionEnd 计算把 draggedID 移到所在段末尾后的显示顺序；
// 找不到账号或已在段末时返回 nil。
func accountMoveToSectionEnd(accounts []store.Account, draggedID string) []string {
	display := accountsInListOrder(accounts)
	from := accountIndex(display, draggedID)
	if from < 0 {
		return nil
	}
	end := len(display) - 1
	if !display[from].PinnedAt.IsZero() {
		// 置顶段的末尾 = 最后一个置顶项（普通段开始前的那一个）。
		for end > 0 && display[end].PinnedAt.IsZero() {
			end--
		}
	}
	if from == end {
		return nil
	}
	return accountIDs(moveAccountInDisplay(display, from, end))
}

// moveAccountInDisplay 返回把下标 from 的元素移动到下标 to 后的新顺序
// （拖拽项占据 to 处元素的位置，其余顺移）。
func moveAccountInDisplay(display []store.Account, from, to int) []store.Account {
	moved := display[from]
	display = slices.Delete(display, from, from+1)
	return slices.Insert(display, to, moved)
}

// accountIndex 返回账号在清单里的下标；找不到返回 -1。
func accountIndex(accounts []store.Account, id string) int {
	return slices.IndexFunc(accounts, func(a store.Account) bool { return a.ID == id })
}

// accountIDs 取出账号清单的 ID 序列。
func accountIDs(accounts []store.Account) []string {
	ids := make([]string, 0, len(accounts))
	for _, acc := range accounts {
		ids = append(ids, acc.ID)
	}
	return ids
}

// matchedAccounts 返回命中搜索词的账号（置顶的在前）；匹配 服务名 / 域名 / 凭据账号 /
// 凭据备注（大小写不敏感），搜索词为空时返回全部。
func (a *App) matchedAccounts() []store.Account {
	query := strings.ToLower(strings.TrimSpace(a.accountQuery))
	accounts := a.store.Accounts()
	if query == "" {
		return accountsInListOrder(accounts)
	}
	var out []store.Account
	for _, acc := range accounts {
		if accountMatches(acc, query) {
			out = append(out, acc)
		}
	}
	return accountsInListOrder(out)
}

// accountsInListOrder 返回账号管理列表的顺序：置顶的在前、普通在后；
// 两段内部都保持库内顺序（即用户拖拽维护的手工顺序，最近置顶靠「置顶时移到库首」体现）。
func accountsInListOrder(accounts []store.Account) []store.Account {
	out := make([]store.Account, 0, len(accounts))
	for _, acc := range accounts {
		if !acc.PinnedAt.IsZero() {
			out = append(out, acc)
		}
	}
	for _, acc := range accounts {
		if acc.PinnedAt.IsZero() {
			out = append(out, acc)
		}
	}
	return out
}

// accountMatches 报告账号是否命中（已转小写的）搜索词。
func accountMatches(acc store.Account, query string) bool {
	fields := []string{acc.Name, acc.URL}
	for _, cred := range acc.Credentials {
		fields = append(fields, cred.Account, cred.Notes)
	}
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
