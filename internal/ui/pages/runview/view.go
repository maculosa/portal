// 文件：view.go
// 功能：任务页与服务器页共用的运行视图：状态标记 / 文案、输出面板与耗时格式化。
//       这里只做展示，运行状态由 internal/ui/exec 提供，宿主能力通过调用方注入。
// 作者：Portal
// 日期：2026-11-15

package runview

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/text"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/exec"
	"cc.banmao.portal/portal/internal/ui/icon"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// 输出面板折叠提示的图标。
var chevronDownIcon = icon.Must("chevron-down")

// StatusMarker 返回状态标记与颜色：○ 未运行、● 运行中、✓ 成功退出、
// ✗ 非零退出、■ 已停止、! 启动失败。
//
// 参数：
//   - t：当前主题；
//   - run：运行状态，nil 表示未运行过。
//
// 返回：状态标记字形与对应颜色。
func StatusMarker(t *ui.Theme, run *exec.Run) (string, ui.Color) {
	if run == nil {
		return "○", t.TextMuted
	}
	switch {
	case run.RetryNote != "":
		return "↻", t.Warning
	case run.Status == exec.StatusRunning:
		return "●", t.Accent
	case run.Status == exec.StatusExited && run.Code == 0:
		return "✓", t.Success
	case run.Status == exec.StatusExited:
		return "✗", t.Danger
	case run.Status == exec.StatusStopped:
		return "■", t.Warning
	case run.Status == exec.StatusFailed:
		return "!", t.Danger
	default:
		return "○", t.TextMuted
	}
}

// StatusBadge 返回运行状态徽标的文案与配色：运行中（accent）、成功（success）、
// 失败（danger）、已停止（warning）、启动失败（danger）。未运行或空闲时文案为空，
// 调用方据此不显示徽标。
//
// 参数：
//   - run：运行状态，nil 表示未运行过。
//
// 返回：徽标文案、前景色与背景色。
func StatusBadge(run *exec.Run) (string, ui.Color, ui.Color) {
	if run == nil || run.Status == exec.StatusIdle {
		return "", ui.Transparent, ui.Transparent
	}
	switch {
	case run.RetryNote != "":
		return run.RetryNote, design.GraphiteWarning(), design.GraphiteWarning().Mix(ui.Transparent, 0.12)
	case run.Status == exec.StatusRunning:
		return "运行中 · " + ElapsedText(run.Elapsed()), design.GraphiteAccent(), design.GraphiteAccentSoft()
	case run.Status == exec.StatusExited && run.Code == 0:
		return "退出 0 · " + ElapsedText(run.Elapsed()), design.GraphiteSuccess(),
			design.GraphiteSuccess().Mix(ui.Transparent, 0.12)
	case run.Status == exec.StatusExited:
		return fmt.Sprintf("退出 %d · %s", run.Code, ElapsedText(run.Elapsed())),
			design.GraphiteDanger(), design.GraphiteDanger().Mix(ui.Transparent, 0.12)
	case run.Status == exec.StatusStopped:
		return "已停止", design.GraphiteWarning(), design.GraphiteWarning().Mix(ui.Transparent, 0.12)
	case run.Status == exec.StatusFailed:
		return "启动失败", design.GraphiteDanger(), design.GraphiteDanger().Mix(ui.Transparent, 0.12)
	default:
		return "", ui.Transparent, ui.Transparent
	}
}

// StatusColor 返回状态文案的颜色，与状态标记一致。
//
// 参数：
//   - t：当前主题；
//   - run：运行状态。
//
// 返回：状态文案颜色。
func StatusColor(t *ui.Theme, run *exec.Run) ui.Color {
	_, color := StatusMarker(t, run)
	return color
}

