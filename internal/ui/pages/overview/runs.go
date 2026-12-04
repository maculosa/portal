// 文件：internal/ui/pages/overview/runs.go
// 功能：概览页的「运行概览」与「最近任务」两张卡：统计、柱状图与运行列表。
//       数据全部来自真实运行历史，窗口可在近 14 / 30 天之间切换。
// 作者：Portal
// 日期：2026-11-23

package overview

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// recentRunLimit 是「最近任务」一屏展示的记录条数。
const recentRunLimit = 6

// dayBucket 是柱状图里的一天：成功与失败（含停止）的条数。
type dayBucket struct {
	Day     time.Time
	Success int
	Failed  int
}

// runStats 是对一段运行历史做统计后的结果。
type runStats struct {
	Today        int           // 今日运行次数
	Yesterday    int           // 昨日运行次数
	Success      int           // 窗口内成功次数
	Failed       int           // 窗口内失败 / 停止次数
	PrevSuccess  int           // 上一窗口成功次数
	PrevFailed   int           // 上一窗口失败次数
	Avg          time.Duration // 窗口内成功运行的平均耗时
	PrevAvg      time.Duration // 上一窗口平均耗时
	Days         []dayBucket   // 按日期升序的每日数据
	Total        int           // 窗口内总运行次数
	Peak         int           // 单日峰值
	PeakDay      time.Time     // 峰值所在日期
	SuccessTotal int           // 窗口内成功数（同 Success，命名给图例用）
}

// pageStats 按时间窗口聚合运行记录。
//
// 参数：
//   - runs：全部运行记录（最新在前）；
//   - days：窗口长度，14 或 30；
//   - now：当前时间。
//
// 返回：窗口统计。
func pageStats(runs []Run, days int, now time.Time) runStats {
	startToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	windowStart := startToday.AddDate(0, 0, -(days - 1))
	prevStart := windowStart.AddDate(0, 0, -days)
	yesterday := startToday.AddDate(0, 0, -1)

	idx := make(map[string]int, days)
	out := runStats{Days: make([]dayBucket, days)}
	for i := 0; i < days; i++ {
		day := windowStart.AddDate(0, 0, i)
		out.Days[i] = dayBucket{Day: day}
		idx[day.Format("2006-01-02")] = i
	}

	var curDur, prevDur time.Duration
	var curOK, prevOK int
	for _, r := range runs {
		at := r.StartedAt.In(time.Local)
		key := at.Format("2006-01-02")
		switch {
		case !at.Before(startToday):
			if at.Before(startToday.AddDate(0, 0, 1)) {
				out.Today++
			}
		case !at.Before(yesterday):
			out.Yesterday++
		}
		if !at.Before(windowStart) && at.Before(startToday.AddDate(0, 0, 1)) {
			i, ok := idx[key]
			if !ok {
				continue
			}
			out.Total++
			if r.State == RunSuccess {
				out.Success++
				out.Days[i].Success++
				if r.Duration > 0 {
					curDur += r.Duration
					curOK++
				}
			} else {
				out.Failed++
				out.Days[i].Failed++
			}
			if n := out.Days[i].Success + out.Days[i].Failed; n > out.Peak {
				out.Peak, out.PeakDay = n, out.Days[i].Day
			}
			continue
		}
		if !at.Before(prevStart) && at.Before(windowStart) {
			if r.State == RunSuccess {
				out.PrevSuccess++
				if r.Duration > 0 {
					prevDur += r.Duration
					prevOK++
				}
			} else {
				out.PrevFailed++
			}
		}
	}
	out.SuccessTotal = out.Success
	if curOK > 0 {
		out.Avg = curDur / time.Duration(curOK)
	}
	if prevOK > 0 {
		out.PrevAvg = prevDur / time.Duration(prevOK)
	}
	return out
}

