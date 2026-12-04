// 文件：internal/ui/pages/overview/page.go
// 功能：项目概览页：四张摘要卡、运行概览与最近任务，右栏是部署状态、
//       快速操作与备注。结构对齐 docs/prototypes/portal-main-graphite.png。
// 作者：Portal
// 日期：2026-11-23

package overview

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// Page 构建项目概览页：摘要在上，运行概览与最近任务占左栏，部署 / 快速操作 / 备注占右栏。
// 项目名与页签在页头，这里不再重复标题。
//
// 参数：
//   - c：当前帧上下文；
//   - h：宿主能力；
//   - p：当前项目。
func Page(c *ui.Context, h Host, p *domain.Project) {
	probe := h.OverviewProbe(p)
	if !probe.Found && !probe.Probing {
		h.OverviewStartProbe(p) // 首次进入该项目时自动探测
		probe = h.OverviewProbe(p)
	}

	ui.Column(c).Gap(design.CardGap).Children(func() {
		if h.OverviewEditing(p) {
			// 编辑态只留项目信息表单与备注：表单较长，并排会让两栏都变窄。
			ui.Row(c).Gap(design.SpaceLG).AlignItems(ui.Stretch).Children(func() {
				infoCard(c, h, p).Grow(3).MinWidth(0)
				notesCard(c, h, p).Grow(2).MinWidth(0)
			})
			return
		}
		if probe.Found && !probe.PathExists {
			missingBanner(c)
		}
		summaryCards(c, h, p, probe)
		if probe.Found && probe.Err != "" {
			ui.Text(c, probe.Err).FontSize(design.FontCaption).TextColor(c.Theme().Warning)
		}
		ui.Row(c).Gap(design.ColumnGap).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(design.CardGap).Children(func() {
				runOverviewCard(c, h, p)
				recentRunsCard(c, h, p)
			})
			ui.Column(c).Width(design.SideColumnW).Shrink(0).Gap(design.CardGap).Children(func() {
				deployCard(c, h, p)
				quickActionsCard(c, h, p)
				notesCard(c, h, p)
			})
		})
	})
}

// summaryCards 构建顶部四张摘要卡：本地路径、归属、默认分支与最近打开。
//
// 参数：
//   - c：当前帧上下文；
//   - h：宿主能力；
//   - p：当前项目；
//   - probe：探测快照。
func summaryCards(c *ui.Context, h Host, p *domain.Project, probe Probe) {
	t := c.Theme()
	owner := strings.TrimSpace(p.Owner)
	ownerTitle, ownerSub := "未归属", "可在项目信息里设置"
	if owner != "" {
		ownerTitle = owner
		if n := h.OverviewOwnerCount(owner); n > 1 {
			ownerSub = fmt.Sprintf("%d 个项目", n)
		} else {
			ownerSub = "1 个项目"
		}
	}

	branch, branchSub, branchColor := "—", "尚未探测", t.TextMuted
	switch {
	case probe.Probing && !probe.Found:
		branch, branchSub = "读取中…", "正在读取 Git 状态"
	case probe.Found && !probe.Info.IsGit:
		branchSub = "不是 Git 仓库"
	case probe.Found:
		branch = probe.Info.Branch
		if branch == "" {
			branch = "—"
		}
		if probe.Info.Dirty {
			branchSub, branchColor = "有未提交变更", t.Warning
		} else {
			branchSub, branchColor = "工作区干净", t.Success
		}
	}

	pathSub := "本地文件夹锚点"
	if probe.Found && !probe.PathExists {
		pathSub = "目录不存在"
	}
	recent, recentSub := "从未打开", "选择项目即开始记录"
	if !p.LastOpenedAt.IsZero() {
		recent = relativeTime(p.LastOpenedAt, time.Now())
		recentSub = clockText(p.LastOpenedAt)
	}

	// 原型第一张卡更宽（1.7fr），其余三张等宽，整行 72 高。
	ui.Row(c).Gap(design.SpaceMD).AlignItems(ui.Stretch).Children(func() {
		summaryCard(c, "本地路径", shortenPath(h.OverviewHome(), p.Path), pathSub, t.TextMuted).Grow(17)
		summaryCard(c, "归属", ownerTitle, ownerSub, t.TextMuted).Grow(10)
		summaryCard(c, "默认分支", branch, branchSub, branchColor).Grow(10)
		summaryCard(c, "最近打开", recent, recentSub, t.TextMuted).Grow(10)
	})
}