// StatusText 返回状态说明：运行中与已结束都带耗时，启动失败带原因。
//
// 参数：
//   - run：运行状态，nil 表示未运行过。
//
// 返回：可直接展示的状态文案。
func StatusText(run *exec.Run) string {
	if run == nil {
		return "未运行"
	}
	if run.RetryNote != "" {
		return run.RetryNote
	}
	switch run.Status {
	case exec.StatusRunning:
		return "运行中 " + ElapsedText(run.Elapsed())
	case exec.StatusExited:
		return fmt.Sprintf("退出 %d · %s", run.Code, ElapsedText(run.Elapsed()))
	case exec.StatusStopped:
		return "已停止 · " + ElapsedText(run.Elapsed())
	case exec.StatusFailed:
		return "启动失败：" + run.RunErr
	default:
		return "未运行"
	}
}

// ListStatusText 返回列表行使用的状态说明：空闲（未运行）时为空，让列表保持安静；
// 运行中与已结束的任务沿用完整文案（含耗时与退出码）。
//
// 参数：
//   - run：运行状态。
//
// 返回：列表行的状态说明；空闲时为空串。
func ListStatusText(run *exec.Run) string {
	if run == nil || run.Status == exec.StatusIdle {
		return ""
	}
	return StatusText(run)
}

// OutputHint 返回输出面板的空态提示。
//
// 参数：
//   - run：运行状态。
//
// 返回：空态提示文案。
func OutputHint(run *exec.Run) string {
	switch {
	case run == nil:
		return "还没有运行过，点「运行」开始"
	case run.Status == exec.StatusRunning:
		return "等待输出…"
	case run.Status == exec.StatusFailed:
		return "启动失败：" + run.RunErr
	case run.Status == exec.StatusExited:
		return "运行结束，没有输出"
	case run.Status == exec.StatusStopped:
		return "已停止，没有输出"
	default:
		return "还没有运行过，点「运行」开始"
	}
}

// OutputPanel 构建输出面板：等宽显示、自动跟随末尾；没有输出时给出提示。
//
// 参数：
//   - c：绘制上下文；
//   - run：运行状态；
//   - label：输出列表的无障碍标签（如「任务输出」「命令输出」）。
func OutputPanel(c *ui.Context, run *exec.Run, label string) {
	if run == nil {
		HintPanel(c, OutputHint(run))
		return
	}
	lines := outputLines(run)
	if len(lines) == 0 {
		HintPanel(c, OutputHint(run))
		return
	}
	OutputTextPanel(c, &run.Out, &run.List, &run.ShowHidden, lines, label)
}

// OutputPanelFlat 构建无卡片外框的输出区：用于已经处在石墨面板内的终端区域，
// 避免面板里再套一层卡片描边。空态与折叠提示的文案与 OutputPanel 一致。
//
// 参数：
//   - c：绘制上下文；
//   - run：运行状态；
//   - label：输出列表的无障碍标签。
func OutputPanelFlat(c *ui.Context, run *exec.Run, label string) {
	if run == nil {
		HintPanelFlat(c, OutputHint(run))
		return
	}
	lines := outputLines(run)
	if len(lines) == 0 {
		HintPanelFlat(c, OutputHint(run))
		return
	}
	outputContent(c, &run.Out, &run.List, &run.ShowHidden, lines, label)
}

// outputLines 返回本帧要渲染的输出行；展开过折叠时把更早的行一起取回。
func outputLines(run *exec.Run) []string {
	lines := run.Out.LinesSnapshot()
	if run.ShowHidden {
		lines = run.Out.FullSnapshot()
	}
	return lines
}

// HintPanelFlat 渲染无卡片外框的空态提示。
//
// 参数：
//   - c：绘制上下文；
//   - hint：提示文案。
func HintPanelFlat(c *ui.Context, hint string) {
	t := c.Theme()
	ui.Column(c).Grow(1).Padding(design.SpaceMD, design.SpaceLG).Children(func() {
		ui.Text(c, hint).FontSize(design.FontSmall).TextColor(t.TextMuted)
	})
}

// HintPanel 渲染输出面板的空态提示。
//
// 参数：
//   - c：绘制上下文；
//   - hint：提示文案。
func HintPanel(c *ui.Context, hint string) {
	t := c.Theme()
	widget.Card(ui.Column(c).Grow(1).Padding(8), t).Children(func() {
		ui.Text(c, hint).FontSize(12).TextColor(t.TextMuted)
	})
}

