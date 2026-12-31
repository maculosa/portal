// 文件：internal/ui/shell/workbench_sidebar.go
// 功能：工作台四页的侧栏：今日（日期导航 + 进度）、收件箱（搜索 + 分段 + 计数）、
//       笔记（搜索 + 列表）、回顾（区间分段 + 四项读数 + 连续天数）。
// 作者：Portal
// 日期：2026-12-28

package shell

import (
	"strconv"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/workstate"
)

// workbenchSidebar 按当前工作台路由分派到四页各自的侧栏。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) workbenchSidebar(c *ui.Context) {
	a.workCtl.Ensure(workstate.TodayStr())
	switch a.router.Path() {
	case pathInbox:
		a.inboxSidebar(c)
	case pathNotes:
		a.notesSidebar(c)
	case pathReview:
		a.reviewSidebar(c)
	default:
		a.todaySidebar(c)
	}
}

// sideGhostButton 构建侧栏里的幽灵按钮（12px、内凹底、悬停提亮）。
//
// 参数：
//   - c：当前帧上下文；
//   - label：可见文字，同时是无障碍名；
//   - tip：气泡说明，空表示不加提示；
//   - inRow：是否放在横向 Row 里（true 用 Grow(1) 均分宽度；false 用 FillWidth 撑满整行）；
//   - run：点击后的动作。
func (a *App) sideGhostButton(c *ui.Context, label, tip string, inRow bool, run func()) {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Height(28).Padding(0, design.SpaceSM).
		Radius(design.RadiusMD).Justify(ui.Center).AlignItems(ui.Center).
		Border(1, design.GraphiteLine()).Background(design.GraphiteInset())
	if tip != "" {
		b.Tooltip(tip)
	}
	// Row 里用 Grow(1) 均分横向宽度；纵向 Column 里用 FillWidth——曾经误用 Grow(1)，
	// 结果按钮在纵向也吃掉全部剩余高度，被拉成一整条竖块。
	if inRow {
		b.Grow(1)
	} else {
		b.FillWidth()
	}
	if b.Hovered() {
		b.Background(design.GraphiteRaised())
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(design.FontSmall).TextColor(t.Text).SingleLine()
	})
	if b.Clicked() && run != nil {
		run()
	}
}

// sideDivider 构建侧栏里的 1 DIP 分界线。
func sideDivider(c *ui.Context) {
	ui.Box(c).FillWidth().Height(1).Shrink(0).Background(design.GraphiteLine())
}

// sideStatRow 构建侧栏里的一行只读统计（左标题、右数值）。
//
// 参数：
//   - c：当前帧上下文；
//   - label：左侧名称；
//   - value：右侧数值文本；
//   - strong：是否用大号等宽数字（回顾页四项读数用）。
func sideStatRow(c *ui.Context, label, value string, strong bool) {
	t := c.Theme()
	ui.Row(c).FillWidth().Height(28).Shrink(0).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(design.FontSmall).TextColor(t.TextMuted).Grow(1).SingleLine()
		size := design.FontSmall
		if strong {
			size = design.FontTitle
		}
		ui.Text(c, value).FontSize(size).FontWeight(500).TextColor(t.Text).Shrink(0)
	})
}