// summaryCard 构建一张摘要卡：标签、主值、副标题。
//
// 参数：
//   - c：当前帧上下文；
//   - label：卡片标签；
//   - value：主值；
//   - sub：副标题；
//   - subColor：副标题颜色。
func summaryCard(c *ui.Context, label, value, sub string, subColor ui.Color) ui.Element {
	t := c.Theme()
	return widget.Card(ui.Column(c).Gap(design.SpaceXS).Padding(11, design.SpaceMD), t).
		MinWidth(0).MinHeight(design.FactHeight).Justify(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(design.FontMicro).TextColor(t.TextMuted).SingleLine()
		ui.Text(c, value).FontSize(design.FontSmall).FontWeight(500).TextColor(t.Text).
			SingleLine().Ellipsis("…").Tooltip(value)
		ui.Text(c, sub).FontSize(design.FontMicro).TextColor(subColor).SingleLine()
	})
}

// missingBanner 构建路径失效的警示条：移除入口在页头 ⋯ 菜单里。
//
// 参数：
//   - c：当前帧上下文。
func missingBanner(c *ui.Context) {
	t := c.Theme()
	widget.Tile(ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Padding(10), t, widget.GlassCardRadius).
		Border(1, t.Danger).Children(func() {
		ui.Text(c, "目录不存在，可能已被移动或删除；可在右上角 ⋯ 里从清单中移除").
			TextColor(t.Danger).Grow(1)
	})
}

// formatDay 把时间格式化为「年-月-日」；零值返回破折号。
func formatDay(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Format("2006-01-02")
}

// relativeTime 把时间转成中文相对描述：刚刚 / N 分钟前 / N 小时前 / N 天前。
func relativeTime(at, now time.Time) string {
	if at.IsZero() {
		return "从未"
	}
	d := now.Sub(at)
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d 小时前", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%d 天前", int(d.Hours()/24))
	default:
		return at.Format("2006-01-02")
	}
}

// clockText 返回副标题用的时刻：今天显示「今天 20:41」，其余显示日期与时刻。
func clockText(at time.Time) string {
	if at.IsZero() {
		return "—"
	}
	now := time.Now()
	if sameDay(at, now) {
		return "今天 " + at.Format("15:04")
	}
	return at.Format("01-02 15:04")
}

// sameDay 报告两个时间是否在同一本地日期。
func sameDay(a, b time.Time) bool {
	ay, am, ad := a.In(time.Local).Date()
	by, bm, bd := b.In(time.Local).Date()
	return ay == by && am == bm && ad == bd
}

// shortenPath 把主目录前缀替换成 ~，让长路径在卡片里也读得清。
func shortenPath(home, path string) string {
	if home == "" {
		return path
	}
	if path == home {
		return "~"
	}
	if strings.HasPrefix(path, home+string('/')) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}

// formatDuration 把运行时长格式化为易读文本：1.8s / 42s / 2m14s / 1h02m。
func formatDuration(d time.Duration) string {
	if d <= 0 {
		return "—"
	}
	switch {
	case d < time.Minute:
		s := d.Seconds()
		if s < 10 {
			return fmt.Sprintf("%.1fs", s)
		}
		return fmt.Sprintf("%.0fs", s)
	case d < time.Hour:
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	default:
		return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	}
}

// formatCompactDuration 把时长压成统计用的短文本：1.8s / 42s / 2m / 1h。
func formatCompactDuration(d time.Duration) string {
	if d <= 0 {
		return "—"
	}
	switch {
	case d < time.Minute:
		s := d.Seconds()
		if s < 10 {
			return fmt.Sprintf("%.1fs", s)
		}
		return fmt.Sprintf("%.0fs", s)
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
}

// pctChange 计算相对变化：from 为 0 时返回空串（没有可比较的基数）。
func pctChange(from, to float64) string {
	if from <= 0 {
		return ""
	}
	diff := (to - from) / from * 100
	if diff >= 0 {
		return fmt.Sprintf("+%.1f%%", diff)
	}
	return fmt.Sprintf("%.1f%%", diff)
}
