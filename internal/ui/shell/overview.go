// 文件：overview.go
// 功能：项目概览的摘要、指标与快捷入口。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// notesDebounce 是备注停止输入后自动保存的等待时间。
const notesDebounce = 500 * time.Millisecond

// openActions 是快捷打开的三个入口，按显示顺序排列。
var openActions = []struct {
	kind  dock.OpenKind
	label string
}{
	{dock.KindFinder, "在访达中显示"},
	{dock.KindTerminal, "在终端中打开"},
	{dock.KindEditor, "用编辑器打开"},
}

// overview 构建项目概览页：状态摘要、项目信息与备注两栏。
// 项目名与页签已上移到 pageHeader，这里不再重复标题，避免同一名字在一屏出现两次；
// 「从清单中移除」收进页头的 ⋯ 菜单，页底不再常驻破坏性按钮。
func (a *App) overview(c *ui.Context, p *domain.Project) {
	if _, found, probing := a.probeState(p.ID); !found && !probing {
		a.startProbe(p.ID) // 首次进入该项目时自动探测
	}
	info, found, probing := a.probeState(p.ID)

	ui.Column(c).Gap(design.SpaceXL).Children(func() {
		a.overviewSummary(c, p, info, found, probing)
		if found && !info.PathExists {
			a.missingBanner(c, p)
		}
		// 左栏是身份信息（只读为主，点编辑才出表单），右栏是随手的备注。
		// 两栏按 3:2 分宽、按 Stretch 对齐高度：长路径有位置展开，备注也随信息卡一起到底，
		// 不再是一高一矮的锯齿边。
		ui.Row(c).Gap(design.SpaceLG).AlignItems(ui.Stretch).Children(func() {
			a.projectInfoCard(c, p).Grow(3).MinWidth(0)
			a.notesCard(c, p).Grow(2).MinWidth(0)
		})
	})
}

// overviewSummary 构建概览顶部：一排紧凑指标与快捷打开入口。
// 描述不在这里重复——它是项目信息卡里的一个字段，空态贴着字段显示比占着页面首行更像提示。
//
// 参数：
//   - c：当前帧上下文；
//   - p：当前项目；
//   - info / found / probing：探测结果与状态。
func (a *App) overviewSummary(c *ui.Context, p *domain.Project, info dock.Info, found, probing bool) {
	t := c.Theme()
	ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
		switch {
		case probing && !found:
			metricPill(c, "状态：探测中…", pillNormal)
		case !found:
			metricPill(c, "状态：尚未探测", pillNormal)
		default:
			metricPill(c, gitSummary(info), gitTone(info))
			metricPill(c, stacksSummary(info), pillNormal)
		}
		metricCountPill(c, "%d 个任务", len(p.Tasks))
		metricCountPill(c, "引用 %d 台服务器", len(p.Servers))
		metricCountPill(c, "引用 %d 个账号", len(p.Accounts))
		ui.Spacer(c)
		if a.iconOnlyButton(c, refreshIcon, "", "刷新", "重新探测项目状态与服务器").Clicked() {
			a.startProbe(p.ID)
		}
	})
	if found && info.Err != "" {
		ui.Text(c, info.Err).FontSize(design.FontCaption).TextColor(t.Warning)
	}
	ui.Divider(c)
	a.quickActions(c, p)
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
func gitTone(info dock.Info) pillTone {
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
func metricCountPill(c *ui.Context, format string, count int) {
	tone := pillNormal
	if count == 0 {
		tone = pillZero
	}
	metricPill(c, fmt.Sprintf(format, count), tone)
}

// formatDay 把时间格式化为「年-月-日」；零值返回破折号。
func formatDay(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Format("2006-01-02")
}

// missingBanner 构建路径失效的警示条：只交代原因与移除入口在页头 ⋯ 里，
// 不再在横幅内重复放按钮（同一动作不在两处出现）。
func (a *App) missingBanner(c *ui.Context, p *domain.Project) {
	t := c.Theme()
	widget.Tile(ui.Row(c).Gap(12).AlignItems(ui.Center).Padding(10), t, widget.GlassCardRadius).
		Border(1, t.Danger).Children(func() {
		ui.Text(c, "目录不存在，可能已被移动或删除；可在右上角 ⋯ 里从清单中移除").
			TextColor(t.Danger).Grow(1)
	})
}

// gitSummary 把 git 探测结果归纳为一行中文描述。
func gitSummary(info dock.Info) string {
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
func stacksSummary(info dock.Info) string {
	if len(info.Stacks) == 0 {
		return "技术栈：未识别"
	}
	return "技术栈：" + strings.Join(info.Stacks, "、")
}

// quickActions 构建快捷打开入口：与状态同卡，标签和按钮排在一条基线上。
func (a *App) quickActions(c *ui.Context, p *domain.Project) {
	t := c.Theme()
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		// 小节标题只是分组提示，不能和卡片标题同重量，否则一屏里会冒出四个「标题」。
		ui.Text(c, "快捷操作").FontSize(design.FontCaption).TextColor(t.TextMuted).Width(56)
		for _, action := range openActions {
			if a.iconButton(c, buttonSpec{
				icon: openKindIcon(action.kind), text: action.label,
				meaning: action.label + " " + p.Path,
			}).Clicked() {
				a.openIn(action.kind, p.Path)
			}
		}
		ui.Spacer(c)
	})
}

