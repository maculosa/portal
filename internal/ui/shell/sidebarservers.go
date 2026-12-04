// 文件：sidebarservers.go
// 功能：服务器侧栏：置顶 / 分组列表、服务器卡片与右键菜单。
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

// serverSidebar 构建服务器模块侧栏：搜索框、服务器列表与底部「＋ 新建服务器」。
// 置顶的服务器排在整个列表最前（置顶区，平铺），其余按所属公司分组。
func (a *App) serverSidebar(c *ui.Context) {
	widget.SidebarShell(c).Children(func() {
		search := ui.TextInput(c, &a.navCtl.Server).Placeholder("搜索服务器").Label("搜索服务器")
		a.takeSidebarSearchFocus(search)

		selected := a.sidebarSelection()
		var list ui.Element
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
		if list.Background(design.GraphiteBase()).Grow(1).Radius(widget.SidebarListRadius).Label("导航").Changed() {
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
func (a *App) serverDisplay() (pinned []domain.Server, groups []serverGroup) {
	matched := a.matchedServers()
	if len(matched) == 0 {
		return nil, nil
	}
	if strings.TrimSpace(a.navCtl.Server) != "" {
		// 搜索态平铺为一组：置顶的仍在最前。
		pinned, rest := splitPinned(matched)
		return pinned, []serverGroup{{title: "搜索结果", servers: append(slices.Clone(pinned), rest...)}}
	}
	pinned, rest := splitPinned(matched)
	return pinned, serverGroupsOf(rest)
}

// splitPinned 把服务器清单拆成置顶区和普通区（保持库内顺序）。
func splitPinned(servers []domain.Server) (pinned, rest []domain.Server) {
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
func serverGroupsOf(servers []domain.Server) []serverGroup {
	byCompany := map[string][]domain.Server{}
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

// serverSidebarCard 构建服务器列表卡片：第一行名称（超长省略号），
// 第二行是 IP（灰，为空则跳过）与状态（小圆点 + 文字，语义色）；
// 选中时两行都随选中项前景色，次要色只在未选中时使用。
// 卡片带右键菜单：测试连接 / 在终端中打开 / 面板操作（打开面板、复制账号、复制密码）/
// 置顶 / 删除，菜单项显示对应快捷键；置顶且未选中的卡片铺强调色淡底做区隔。
func (a *App) serverSidebarCard(c *ui.Context, srv domain.Server, chosen bool) {
	t := c.Theme()
	item := ui.SidebarItem(c, serverRoute(srv.ID), nil, srv.Name)
	item.MinHeight(design.RowLoose) // 两行卡片：按侧栏最宽松的一档行高对齐
	widget.FocusRing(item, design.RadiusMD)
	styleSelectedSidebarItem(item, chosen, t)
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
func (a *App) serverMenu(c *ui.Context, m *ui.Menu, srv domain.Server) {
	if m.Item("测试连接").Shortcut(a.menuShortcut(actServerTest)).Chosen() {
		a.serverCtl.TestConnection(srv.ID)
	}
	if m.Item("在终端中打开").Shortcut(a.menuShortcut(actServerTerminal)).Chosen() {
		a.serverCtl.OpenTerminal(srv.ID)
	}
	m.Separator()
	a.panelMenuGroup(c, m, srv)
	m.Separator()
	pinLabel := "置顶"
	if !srv.PinnedAt.IsZero() {
		pinLabel = "取消置顶"
	}
	if m.Item(pinLabel).Shortcut(a.menuShortcut(actServerPin)).Chosen() {
		a.serverCtl.TogglePin(srv.ID)
	}
	m.Separator()
	if m.Item("删除服务器").Shortcut(a.menuShortcut(actServerRemove)).Chosen() {
		a.serverCtl.AskRemove(srv.ID)
	}
}

// panelMenuGroup 构建「打开面板 / 复制账号 / 复制密码」这一组菜单项。
// 单面板时三项直接可点（不可用时禁用）；多面板时各自展开子菜单逐面板列出；
// 完全没有面板时只留一个禁用的「打开面板」提示入口。
func (a *App) panelMenuGroup(c *ui.Context, m *ui.Menu, srv domain.Server) {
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
func (a *App) openPanelMenuItem(m *ui.Menu, label string, p domain.Panel) {
	url := strings.TrimSpace(p.URL)
	if m.Item(label).Disabled(url == "").Chosen() {
		a.openIn(dock.KindURL, normalizeAddr(url))
	}
}

// copyPanelAccountMenuItem 添加一项「复制账号」：账号为空时禁用。
func (a *App) copyPanelAccountMenuItem(c *ui.Context, m *ui.Menu, label string, p domain.Panel) {
	if m.Item(label).Disabled(strings.TrimSpace(p.Account) == "").Chosen() {
		c.WriteClipboard(p.Account)
		a.notifySuccess(panelDisplayName(p) + "的账号已复制到剪贴板")
	}
}

// copyPanelPasswordMenuItem 添加一项「复制密码」：沿用密码行的可用性规则，
// 钥匙串没密码或密码功能不可用时禁用；锁定态可点，点击后先解锁再判断条目是否存在。
func (a *App) copyPanelPasswordMenuItem(m *ui.Menu, label string, srv domain.Server, p domain.Panel) {
	ref := domain.PanelSecretRef(srv.ID, p.ID)
	if m.Item(label).Disabled(!a.secretCopyable(ref)).Chosen() {
		a.copySecret(vaultOriginMain, ref, panelDisplayName(p)+"的密码")
	}
}

// panelDisplayName 返回一个 domain.Panel 在菜单里的显示名：
// 优先 Label，空时回落为 Kind（如 PanelKindBT → 「宝塔面板」，未知则用「其他面板」）。
func panelDisplayName(p domain.Panel) string {
	if label := strings.TrimSpace(p.Label); label != "" {
		return label
	}
	switch p.Kind {
	case domain.PanelKindBT:
		return "宝塔面板"
	case domain.PanelKind1Panel:
		return "1Panel"
	case domain.PanelKindOther:
		return "其他面板"
	default:
		return "面板"
	}
}

// matchedServers 返回命中搜索词的服务器；匹配 名称 / IP / 公司 / 厂商 / 地区 / 标签
// （大小写不敏感），搜索词为空时返回全部。
func (a *App) matchedServers() []domain.Server {
	query := strings.ToLower(strings.TrimSpace(a.navCtl.Server))
	servers := a.store.Servers()
	if query == "" {
		return servers
	}
	var out []domain.Server
	for _, srv := range servers {
		if serverMatches(srv, query) {
			out = append(out, srv)
		}
	}
	return out
}

// serverMatches 报告服务器是否命中（已转小写的）搜索词。
func serverMatches(srv domain.Server, query string) bool {
	fields := append([]string{srv.Name, srv.Host, srv.Company, srv.Vendor, srv.Region}, srv.Tags...)
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), query) {
			return true
		}
	}
	return false
}
