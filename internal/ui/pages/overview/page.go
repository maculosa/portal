// 文件：internal/ui/pages/overview/page.go
// 功能：项目概览页：状态摘要、快捷打开入口、路径失效警示，以及信息 / 备注两栏的骨架。
// 作者：Portal
// 日期：2026-11-15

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

// Page 构建项目概览页：状态摘要、项目信息与备注两栏。
// 项目名与页签已上移到 pageHeader，这里不再重复标题，避免同一名字在一屏出现两次；
// 「从清单中移除」收进页头的 ⋯ 菜单，页底不再常驻破坏性按钮。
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

	ui.Column(c).Gap(design.SpaceXL).Children(func() {
		summary(c, h, p, probe)
		if probe.Found && !probe.PathExists {
			missingBanner(c)
		}
		// 左栏是身份信息（只读为主，点编辑才出表单），右栏是随手的备注。
		// 两栏按 3:2 分宽、按 Stretch 对齐高度：长路径有位置展开，备注也随信息卡一起到底，
		// 不再是一高一矮的锯齿边。
		ui.Row(c).Gap(design.SpaceLG).AlignItems(ui.Stretch).Children(func() {
			infoCard(c, h, p).Grow(3).MinWidth(0)
			notesCard(c, h, p).Grow(2).MinWidth(0)
		})
	})
}

// summary 构建概览顶部：一排紧凑指标与快捷打开入口。
// 描述不在这里重复——它是项目信息卡里的一个字段，空态贴着字段显示比占着页面首行更像提示。
//
// 参数：
//   - c：当前帧上下文；
//   - h：宿主能力；
//   - p：当前项目；
//   - probe：探测结果与状态。
func summary(c *ui.Context, h Host, p *domain.Project, probe Probe) {
	t := c.Theme()
	ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
		switch {
		case probe.Probing && !probe.Found:
			metricPill(c, "状态：探测中…", pillNormal)
		case !probe.Found:
			metricPill(c, "状态：尚未探测", pillNormal)
		default:
			metricPill(c, gitSummary(probe.Info), gitTone(probe.Info))
			metricPill(c, stacksSummary(probe.Info), pillNormal)
		}
		metricCountPill(c, "%d 个任务", len(p.Tasks))
		metricCountPill(c, "引用 %d 台服务器", len(p.Servers))
		metricCountPill(c, "引用 %d 个账号", len(p.Accounts))
		ui.Spacer(c)
		if h.OverviewIconOnlyButton(c, refreshIcon, "", "刷新", "重新探测项目状态与服务器").Clicked() {
			h.OverviewStartProbe(p)
		}
	})
	if probe.Found && probe.Err != "" {
		ui.Text(c, probe.Err).FontSize(design.FontCaption).TextColor(t.Warning)
	}
	ui.Divider(c)
	quickActions(c, h, p)
}

// pillTone 是指标 pill 的语义：只换文字色、不换底色，
// 一排指标才不会出现好几个同等重量的强调块。
type pillTone int

const (
	pillNormal   pillTone = iota // 普通信息
	pillZero                     // 计数为零：几乎不承载信息，再弱化一档
	pillPositive                 // 正常态（工作区干净）
	pillWarn                     // 需要留意（有未提交变更）
)

// gitTone 给 Git 指标选语义色：「不是仓库」是中性事实，不该用强调色；
// 干净用正常色，有未提交变更用警示色。
//
// 参数：
//   - info：探测结果。
//
// 返回：指标语义。
func gitTone(info Info) pillTone {
	switch {
	case !info.IsGit:
		return pillNormal
	case info.Dirty:
		return pillWarn
	default:
		return pillPositive
	}
}

