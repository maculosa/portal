// 文件：internal/ui/shell/workbench_inbox.go
// 功能：收件箱页（/w/inbox）：页头 + 左列表（40%）+ 右详情（60%）。
//       详情里改标题 / 备注 / 归属项目，「安排」把条目变成今日 / 明天 / 以后的待办，
//       「转为笔记」建笔记并归档原条目，⋯ 里是归档与删除。
// 作者：Portal
// 日期：2026-12-28

package shell

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/workstate"
)

// wbAgedDays 是「已搁置 N 天」提示的起始天数：超过这个天数才在列表行提示。
const wbAgedDays = 7

// inboxPage 构建收件箱页主区。
//
// 参数：
//   - c：当前帧上下文；
//   - r：当前路由。
func (a *App) inboxPage(c *ui.Context, r *ui.Route) {
	today := workstate.TodayStr()
	a.workCtl.Ensure(today)
	st := &a.workCtl.Inbox
	archived := st.Filter == workstate.InboxFilterArchived
	all := a.store.Items()
	visible := workstate.FilterItems(workstate.InboxItems(all, archived), st.Query)
	a.workCtl.SyncInbox(visible, today)
	checked := a.workCtl.CheckedIDs(visible)
	pending := len(workstate.InboxItems(all, false))
	subtitle := "待整理 " + strconv.Itoa(pending)
	if archived {
		subtitle = "已归档 " + strconv.Itoa(len(workstate.InboxItems(all, true)))
	}
	a.wbPageHead(c, r, "收件箱", subtitle, func() {
		if !archived && len(checked) > 0 {
			if a.iconButton(c, buttonSpec{
				icon: archiveIcon, text: "归档所选（" + strconv.Itoa(len(checked)) + "）",
				meaning: "把勾选的条目一起归档",
			}).Clicked() {
				a.archiveChecked(checked)
				return
			}
		}
		a.inboxOverflow(c, archived)
	})
	if len(visible) == 0 {
		a.inboxEmpty(c, all, today, archived)
		return
	}
	t := c.Theme()
	// Row 默认交叉轴居中：必须 Stretch 让两列与分隔线都撑满剩余高度，
	// 否则列表与详情会缩到内容高度、垂直居中，中间留下大片空白。
	ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).BasisPercent(design.WBInboxListBasis).MinWidth(design.WBInboxListMinW).Shrink(1).MinHeight(0).
			Children(func() { a.inboxList(c, visible, today, archived) })
		ui.Box(c).Width(1).Shrink(0).Background(t.Border)
		ui.Column(c).Grow(1).MinWidth(design.WBInboxDetailMinW).MinHeight(0).
			Children(func() {
				if archived {
					a.inboxArchivedDetail(c, st.Selected, visible)
					return
				}
				a.inboxDetail(c, today)
			})
	})
}

// inboxOverflow 构建收件箱页头的 ⋯ 溢出菜单：归档当前条目 / 删除当前条目。
//
// 参数：
//   - c：当前帧上下文；
//   - archived：当前是否在「已归档」分段。
func (a *App) inboxOverflow(c *ui.Context, archived bool) {
	overflowMenu(c, "更多收件箱操作", "更多收件箱操作", func(m *ui.Menu) {
		id := a.workCtl.Inbox.Selected
		if id == "" {
			return
		}
		if archived {
			if m.Item("放回收件箱").Chosen() {
				a.restoreItem(id)
			}
		} else if m.Item("归档").Chosen() {
			a.archiveItem(id)
			a.workCtl.Inbox.DraftFor = ""
		}
		m.Separator()
		if m.Item("删除").Chosen() {
			a.askDeleteItem(id)
		}
	})
}

// inboxList 构建收件箱左侧列表：每条一行（高 52），行内有批量勾选与搁置提示。
//
// 参数：
//   - c：当前帧上下文；
//   - visible：当前分段的条目（顺序即列表顺序）；
//   - today：今天；
//   - archived：是否在已归档分段。
func (a *App) inboxList(c *ui.Context, visible []domain.WorkItem, today string, archived bool) {
	st := &a.workCtl.Inbox
	sel := -1
	for i, it := range visible {
		if it.ID == st.Selected {
			sel = i
			break
		}
	}
	st.List.Key = func(row int) any { return visible[row].ID }
	st.List.Label = func(row int) string { return visible[row].Title }
	st.List.Selected = &sel
	el := ui.List(c, &st.List, len(visible), func(i int) {
		a.inboxRow(c, visible[i], today, archived)
	})
	if el.Changed() && sel >= 0 && sel < len(visible) {
		st.Selected = visible[sel].ID
		a.invalidate()
	}
}

