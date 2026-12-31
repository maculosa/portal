// 文件：internal/ui/shell/workbench_review.go
// 功能：回顾页（/w/review）：页头（区间 +「完成本次回顾」）+ 每日完成条形图
//       （纯 ui.Box，零值不画柱）+ 按天折叠清单 + 小结输入。数据由 workstate.Stats 派生。
// 作者：Portal
// 日期：2026-12-28

package shell

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/workstate"
)

// reviewPage 构建回顾页主区。
//
// 参数：
//   - c：当前帧上下文；
//   - r：当前路由。
func (a *App) reviewPage(c *ui.Context, r *ui.Route) {
	today := workstate.TodayStr()
	a.workCtl.Ensure(today)
	st := &a.workCtl.Review
	from, to := reviewRange(st.Range, today)
	monthly := st.Range == workstate.RangeMonth
	sum := workstate.Stats(a.store.Items(), a.store.Notes(), from, to, today, monthly)
	_, reviewed := workstate.ReviewFor(a.store.Reviews(), today)
	a.workCtl.SyncReviewNote(a.store.Reviews(), today)

	a.wbPageHead(c, r, "回顾", workstate.RangeLabel(from, to), func() {
		if sum.Empty() {
			return // 空态里没有可确认的内容，页头不放主按钮
		}
		label, primary := "完成本次回顾", true
		if reviewed {
			label, primary = "已回顾 · 今天", false
		}
		btn := a.iconButton(c, buttonSpec{
			icon: checkIcon, text: label, primary: primary,
			meaning: "用当前数据保存今天的回顾小结",
		})
		if btn.Clicked() {
			a.saveReview(sum, today)
		}
	})
	if sum.Empty() {
		title := "这周还没有记录"
		if monthly {
			title = "这个月还没有记录"
		}
		wbEmpty(c, chartIcon, title, "先去完成一件今天的事。", func() {
			if a.iconButton(c, buttonSpec{
				icon: sunIcon, text: "去今日页", meaning: "回到今日页", primary: true,
			}).Clicked() {
				a.openWorkbench(pathToday)
			}
		})
		return
	}
	a.reviewBody(c, sum)
}

// reviewBody 构建回顾页的滚动内容：柱形图卡片 + 按天折叠清单 + 小结输入。
//
// 参数：
//   - c：当前帧上下文；
//   - sum：区间统计。
func (a *App) reviewBody(c *ui.Context, sum workstate.Summary) {
	st := &a.workCtl.Review
	ui.Scroll(c).Grow(1).Padding(design.SpaceLG, design.ContentPadX, design.ContentPadBot, design.ContentPadX).
		Children(func() {
			ui.Column(c).FillWidth().Gap(design.SpaceMD).Children(func() {
				if sum.MaxDone() > 0 {
					a.reviewChart(c, sum)
				}
				for i := len(sum.Days) - 1; i >= 0; i-- {
					d := sum.Days[i]
					if d.Done == 0 {
						continue
					}
					a.reviewDay(c, d)
				}
				ui.TextInput(c, &st.Note).Label("一句话小结").
					Placeholder("今天做得最顺的一件事是…").Height(34)
			})
		})
}