// metricPill 构建一枚紧凑指标：统一的 track 底，语义只由文字色表达。
//
// 参数：
//   - c：当前帧上下文；
//   - text：指标文案；
//   - tone：文字色语义。
func metricPill(c *ui.Context, text string, tone pillTone) {
	t := c.Theme()
	fg := t.TextMuted
	switch tone {
	case pillZero:
		fg = design.TextDisabled(t)
	case pillPositive:
		fg = t.Success
	case pillWarn:
		fg = t.Warning
	}
	ui.Text(c, text).FontSize(design.FontCaption).TextColor(fg).
		Padding(design.SpaceXS, design.SpaceSM).Radius(design.RadiusMD).Background(design.TrackColor(t)).Shrink(0)
}

// metricCountPill 是计数指标的便捷写法：为零时自动降级，
// 「引用 0 台服务器」不该和「1 个任务」一样显眼。
//
// 参数：
//   - c：当前帧上下文；
//   - format：计数文案模板；
//   - count：计数。
func metricCountPill(c *ui.Context, format string, count int) {
	tone := pillNormal
	if count == 0 {
		tone = pillZero
	}
	metricPill(c, fmt.Sprintf(format, count), tone)
}

// formatDay 把时间格式化为「年-月-日」；零值返回破折号。
//
// 参数：
//   - t：时间。
//
// 返回：格式化后的日期，或「—」。
func formatDay(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Format("2006-01-02")
}

// missingBanner 构建路径失效的警示条：只交代原因与移除入口在页头 ⋯ 里，
// 不再在横幅内重复放按钮（同一动作不在两处出现）。
//
// 参数：
//   - c：当前帧上下文。
func missingBanner(c *ui.Context) {
	t := c.Theme()
	widget.Tile(ui.Row(c).Gap(12).AlignItems(ui.Center).Padding(10), t, widget.GlassCardRadius).
		Border(1, t.Danger).Children(func() {
		ui.Text(c, "目录不存在，可能已被移动或删除；可在右上角 ⋯ 里从清单中移除").
			TextColor(t.Danger).Grow(1)
	})
}

// gitSummary 把 git 探测结果归纳为一行中文描述。
//
// 参数：
//   - info：探测结果。
//
// 返回：Git 状态文案。
func gitSummary(info Info) string {
	switch {
	case !info.IsGit:
		return "Git：不是仓库"
	case info.Branch == "":
		return "Git：仓库（分支未知）"
	case info.Dirty:
		return "Git：" + info.Branch + "（有未提交变更）"
	default:
		return "Git：" + info.Branch + "（工作区干净）"
	}
}

// stacksSummary 把技术栈归纳为一行中文描述。
//
// 参数：
//   - info：探测结果。
//
// 返回：技术栈文案。
func stacksSummary(info Info) string {
	if len(info.Stacks) == 0 {
		return "技术栈：未识别"
	}
	return "技术栈：" + strings.Join(info.Stacks, "、")
}

// quickActions 构建快捷打开入口：与状态同卡，标签和按钮排在一条基线上。
//
// 参数：
//   - c：当前帧上下文；
//   - h：宿主能力；
//   - p：当前项目。
func quickActions(c *ui.Context, h Host, p *domain.Project) {
	t := c.Theme()
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		// 小节标题只是分组提示，不能和卡片标题同重量，否则一屏里会冒出四个「标题」。
		ui.Text(c, "快捷操作").FontSize(design.FontCaption).TextColor(t.TextMuted).Width(56)
		for _, action := range OpenActions {
			if h.OverviewButton(c, Button{
				Icon: openKindIcon(action.Kind), Text: action.Label,
				Meaning: action.Label + " " + p.Path,
			}).Clicked() {
				h.OverviewOpen(action.Kind, p.Path)
			}
		}
		ui.Spacer(c)
	})
}

// openKindIcon 返回「用某个外部程序打开」动作对应的图标。
//
// 参数：
//   - kind：打开方式。
//
// 返回：对应图标；未知方式兜底为外部打开图标。
func openKindIcon(kind OpenKind) *ui.SVG {
	switch kind {
	case OpenFinder:
		return folderOpenIcon
	case OpenTerminal:
		return terminalIcon
	case OpenEditor:
		return editIcon
	}
	return externalIcon
}
