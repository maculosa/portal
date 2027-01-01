// 文件：internal/ui/shell/bookmarkview.go
// 功能：书签列表页（/b/{view} 与 /b/item/<id>）：页头展示方式切换、动作区、隐藏视图的
//       电脑密码门禁、列显示（紧凑单列行，动作按钮行）与卡片视图（多列网格，默认；
//       动作收进右键菜单、左键单击即在内置浏览器打开）与空态。
// 作者：Portal
// 日期：2026-12-31

package shell

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/bookmarkstate"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
	"cc.banmao.portal/portal/internal/ui/workstate"
)

// 卡片视图的网格参数：每张卡片的最小宽度（DIP）与卡片之间的间距。
const (
	bookmarkCardMinWidth float32 = 300 // 单张卡片最小宽度：标题、摘要与两列以上的排布都放得下
	bookmarkCardGap      float32 = design.SpaceLG
)

// bookmarkPage 构建书签列表页：页头 + 隐藏视图门禁或书签列表。
//
// 参数：
//   - c：当前帧上下文；
//   - r：当前路由（/b/{view} 或 /b/item/<id>）。
func (a *App) bookmarkPage(c *ui.Context, r *ui.Route) {
	a.syncBookmarkView()
	ctl := a.bookmarkCtl
	view := ctl.List.View
	hiddenOpen := ctl.Gate.Status == bookmarkstate.GateOpen

	title := bookmarkstate.ViewLabel(view)
	subtitle := a.bookmarkSubtitle(view, hiddenOpen)
	hiddenView := view == domain.BookmarkViewHidden

	a.wbPageHead(c, r, title, subtitle, func() {
		a.bookmarkLayoutToggle(c)
		if hiddenView && hiddenOpen {
			if a.iconButton(c, buttonSpec{
				icon: lockIcon, text: "重新上锁", label: "重新上锁隐藏书签",
				meaning: "立即清空内存里的隐藏书签明文并重新上锁",
			}).Clicked() {
				a.lockBookmarkGate("已手动重新上锁")
				a.invalidate()
			}
		}
		if hiddenView {
			if a.iconButton(c, buttonSpec{
				icon: plusIcon, text: "新建隐藏书签", meaning: "新建一条需要电脑密码才能查看的隐藏书签",
				primary: true,
			}).Clicked() {
				a.openBookmarkCreate(true)
			}
			return
		}
		if a.iconButton(c, buttonSpec{
			icon: plusIcon, text: "新建书签", meaning: "新建一条书签", primary: true,
		}).Clicked() {
			a.openBookmarkCreate(false)
		}
	})

	if hiddenView && !hiddenOpen {
		a.bookmarkGate(c)
		return
	}
	items := a.bookmarkBookmarksForView(hiddenOpen)
	if len(items) == 0 {
		a.bookmarkEmpty(c, view, hiddenOpen)
		return
	}
	ui.Scroll(c).Grow(1).MinHeight(0).Padding(design.ContentPadTop, design.ContentPadX, design.ContentPadBot, design.ContentPadX).
		Children(func() {
			if a.bookmarkLayout() == domain.BookmarkLayoutList {
				ui.Column(c).FillWidth().Gap(design.SpaceXS).Children(func() {
					for _, b := range items {
						a.bookmarkRow(c, b, hiddenOpen)
					}
				})
				return
			}
			a.bookmarkCardGrid(c, items, hiddenOpen)
		})
}

// bookmarkLayout 返回当前生效的书签展示方式（存储在书签设置里）。
//
// 返回：domain.BookmarkLayoutList 或 domain.BookmarkLayoutCards（默认）。
func (a *App) bookmarkLayout() string {
	if a.store == nil {
		return domain.BookmarkLayoutCards
	}
	return a.store.Settings().Bookmarks.EffectiveLayout()
}

