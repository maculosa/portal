package shell

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"portal/core"
)

// 运行与输出组件的共用参数与上限（任务页与服务器页共用）。
const (
	taskOutputLimit     = 5000                   // 每次运行保留的输出行数上限
	taskOutputDrop      = 1000                   // 达到上限时一次丢弃的旧行数（摊销开销）
	outputPaintInterval = 100 * time.Millisecond // 输出写入触发的重绘间隔
)

// runStatus 是一次运行的状态。
type runStatus int

const (
	statusIdle    runStatus = iota // 未运行
	statusRunning                  // 运行中
	statusExited                   // 已退出（看退出码区分成功与否）
	statusStopped                  // 被主动停止
	statusFailed                   // 启动失败
)

// outputBuffer 是一次运行输出的环形缓冲，读取协程与视图共用。
type outputBuffer struct {
	mu    sync.Mutex
	lines []string
}

// append 追加一行；超过上限时按批丢弃最早的行。
func (b *outputBuffer) append(line string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.lines) >= taskOutputLimit {
		b.lines = append(b.lines[:0], b.lines[taskOutputDrop:]...)
	}
	b.lines = append(b.lines, line)
}

// linesSnapshot 返回输出行的副本（视图渲染与复制用）。
func (b *outputBuffer) linesSnapshot() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.lines)
}

// text 返回整段输出的纯文本，供复制到剪贴板。
func (b *outputBuffer) text() string {
	return strings.Join(b.linesSnapshot(), "\n")
}

// reset 清空输出。
func (b *outputBuffer) reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lines = nil
}

// execRun 是一次运行的状态（未运行过也有输出区状态）。
type execRun struct {
	session core.Session // 运行中的会话；结束或被停止后为 nil
	out     outputBuffer // 输出缓冲（读取协程写入，视图读取）
	list    ui.ListState // 输出列表（跟随末尾）
	status  runStatus    // 运行状态
	code    int          // 退出码（被停止时为 -1）
	started time.Time    // 开始时刻
	ended   time.Time    // 结束时刻；运行中为零值
	runErr  string       // 启动失败的原因
}

// elapsed 返回运行耗时：运行中算到此刻，结束后算到结束时刻。
func (r *execRun) elapsed() time.Duration { return elapsedOf(r.started, r.ended) }

// elapsedOf 返回一段运行的耗时：进行中算到此刻，结束后算到结束时刻。
func elapsedOf(started, ended time.Time) time.Duration {
	if started.IsZero() {
		return 0
	}
	end := ended
	if end.IsZero() {
		end = time.Now()
	}
	if end.Before(started) {
		return 0
	}
	return end.Sub(started)
}

// startExecRun 记录一次运行的开始状态，并接线共用回调后交给 start 启动：
// 输出行进缓冲并按 outputPaintInterval 节流重绘，结束时回主线程更新状态与退出码。
//
// 参数：
//   - run：本次运行的状态对象（会先清空输出、写入「$ 命令」回显）；
//   - command：用于回显的命令原文；
//   - start：具体执行器的启动函数（本地 shell 或远端 ssh），入参为两个共用回调。
//
// 返回启动错误；此时 run 已标记为「启动失败」，调用方只需提示用户。
func (a *App) startExecRun(run *execRun, command string,
	start func(onLine func(line string), onExit func(code int, stopped bool)) (core.Session, error)) error {

	run.out.reset()
	run.out.append("$ " + command)
	run.status, run.code, run.runErr = statusRunning, 0, ""
	run.started, run.ended = time.Now(), time.Time{}
	run.list.FollowEnd = true // 新一次运行从末尾开始跟随输出

	var lastPaint time.Time
	session, err := start(
		func(line string) {
			run.out.append(line)
			if time.Since(lastPaint) >= outputPaintInterval {
				lastPaint = time.Now()
				a.invalidate() // 输出由缓冲的互斥保护，这里只请求重绘
			}
		},
		func(code int, stopped bool) {
			a.postMain(func() {
				run.session = nil
				run.code, run.ended = code, time.Now()
				if stopped {
					run.status = statusStopped
					return
				}
				run.status = statusExited
			})
		})
	if err != nil {
		run.status, run.runErr = statusFailed, err.Error()
		return err
	}
	run.session = session
	return nil
}