// openIn 在外部程序中打开路径；失败时提示原因。
// 链接类地址只放行 http/https：面板与账号地址可能来自导入或备份恢复的数据，
// 不能让 file://、smb:// 之类的协议直接交给系统处理程序。
func (a *App) openIn(kind dock.OpenKind, path string) {
	if kind == dock.KindURL && !isWebURL(path) {
		a.notifyError("只能打开 http/https 链接")
		return
	}
	if err := a.opener.Open(kind, path); err != nil {
		a.notifyError("打开失败：" + err.Error())
	}
}

// isWebURL 判断地址是否是可放行的网页链接（忽略大小写与首尾空白）。
func isWebURL(url string) bool {
	lower := strings.ToLower(strings.TrimSpace(url))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

// projectInfoCard 构建项目信息卡：默认只读展示，点「编辑」才切到表单。
// 概览页不再常驻一排输入框——常驻输入框会让人误以为改动还没保存。
//
// 参数：
//   - c：当前帧上下文；
//   - p：当前项目。
//
// 返回卡片容器，调用方负责它的宽度与高度分配。
func (a *App) projectInfoCard(c *ui.Context, p *domain.Project) *ui.Element {
	t := c.Theme()
	return widget.Card(ui.Column(c).Gap(design.SpaceMD).Padding(design.SpaceMD), t).Children(func() {
		editing := a.metaEditing == p.ID
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "项目信息").FontSize(design.FontBody).FontWeight(600).TextColor(t.Text)
			ui.Spacer(c)
			if editing {
				if a.iconButton(c, buttonSpec{
					icon: checkIcon, text: "完成", meaning: "完成项目信息编辑", primary: true,
				}).Clicked() {
					a.metaEditing = ""
				}
				return
			}
			if a.iconButton(c, buttonSpec{
				icon: editIcon, text: "编辑", meaning: "编辑项目名称、路径与备注",
			}).Clicked() {
				a.metaEditing = p.ID
			}
		})
		if editing {
			a.projectMetaForm(c, p)
			return
		}
		a.projectMetaReadOnly(c, p)
	})
}

// 备注框的高度范围（DIP）：内容少时保持紧凑，行数多时逐步长高，
// 超过上限后交给文本框自己滚动。
const (
	notesMinHeight  float32 = 120 // 最小高度：空备注也留出几行可写
	notesMaxHeight  float32 = 320 // 最大高度：再长就滚动，避免撑开整页
	notesLineHeight float32 = 20  // 每行文本的估算高度（含行距）
	notesPadding    float32 = 24  // 上下内边距的余量
)