// setBookmarkLayout 切换并保存书签列表的展示方式：规范化后写入书签设置并落盘，
// 随后刷新界面并给出提示。
//
// 参数：
//   - layout：目标展示方式；未知值按默认卡片视图处理。
func (a *App) setBookmarkLayout(layout string) {
	choice := domain.BookmarkLayoutCards
	if layout == domain.BookmarkLayoutList {
		choice = domain.BookmarkLayoutList
	}
	next := a.store.Settings().Bookmarks
	next.Layout = settingsstate.BookmarkLayoutSetting(choice)
	if next.Layout == a.store.Settings().Bookmarks.Layout {
		a.invalidate()
		return
	}
	a.store.SetBookmarkSettings(next)
	a.persist()
	a.invalidate()
	a.notifySuccess("书签展示方式已切换：" + settingsstate.BookmarkLayoutLabel(next.Layout))
}

// bookmarkLayoutToggle 构建页头的书签展示方式分段控件：列显示与卡片视图互切，
// 选中项每帧由持久化的书签设置推导，切换后立即落盘。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) bookmarkLayoutToggle(c *ui.Context) {
	selected := 0
	if a.bookmarkLayout() == domain.BookmarkLayoutList {
		selected = 1
	}
	// labels 顺序固定为（卡片视图, 列显示），selected 是该顺序里的下标：
	// 默认卡片视图对应 0，列显示对应 1。
	seg := ui.Segmented(c, &selected, settingsstate.BookmarkLayoutCardsLabel, settingsstate.BookmarkLayoutListLabel).
		Label("书签展示方式")
	if seg.Changed() {
		if selected == 1 {
			a.setBookmarkLayout(domain.BookmarkLayoutList)
		} else {
			a.setBookmarkLayout(domain.BookmarkLayoutCards)
		}
	}
}

// bookmarkCardGrid 构建卡片视图：按可用内容宽度计算列数，把书签排成多列网格。
//
// 参数：
//   - c：当前帧上下文；
//   - items：当前视图 / 筛选下的书签；
//   - hiddenOpen：隐藏视图门禁是否已通过。
func (a *App) bookmarkCardGrid(c *ui.Context, items []domain.Bookmark, hiddenOpen bool) {
	n := a.bookmarkCardColumns(c)
	tracks := make([]ui.Track, n)
	for i := range tracks {
		tracks[i] = ui.Fr(1)
	}
	ui.Grid(c).FillWidth().ColumnTracks(tracks...).
		GapX(bookmarkCardGap).GapY(bookmarkCardGap).
		Children(func() {
			for _, b := range items {
				a.bookmarkCard(c, b, hiddenOpen)
			}
		})
}

// bookmarkCardColumns 计算卡片视图的列数：按窗口宽度减去图标栏、侧栏与内容区内边距
// 得到可用内容宽，再按单张卡片最小宽度均分，至少 1 列。
//
// 参数：
//   - c：当前帧上下文。
//
// 返回：列数（1 起）。
func (a *App) bookmarkCardColumns(c *ui.Context) int {
	winW, _ := c.Size()
	return bookmarkCardColumnsFor(winW, railWidthFor(c), a.layoutCtl.Sidebar)
}

// bookmarkCardColumnsFor 按窗口宽度、图标栏宽度与侧栏宽度计算卡片网格的列数。
//
// 参数：
//   - winW：窗口宽度（DIP）；
//   - railW：图标栏宽度（DIP）；
//   - sidebarW：模块侧栏宽度（DIP）。
//
// 返回：列数（至少 1）。
func bookmarkCardColumnsFor(winW, railW, sidebarW float32) int {
	// 窗口两侧外留白 8×2、图标栏、侧栏、分栏线 1、内容区左右内边距。
	avail := winW - 16 - railW - sidebarW - sidebarSplitLine - design.ContentPadX*2
	if avail <= 0 {
		return 1
	}
	n := int((avail + bookmarkCardGap) / (bookmarkCardMinWidth + bookmarkCardGap))
	if n < 1 {
		n = 1
	}
	return n
}