// OutputTextPanel 渲染输出面板的正文：等宽、逐行、跟随末尾。
// 输出超过上限被截断时，顶部给一条「已隐藏更早 N 行」的提示，
// 点击可把转存的历史接回来（只影响本次运行的展示，不改变缓冲本身）。
//
// 参数：
//   - c：绘制上下文；
//   - out：输出缓冲，用于取折叠行数；
//   - list：输出列表状态（跟随末尾、滚动位置）；
//   - showHidden：本次运行的折叠状态，点击提示后置为 true；
//   - lines：本帧要渲染的行；
//   - label：列表的无障碍标签。
func OutputTextPanel(c *ui.Context, out *exec.Buffer, list *ui.ListState, showHidden *bool,
	lines []string, label string) {

	t := c.Theme()
	widget.Card(ui.Column(c).Grow(1).Padding(8), t).Children(func() {
		outputContent(c, out, list, showHidden, lines, label)
	})
}

// outputContent 绘制折叠提示与输出列表，由带卡片与扁平两种外壳共用。
func outputContent(c *ui.Context, out *exec.Buffer, list *ui.ListState, showHidden *bool,
	lines []string, label string) {

	t := c.Theme()
	if !*showHidden {
		if hidden := out.HiddenCount(); hidden > 0 {
			// 这条提示是自绘的可点行，用 ButtonBase 而不是 Row：它能 Tab 到、
			// 回车 / 空格也能展开，焦点环由框架按统一样式绘制。
			hint := ui.ButtonBase(c).Label(fmt.Sprintf("展开更早的 %d 行输出", hidden)).
				FillWidth().Justify(ui.Start).Padding(design.SpaceXS, design.SpaceSM).Radius(design.RadiusSM).
				Cursor(ui.CursorPointer)
			hint.Children(func() {
				ui.Row(c).Gap(design.SpaceXXS).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, chevronDownIcon).FontSize(design.FontSmall).
						TextColor(t.TextMuted).Shrink(0)
					ui.Textf(c, "已隐藏更早 %d 行，点击展开", hidden).
						FontSize(design.FontSmall).TextColor(t.TextMuted)
				})
			})
			if hint.Clicked() {
				*showHidden = true
			}
		}
	}
	ui.List(c, list, len(lines), func(i int) {
		outputLine(c, lines[i])
	}).Grow(1).Label(label)
}

// outputLine 渲染一行输出：行内的 http/https 链接以强调色显示，双击用默认浏览器打开；
// 没有链接的行仍按原来的等宽文本渲染，保持列对齐。
//
// 参数：
//   - c：绘制上下文；
//   - line：本行的原始输出文本。
func outputLine(c *ui.Context, line string) {
	segs := text.SplitLinks(line)
	if len(segs) == 1 && segs[0].URL == "" {
		ui.Text(c, line).Font("monospace").FontSize(12).SingleLine().Padding(1, 6)
		return
	}

	row := ui.Row(c).Gap(0).Padding(1, 6)
	row.Children(func() {
		for _, seg := range segs {
			if seg.URL == "" {
				ui.Text(c, seg.Text).Font("monospace").FontSize(12).SingleLine()
				continue
			}
			link := ui.Text(c, seg.Text).Font("monospace").FontSize(12).SingleLine().
				TextColor(c.Theme().Accent).Cursor(ui.CursorPointer).
				Tooltip("双击用默认浏览器打开")
			if link.Hovered() {
				link.Underline()
			}
			if link.DoubleClicked() {
				c.OpenURL(seg.URL)
			}
		}
	})
}

// ElapsedText 把耗时格式化为紧凑文案：0.4s、12s、3m20s。
//
// 参数：
//   - d：耗时。
//
// 返回：紧凑的耗时文案。
func ElapsedText(d time.Duration) string {
	switch {
	case d < time.Second:
		return fmt.Sprintf("%.1fs", d.Seconds())
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	default:
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
}