// reviewChart 构建每日完成条形图卡片：柱高按区间内单日最大完成数归一化，
// 今天用强调实色并在柱顶写出数值；零值的那天不画柱（只留空位保持对齐）。
//
// 参数：
//   - c：当前帧上下文；
//   - sum：区间统计（MaxDone > 0）。
func (a *App) reviewChart(c *ui.Context, sum workstate.Summary) {
	t := c.Theme()
	barW, barGap := design.WBChartBarWidth, design.WBChartBarGap
	if len(sum.Days) > 10 { // 本月视图：柱更窄
		barW, barGap = design.WBChartMonthBarWidth, design.WBChartMonthBarGap
	}
	maxDone := sum.MaxDone()
	ui.Column(c).FillWidth().Shrink(0).Padding(design.SpaceLG).Gap(design.SpaceSM).
		Radius(design.RadiusLG).Background(design.GraphitePanel()).Border(1, t.Border).
		Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "每日完成").FontSize(design.PanelTitleFont).FontWeight(600).TextColor(t.Text)
				ui.Spacer(c)
				ui.Text(c, workstate.RangeLabel(sum.From, sum.To)).FontSize(design.FontCaption).
					TextColor(design.GraphiteText3()).SingleLine()
			})
			// 柱：一排等宽列，底部对齐。
			ui.Row(c).FillWidth().Height(design.WBChartMaxHeight).AlignItems(ui.End).
				Gap(barGap).Children(func() {
				for _, d := range sum.Days {
					d := d
					h := float32(0)
					if d.Done > 0 {
						h = design.WBChartMinHeight +
							(design.WBChartMaxHeight-design.WBChartMinHeight)*float32(d.Done)/float32(maxDone)
					}
					ui.Column(c).Width(barW).Shrink(0).Height(design.WBChartMaxHeight).
						Justify(ui.End).AlignItems(ui.Center).Gap(2).Children(func() {
						if d.Done > 0 && (d.Today || d.Done == maxDone) {
							ui.Text(c, strconv.Itoa(d.Done)).FontSize(design.FontCaption).
								TextColor(design.GraphiteText3()).SingleLine()
						}
						if d.Done > 0 {
							color := design.WBChartBarRest(t)
							if d.Today {
								color = design.WBChartBarToday(t)
							}
							ui.Box(c).Width(barW).Height(h).Radius(design.RadiusSM).Background(color)
						} else {
							ui.Box(c).Width(barW).Height(0)
						}
					})
				}
			})
			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(design.WBChartBaseline(t))
			// 柱下标签。
			ui.Row(c).FillWidth().Height(design.WBChartLabelHeight).AlignItems(ui.Center).
				Gap(barGap).Children(func() {
				for _, d := range sum.Days {
					color := design.GraphiteText3()
					if d.Today {
						color = t.Accent
					}
					ui.Text(c, d.Label).FontSize(design.FontCaption).TextColor(color).
						Width(barW).Shrink(0).SingleLine().TextAlign(ui.Center)
				}
			})
		})
}

// reviewDay 构建按天的一组折叠清单：组头「12-28 周日 · 完成 2」，展开后是当天的完成清单。
//
// 参数：
//   - c：当前帧上下文；
//   - d：某一天的明细（Done > 0）。
func (a *App) reviewDay(c *ui.Context, d workstate.Day) {
	t := c.Theme()
	st := &a.workCtl.Review
	open := !st.Collapsed[d.Date]
	label := workstate.MonthDay(d.Date) + " " + d.Weekday + " · 完成 " + strconv.Itoa(d.Done)
	ui.Collapsible(c, label, &open, func() {
		ui.Column(c).FillWidth().Gap(design.SpaceXXS).Children(func() {
			for _, it := range d.Items {
				ui.Row(c).FillWidth().Height(design.WBSectionHeadHeight).AlignItems(ui.Center).
					Gap(design.SpaceSM).Children(func() {
					ui.Icon(c, checkIcon).FontSize(design.FontCaption).
						TextColor(design.WBItemDoneText(t))
					ui.Text(c, it.Title).FontSize(design.FontSmall).TextColor(t.Text).
						SingleLine().Ellipsis("…").Grow(1)
					ui.Text(c, workstate.ClockLabel(it.CompletedAt)).FontSize(design.FontCaption).
						TextColor(design.GraphiteText3()).Shrink(0)
				})
			}
		})
	})
	st.Collapsed[d.Date] = !open
}

// saveReview 保存今天的回顾确认：完成 / 捕捉 / 笔记数与小结一起落盘（同日覆盖）。
//
// 参数：
//   - sum：区间统计；
//   - today：今天。
func (a *App) saveReview(sum workstate.Summary, today string) {
	a.store.SaveReview(domain.Review{
		Date:      today,
		DoneCount: sum.Done,
		Captured:  sum.Captured,
		NoteCount: sum.Notes,
		Note:      a.workCtl.Review.Note,
		At:        time.Now(),
	})
	a.persist()
	a.notifySuccess("已完成今天的回顾")
	a.invalidate()
}