// inboxRow 构建收件箱列表的一行：勾选框 + 标题 + （项目 · 日期）+ 搁置提示。
//
// 参数：
//   - c：当前帧上下文；
//   - it：条目；
//   - today：今天；
//   - archived：是否在已归档分段。
func (a *App) inboxRow(c *ui.Context, it domain.WorkItem, today string, archived bool) {
	t := c.Theme()
	ui.Row(c).FillWidth().Height(design.WBInboxRowHeight).Shrink(0).
		AlignItems(ui.Center).Gap(design.SpaceSM).Padding(0, design.SpaceMD).Children(func() {
		if !archived {
			a.inboxCheck(c, it)
		}
		ui.Column(c).Grow(1).MinWidth(0).Justify(ui.Center).Gap(design.WBInboxRowGap).Children(func() {
			ui.Text(c, it.Title).FontSize(design.FontBody).FontWeight(500).TextColor(t.Text).
				SingleLine().Ellipsis("…")
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				if p := a.wbProject(it.ProjectID); p != nil {
					wbProjectChip(c, p.Name)
				} else if it.ProjectID != "" {
					ui.Text(c, "项目已移除").FontSize(design.FontCaption).
						TextColor(design.WBAttention(t)).Shrink(0)
				} else {
					ui.Text(c, "不关联").FontSize(design.FontCaption).
						TextColor(design.GraphiteText3()).Shrink(0)
				}
				stamp := workstate.MonthDay(workstate.DateOf(it.CreatedAt))
				if archived {
					stamp = workstate.MonthDay(workstate.DateOf(it.ArchivedAt))
				}
				ui.Text(c, stamp).FontSize(design.FontCaption).
					TextColor(design.GraphiteText3()).Shrink(0).SingleLine()
			})
		})
		if days := workstate.AgedDays(it.CreatedAt, today); days >= wbAgedDays {
			ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(design.SpaceXS).Children(func() {
				ui.Box(c).Size(6, 6).Radius(design.RadiusFull).Background(design.WBAttention(t))
				ui.Text(c, "已搁置 "+strconv.Itoa(days)+" 天").FontSize(design.FontCaption).
					TextColor(design.WBAttention(t)).SingleLine()
			})
		}
	})
}

// inboxCheck 构建列表行左侧的批量勾选框：纯图标按钮，点击切换 Inbox.Checked。
//
// 参数：
//   - c：当前帧上下文；
//   - it：条目。
func (a *App) inboxCheck(c *ui.Context, it domain.WorkItem) {
	t := c.Theme()
	on := a.workCtl.Inbox.Checked[it.ID]
	b := ui.ButtonBase(c).Size(18, 18).Shrink(0).Label("勾选：" + it.Title).
		Tooltip("勾选这条，用于批量归档").AlignItems(ui.Center).Justify(ui.Center).Checked(on)
	b.Children(func() {
		box := ui.Box(c).Size(14, 14).Radius(design.RadiusSM).AlignItems(ui.Center).Justify(ui.Center)
		if on {
			box.Background(t.Accent)
			box.Children(func() {
				ui.Icon(c, checkIcon).FontSize(10).TextColor(design.GraphiteOnAccent())
			})
		} else {
			box.Background(ui.Transparent).Border(1, design.GraphiteLineStrong())
		}
	})
	if b.Clicked() {
		if on {
			delete(a.workCtl.Inbox.Checked, it.ID)
		} else {
			a.workCtl.Inbox.Checked[it.ID] = true
		}
		a.invalidate()
	}
}

// inboxDetail 构建收件箱右侧的详情编辑面板（待整理分段的选中条目）。
//
// 参数：
//   - c：当前帧上下文；
//   - today：今天。
func (a *App) inboxDetail(c *ui.Context, today string) {
	st := &a.workCtl.Inbox
	t := c.Theme()
	if st.Selected == "" {
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, "选一条待整理的念头开始整理").FontSize(design.FontBody).TextColor(t.TextMuted)
		})
		return
	}
	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).Grow(1).MinHeight(0).Padding(design.SpaceMD, design.SpaceLG).
			Gap(design.WBFormGap).Children(func() {
			if strings.TrimSpace(st.Draft.Title) == "" && st.Draft.Touched {
				ui.Text(c, "标题不能为空").FontSize(design.FontSmall).TextColor(t.Danger)
			}
			ui.Text(c, "标题").FontSize(design.FontCaption).TextColor(design.GraphiteText3())
			ui.TextInput(c, &st.Draft.Title).Label("标题").Placeholder("这条念头的标题").
				Height(36).FontSize(design.FontTitle).FontWeight(500)
			ui.Text(c, "备注").FontSize(design.FontCaption).TextColor(design.GraphiteText3())
			ui.TextArea(c, &st.Draft.Body).Label("备注").Placeholder("补充说明（可留空）").
				Grow(1).MinHeight(96).FontSize(design.FontSmall)
			ui.Text(c, "归属项目").FontSize(design.FontCaption).TextColor(design.GraphiteText3())
			a.wbProjectSelect(c, &st.Draft.ProjectID, "归属项目")
			if len(a.store.Projects()) == 0 {
				ui.Text(c, "还没有项目，可在工具箱 → 项目 里添加").
					FontSize(design.FontCaption).TextColor(design.GraphiteDisabled())
			}
			ui.Text(c, "安排到").FontSize(design.FontCaption).TextColor(design.GraphiteText3())
			ui.Segmented(c, &st.Draft.DuePreset, "今天", "明天", "以后再说").
				Label("安排到").FillWidth()
		})
		// 动作条：次「转为笔记」+ 主「安排」+ 溢出「归档 / 删除」。
		ui.Row(c).FillWidth().Height(design.WBActionBarHeight).Shrink(0).AlignItems(ui.Center).
			Gap(design.SpaceSM).Padding(0, design.SpaceLG).
			BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: notebookIcon, text: "转为笔记", meaning: "把这条念头存成一条笔记",
			}).Clicked() {
				a.itemToNote(st.Selected)
				return
			}
			ui.Spacer(c)
			empty := strings.TrimSpace(st.Draft.Title) == ""
			plan := a.iconButton(c, buttonSpec{
				icon: checkIcon, text: "安排", meaning: "把这条安排到所选日期", primary: true,
			})
			plan.Disabled(empty)
			if plan.Clicked() && !empty {
				a.planInboxDraft(today)
			}
			overflowMenu(c, "更多条目操作", "更多条目操作", func(m *ui.Menu) {
				id := st.Selected
				if m.Item("归档").Chosen() {
					a.archiveItem(id)
					st.DraftFor = ""
				}
				m.Separator()
				if m.Item("删除").Chosen() {
					a.askDeleteItem(id)
				}
			})
		})
	})
}