// bookmarkCard 构建卡片视图里的一张书签卡片：标题、域名、分类与标记、摘要、
// 访问次数；选中态高亮，隐藏书签未解锁时显示占位文案。
// 卡片上不摆动作按钮：8 个动作收进整张卡片的右键菜单（bookmarkCardMenu）。
// 整张卡片是一枚可聚焦的「按钮」：左键单击、回车与空格都选中它并在内置浏览器打开，
// 右键与 Shift+F10 / 菜单键都弹出同一份动作菜单；未选中时悬停抬亮底面与描边。
//
// 参数：
//   - c：当前帧上下文；
//   - b：书签；
//   - hiddenOpen：隐藏视图门禁是否已通过（这里用于标记展示）。
func (a *App) bookmarkCard(c *ui.Context, b domain.Bookmark, hiddenOpen bool) {
	t := c.Theme()
	_ = hiddenOpen
	selected := a.bookmarkCtl.List.Selected == b.ID
	lockedPlaceholder := b.Hidden && b.URL == ""
	title := bookmarkTitle(b)
	host := b.DisplayHost()

	card := ui.Column(c).FillWidth().Shrink(0).
		Padding(design.SpaceMD, design.SpaceLG).
		Radius(design.RadiusLG).Gap(design.SpaceSM).
		Background(design.GraphitePanel())
	// 底面：选中态优先（强调色描边 + 强调底），其次悬停态（抬亮底面 + 更亮的描边）。
	switch {
	case selected:
		card.Border(1, t.Accent).Background(design.GraphiteAccentSoft())
	case card.Hovered():
		card.Border(1, design.GraphiteLineStrong()).Background(design.GraphiteRaised())
	default:
		card.Border(1, t.Border)
	}
	// 可聚焦 + 键盘焦点环：Tab 能到达，Enter / Space 由 mygo 转成点击，
	// 聚焦时 Shift+F10 与菜单键由 mygo 就地弹出这张卡片的右键菜单。
	widget.FocusRing(card, design.RadiusLG).Focusable()
	card.ContextMenu(func(m *ui.Menu) { a.bookmarkCardMenu(c, m, b, lockedPlaceholder) })
	card.Children(func() {
		// 第一行：标题 + 标记，标题可占两行。
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceXS).Children(func() {
			ui.Text(c, title).FontSize(design.FontTitle).FontWeight(600).
				TextColor(t.Text).MaxLines(2).Ellipsis("…").Shrink(1)
			ui.Spacer(c)
			bookmarkMarks(c, t, b)
		})
		// 第二行：域名、分类徽标与访问次数。
		if host != "" || b.Category != "" || b.VisitCount > 0 {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
				if host != "" {
					ui.Text(c, host).FontSize(design.FontCaption).TextColor(design.GraphiteText3()).
						SingleLine().Ellipsis("…").Shrink(1)
				}
				if b.Category != "" {
					bookmarkChip(c, t, b.Category, design.GraphiteText3())
				}
				ui.Spacer(c)
				if b.VisitCount > 0 {
					ui.Text(c, "访问 "+strconvItoa(b.VisitCount)+" 次").FontSize(design.FontCaption).
						TextColor(design.GraphiteText3()).Shrink(0)
				}
			})
		}
		// 摘要（有则显示；锁定占位给引导文案）。
		if !lockedPlaceholder && strings.TrimSpace(b.Summary) != "" {
			ui.Text(c, b.Summary).FontSize(design.FontSmall).TextColor(t.TextMuted).
				MaxLines(2).Ellipsis("…").FillWidth()
		} else if lockedPlaceholder {
			ui.Text(c, "解锁隐藏视图后可查看地址与内容").FontSize(design.FontSmall).
				TextColor(design.GraphiteText3())
		}
	})
	// 左键单击（或聚焦后回车 / 空格）整张卡片：选中并在内置浏览器打开这条书签。
	// 右键只弹上下文菜单，不会走到这里（mygo 把次级按键的点击单独计给右键）。
	if card.Clicked() {
		a.activateBookmark(b.ID)
	}
}