// runOverviewCard 构建「运行概览」卡：三项统计、时间窗口切换与每日柱状图。
//
// 参数：
//   - c：当前帧上下文；
//   - h：宿主能力；
//   - p：当前项目。
func runOverviewCard(c *ui.Context, h Host, p *domain.Project) {
	t := c.Theme()
	window := h.OverviewRunWindow(p)
	stats := pageStats(h.OverviewRuns(p), window, time.Now())
	prevDone := stats.PrevSuccess + stats.PrevFailed
	curDone := stats.Success + stats.Failed

	okRate := 0.0
	if curDone > 0 {
		okRate = float64(stats.Success) / float64(curDone) * 100
	}
	prevRate := 0.0
	if prevDone > 0 {
		prevRate = float64(stats.PrevSuccess) / float64(prevDone) * 100
	}

	widget.Card(ui.Column(c).Gap(design.SpaceSM).Padding(design.PanelPadY, design.PanelPadX), t).
		MinHeight(design.RunPanelHeight).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, "运行概览").FontSize(13.5).FontWeight(600).TextColor(t.Text)
				ui.Textf(c, "最近 %d 天的任务执行情况", window).
					FontSize(design.FontCaption).TextColor(t.TextMuted)
			})
			ui.Spacer(c)
			windowToggle(c, h, p, 14, window)
			windowToggle(c, h, p, 30, window)
		})

		ui.Row(c).Gap(design.SpaceLG).Children(func() {
			statBlock(c, "今日运行", fmt.Sprintf("%d", stats.Today), "次",
				todayDelta(stats), deltaColor(stats.Today, stats.Yesterday))
			rateDelta, rateColor := rateDelta(stats, okRate, prevRate)
			statBlock(c, "成功率", fmt.Sprintf("%.1f%%", okRate), "", rateDelta, rateColor)
			avgDelta, avgColor := avgDelta(stats, window)
			statBlock(c, "平均耗时", formatCompactDuration(stats.Avg), "", avgDelta, avgColor)
		})

		runChart(c, stats)
		runLegend(c, stats, window)
	})
}

// lastWindowLabel 返回上一窗口的称呼：14 天称「上周」，30 天称「上月」。
func lastWindowLabel(window int) string {
	if window >= 30 {
		return "较上月"
	}
	return "较上周"
}

// todayDelta 返回今日运行的对比说明。
func todayDelta(s runStats) string {
	if s.Yesterday == 0 {
		if s.Today == 0 {
			return "今日还没有运行"
		}
		return "昨日无记录"
	}
	return pctChange(float64(s.Yesterday), float64(s.Today)) + " 较昨日"
}

// rateDelta 返回成功率的百分点变化与颜色。
func rateDelta(s runStats, rate, prev float64) (string, ui.Color) {
	if s.PrevSuccess+s.PrevFailed == 0 {
		return "暂无可比数据", ui.Transparent
	}
	diff := rate - prev
	if diff == 0 {
		return "与上期持平", ui.Transparent
	}
	if diff > 0 {
		return fmt.Sprintf("+%.1f%% 较上期", diff), design.GraphiteSuccess()
	}
	return fmt.Sprintf("%.1f%% 较上期", diff), design.GraphiteDanger()
}

// avgDelta 返回平均耗时的变化与颜色：耗时变短是好事，用成功色。
func avgDelta(s runStats, window int) (string, ui.Color) {
	if s.PrevAvg <= 0 || s.Avg <= 0 {
		return "暂无可比数据", ui.Transparent
	}
	change := pctChange(s.PrevAvg.Seconds(), s.Avg.Seconds())
	if change == "" {
		return "暂无可比数据", ui.Transparent
	}
	if s.Avg < s.PrevAvg {
		return change + " " + lastWindowLabel(window), design.GraphiteSuccess()
	}
	if s.Avg > s.PrevAvg {
		return change + " " + lastWindowLabel(window), design.GraphiteDanger()
	}
	return "与上期持平", ui.Transparent
}

// deltaColor 给「今日 vs 昨日」一个语义色：增长用成功色，下降用危险色。
func deltaColor(today, yesterday int) ui.Color {
	switch {
	case yesterday == 0 || today == yesterday:
		return ui.Transparent
	case today > yesterday:
		return design.GraphiteSuccess()
	default:
		return design.GraphiteDanger()
	}
}

// statBlock 构建一项统计：标签、主值、可选单位与对比说明。
func statBlock(c *ui.Context, label, value, unit, delta string, deltaColor ui.Color) {
	t := c.Theme()
	ui.Column(c).Grow(1).Gap(design.SpaceXXS).Children(func() {
		ui.Text(c, label).FontSize(design.FontCaption).TextColor(t.TextMuted)
		ui.Row(c).AlignItems(ui.End).Gap(design.SpaceXXS).Children(func() {
			ui.Text(c, value).FontSize(20).FontWeight(600).TextColor(t.Text)
			if unit != "" {
				ui.Text(c, unit).FontSize(design.FontCaption).TextColor(t.TextMuted)
			}
		})
		if delta != "" {
			ui.Text(c, delta).FontSize(design.FontCaption).TextColor(deltaColor).SingleLine()
		}
	})
}