// todaySidebar 构建今日页侧栏：日期标题 + 前一天 / 后一天 / 回到今天 + 进度卡 +
// 「去整理收件箱 N」+ 已过期 / 以后再说两行只读统计。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) todaySidebar(c *ui.Context) {
	t := c.Theme()
	today := workstate.TodayStr()
	st := &a.workCtl.Today
	date := st.Date
	if date == "" {
		date = today
	}
	items := a.store.Items()
	entries := workstate.TodayEntries(items, date, today)
	var openToday, doneToday, overdue, someday int
	for _, e := range entries {
		if e.Header {
			switch e.Section {
			case workstate.SectionOverdue:
				overdue = e.Count
			case workstate.SectionSomeday:
				someday = e.Count
			}
			continue
		}
		if e.Section != workstate.SectionToday {
			continue
		}
		if e.Item.Status == domain.ItemDone {
			doneToday++
		} else {
			openToday++
		}
	}
	total := openToday + doneToday
	inbox := len(workstate.InboxItems(items, false))

	ui.Column(c).Grow(1).MinHeight(0).Padding(design.SpaceMD, design.SpaceLG).
		Gap(design.SpaceSM).Children(func() {
		ui.Text(c, workstate.DateLabel(date)).FontSize(design.FontTitle).FontWeight(600).SingleLine()
		ui.Row(c).FillWidth().Shrink(0).Gap(design.SpaceXS).Children(func() {
			a.sideGhostButton(c, "前一天", "查看前一天的安排", true, func() {
				if d := workstate.ShiftDate(date, -1); d != "" {
					a.workCtl.SelectDate(d)
					a.invalidate()
				}
			})
			a.sideGhostButton(c, "后一天", "查看后一天的安排", true, func() {
				if d := workstate.ShiftDate(date, 1); d != "" {
					a.workCtl.SelectDate(d)
					a.invalidate()
				}
			})
			a.sideGhostButton(c, "回到今天", "回到今天的安排", true, func() {
				a.workCtl.ResetDate(today)
				a.invalidate()
			})
		})
		// 进度卡：今日 2 / 3 完成 + 进度条。
		ui.Column(c).FillWidth().Shrink(0).Padding(design.SpaceMD).Gap(design.SpaceSM).
			Radius(design.RadiusLG).Background(design.GraphitePanel()).Border(1, t.Border).
			Children(func() {
				ui.Textf(c, "今日 %d / %d 完成", doneToday, total).
					FontSize(design.FontSmall).FontWeight(500).TextColor(t.Text).SingleLine()
				gauge := ui.Box(c).FillWidth().Height(4).Radius(design.RadiusFull).
					Background(design.GraphiteInset())
				gauge.Children(func() {
					if total > 0 && doneToday > 0 {
						ui.Box(c).Height(4).Radius(design.RadiusFull).Background(t.Accent).
							WidthPercent(float32(doneToday) / float32(total) * 100)
					}
				})
			})
		if inbox > 0 {
			a.sideGhostButton(c, "去整理收件箱 "+strconv.Itoa(inbox), "打开收件箱把念头安排到今天",
				false, func() { a.openWorkbench(pathInbox) })
		}
		if overdue > 0 || someday > 0 {
			sideDivider(c)
			if overdue > 0 {
				sideStatRow(c, "已过期", strconv.Itoa(overdue), false)
			}
			if someday > 0 {
				sideStatRow(c, "以后再说", strconv.Itoa(someday), false)
			}
		}
	})
}

// inboxSidebar 构建收件箱侧栏：搜索框（⌘F）+ 待整理 / 已归档分段 + 底部计数。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) inboxSidebar(c *ui.Context) {
	st := &a.workCtl.Inbox
	today := workstate.TodayStr()
	open := workstate.FilterItems(workstate.InboxItems(a.store.Items(), false), st.Query)
	oldest := 0
	for _, it := range open {
		if d := workstate.AgedDays(it.CreatedAt, today); d > oldest {
			oldest = d
		}
	}
	ui.Column(c).Grow(1).MinHeight(0).Padding(design.SpaceMD, design.SpaceLG).
		Gap(design.SpaceSM).Children(func() {
		a.sidebarSearchField(c, &st.Query, "搜索收件箱", "⌘F")
		seg := ui.Segmented(c, &st.Filter, "待整理", "已归档").Label("收件箱分段").FillWidth()
		if seg.Changed() {
			st.Selected, st.DraftFor, st.Draft = "", "", workstate.ItemDraft{}
			a.workCtl.ClearChecked()
			a.invalidate()
		}
		ui.Spacer(c)
		sideDivider(c)
		ui.Textf(c, "待整理 %d · 最久 %d 天", len(open), oldest).
			FontSize(design.FontCaption).TextColor(design.GraphiteText3()).SingleLine()
		ui.Text(c, "按 "+bindingLabel(ui.Cmd, ui.KeyEnter)+" 安排选中的一条").
			FontSize(design.FontCaption).TextColor(design.GraphiteDisabled()).SingleLine()
	})
}

// notesSidebar 构建笔记侧栏：搜索框 + 笔记列表（按更新时间倒序）+ 底部统计。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) notesSidebar(c *ui.Context) {
	st := &a.workCtl.Notes
	list := workstate.NoteEntries(a.store.Notes(), st.Query)
	a.workCtl.SyncNotes(list)
	sel := -1
	for i, n := range list {
		if n.ID == st.Selected {
			sel = i
			break
		}
	}
	st.List.Key = func(row int) any { return list[row].ID }
	st.List.Label = func(row int) string { return workstate.NoteTitle(list[row]) }
	st.List.Selected = &sel
	var el ui.Element
	ui.Column(c).Grow(1).MinHeight(0).Padding(design.SpaceMD, design.SpaceLG).
		Gap(design.SpaceSM).Children(func() {
		a.sidebarSearchField(c, &st.Query, "搜索笔记", "⌘F")
		ui.Box(c).Grow(1).MinHeight(0).Children(func() {
			el = ui.List(c, &st.List, len(list), func(i int) { a.noteListRow(c, list[i]) })
		})
		sideDivider(c)
		ui.Text(c, a.notesFooter(list, titleForLastUpdated(list))).
			FontSize(design.FontCaption).TextColor(design.GraphiteText3()).SingleLine()
	})
	if el.Changed() && sel >= 0 && sel < len(list) {
		a.saveNoteDraft() // 切换前先落盘未保存的草稿
		a.workCtl.SelectNote(list[sel].ID)
		a.invalidate()
	}
}