// bookmarkSubtitle 返回书签页头右侧的副信息：计数与当前的分类 / 搜索筛选说明。
//
// 参数：
//   - view：当前视图；
//   - hiddenOpen：隐藏视图门禁是否已通过。
//
// 返回：副标题文本（不含标题本身）。
func (a *App) bookmarkSubtitle(view string, hiddenOpen bool) string {
	ctl := a.bookmarkCtl
	items := a.bookmarkBookmarksForView(hiddenOpen)
	parts := []string{"共 " + strconvItoa(len(items)) + " 条"}
	if cat := ctl.List.Category; cat != "" {
		parts = append(parts, "分类："+cat)
	}
	if q := strings.TrimSpace(ctl.List.Query); q != "" {
		parts = append(parts, "搜索："+q)
	}
	return strings.Join(parts, " · ")
}

// bookmarkEmpty 构建书签列表的空态：按视图与筛选条件给出不同的引导文案。
//
// 参数：
//   - c：当前帧上下文；
//   - view：当前视图；
//   - hiddenOpen：隐藏视图门禁是否已通过。
func (a *App) bookmarkEmpty(c *ui.Context, view string, hiddenOpen bool) {
	ctl := a.bookmarkCtl
	if strings.TrimSpace(ctl.List.Query) != "" || ctl.List.Category != "" {
		desc := "换个关键词或分类试试。"
		if hiddenOpen && view == domain.BookmarkViewHidden {
			desc = "未解锁的隐藏书签里没有匹配项，或换个关键词试试。"
		}
		wbEmpty(c, searchIcon, "没有匹配的书签", desc, func() {
			if a.iconButton(c, buttonSpec{
				icon: eraserIcon, text: "清空筛选", meaning: "清除搜索词与分类筛选",
			}).Clicked() {
				ctl.List.Query = ""
				ctl.List.Category = ""
				a.invalidate()
			}
		})
		return
	}
	switch view {
	case domain.BookmarkViewFrequent:
		wbEmpty(c, flameIcon, "还没有常用书签", "在书签行上点「常用」，把每天都要打开的网站标出来。", nil)
	case domain.BookmarkViewFavorite:
		wbEmpty(c, starIcon, "还没有收藏书签", "在书签行上点「收藏」，把值得反复回看的内容收在这里。", nil)
	case domain.BookmarkViewHidden:
		wbEmpty(c, eyeOffIcon, "还没有隐藏书签", "新建书签时勾选「隐藏」，地址与标题会加密保存，磁盘上不会留下明文。", func() {
			if a.iconButton(c, buttonSpec{
				icon: plusIcon, text: "新建隐藏书签", meaning: "新建一条需要电脑密码才能查看的隐藏书签",
				primary: true,
			}).Clicked() {
				a.openBookmarkCreate(true)
			}
		})
	default:
		wbEmpty(c, bookmarkIcon, "还没有书签", "把常逛的网站收进来，按分类整理。支持标记常用 / 收藏，也可以隐藏起来。", func() {
			if a.iconButton(c, buttonSpec{
				icon: plusIcon, text: "新建书签", meaning: "新建一条书签", primary: true,
			}).Clicked() {
				a.openBookmarkCreate(false)
			}
		})
	}
}

// bookmarkGate 构建隐藏视图未解锁时的门禁区：输入电脑密码验证后展示隐藏书签；
// 密码只在内存里，校验后立即清空，输入框用密码掩码显示。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) bookmarkGate(c *ui.Context) {
	t := c.Theme()
	g := &a.bookmarkCtl.Gate
	checking := g.Status == bookmarkstate.GateChecking
	ui.Column(c).Grow(1).AlignItems(ui.Center).PaddingTop(design.WBEmptyPadTop).
		Gap(design.SpaceMD).PaddingLeft(design.Space2XL).PaddingRight(design.Space2XL).
		Children(func() {
			ui.Icon(c, lockIcon).FontSize(design.WBEmptyIconSize).TextColor(design.GraphiteDisabled())
			ui.Text(c, "隐藏书签需要电脑密码").FontSize(design.FontTitle).FontWeight(600)
			ui.Text(c, "使用当前电脑的登录密码解锁查看；解锁后闲置 5 分钟自动重新上锁。").
				FontSize(design.FontBody).TextColor(t.TextMuted).
				Wrap().MaxWidth(380).TextAlign(ui.Center)
			input := ui.TextInput(c, &g.Password).Password().
				Placeholder("输入电脑密码").Label("电脑密码").Width(280).AutoFocus()
			if input.Changed() {
				g.Err = ""
			}
			if input.Submitted() && !checking {
				a.submitBookmarkGate()
			}
			if g.Err != "" {
				ui.Text(c, g.Err).FontSize(design.FontSmall).TextColor(t.Danger)
			}
			if checking {
				ui.Text(c, "正在校验电脑密码…").FontSize(design.FontSmall).TextColor(t.TextMuted)
			}
			if a.iconButton(c, buttonSpec{
				icon: lockOpenIcon, text: "解锁", label: "解锁隐藏书签",
				meaning: "验证电脑密码后查看隐藏书签", primary: true,
			}).Disabled(checking).Clicked() {
				a.submitBookmarkGate()
			}
		})
}