// windowToggle 构建一个时间窗口切换按钮：「近 14 天」/「近 30 天」。
func windowToggle(c *ui.Context, h Host, p *domain.Project, days, current int) {
	t := c.Theme()
	label := fmt.Sprintf("近 %d 天", days)
	b := ui.ButtonBase(c).Label(label).Tooltip("按最近 "+fmt.Sprint(days)+" 天统计").
		Padding(design.SpaceXS, design.SpaceSM).Radius(design.RadiusMD)
	switch {
	case days == current:
		b.Background(design.GraphiteRaised()).TextColor(t.Text)
	case b.Hovered():
		b.Background(design.GraphiteRaised().Mix(t.Text, 0.04)).TextColor(t.Text)
	default:
		b.TextColor(t.TextMuted)
	}
	b.Children(func() { ui.Text(c, label).FontSize(design.FontCaption) })
	if b.Clicked() && days != current {
		h.OverviewSetRunWindow(p, days)
	}
}

// runChart 构建每日运行柱状图：成功与失败堆叠，每根柱子可悬浮查看当天数字。
func runChart(c *ui.Context, s runStats) {
	t := c.Theme()
	if s.Total == 0 {
		ui.Box(c).Height(104).FillWidth().Radius(design.RadiusMD).
			Background(design.GraphiteInset()).Center().Children(func() {
			ui.Text(c, "这段时间还没有运行记录").FontSize(design.FontCaption).TextColor(t.TextMuted)
		})
		return
	}
	labels := make([]string, len(s.Days))
	for i, d := range s.Days {
		labels[i] = d.Day.Format("01-02")
	}
	x := chart.NewBand(labels...).Padding(0.30, 0.10)
	maxV := 1
	for _, b := range s.Days {
		if n := b.Success + b.Failed; n > maxV {
			maxV = n
		}
	}
	y := chart.NewLinear(0, float64(maxV)).Nice(3)

	step := 1
	if len(s.Days) > 16 {
		step = 5
	}
	var ticks []chart.Tick
	for i := range s.Days {
		if i%step == 0 {
			ticks = append(ticks, chart.Tick{At: x.At(i), Label: labels[i]})
		}
	}

	chart.Plot(c, chart.Axes{Bottom: ticks}, func(area ui.Element) {
		area.Children(func() {
			for _, f := range []float32{0.5, 1} {
				chart.RuleY(c, f, 1).Background(t.Border.Alpha(0.55))
			}
			for i, b := range s.Days {
				success := b.Success
				failed := b.Failed
				tip := fmt.Sprintf("%s · 成功 %d · 失败 %d", labels[i], success, failed)
				if success+failed == 0 {
					// 没有运行的日子留一条 2px 的轨道，避免图表忽左忽右地跳。
					chart.Rect(c, x.Band(i), y.Span(0, float64(maxV)*0.02)).
						Background(design.GraphiteActive()).Radius(2).Tooltip(tip)
					continue
				}
				if success > 0 {
					chart.Rect(c, x.Band(i), y.Span(0, float64(success))).Radius(3).
						Tooltip(tip).Draw(func(p *ui.Painter, r ui.Rect) {
						p.FillGradient(r, ui.LinearGradient{Angle: 180,
							From: t.Accent.Alpha(0.95), To: t.Accent.Alpha(0.35)}, 3)
					})
				}
				if failed > 0 {
					chart.Rect(c, x.Band(i), chart.Span{
						Lo: y.At(float64(success)), Hi: y.At(float64(success + failed)),
					}).Background(t.Danger).Radius(3).Tooltip(tip)
				}
			}
		})
	}).Height(104).Gap(design.SpaceXS)
}

// runLegend 构建图例：成功 / 失败计数与峰值说明。
func runLegend(c *ui.Context, s runStats, window int) {
	t := c.Theme()
	ui.Row(c).Gap(design.SpaceLG).AlignItems(ui.Center).Children(func() {
		legendItem(c, t.Accent, fmt.Sprintf("成功 %d", s.SuccessTotal))
		legendItem(c, t.Danger, fmt.Sprintf("失败 %d", s.Failed))
		ui.Spacer(c)
		if s.Peak > 0 {
			ui.Textf(c, "峰值 %d 次 · %s", s.Peak, s.PeakDay.Format("01-02")).
				FontSize(design.FontCaption).TextColor(t.TextMuted)
		} else {
			ui.Textf(c, "近 %d 天共 %d 次运行", window, s.Total).
				FontSize(design.FontCaption).TextColor(t.TextMuted)
		}
	})
}

// legendItem 构建图例里的一项：圆点 + 文本。
func legendItem(c *ui.Context, color ui.Color, text string) {
	t := c.Theme()
	ui.Row(c).Gap(design.SpaceXS).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "●").FontSize(8).TextColor(color)
		ui.Text(c, text).FontSize(design.FontCaption).TextColor(t.TextMuted)
	})
}