// noteListRow 构建笔记列表的一行：标题 + 「MM-DD · 来自收件箱」。
//
// 参数：
//   - c：当前帧上下文；
//   - n：笔记。
func (a *App) noteListRow(c *ui.Context, n domain.Note) {
	t := c.Theme()
	ui.Column(c).FillWidth().Height(design.WBNoteRowHeight).Shrink(0).
		Justify(ui.Center).Gap(1).Children(func() {
		ui.Text(c, workstate.NoteTitle(n)).FontSize(design.FontBody).FontWeight(500).
			TextColor(t.Text).SingleLine().Ellipsis("…")
		meta := workstate.MonthDay(workstate.DateOf(n.UpdatedAt))
		if n.ItemID != "" {
			meta += " · 来自收件箱"
		}
		ui.Text(c, meta).FontSize(design.FontCaption).TextColor(design.GraphiteText3()).SingleLine()
	})
}

// notesFooter 返回笔记侧栏底部的统计文案。
//
// 参数：
//   - list：当前可见的笔记；
//   - last：最近更新日期（MM-DD）；空表示还没有笔记。
func (a *App) notesFooter(list []domain.Note, last string) string {
	if last == "" {
		return "共 " + strconv.Itoa(len(list)) + " 篇"
	}
	return "共 " + strconv.Itoa(len(list)) + " 篇 · 最近更新 " + last
}

// titleForLastUpdated 返回列表里最近一次更新的日期（MM-DD）；列表为空返回空串。
func titleForLastUpdated(list []domain.Note) string {
	best := ""
	for _, n := range list {
		d := workstate.DateOf(n.UpdatedAt)
		if d == "" {
			continue
		}
		if best == "" || workstate.DateCmp(d, best) > 0 {
			best = d
		}
	}
	if best == "" {
		return ""
	}
	return workstate.MonthDay(best)
}

// reviewSidebar 构建回顾页侧栏：本周 / 本月分段 + 四项读数 + 连续回顾天数。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) reviewSidebar(c *ui.Context) {
	st := &a.workCtl.Review
	today := workstate.TodayStr()
	from, to := reviewRange(st.Range, today)
	sum := workstate.Stats(a.store.Items(), a.store.Notes(), from, to, today, st.Range == workstate.RangeMonth)
	streak := workstate.ReviewStreak(a.store.Reviews(), today)
	ui.Column(c).Grow(1).MinHeight(0).Padding(design.SpaceMD, design.SpaceLG).
		Gap(design.SpaceXS).Children(func() {
		seg := ui.Segmented(c, &st.Range, "本周", "本月").Label("回顾区间").FillWidth()
		if seg.Changed() {
			a.invalidate()
		}
		sideDivider(c)
		sideStatRow(c, "完成", strconv.Itoa(sum.Done), true)
		sideStatRow(c, "捕捉", strconv.Itoa(sum.Captured), true)
		sideStatRow(c, "新笔记", strconv.Itoa(sum.Notes), true)
		sideStatRow(c, "收件箱剩余", strconv.Itoa(sum.InboxLeft), true)
		if streak > 0 {
			sideDivider(c)
			ui.Text(c, "连续回顾 "+strconv.Itoa(streak)+" 天").FontSize(design.FontCaption).
				TextColor(design.GraphiteText3()).SingleLine()
		}
	})
}

// reviewRange 返回回顾页当前区间（本周 / 本月）的起止日期。
//
// 参数：
//   - rng：workstate.RangeWeek 或 workstate.RangeMonth；
//   - today：今天。
//
// 返回：区间起止日期；区间非法时返回空串。
func reviewRange(rng int, today string) (from, to string) {
	if rng == workstate.RangeMonth {
		from, to, _ = workstate.MonthRange(today)
		return from, to
	}
	from, to, _ = workstate.WeekRange(today)
	return from, to
}