// bookmarkRow 构建一条紧凑单列行卡片（列显示）：标题、域名、分类与标记、摘要、
// 以及动作按钮行。
//
// 参数：
//   - c：当前帧上下文；
//   - b：书签；
//   - hiddenOpen：隐藏视图门禁是否已通过（未通过时隐藏书签不出现，这里用于标记展示）。
func (a *App) bookmarkRow(c *ui.Context, b domain.Bookmark, hiddenOpen bool) {
	t := c.Theme()
	_ = hiddenOpen
	selected := a.bookmarkCtl.List.Selected == b.ID
	lockedPlaceholder := b.Hidden && b.URL == ""
	title := bookmarkTitle(b)
	host := b.DisplayHost()

	card := ui.Column(c).FillWidth().Shrink(0).
		Padding(design.SpaceMD, design.SpaceLG).
		Radius(design.RadiusLG).Gap(design.SpaceXS).
		Background(design.GraphitePanel())
	if selected {
		card.Border(1, t.Accent).Background(design.GraphiteAccentSoft())
	} else {
		card.Border(1, t.Border)
	}
	card.Children(func() {
		// 第一行：标题 + 域名 + 分类 + 标记。
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
			ui.Text(c, title).FontSize(design.FontTitle).FontWeight(600).
				TextColor(t.Text).SingleLine().Ellipsis("…").Shrink(1)
			if host != "" {
				ui.Text(c, host).FontSize(design.FontCaption).TextColor(design.GraphiteText3()).
					SingleLine().Shrink(0)
			}
			if b.Category != "" {
				bookmarkChip(c, t, b.Category, design.GraphiteText3())
			}
			bookmarkMarks(c, t, b)
			ui.Spacer(c)
		})
		// 第二行：摘要（有则显示）。
		if !lockedPlaceholder && strings.TrimSpace(b.Summary) != "" {
			ui.Text(c, b.Summary).FontSize(design.FontSmall).TextColor(t.TextMuted).
				SingleLine().Ellipsis("…").FillWidth()
		} else if lockedPlaceholder {
			ui.Text(c, "解锁隐藏视图后可查看地址与内容").FontSize(design.FontSmall).
				TextColor(design.GraphiteText3())
		}
		// 第三行：访问次数 + 动作按钮。
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceXXS).Children(func() {
			if b.VisitCount > 0 {
				ui.Text(c, "访问 "+strconvItoa(b.VisitCount)+" 次").FontSize(design.FontCaption).
					TextColor(design.GraphiteText3()).Shrink(0)
			}
			ui.Spacer(c)
			a.bookmarkActions(c, b, lockedPlaceholder)
		})
	})
}

// bookmarkTitle 返回书签在列表与卡片里展示的标题：隐藏书签未解锁（地址为空）时用占位文案。
//
// 参数：
//   - b：书签。
//
// 返回：展示标题。
func bookmarkTitle(b domain.Bookmark) string {
	if b.Hidden && b.URL == "" {
		return "隐藏书签（未解锁）"
	}
	return b.DisplayTitle()
}