// recentRunsCard 构建「最近任务」表格：任务、命令、耗时、时间与再次运行按钮。
//
// 参数：
//   - c：当前帧上下文；
//   - h：宿主能力；
//   - p：当前项目。
func recentRunsCard(c *ui.Context, h Host, p *domain.Project) {
	t := c.Theme()
	runs := h.OverviewRuns(p)
	widget.Card(ui.Column(c).Gap(design.SpaceSM).Padding(design.SpaceLG), t).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, "最近任务").FontSize(13.5).FontWeight(600).TextColor(t.Text)
				ui.Text(c, "当前项目的运行记录").FontSize(design.FontCaption).TextColor(t.TextMuted)
			})
			ui.Spacer(c)
			if h.OverviewButton(c, Button{
				Icon: arrowRightIcon, Text: "查看全部", Label: "查看全部任务",
				Meaning: "切到任务页查看全部运行记录",
			}).Clicked() {
				h.OverviewOpenTasks(p)
			}
		})
		if len(runs) == 0 {
			ui.Text(c, "还没有运行记录；在任务页运行一次后，结果会出现在这里。").
				FontSize(design.FontCaption).TextColor(t.TextMuted).Padding(design.SpaceSM, 0)
			return
		}
		runTableHeader(c)
		for i, r := range runs {
			if i >= recentRunLimit {
				break
			}
			runRow(c, h, p, r)
		}
	})
}

// runTableHeader 构建表格表头。
func runTableHeader(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).FillWidth().Padding(design.SpaceXS, design.SpaceSM).Gap(design.SpaceMD).Children(func() {
		ui.Text(c, "任务").FontSize(design.FontCaption).TextColor(t.TextMuted).Grow(1)
		ui.Text(c, "命令").FontSize(design.FontCaption).TextColor(t.TextMuted).Grow(2)
		ui.Text(c, "耗时").FontSize(design.FontCaption).TextColor(t.TextMuted).
			Width(64).TextAlign(ui.End).Shrink(0)
		ui.Text(c, "时间").FontSize(design.FontCaption).TextColor(t.TextMuted).
			Width(80).TextAlign(ui.End).Shrink(0)
		ui.Box(c).Width(28).Shrink(0)
	})
}

// runRow 构建一条运行记录。
func runRow(c *ui.Context, h Host, p *domain.Project, r Run) {
	t := c.Theme()
	color := t.Success
	switch r.State {
	case RunFailed:
		color = t.Danger
	case RunStopped:
		color = t.Warning
	}
	timeText := r.StartedAt.In(time.Local).Format("15:04")
	if !sameDay(r.StartedAt, time.Now()) {
		timeText = r.StartedAt.In(time.Local).Format("01-02 15:04")
	}
	exists := projectTask(p, r.TaskID)
	running := h.OverviewTaskRunning(p, r.TaskID)

	ui.Row(c).FillWidth().MinHeight(design.RowDefault).Padding(0, design.SpaceSM).
		Gap(design.SpaceMD).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border.Alpha(0.55)).Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).Gap(design.SpaceXS).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "●").FontSize(8).TextColor(color).Shrink(0)
			ui.Text(c, r.Name).FontSize(design.FontSmall).FontWeight(600).TextColor(t.Text).
				SingleLine().Ellipsis("…").Tooltip(r.Name)
		})
		ui.Text(c, r.Command).FontSize(design.FontCaption).TextColor(t.TextMuted).
			Grow(2).MinWidth(0).SingleLine().Ellipsis("…").Tooltip(r.Command)
		ui.Text(c, formatDuration(r.Duration)).FontSize(design.FontCaption).TextColor(t.TextMuted).
			Width(64).TextAlign(ui.End).Shrink(0)
		ui.Text(c, timeText).FontSize(design.FontCaption).TextColor(t.TextMuted).
			Width(80).TextAlign(ui.End).Shrink(0)
		meaning := "运行 " + r.Name
		if running {
			meaning = r.Name + " 正在运行"
		} else if !exists {
			meaning = "任务已删除"
		}
		btn := h.OverviewIconOnlyButton(c, playIcon, "", "运行 "+r.Name, meaning).
			Width(28).Height(26).Padding(design.SpaceXXS)
		btn.Disabled(running || !exists)
		if btn.Clicked() && !running && exists {
			h.OverviewRunTask(p, r.TaskID)
		}
	})
}

// projectTask 报告项目里是否还有某个任务。
func projectTask(p *domain.Project, taskID string) bool {
	for _, task := range p.Tasks {
		if task.ID == taskID {
			return true
		}
	}
	return false
}
