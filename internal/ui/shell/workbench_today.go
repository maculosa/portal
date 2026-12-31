// 文件：internal/ui/shell/workbench_today.go
// 功能：今日页（/w/today）：页头 + 三段列表（今日 / 已过期 / 以后再说）+
//       顶部悬浮的玻璃捕捉胶囊 + 滚动边缘。行由 workstate.TodayEntries 派生。
// 作者：Portal
// 日期：2026-12-28

package shell

import (
	"strconv"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
	"cc.banmao.portal/portal/internal/ui/workstate"
)

// todayListPadTop 是今日页滚动列表的上内边距：让出捕捉胶囊的高度（胶囊 top 12 + 高 56 + 10）。
const todayListPadTop = design.WBTodayHeroTop + design.WBTodayHeroHeight + 10

// todayPage 构建今日页主区：页头 + （滚动列表 / 滚动边缘 / 悬浮捕捉胶囊）三层栈。
// 顺序即绘制顺序：Scroll → ScrollEdge → 胶囊，胶囊才采样得到前两者。
//
// 参数：
//   - c：当前帧上下文；
//   - r：当前路由。
func (a *App) todayPage(c *ui.Context, r *ui.Route) {
	today := workstate.TodayStr()
	a.workCtl.Ensure(today)
	st := &a.workCtl.Today
	date := st.Date
	if date == "" {
		date = today
	}
	entries := workstate.TodayEntries(a.store.Items(), date, today)
	a.wbPageHead(c, r, "今日", workstate.DateLabel(date), func() {
		a.todayOverflow(c, date, today)
	})
	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		a.todayList(c, entries, date, today)
		a.todayEdge(c)
		a.todayCapture(c)
	})
}

// todayOverflow 构建今日页头的 ⋯ 溢出菜单：回到今天、去整理收件箱、顺延全部已过期。
//
// 参数：
//   - c：当前帧上下文；
//   - date：正在查看的日期；
//   - today：真实今天。
func (a *App) todayOverflow(c *ui.Context, date, today string) {
	overflowMenu(c, "更多今日操作", "更多今日操作", func(m *ui.Menu) {
		if m.Item("回到今天").Chosen() {
			a.workCtl.ResetDate(today)
		}
		if m.Item("去整理收件箱").Chosen() {
			a.openWorkbench(pathInbox)
		}
		if m.Item("顺延全部已过期").Chosen() {
			a.deferOverdue(date)
		}
	})
}

// todayList 构建今日页的滚动列表：三段（今日 / 已过期 / 以后再说）按派生结果渲染。
// 计数为 0 的分段不出现段头；三段全空时只渲染空态块。
//
// 参数：
//   - c：当前帧上下文；
//   - entries：workstate.TodayEntries 的输出；
//   - date：正在查看的日期；
//   - today：真实今天。
func (a *App) todayList(c *ui.Context, entries []workstate.TodayEntry, date, today string) {
	ui.Scroll(c).Grow(1).Padding(todayListPadTop, design.ContentPadX, design.ContentPadBot, design.ContentPadX).
		Children(func() {
			ui.Column(c).FillWidth().Gap(design.SpaceXXS).Children(func() {
				// 每日书签推荐卡片固定出现在今日列表顶部（与是否有待办无关）。
				a.todayBookmarkCard(c)
				if len(entries) == 0 {
					a.todayEmpty(c, today)
					return
				}
				folded := a.workCtl.Collapsed(workstate.SectionSomeday)
				for _, e := range entries {
					e := e
					if e.Header {
						a.todaySectionHead(c, e, date)
						continue
					}
					if e.Section == workstate.SectionSomeday && folded {
						continue
					}
					a.todayRow(c, e)
				}
			})
		})
}

