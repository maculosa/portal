package shell

import (
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
	"portal/internal/storage"
	"portal/internal/ui/design"
	"portal/internal/ui/widget"
)

// unowned 是没有归属（Owner 为空）的项目所在分组的标题。
const unowned = "未归属"

// group 是侧边栏里的一个项目分组。
type group struct {
	title    string            // 分组标题（归属名、「未归属」或「搜索结果」）
	projects []storage.Project // 组内项目，保持清单顺序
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

// projectSidebar 构建项目模块侧栏：搜索框、置顶区与标签分组、底部「添加项目」。
func (a *App) projectSidebar(c *ui.Context) {
	sidebarShell(c).Children(func() {
		search := ui.TextInput(c, &a.query).Placeholder("搜索项目").Label("搜索项目")
		a.takeSidebarSearchFocus(search)

		selected := a.sidebarSelection()
		var list *ui.Element
		widget.WithNeutralSelection(c, func() {
			list = ui.Sidebar(c, &selected, func() {
				if len(a.store.Projects()) == 0 {
					// 空态自己带主按钮：此时底部的「添加项目」不再重复渲染。
					widget.EmptyState(c, widget.EmptyOptions{
						Title:   "还没有项目",
						Detail:  "把 Finder 里的文件夹拖进窗口，或点下面的按钮选择目录。",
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
	var singles []storage.Project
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
func duplicatedNames(pinned []storage.Project, groups []group) map[string]bool {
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
// 置顶的服务器排在整个列表最前（置顶区，平铺），其余按所属公司分组。
func (a *App) serverSidebar(c *ui.Context) {
	sidebarShell(c).Children(func() {
		search := ui.TextInput(c, &a.serverQuery).Placeholder("搜索服务器").Label("搜索服务器")
		a.takeSidebarSearchFocus(search)

		selected := a.sidebarSelection()
		var list *ui.Element
		widget.WithNeutralSelection(c, func() {
			list = ui.Sidebar(c, &selected, func() {
				if len(a.store.Servers()) == 0 {
					// 空态自己带主按钮：此时底部的「新建服务器」不再重复渲染。
					widget.EmptyState(c, widget.EmptyOptions{
						Title:  "还没有服务器",
						Detail: "把远端主机加进来，就能在这里 SSH 执行命令、一键部署。",
						Primary: widget.StateAction{Label: "新建服务器", OnClick: func() {
							a.router.Push(serverNewRoute)
							a.invalidate()
						}},
						Compact: true,
					})
					return
				}
				pinned, groups := a.serverDisplay()
				if len(pinned) == 0 && len(groups) == 0 {
					widget.EmptyState(c, widget.EmptyOptions{
						Title:   "没有匹配的服务器",
						Detail:  "换个关键词试试。",
						Compact: true,
					})
					return
				}
				for _, srv := range pinned {
					a.serverSidebarCard(c, srv, serverPageSelected(selected, srv.ID))
				}
				for _, g := range groups {
					ui.SidebarSection(c, g.title, nil, func() {
						for _, srv := range g.servers {
							a.serverSidebarCard(c, srv, serverPageSelected(selected, srv.ID))
						}
					})
				}
			})
		})
		if list.Grow(1).Radius(sidebarListRadius).Label("导航").Changed() {
			a.openSidebarPath(selected)
		}

		if a.iconButton(c, buttonSpec{
			icon: plusIcon, action: actServerNew, text: "新建服务器",
			meaning: "新建一台服务器", primary: true,
		}).Clicked() {
			a.router.Push(serverNewRoute)
			a.invalidate()
		}
	})
}

// serverDisplay 返回服务器侧栏的显示内容：置顶区（平铺在最前）与公司分组。
// 搜索时置顶的并入搜索结果一组并排在最前。
func (a *App) serverDisplay() (pinned []storage.Server, groups []serverGroup) {
	matched := a.matchedServers()
	if len(matched) == 0 {
		return nil, nil
	}
	if strings.TrimSpace(a.serverQuery) != "" {
		// 搜索态平铺为一组：置顶的仍在最前。
		pinned, rest := splitPinned(matched)
		return pinned, []serverGroup{{title: "搜索结果", servers: append(slices.Clone(pinned), rest...)}}
	}
	pinned, rest := splitPinned(matched)
	return pinned, serverGroupsOf(rest)
}

// splitPinned 把服务器清单拆成置顶区和普通区（保持库内顺序）。
func splitPinned(servers []storage.Server) (pinned, rest []storage.Server) {
	for _, srv := range servers {
		if !srv.PinnedAt.IsZero() {
			pinned = append(pinned, srv)
		} else {
			rest = append(rest, srv)
		}
	}
	return pinned, rest
}

// serverGroupsOf 把非置顶服务器按公司分组（公司名排序，「未填公司」固定最后）。
func serverGroupsOf(servers []storage.Server) []serverGroup {
	byCompany := map[string][]storage.Server{}
	for _, srv := range servers {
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
	out := make([]serverGroup, 0, len(titles))
	for _, title := range titles {
		out = append(out, serverGroup{title: title, servers: byCompany[title]})
	}
	return out
}

// sidebarSubtext 给侧栏卡片的次要行上色：选中项现在是中性选中底，
// 次要信息仍用给定的灰色 / 语义色，不必再为蓝底反白让路。
func sidebarSubtext(chosen bool, text *ui.Element, secondary ui.Color) {
	text.TextColor(secondary)
}

// serverSidebarCard 构建服务器列表卡片：第一行名称（超长省略号），
// 第二行是 IP（灰，为空则跳过）与状态（小圆点 + 文字，语义色）；
// 选中时两行都随选中项前景色，次要色只在未选中时使用。
// 卡片带右键菜单：测试连接 / 在终端中打开 / 面板操作（打开面板、复制账号、复制密码）/
// 置顶 / 删除，菜单项显示对应快捷键；置顶且未选中的卡片铺强调色淡底做区隔。
func (a *App) serverSidebarCard(c *ui.Context, srv storage.Server, chosen bool) {
	t := c.Theme()
	item := ui.SidebarItem(c, serverRoute(srv.ID), nil, srv.Name)
	item.MinHeight(design.RowLoose) // 两行卡片：按侧栏最宽松的一档行高对齐
	widget.FocusRing(item, design.RadiusMD)
	if bg := pinnedCardBackground(t, !srv.PinnedAt.IsZero(), chosen); bg != ui.Transparent {
		item.Background(bg)
	}
	// 名称占满第一行（框架给它的 Grow），第二行整宽内容换行到下一行：
	// 名称为行内第一个元素，整宽的第二行放不下，自然换行。
	item.Wrap().GapY(4)
	item.Children(func() {
		ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
			// 名称与 IP 相同时第二行不再重复主机名，只留状态，省出一行信息位。
			if host := strings.TrimSpace(srv.Host); host != "" && host != strings.TrimSpace(srv.Name) {
				sidebarSubtext(chosen, ui.Text(c, host).FontSize(design.FontCaption).SingleLine().Shrink(0), t.TextMuted)
			}
			status := serverStatusName(srv.Status)
			sidebarSubtext(chosen, ui.Text(c, "●").FontSize(8).Shrink(0), serverStatusColor(t, status))
			sidebarSubtext(chosen, ui.Text(c, status).FontSize(design.FontCaption).SingleLine().Shrink(0),
				serverStatusColor(t, status))
		})
	})
	item.ContextMenu(func(m *ui.Menu) { a.serverMenu(c, m, srv) })
}

// serverMenu 构建服务器列表项的右键菜单：连接与终端之后是面板操作一组
// （打开面板、复制账号、复制密码），再是置顶 / 取消置顶与删除服务器；
// 菜单项与全局服务器模块快捷键一一对应（键位见 keymap.go，可在设置里自定义）。
func (a *App) serverMenu(c *ui.Context, m *ui.Menu, srv storage.Server) {
	if m.Item("测试连接").Shortcut(a.menuShortcut(actServerTest)).Chosen() {
		a.testConnection(srv.ID)
	}
	if m.Item("在终端中打开").Shortcut(a.menuShortcut(actServerTerminal)).Chosen() {
		a.openServerTerminal(srv.ID)
	}
	m.Separator()
	a.panelMenuGroup(c, m, srv)
	m.Separator()
	pinLabel := "置顶"
	if !srv.PinnedAt.IsZero() {
		pinLabel = "取消置顶"
	}
	if m.Item(pinLabel).Shortcut(a.menuShortcut(actServerPin)).Chosen() {
		a.toggleServerPin(srv.ID)
	}
	m.Separator()
	if m.Item("删除服务器").Shortcut(a.menuShortcut(actServerRemove)).Chosen() {
		a.askRemoveServer(srv.ID)
	}
}

// panelMenuGroup 构建「打开面板 / 复制账号 / 复制密码」这一组菜单项。
// 单面板时三项直接可点（不可用时禁用）；多面板时各自展开子菜单逐面板列出；
// 完全没有面板时只留一个禁用的「打开面板」提示入口。
func (a *App) panelMenuGroup(c *ui.Context, m *ui.Menu, srv storage.Server) {
	if len(srv.Panels) == 0 {
		m.Item("打开面板").Disabled(true)
		return
	}
	if len(srv.Panels) == 1 {
		p := srv.Panels[0]
		a.openPanelMenuItem(m, "打开面板", p)
		a.copyPanelAccountMenuItem(c, m, "复制账号", p)
		a.copyPanelPasswordMenuItem(m, "复制密码", srv, p)
		return
	}
	m.Submenu("打开面板", func(m *ui.Menu) {
		for _, p := range srv.Panels {
			a.openPanelMenuItem(m, panelDisplayName(p), p)
		}
	})
	m.Submenu("复制账号", func(m *ui.Menu) {
		for _, p := range srv.Panels {
			a.copyPanelAccountMenuItem(c, m, panelDisplayName(p), p)
		}
	})
	m.Submenu("复制密码", func(m *ui.Menu) {
		for _, p := range srv.Panels {
			a.copyPanelPasswordMenuItem(m, panelDisplayName(p), srv, p)
		}
	})
}

// openPanelMenuItem 添加一项「打开面板」：地址为空时禁用，点击走系统浏览器。
func (a *App) openPanelMenuItem(m *ui.Menu, label string, p storage.Panel) {
	url := strings.TrimSpace(p.URL)
	if m.Item(label).Disabled(url == "").Chosen() {
		a.openIn(platform.KindURL, normalizeAddr(url))
	}
}

// copyPanelAccountMenuItem 添加一项「复制账号」：账号为空时禁用。
func (a *App) copyPanelAccountMenuItem(c *ui.Context, m *ui.Menu, label string, p storage.Panel) {
	if m.Item(label).Disabled(strings.TrimSpace(p.Account) == "").Chosen() {
		c.WriteClipboard(p.Account)
		a.notifySuccess(panelDisplayName(p) + "的账号已复制到剪贴板")
	}
}

// copyPanelPasswordMenuItem 添加一项「复制密码」：沿用密码行的可用性规则，
// 钥匙串没密码或密码功能不可用时禁用；锁定态可点，点击后先解锁再判断条目是否存在。
func (a *App) copyPanelPasswordMenuItem(m *ui.Menu, label string, srv storage.Server, p storage.Panel) {
	ref := storage.PanelSecretRef(srv.ID, p.ID)
	if m.Item(label).Disabled(!a.secretCopyable(ref)).Chosen() {
		a.copySecret(vaultOriginMain, ref, panelDisplayName(p)+"的密码")
	}
}

// panelDisplayName 返回一个 storage.Panel 在菜单里的显示名：
// 优先 Label，空时回落为 Kind（如 PanelKindBT → 「宝塔面板」，未知则用「其他面板」）。
func panelDisplayName(p storage.Panel) string {
	if label := strings.TrimSpace(p.Label); label != "" {
		return label
	}
	switch p.Kind {
	case storage.PanelKindBT:
		return "宝塔面板"
	case storage.PanelKind1Panel:
		return "1Panel"
	case storage.PanelKindOther:
		return "其他面板"
	default:
		return "面板"
	}
}

// serverGroup 是服务器侧栏里的一个公司分组。
type serverGroup struct {
	title   string           // 分组标题（公司名、「未填公司」或「搜索结果」）
	servers []storage.Server // 组内服务器，保持清单顺序
}

// noCompany 是所属公司为空时的分组标题。
const noCompany = "未填公司"

// matchedServers 返回命中搜索词的服务器；匹配 名称 / IP / 公司 / 厂商 / 地区 / 标签
// （大小写不敏感），搜索词为空时返回全部。
func (a *App) matchedServers() []storage.Server {
	query := strings.ToLower(strings.TrimSpace(a.serverQuery))
	servers := a.store.Servers()
	if query == "" {
		return servers
	}
	var out []storage.Server
	for _, srv := range servers {
		if serverMatches(srv, query) {
			out = append(out, srv)
		}
	}
	return out
}

// serverMatches 报告服务器是否命中（已转小写的）搜索词。
func serverMatches(srv storage.Server, query string) bool {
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
	sidebarShell(c).Children(func() {
		search := ui.TextInput(c, &a.accountQuery).Placeholder("搜索账号").Label("搜索账号")
		a.takeSidebarSearchFocus(search)

		selected := a.sidebarSelection()
		var list *ui.Element
		widget.WithNeutralSelection(c, func() {
			list = ui.Sidebar(c, &selected, func() {
				if len(a.store.Accounts()) == 0 {
					// 空态自己带主按钮：此时底部的「新建账号」不再重复渲染。
					widget.EmptyState(c, widget.EmptyOptions{
						Title:  "还没有账号",
						Detail: "把域名、后台与登录凭据集中记在这里，密码存本地加密库。",
						Primary: widget.StateAction{Label: "新建账号", OnClick: func() {
							a.router.Push(accountNewRoute)
							a.invalidate()
						}},
						Compact: true,
					})
					return
				}
				accounts := a.matchedAccounts()
				if len(accounts) == 0 {
					widget.EmptyState(c, widget.EmptyOptions{
						Title:   "没有匹配的账号",
						Detail:  "换个关键词试试。",
						Compact: true,
					})
					return
				}
				for _, acc := range accounts {
					a.accountSidebarCard(c, acc)
				}
			})
		})
		list.Grow(1).Radius(sidebarListRadius).Label("导航")
		// 拖到列表空白（卡片之外）：把账号移到所在段末尾；搜索态不挂（与卡片一致）。
		if strings.TrimSpace(a.accountQuery) == "" {
			if dragged, ok := ui.Drop[string](list); ok {
				a.moveAccountToSectionEnd(dragged)
			}
		}
		if list.Changed() {
			a.openSidebarPath(selected)
		}

		if a.iconButton(c, buttonSpec{
			icon: plusIcon, action: actAccountNew, text: "新建账号",
			meaning: "新建一个账号条目", primary: true,
		}).Clicked() {
			a.router.Push(accountNewRoute)
			a.invalidate()
		}
	})
}

// accountSidebarCard 构建账号列表卡片：第一行服务名（超长省略号），
// 第二行域名（灰，空显示「未填域名」占位）；做法与服务器卡片一致。
// 卡片带右键菜单：打开域名 / 复制域名 / 编辑 / 置顶 / 删除，菜单项显示对应快捷键；
// 置顶且未选中的卡片铺强调色淡底做区隔。
func (a *App) accountSidebarCard(c *ui.Context, acc storage.Account) {
	t := c.Theme()
	item := ui.SidebarItem(c, accountRoute(acc.ID), nil, acc.Name)
	item.MinHeight(design.RowComfortable) // 侧栏普通行：与项目项同一档行高
	widget.FocusRing(item, design.RadiusMD)
	item.Wrap().GapY(4)
	chosen := a.sidebarSelection() == accountRoute(acc.ID)
	if bg := pinnedCardBackground(t, !acc.PinnedAt.IsZero(), chosen); bg != ui.Transparent {
		item.Background(bg)
	}
	item.Children(func() {
		value, _ := accountValue(acc.URL, "未填域名")
		ui.Row(c).WidthPercent(100).Children(func() {
			sidebarSubtext(chosen, ui.Text(c, value).FontSize(design.FontCaption).SingleLine(), t.TextMuted)
		})
	})
	item.ContextMenu(func(m *ui.Menu) { a.accountMenu(c, m, acc) })
	a.accountCardDrag(item, acc)
}

// pinnedCardBackground 返回列表卡片（项目 / 账号）的置顶区隔底色：
// 置顶且未选中时铺强调色淡底，其余情况透明（选中态用框架的实色高亮，两种底色不叠加）。
func pinnedCardBackground(t *ui.Theme, pinned, chosen bool) ui.Color {
	if !pinned || chosen {
		return ui.Transparent
	}
	return t.Accent.Alpha(0.08)
}

// accountCardDrag 给账号卡片挂拖拽排序：按住拖动、落到别的卡片上换位置。
// 不额外画落点指示：框架的拖拽副本（半透明、跟随指针）本身画在最上层，
// 目标卡片会被它盖住，描边或指示条都看不到；副本停在哪就落在哪。
// 搜索过滤时完全不挂（过滤视图里的顺序没有明确语义）。
func (a *App) accountCardDrag(item *ui.Element, acc storage.Account) {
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
func accountMoveOrder(accounts []storage.Account, draggedID, targetID string) []string {
	display := accountsInListOrder(accounts)
	from, to := accountIndex(display, draggedID), accountIndex(display, targetID)
	if from < 0 || to < 0 || from == to {
		return nil
	}
	if display[from].PinnedAt.IsZero() != display[to].PinnedAt.IsZero() {
		return nil // 跨段拖拽无效：置顶与否仍由菜单 / 快捷键决定
	}
	return accountIDs(moveInDisplay(display, from, to))
}

// accountMoveToSectionEnd 计算把 draggedID 移到所在段末尾后的显示顺序；
// 找不到账号或已在段末时返回 nil。
func accountMoveToSectionEnd(accounts []storage.Account, draggedID string) []string {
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
	return accountIDs(moveInDisplay(display, from, end))
}

// moveInDisplay 返回把下标 from 的元素移动到下标 to 后的新顺序
// （拖拽项占据 to 处元素的位置，其余顺移）；项目与账号列表共用。
func moveInDisplay[T any](display []T, from, to int) []T {
	moved := display[from]
	display = slices.Delete(display, from, from+1)
	return slices.Insert(display, to, moved)
}

// accountIndex 返回账号在清单里的下标；找不到返回 -1。
func accountIndex(accounts []storage.Account, id string) int {
	return slices.IndexFunc(accounts, func(a storage.Account) bool { return a.ID == id })
}

// accountIDs 取出账号清单的 ID 序列。
func accountIDs(accounts []storage.Account) []string {
	ids := make([]string, 0, len(accounts))
	for _, acc := range accounts {
		ids = append(ids, acc.ID)
	}
	return ids
}

// matchedAccounts 返回命中搜索词的账号（置顶的在前）；匹配 服务名 / 域名 / 凭据账号 /
// 凭据备注（大小写不敏感），搜索词为空时返回全部。
func (a *App) matchedAccounts() []storage.Account {
	query := strings.ToLower(strings.TrimSpace(a.accountQuery))
	accounts := a.store.Accounts()
	if query == "" {
		return accountsInListOrder(accounts)
	}
	var out []storage.Account
	for _, acc := range accounts {
		if accountMatches(acc, query) {
			out = append(out, acc)
		}
	}
	return accountsInListOrder(out)
}

// accountsInListOrder 返回账号管理列表的顺序：置顶的在前、普通在后；
// 两段内部都保持库内顺序（即用户拖拽维护的手工顺序，最近置顶靠「置顶时移到库首」体现）。
func accountsInListOrder(accounts []storage.Account) []storage.Account {
	out := make([]storage.Account, 0, len(accounts))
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
func accountMatches(acc storage.Account, query string) bool {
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
// 项目项带右键菜单（打开三件套 / 复制路径 / 置顶 / 移除）与同组拖拽排序；
// 置顶且未选中的项铺强调色淡底做区隔。
func (a *App) sidebarItem(c *ui.Context, p storage.Project, duplicate bool) {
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
	if info, found, _ := a.probeState(p.ID); found && !info.PathExists {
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
// （在访达中显示、在终端中打开、用编辑器打开、复制路径、置顶 / 取消置顶、从清单中移除；
// 键位见 keymap.go，可在设置里自定义）。
func (a *App) projectMenu(c *ui.Context, m *ui.Menu, p storage.Project) {
	if m.Item("在访达中显示").Shortcut(a.menuShortcut(actProjectFinder)).Chosen() {
		a.openIn(platform.KindFinder, p.Path)
	}
	if m.Item("在终端中打开").Shortcut(a.menuShortcut(actProjectTerminal)).Chosen() {
		a.openIn(platform.KindTerminal, p.Path)
	}
	if m.Item("用编辑器打开").Shortcut(a.menuShortcut(actProjectEditor)).Chosen() {
		a.openIn(platform.KindEditor, p.Path)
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
func (a *App) copyProjectPath(c *ui.Context, p storage.Project) {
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
func (a *App) projectCardDrag(item *ui.Element, p storage.Project) {
	if strings.TrimSpace(a.query) != "" {
		return
	}
	item.Drag(p.ID)
	if dragged, ok := ui.Drop[string](item); ok {
		a.moveProjectTo(dragged, p.ID)
	}
}

// moveProjectTo 处理拖拽落到某个项目上：把拖拽的项目移到目标项目的位置（同组才生效）。
func (a *App) moveProjectTo(draggedID, targetID string) {
	a.applyProjectOrder(projectMoveOrder(a.store.Projects(), draggedID, targetID))
}

// applyProjectOrder 把新的显示顺序写回项目清单并落盘；nil（无效拖拽）时什么都不做。
func (a *App) applyProjectOrder(ids []string) {
	if ids == nil || !a.store.SetProjectOrder(ids) {
		return
	}
	a.persist()
}

// projectMoveOrder 计算把 draggedID 移到 targetID 位置后的显示顺序。
// 两者必须同段：都置顶，或都未置顶且同属一个标签组（第一个标签相同，含都未分组）；
// 跨段 / 跨组、找不到或落到自己身上返回 nil。返回完整的显示顺序（与侧栏渲染一致），
// 可直接交给 Store.SetProjectOrder 回写。
func projectMoveOrder(projects []storage.Project, draggedID, targetID string) []string {
	display := projectDisplayOrder(projects)
	from, to := projectIndex(display, draggedID), projectIndex(display, targetID)
	if from < 0 || to < 0 || from == to {
		return nil
	}
	if !projectSameSection(display[from], display[to]) {
		return nil
	}
	return projectIDs(moveInDisplay(display, from, to))
}

// projectSameSection 报告两个项目是否属于同一拖拽范围：都置顶，或都未置顶且
// 归属相同（都未归属按同组算）。
func projectSameSection(a, b storage.Project) bool {
	aPinned, bPinned := !a.PinnedAt.IsZero(), !b.PinnedAt.IsZero()
	if aPinned != bPinned {
		return false
	}
	if aPinned {
		return true
	}
	return projectOwner(a) == projectOwner(b)
}

// projectDisplayOrder 返回项目列表的完整显示顺序（与侧栏渲染一致）：
// 置顶区（库内顺序）+ 各归属组（组间按归属名排序、未归属最后；组内按库内顺序，
// 有归属的单项目分组同样按标题成组）+ 「未归属」的孤项平铺在最后。
func projectDisplayOrder(projects []storage.Project) []storage.Project {
	var pinned, rest []storage.Project
	for _, p := range projects {
		if p.PinnedAt.IsZero() {
			rest = append(rest, p)
		} else {
			pinned = append(pinned, p)
		}
	}
	out := pinned
	var singles []storage.Project
	for _, g := range groupByOwner(rest) {
		if len(g.projects) == 1 && g.title == unowned {
			singles = append(singles, g.projects[0]) // 与渲染一致：未归属的孤项平铺在最后
			continue
		}
		out = append(out, g.projects...)
	}
	return append(out, singles...)
}

// projectIndex 返回项目在清单里的下标；找不到返回 -1。
func projectIndex(projects []storage.Project, id string) int {
	return slices.IndexFunc(projects, func(p storage.Project) bool { return p.ID == id })
}

// projectIDs 取出项目清单的 ID 序列。
func projectIDs(projects []storage.Project) []string {
	ids := make([]string, 0, len(projects))
	for _, p := range projects {
		ids = append(ids, p.ID)
	}
	return ids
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

// projectDisplay 返回项目侧栏的显示内容：置顶区（平铺在最前）与归属分组。
// 置顶的排在置顶区（库内顺序）；平时它们从归属组里摘出来，搜索时并入
// 「搜索结果」一组并排在最前。
func (a *App) projectDisplay() (pinned []storage.Project, groups []group) {
	query := strings.ToLower(strings.TrimSpace(a.query))
	var matched []storage.Project
	for _, p := range a.store.Projects() {
		if query == "" || matchesQuery(p, query) {
			matched = append(matched, p)
		}
	}
	if len(matched) == 0 {
		return nil, nil
	}
	var rest []storage.Project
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
func groupByOwner(projects []storage.Project) []group {
	byOwner := make(map[string][]storage.Project)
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
func projectOwner(p storage.Project) string {
	if strings.TrimSpace(p.Owner) != "" {
		return p.Owner
	}
	return unowned
}

// matchesQuery 判断项目是否命中搜索词（名称 / 路径 / 归属 / 标签，大小写不敏感）。
func matchesQuery(p storage.Project, query string) bool {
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
