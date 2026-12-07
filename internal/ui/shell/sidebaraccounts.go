// 文件：sidebaraccounts.go
// 功能：账号侧栏：账号卡片、匹配过滤与拖拽入口。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"strings"

	"github.com/egoist/mygo/ui"

	accpkg "cc.banmao.portal/portal/internal/ui/accountstate"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// accountSidebar 构建账号模块侧栏：搜索框、账号列表与底部「＋ 新建账号」。
func (a *App) accountSidebar(c *ui.Context) {
	widget.SidebarShell(c).Children(func() {
		search := ui.TextInput(c, &a.navCtl.Account).Placeholder("搜索账号").Label("搜索账号")
		a.takeSidebarSearchFocus(search)

		selected := a.sidebarSelection()
		var list ui.Element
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
				a.accountSidebarSections(c, accounts)
			})
		})
		list.Background(design.GraphiteBase()).Grow(1).Radius(widget.SidebarListRadius).Label("导航")
		// 拖到列表空白（卡片之外）：把账号移到所在段末尾；搜索态不挂（与卡片一致）。
		if strings.TrimSpace(a.navCtl.Account) == "" {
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

// accountSidebarSections 按置顶与普通分组渲染账号。
// 搜索时所有分组展开、标题只显示命中数量；没有命名分组时，未分组账号保持平铺，
// 兼容原有简洁列表。折叠状态只作用于非搜索态，选中被折叠组内账号时仍显示详情。
//
// 参数：
//   - c：当前帧上下文；
//   - accounts：命中搜索条件的账号，顺序与库内保存顺序一致。
func (a *App) accountSidebarSections(c *ui.Context, accounts []domain.Account) {
	pinned, groups := domain.AccountSections(accounts)
	searching := strings.TrimSpace(a.navCtl.Account) != ""
	hasNamed := false
	for _, group := range groups {
		if group.Name != "" {
			hasNamed = true
			break
		}
	}
	if len(pinned) > 0 {
		a.accountGroupSection(c, accountPinnedGroup, "置顶", pinned, searching)
	}
	for _, group := range groups {
		if group.Name == "" && !hasNamed {
			for _, acc := range group.Accounts {
				a.accountSidebarCard(c, acc)
			}
			continue
		}
		title := group.Name
		if title == "" {
			title = domain.AccountUngroupedTitle
		}
		a.accountGroupSection(c, "account:group:"+group.Name, title, group.Accounts, searching)
	}
}

// accountPinnedGroup 是置顶区在折叠状态 map 中的键。
const accountPinnedGroup = "account:pinned"

// accountGroupSection 渲染一个账号分区标题及组内卡片。
// 标题的右键菜单用于重命名 / 解散命名分组；置顶与未分组只有标题，没有管理动作。
//
// 参数：
//   - c：当前帧上下文；
//   - key：折叠状态键；
//   - title：可见标题；
//   - accounts：组内账号；
//   - forceOpen：搜索态强制展开，且不写回折叠状态。
func (a *App) accountGroupSection(c *ui.Context, key, title string,
	accounts []domain.Account, forceOpen bool) {

	open := forceOpen || !a.navCtl.Collapsed(key)
	var toggle *bool
	if !forceOpen {
		toggle = &open
	}
	head := widget.SidebarSectionHeader(c, title, len(accounts), toggle)
	if title != "置顶" && title != domain.AccountUngroupedTitle {
		head.ContextMenu(func(m *ui.Menu) {
			if m.Item("重命名分组…").Chosen() {
				a.accountCtl.BeginRenameGroup(title)
			}
			if m.Item("解散分组").Chosen() {
				a.accountCtl.AskDissolveGroup(title)
			}
		})
	}
	if !forceOpen {
		a.navCtl.SetCollapsed(key, !open)
	}
	if !open {
		return
	}
	for _, acc := range accounts {
		a.accountSidebarCard(c, acc)
	}
}

// accountSidebarCard 构建账号列表卡片：第一行服务名（超长省略号），
// 第二行域名（灰，空显示「未填域名」占位）；做法与服务器卡片一致。
// 卡片带右键菜单：打开域名 / 复制域名 / 编辑 / 置顶 / 删除，菜单项显示对应快捷键；
// 置顶且未选中的卡片铺强调色淡底做区隔。
func (a *App) accountSidebarCard(c *ui.Context, acc domain.Account) {
	t := c.Theme()
	item := ui.SidebarItem(c, accountRoute(acc.ID), nil, acc.Name)
	item.MinHeight(design.RowComfortable) // 侧栏普通行：与项目项同一档行高
	widget.FocusRing(item, design.RadiusMD)
	item.Wrap().GapY(4)
	chosen := a.sidebarSelection() == accountRoute(acc.ID)
	styleSelectedSidebarItem(item, chosen, t)
	if bg := pinnedCardBackground(t, !acc.PinnedAt.IsZero(), chosen); bg != ui.Transparent {
		item.Background(bg)
	}
	item.Children(func() {
		value, _ := accpkg.AccountValue(acc.URL, "未填域名")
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
func (a *App) accountCardDrag(item ui.Element, acc domain.Account) {
	if strings.TrimSpace(a.navCtl.Account) != "" {
		return
	}
	item.Drag(acc.ID)
	if dragged, ok := ui.Drop[string](item); ok {
		a.moveAccountTo(dragged, acc.ID)
	}
}

// matchedAccounts 返回命中搜索词的账号（置顶的在前）；匹配 服务名 / 域名 / 凭据账号 /
// 凭据备注（大小写不敏感），搜索词为空时返回全部。
func (a *App) matchedAccounts() []domain.Account {
	query := strings.ToLower(strings.TrimSpace(a.navCtl.Account))
	accounts := a.store.Accounts()
	if query == "" {
		return accountsInListOrder(accounts)
	}
	var out []domain.Account
	for _, acc := range accounts {
		if accountMatches(acc, query) {
			out = append(out, acc)
		}
	}
	return accountsInListOrder(out)
}

// accountsInListOrder 返回与账号侧栏一致的扁平顺序：置顶区、按名称排序的命名分组、
// 最后是未分组；组内保持库内顺序。无分组时与旧版「置顶在前、其余保持库内顺序」相同。
func accountsInListOrder(accounts []domain.Account) []domain.Account {
	pinned, groups := domain.AccountSections(accounts)
	out := make([]domain.Account, 0, len(accounts))
	out = append(out, pinned...)
	for _, group := range groups {
		out = append(out, group.Accounts...)
	}
	return out
}

// accountMatches 报告账号是否命中（已转小写的）搜索词。
func accountMatches(acc domain.Account, query string) bool {
	fields := []string{acc.Name, acc.URL, acc.Group}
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