// todaySectionHead 构建段头行：「今日 N」/「已过期 N」+「全部顺延到今天」/
// 「以后再说 N」+ 折叠切换。
//
// 参数：
//   - c：当前帧上下文；
//   - e：段头行（Header 为真）；
//   - date：正在查看的日期。
func (a *App) todaySectionHead(c *ui.Context, e workstate.TodayEntry, date string) {
	t := c.Theme()
	ui.Row(c).FillWidth().Height(design.WBSectionHeadHeight).Shrink(0).
		AlignItems(ui.Center).Gap(design.SpaceXS).
		Padding(design.SpaceSM, design.WBItemIndent, 0, design.WBItemIndent).Children(func() {
		ui.Text(c, e.Title).FontSize(design.FontCaption).FontWeight(600).TextColor(t.TextMuted)
		ui.Text(c, strconv.Itoa(e.Count)).FontSize(design.FontCaption).
			TextColor(design.GraphiteText3())
		ui.Spacer(c)
		switch e.Section {
		case workstate.SectionOverdue:
			a.todaySmallButton(c, "全部顺延到今天", "", func() { a.deferOverdue(date) })
		case workstate.SectionSomeday:
			label := "折叠以后再说"
			if a.workCtl.Collapsed(workstate.SectionSomeday) {
				label = "展开以后再说"
			}
			a.todaySmallButton(c, label, "", func() {
				a.workCtl.ToggleCollapsed(workstate.SectionSomeday)
				a.invalidate()
			})
		}
	})
}

// todaySmallButton 构建段头右侧的小按钮（12px、无底、悬停提亮）。
//
// 参数：
//   - c：当前帧上下文；
//   - label：可见文字，同时是默认的无障碍名；
//   - name：无障碍名；空时用 label；
//   - run：点击后的动作。
func (a *App) todaySmallButton(c *ui.Context, label, name string, run func()) {
	if name == "" {
		name = label
	}
	b := ui.ButtonBase(c).Label(name).Tooltip(name).Height(22).Padding(0, design.SpaceSM).
		Radius(design.RadiusSM).Justify(ui.Center).AlignItems(ui.Center)
	if b.Hovered() {
		b.Background(design.GraphiteRaised())
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(design.FontCaption).TextColor(design.GraphiteText3()).SingleLine()
	})
	if b.Clicked() && run != nil {
		run()
	}
}

// todayRow 构建今日页的一条工作项：勾选框 + 标题 + 项目徽标 + 提示。
// 整行是一个按钮：点标题（或行任意处）切换完成状态；已完成的行置灰并加删除线。
//
// 参数：
//   - c：当前帧上下文；
//   - e：工作项行。
func (a *App) todayRow(c *ui.Context, e workstate.TodayEntry) {
	t := c.Theme()
	it := e.Item
	done := it.Status == domain.ItemDone
	// 整行可点：无障碍名就是标题，测试与读屏都按标题定位（tt.Click(标题) 即切换完成）。
	row := ui.ButtonBase(c).Label(it.Title).Tooltip(it.Title).FillWidth().Shrink(0).
		Height(design.WBItemRowHeight).AlignItems(ui.Center).Gap(design.WBItemGap).
		Padding(0, design.WBItemIndent).Radius(design.RadiusSM).Checked(done)
	switch {
	case a.workCtl.Today.Selected == it.ID:
		row.Background(design.GraphiteAccentSoft())
	case row.Hovered():
		row.Background(design.GraphiteRaised())
	}
	row.Children(func() {
		// 勾选框：纯绘制（整行已经是一个按钮，不再嵌套第二个可点控件）。
		box := ui.Box(c).Size(16, 16).Shrink(0).Radius(design.RadiusSM).AlignItems(ui.Center).Justify(ui.Center)
		if done {
			box.Background(t.Accent)
			box.Children(func() {
				ui.Icon(c, checkIcon).FontSize(11).TextColor(design.GraphiteOnAccent())
			})
		} else {
			box.Background(ui.Transparent).Border(1, design.GraphiteLineStrong())
		}
		title := ui.Text(c, it.Title).FontSize(design.FontBody).FontWeight(500).
			SingleLine().Ellipsis("…").Shrink(1).Grow(1)
		if done {
			title.TextColor(design.WBItemDoneText(t)).Strikethrough()
		} else {
			title.TextColor(t.Text)
		}
		if p := a.wbProject(it.ProjectID); p != nil {
			wbProjectChip(c, p.Name)
		} else if it.ProjectID != "" {
			ui.Text(c, "项目已移除").FontSize(design.FontCaption).
				TextColor(design.WBAttention(t)).Shrink(0)
		}
		if e.Hint != "" {
			ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(design.SpaceXS).Children(func() {
				ui.Box(c).Size(6, 6).Radius(design.RadiusFull).
					Background(design.WBAttention(t))
				ui.Text(c, e.Hint).FontSize(design.FontCaption).
					TextColor(design.WBAttention(t)).SingleLine()
			})
		}
	})
	if row.Clicked() {
		a.workCtl.Today.Selected = it.ID
		a.toggleItemDone(it.ID, done)
	}
}