// bookmarkMarks 在书签行 / 卡片上展示常用、收藏与隐藏标记图标。
//
// 参数：
//   - c：当前帧上下文；
//   - t：主题；
//   - b：书签。
func bookmarkMarks(c *ui.Context, t *ui.Theme, b domain.Bookmark) {
	if b.Frequent {
		ui.Icon(c, flameIcon).FontSize(design.IconInline).TextColor(t.Warning).Shrink(0)
	}
	if b.Favorite {
		ui.Icon(c, starIcon).FontSize(design.IconInline).TextColor(t.Accent).Shrink(0)
	}
	if b.Hidden {
		ui.Icon(c, eyeOffIcon).FontSize(design.IconInline).TextColor(design.GraphiteText3()).Shrink(0)
	}
}

// bookmarkAction 表示一条书签的一个动作：在列显示里是图标 + 文字按钮，在卡片视图里是
// 右键菜单项；两种形态共用同一批文案、语义与禁用规则。
type bookmarkAction struct {
	icon     *ui.SVG
	text     string // 按钮与右键菜单项上的可见文字
	label    string // 无障碍名（列显示的按钮用）
	meaning  string // 气泡里的含义
	disabled bool   // 当前是否禁用（隐藏书签占位、地址为空等）
	group    bool   // 真时在右键菜单里与上一项之间加一条分隔线
	danger   bool   // 真时右键菜单项用危险色（删除）
	on       func(c *ui.Context)
}

// bookmarkActionsFor 返回一条书签的 8 个动作（打开 / 复制 / 编辑 / 常用 / 收藏 /
// 分享 / 海报 / 删除）及其当前的禁用状态：列显示把它们渲染成按钮行，
// 卡片视图把它们渲染成整张卡片的右键菜单，两处共用这一份定义。
//
// 参数：
//   - b：书签；
//   - lockedPlaceholder：隐藏书签是否处于未解锁占位态（禁用除删除外的动作）。
//
// 返回：按展示顺序排列的动作列表。
func (a *App) bookmarkActionsFor(b domain.Bookmark, lockedPlaceholder bool) []bookmarkAction {
	title := bookmarkTitle(b)
	freqText, freqLabel := "常用", "设为常用："+title
	if b.Frequent {
		freqText, freqLabel = "取消常用", "取消常用："+title
	}
	favText, favLabel := "收藏", "设为收藏："+title
	if b.Favorite {
		favText, favLabel = "取消收藏", "取消收藏："+title
	}
	return []bookmarkAction{
		{icon: externalIcon, text: "打开", label: "打开书签：" + title,
			meaning:  "在内置浏览器中打开这条书签",
			disabled: lockedPlaceholder,
			on: func(*ui.Context) {
				a.activateBookmark(b.ID)
			}},
		{icon: copyIcon, text: "复制", label: "复制书签链接：" + title,
			meaning:  "复制书签链接到剪贴板",
			disabled: lockedPlaceholder || b.URL == "",
			on: func(c *ui.Context) {
				c.WriteClipboard(b.URL)
				a.notifySuccess("链接已复制到剪贴板")
			}},
		{icon: editIcon, text: "编辑", label: "编辑书签：" + title,
			meaning:  "编辑书签的标题、地址、摘要与分类",
			disabled: lockedPlaceholder,
			on: func(*ui.Context) {
				a.bookmarkCtl.List.Selected = b.ID
				a.openBookmarkEdit(b.ID)
			}},
		{icon: flameIcon, text: freqText, label: freqLabel,
			meaning:  "切换常用标记",
			disabled: lockedPlaceholder,
			group:    true,
			on: func(*ui.Context) {
				a.toggleBookmarkFlag(b.ID, true)
			}},
		{icon: starIcon, text: favText, label: favLabel,
			meaning:  "切换收藏标记",
			disabled: lockedPlaceholder,
			on: func(*ui.Context) {
				a.toggleBookmarkFlag(b.ID, false)
			}},
		{icon: shareIcon, text: "分享", label: "分享书签：" + title,
			meaning:  "生成限时分享链接",
			disabled: lockedPlaceholder,
			group:    true,
			on: func(*ui.Context) {
				a.bookmarkCtl.List.Selected = b.ID
				a.openShareModal(b.ID)
			}},
		{icon: imageIcon, text: "海报", label: "生成海报：" + title,
			meaning:  "生成海报分享卡片",
			disabled: lockedPlaceholder,
			on: func(*ui.Context) {
				a.bookmarkCtl.List.Selected = b.ID
				a.openBookmarkPoster(b.ID)
			}},
		{icon: trashIcon, text: "删除", label: "删除书签：" + title,
			meaning: "删除这条书签及其分享链接",
			group:   true,
			danger:  true,
			on: func(*ui.Context) {
				a.askRemoveBookmark(b.ID)
			}},
	}
}