// statusMarker 返回状态标记与颜色：○ 未运行、● 运行中、✓ 成功退出、
// ✗ 非零退出、■ 已停止、! 启动失败。
func statusMarker(t *ui.Theme, run *execRun) (string, ui.Color) {
	if run == nil {
		return "○", t.TextMuted
	}
	switch {
	case run.status == statusRunning:
		return "●", t.Accent
	case run.status == statusExited && run.code == 0:
		return "✓", t.Success
	case run.status == statusExited:
		return "✗", t.Danger
	case run.status == statusStopped:
		return "■", t.Warning
	case run.status == statusFailed:
		return "!", t.Danger
	default:
		return "○", t.TextMuted
	}
}

// statusColor 返回状态文案的颜色，与状态标记一致。
func statusColor(t *ui.Theme, run *execRun) ui.Color {
	_, color := statusMarker(t, run)
	return color
}

// statusText 返回状态说明：运行中与已结束都带耗时，启动失败带原因。
func statusText(run *execRun) string {
	if run == nil {
		return "未运行"
	}
	switch run.status {
	case statusRunning:
		return "运行中 " + elapsedText(run.elapsed())
	case statusExited:
		return fmt.Sprintf("退出 %d · %s", run.code, elapsedText(run.elapsed()))
	case statusStopped:
		return "已停止 · " + elapsedText(run.elapsed())
	case statusFailed:
		return "启动失败：" + run.runErr
	default:
		return "未运行"
	}
}

// listStatusText 返回列表行使用的状态说明：空闲（未运行）时为空，让列表保持安静；
// 运行中与已结束的任务沿用完整文案（含耗时与退出码）。
func listStatusText(run *execRun) string {
	if run == nil || run.status == statusIdle {
		return ""
	}
	return statusText(run)
}

// outputHint 返回输出面板的空态提示。
func outputHint(run *execRun) string {
	switch {
	case run == nil:
		return "还没有运行过，点「运行」开始"
	case run.status == statusRunning:
		return "等待输出…"
	case run.status == statusFailed:
		return "启动失败：" + run.runErr
	case run.status == statusExited:
		return "运行结束，没有输出"
	case run.status == statusStopped:
		return "已停止，没有输出"
	default:
		return "还没有运行过，点「运行」开始"
	}
}

// outputPanel 构建输出面板：等宽显示、自动跟随末尾；没有输出时给出提示。
// label 是输出列表的无障碍标签（如「任务输出」「命令输出」）。
func outputPanel(c *ui.Context, run *execRun, label string) {
	if run == nil {
		outputHintPanel(c, outputHint(run))
		return
	}
	// 每帧取一份切片头副本（缓冲已克隆），行数与会话追加互不干扰。
	lines := run.out.linesSnapshot()
	if len(lines) == 0 {
		outputHintPanel(c, outputHint(run))
		return
	}
	outputTextPanel(c, &run.list, lines, label)
}

// outputHintPanel 渲染输出面板的空态提示。
func outputHintPanel(c *ui.Context, hint string) {
	t := c.Theme()
	ui.Column(c).Grow(1).Padding(8).Radius(t.Radius).Border(1, t.Border).Children(func() {
		ui.Text(c, hint).FontSize(12).TextColor(t.TextMuted)
	})
}

// outputTextPanel 渲染输出面板的正文：等宽、逐行、跟随末尾。
func outputTextPanel(c *ui.Context, list *ui.ListState, lines []string, label string) {
	t := c.Theme()
	ui.Column(c).Grow(1).Padding(8).Radius(t.Radius).Border(1, t.Border).Children(func() {
		ui.List(c, list, len(lines), func(i int) {
			ui.Text(c, lines[i]).Font("monospace").FontSize(12).SingleLine().Padding(1, 6)
		}).Grow(1).Label(label)
	})
}

// elapsedText 把耗时格式化为紧凑文案：0.4s、12s、3m20s。
func elapsedText(d time.Duration) string {
	switch {
	case d < time.Second:
		return fmt.Sprintf("%.1fs", d.Seconds())
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	default:
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
}