// planInboxDraft 把详情草稿写回条目并按「安排到」分段定下到期日。
//
// 参数：
//   - today：今天。
func (a *App) planInboxDraft(today string) {
	st := &a.workCtl.Inbox
	id := st.Selected
	title := st.Draft.ItemDraftTitle()
	if id == "" || title == "" {
		st.Draft.Touched = true
		return
	}
	dueOn := ""
	switch st.Draft.DuePreset {
	case workstate.DueToday:
		dueOn = today
	case workstate.DueTomorrow:
		dueOn = workstate.ShiftDate(today, 1)
	}
	body, project := st.Draft.Body, st.Draft.ProjectID
	now := time.Now()
	visible := workstate.FilterItems(workstate.InboxItems(a.store.Items(), false), st.Query)
	if !a.store.UpdateItem(id, func(w *domain.WorkItem) {
		w.Title, w.Body, w.ProjectID = title, body, project
		domain.ScheduleItem(w, dueOn, now)
	}) {
		return
	}
	a.persist()
	st.Selected = workstate.NextInboxID(visible, id)
	st.Draft.Touched = false
	a.notifySuccess("已安排")
	a.invalidate()
}

// inboxArchivedDetail 构建已归档条目的只读详情：标题、备注、归档时间与「放回收件箱」。
//
// 参数：
//   - c：当前帧上下文；
//   - id：选中条目 ID；
//   - visible：已归档列表。
func (a *App) inboxArchivedDetail(c *ui.Context, id string, visible []domain.WorkItem) {
	t := c.Theme()
	var it domain.WorkItem
	found := false
	for _, v := range visible {
		if v.ID == id {
			it, found = v, true
			break
		}
	}
	if !found {
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, "选一条已归档的条目查看").FontSize(design.FontBody).TextColor(t.TextMuted)
		})
		return
	}
	ui.Column(c).Grow(1).MinHeight(0).Padding(design.SpaceMD, design.SpaceLG).
		Gap(design.SpaceSM).Children(func() {
		ui.Text(c, it.Title).FontSize(design.FontTitle).FontWeight(600).Wrap()
		if it.Body != "" {
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Text(c, it.Body).FontSize(design.FontSmall).TextColor(t.Text).Wrap()
			})
		} else {
			ui.Spacer(c)
		}
		meta := "归档于 " + workstate.DateLabel(workstate.DateOf(it.ArchivedAt))
		if it.NoteID != "" {
			meta += " · 已转为笔记"
		}
		ui.Text(c, meta).FontSize(design.FontCaption).TextColor(design.GraphiteText3()).SingleLine()
		ui.Row(c).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: undoIcon, text: "放回收件箱", meaning: "把这条放回待整理",
			}).Clicked() {
				a.restoreItem(it.ID)
				return
			}
		})
	})
}

// inboxEmpty 构建收件箱的空态：跨列表与详情的整块空态。
//
// 参数：
//   - c：当前帧上下文；
//   - all：全部工作项；
//   - today：今天；
//   - archived：是否在已归档分段。
func (a *App) inboxEmpty(c *ui.Context, all []domain.WorkItem, today string, archived bool) {
	if archived {
		wbEmpty(c, archiveIcon, "还没有归档的条目", "归档过的念头会出现在这里，可随时放回收件箱。", nil)
		return
	}
	n := workstate.ArchivedInWindow(all, today, 7)
	desc := "最近 7 天你整理了 " + strconv.Itoa(n) + " 条。"
	if n == 0 {
		desc = "休息一下，或者记一条新想法。"
	}
	wbEmpty(c, inboxIcon, "收件箱清空了", desc, func() {
		if a.iconButton(c, buttonSpec{
			icon: plusIcon, text: "继续捕捉", meaning: "回到今日页把光标放到捕捉框", primary: true,
		}).Clicked() {
			a.FocusCapture()
		}
	})
}