// bookmarkActions 构建列显示（紧凑单列行）里的 8 个动作按钮：文案、语义与禁用规则
// 取自 bookmarkActionsFor，与卡片视图的右键菜单完全一致。
//
// 参数：
//   - c：当前帧上下文；
//   - b：书签；
//   - lockedPlaceholder：隐藏书签是否处于未解锁占位态（禁用除删除外的动作）。
func (a *App) bookmarkActions(c *ui.Context, b domain.Bookmark, lockedPlaceholder bool) {
	for _, act := range a.bookmarkActionsFor(b, lockedPlaceholder) {
		clicked := a.iconButton(c, buttonSpec{
			icon: act.icon, text: act.text, label: act.label, meaning: act.meaning,
		}).Disabled(act.disabled).Clicked()
		if clicked && act.on != nil {
			act.on(c)
		}
	}
}

// bookmarkCardMenu 构建卡片视图的右键菜单：8 个动作按组排开（打开 / 复制 / 编辑、
// 常用 / 收藏、分享 / 海报、删除），删除项用危险色；文案、语义与禁用规则与
// 列显示的按钮行同源。
//
// 参数：
//   - c：当前帧上下文（「复制」要用它的剪贴板能力）；
//   - m：菜单构建器；
//   - b：书签；
//   - lockedPlaceholder：隐藏书签是否处于未解锁占位态（禁用除删除外的动作）。
func (a *App) bookmarkCardMenu(c *ui.Context, m *ui.Menu, b domain.Bookmark, lockedPlaceholder bool) {
	for _, act := range a.bookmarkActionsFor(b, lockedPlaceholder) {
		if act.group {
			m.Separator()
		}
		item := m.Item(act.text).Disabled(act.disabled)
		if act.danger {
			item.Danger()
		}
		if item.Chosen() && act.on != nil {
			act.on(c)
		}
	}
}

// bookmarkChip 构建一枚只读的分类徽标（小号文字 + 描边 + 圆角）。
//
// 参数：
//   - c：当前帧上下文；
//   - t：主题；
//   - text：徽标文字；
//   - color：文字色。
func bookmarkChip(c *ui.Context, t *ui.Theme, text string, color ui.Color) {
	ui.Row(c).Shrink(0).Height(design.WBItemBadgeHeight).Padding(0, 6).
		Radius(design.RadiusSM).AlignItems(ui.Center).
		Background(design.GraphiteRaised()).Border(1, t.Border).
		Children(func() {
			ui.Text(c, text).FontSize(design.FontCaption).TextColor(color).
				SingleLine().Ellipsis("…").MaxWidth(120)
		})
}

// openBookmarkPoster 打开海报弹层：引用当天推荐里该书的文案（若有）。
//
// 参数：
//   - id：书签 ID。
func (a *App) openBookmarkPoster(id string) {
	copyText := ""
	if rec, ok := a.recommendByDate(workstate.TodayStr()); ok && rec.AddedID == id {
		copyText = rec.CopyAdded
	}
	a.openPosterModal(id, copyText)
}

// bookmarkShareStateText 返回一条分享记录当前状态的界面文案。
//
// 参数：
//   - sh：分享记录；
//   - now：当前时间。
//
// 返回：有效 / 已提前失效 / 已过期 / 次数已用完。
func bookmarkShareStateText(sh domain.BookmarkShare, now time.Time) string {
	switch {
	case sh.Revoked:
		return "已提前失效"
	case sh.Expired(now):
		return "已过期"
	case sh.Exhausted():
		return "次数已用完"
	default:
		return "有效"
	}
}
