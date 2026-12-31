// 文件：internal/ui/shell/bookmark_sidebar.go
// 功能：书签模块侧栏：搜索框、固定视图（全部 / 常用 / 收藏 / 隐藏）与计数、
//       分类分组（筛选、右键移除、新建分类）以及底部新建按钮。
// 作者：Portal
// 日期：2026-12-31

package shell

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// bookmarkCategoryPrefix 是侧栏分类项的 ID 前缀：openSidebarPath 据此把点击
// 转成列表分类筛选而不是路由跳转。
const bookmarkCategoryPrefix = "bookmark-cat:"

// bookmarkSidebarItem 是侧栏里的一个固定视图项。
type bookmarkSidebarItem struct {
	view  string  // 视图常量（domain.BookmarkView*）
	label string  // 显示名
	icon  *ui.SVG // 左侧图标
	count int     // 右侧计数
}

// bookmarkSidebar 构建书签模块侧栏：搜索框、四个固定视图、分类分组与底部新建按钮。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) bookmarkSidebar(c *ui.Context) {
	t := c.Theme()
	ctl := a.bookmarkCtl
	ctl.EnsureView()
	widget.SidebarShell(c).Children(func() {
		a.sidebarSearchField(c, &ctl.List.Query, "搜索书签", "⌘F")

		selected := a.sidebarSelection()
		if ctl.List.Category != "" && ctl.List.View == domain.BookmarkViewAll {
			selected = bookmarkCategoryPrefix + ctl.List.Category
		}
		countAll, countFrequent, countFav, countHidden := a.bookmarkCounts()
		views := []bookmarkSidebarItem{
			{domain.BookmarkViewAll, "全部", bookmarkIcon, countAll},
			{domain.BookmarkViewFrequent, "常用", flameIcon, countFrequent},
			{domain.BookmarkViewFavorite, "收藏", starIcon, countFav},
			{domain.BookmarkViewHidden, "隐藏", eyeOffIcon, countHidden},
		}
		// 各分类下的书签计数（隐藏书签封存时不展示分类，只统计普通书签）。
		catCounts := map[string]int{}
		for _, b := range a.store.BookmarkList() {
			if b.Hidden || b.Category == "" {
				continue
			}
			catCounts[b.Category]++
		}
		categories := a.store.BookmarkCategories()

		var list ui.Element
		widget.WithNeutralSelection(c, func() {
			list = ui.Sidebar(c, &selected, func() {
				for _, v := range views {
					v := v
					route := bookmarkViewRoute(v.view)
					chosen := ctl.List.View == v.view && ctl.List.Category == ""
					item := ui.SidebarItem(c, route, v.icon, v.label)
					item.MinHeight(design.RowComfortable)
					widget.FocusRing(item, design.RadiusMD)
					styleSelectedSidebarItem(item, chosen, t)
					item.Children(func() {
						ui.Text(c, strconvItoa(v.count)).FontSize(design.FontCaption).
							TextColor(design.GraphiteText3()).Shrink(0)
					})
				}
				ui.SidebarSection(c, "分类", nil, func() {
					for _, name := range categories {
						name := name
						id := bookmarkCategoryPrefix + name
						chosen := ctl.List.Category == name && ctl.List.View == domain.BookmarkViewAll
						item := ui.SidebarItem(c, id, folderIcon, name)
						item.MinHeight(design.RowComfortable)
						widget.FocusRing(item, design.RadiusMD)
						styleSelectedSidebarItem(item, chosen, t)
						if n := catCounts[name]; n > 0 {
							item.Children(func() {
								ui.Text(c, strconvItoa(n)).FontSize(design.FontCaption).
									TextColor(design.GraphiteText3()).Shrink(0)
							})
						}
						item.ContextMenu(func(m *ui.Menu) {
							if m.Item("移除分类").Chosen() {
								a.askRemoveBookmarkCategory(name)
							}
						})
					}
					if len(categories) == 0 && !ctl.Special.NewCategory {
						ui.Text(c, "还没有分类").FontSize(design.FontCaption).
							TextColor(design.GraphiteText3()).
							Padding(design.SpaceXS, design.SpaceSM)
					}
					a.bookmarkNewCategoryRow(c)
				})
			})
		})
		if list.Background(design.GraphiteBase()).Grow(1).Radius(widget.SidebarListRadius).Label("导航").Changed() {
			a.openSidebarPath(selected)
		}

		// 底部主按钮：隐藏视图里直接新建隐藏书签，其余视图新建普通书签。
		hiddenView := ctl.List.View == domain.BookmarkViewHidden
		spec := buttonSpec{
			icon: plusIcon, text: "新建书签", meaning: "新建一条书签", primary: true,
		}
		if hiddenView {
			spec.text = "新建隐藏书签"
			spec.meaning = "新建一条需要电脑密码才能查看的隐藏书签"
		}
		if a.iconButton(c, spec).Clicked() {
			a.openBookmarkCreate(hiddenView)
		}
	})
}

// bookmarkNewCategoryRow 构建侧栏「新建分类」控件：平时是一枚幽灵按钮，点开后
// 变成输入框 + 添加 / 取消按钮；回车或点「添加分类」交给 addBookmarkCategoryFromDraft。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) bookmarkNewCategoryRow(c *ui.Context) {
	ctl := a.bookmarkCtl
	if !ctl.Special.NewCategory {
		a.sideGhostButton(c, "＋ 新建分类", "添加一个书签分类", false, func() {
			ctl.Special.NewCategory = true
			a.invalidate()
		})
		return
	}
	ui.Column(c).FillWidth().Padding(design.SpaceXS, design.SpaceSM).Gap(design.SpaceXS).Children(func() {
		input := ui.TextInput(c, &ctl.Special.CategoryDraft).Label("新分类名称").
			Placeholder("输入分类名，回车确认").FillWidth()
		if input.Submitted() {
			a.addBookmarkCategoryFromDraft()
		}
		ui.Row(c).FillWidth().Gap(design.SpaceXS).Children(func() {
			a.sideGhostButton(c, "添加分类", "保存新分类", true, func() {
				a.addBookmarkCategoryFromDraft()
			})
			a.sideGhostButton(c, "取消", "取消新建分类", true, func() {
				ctl.Special.NewCategory = false
				ctl.Special.CategoryDraft = ""
				a.invalidate()
			})
		})
	})
}

// selectBookmarkCategory 按分类筛选书签列表：切回「全部」视图并记住分类筛选。
//
// 参数：
//   - name：分类名；空表示不按分类筛选。
func (a *App) selectBookmarkCategory(name string) {
	ctl := a.bookmarkCtl
	ctl.List.Category = name
	if name != "" {
		ctl.List.View = domain.BookmarkViewAll
		a.router.Replace(bookmarkViewRoute(domain.BookmarkViewAll))
	}
	a.invalidate()
}