// wbProjectChip 构建行内只读的项目徽标：18 高、中性面、名字最多 120 宽。
//
// 参数：
//   - c：当前帧上下文；
//   - name：项目名。
func wbProjectChip(c *ui.Context, name string) {
	t := c.Theme()
	ui.Row(c).Shrink(0).Height(design.WBItemBadgeHeight).Padding(0, 6).
		Radius(design.RadiusSM).AlignItems(ui.Center).
		Background(design.WBProjectBadgeBackdrop(t)).Border(1, t.Border).
		TextColor(design.WBProjectBadgeText(t)).Children(func() {
		ui.Text(c, name).FontSize(design.FontCaption).SingleLine().Ellipsis("…").MaxWidth(120)
	})
}

// todayEmpty 构建今日页的空态：工作台全空、收件箱有条目、只是今天没有安排三种文案。
//
// 参数：
//   - c：当前帧上下文；
//   - today：真实今天。
func (a *App) todayEmpty(c *ui.Context, today string) {
	wb := a.store.Workbench()
	inbox := len(workstate.InboxItems(a.store.Items(), false))
	desc := "用上面的输入框记一件要做的事，或从收件箱挑三件安排到今天。"
	switch {
	case len(wb.Items) == 0 && len(wb.Notes) == 0 && len(wb.Reviews) == 0:
		desc = "工作台是空的。先记下三件要做的事——按 " + bindingLabel(ui.Cmd, ui.KeyN) + " 或在下面输入框回车。"
	case inbox > 0:
		desc = "收件箱里有 " + strconv.Itoa(inbox) + " 条待整理，挑几件安排到今天。"
	}
	wbEmpty(c, listChecksIcon, "今天还没有安排", desc, func() {
		if a.iconButton(c, buttonSpec{
			icon: plusIcon, text: "写下一个念头", meaning: "把光标放到捕捉框", primary: true,
		}).Clicked() {
			a.workCtl.Today.CaptureFocus = true
			a.invalidate()
		}
		if inbox > 0 {
			if a.iconButton(c, buttonSpec{
				icon: inboxIcon, text: "去收件箱挑事", meaning: "打开收件箱把念头安排到今天",
			}).Clicked() {
				a.openWorkbench(pathInbox)
			}
		}
	})
}

// todayEdge 在滚动内容顶部画一条 Soft 滚动边缘：内容滚到胶囊下面时淡入内容底色，
// 避免 13px 正文透过玻璃与胶囊里的文字重影。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) todayEdge(c *ui.Context) {
	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(design.WBScrollEdgeHeight).
		PassThrough().
		Material(glass.ScrollEdge{Background: design.WBScrollEdgeBackground(c.Theme())})
}

// todayCapture 构建今日页顶部的捕捉胶囊：悬浮在列表之上，点一下就能打字。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) todayCapture(c *ui.Context) {
	st := &a.workCtl.Today
	bar := ui.Row(c).Absolute().Top(design.WBTodayHeroTop).
		Left(design.WBTodayHeroPadX).Right(design.WBTodayHeroPadX).
		Height(design.WBTodayHeroHeight).AlignItems(ui.Center).Gap(design.WBTodayHeroGap).
		Padding(0, design.SpaceLG)
	bar = widget.WBTodayHeroGlass(c, bar)
	bar.Shadow(0, 6, 20, 0, ui.RGBA(0, 0, 0, 0.18))
	bar.Children(func() {
		ui.Icon(c, plusIcon).FontSize(design.IconInline).TextColor(design.GraphiteText3())
		input := ui.TextInput(c, &st.Capture).Label("快速捕捉").
			Placeholder("记一件要做的事，回车存入收件箱").
			Grow(1).Height(design.RowToolbar).FontSize(design.FontBody).
			Background(ui.Transparent).Border(0, ui.Transparent)
		if st.CaptureFocus {
			input.Focus()
			st.CaptureFocus = false // 焦点请求只消费一次
		}
		if input.Submitted() {
			a.captureItem()
		}
		ui.Text(c, "↵").FontSize(design.FontCaption).TextColor(design.GraphiteText3()).
			Tooltip("回车存入收件箱")
	})
}
