package shell

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
	"portal/internal/storage"
	"portal/internal/ui/design"
	"portal/internal/ui/widget"
)

// 运行与输出组件的共用参数与上限（任务页与服务器页共用）。
const (
	taskOutputLimit     = 5000                   // 每次运行保留的输出行数上限
	taskOutputDrop      = 1000                   // 达到上限时一次丢弃的旧行数（摊销开销）
	taskOutputArchive   = taskOutputLimit * 2    // 被丢弃的旧行最多再留这么多，供「展开」回看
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
	mu      sync.Mutex
	lines   []string // 当前展示的窗口（最多 taskOutputLimit 行）
	archive []string // 被挤出窗口的更早行，供「展开」时回看（最多 taskOutputArchive 行）
}

// append 追加一行；超过上限时按批丢弃最早的行，
// 被丢弃的行转存进 archive，界面据此给出「已隐藏更早 N 行」的提示。
func (b *outputBuffer) append(line string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.lines) >= taskOutputLimit {
		b.archiveLines(b.lines[:taskOutputDrop])
		b.lines = append(b.lines[:0], b.lines[taskOutputDrop:]...)
	}
	b.lines = append(b.lines, line)
}

// archiveLines 把一批行转存进 archive；archive 超过上限时同样按批丢弃最旧的，
// 避免长时间运行的命令把内存撑大。
func (b *outputBuffer) archiveLines(dropped []string) {
	b.archive = append(b.archive, dropped...)
	if extra := len(b.archive) - taskOutputArchive; extra > 0 {
		b.archive = append(b.archive[:0], b.archive[extra:]...)
	}
}

// linesSnapshot 返回当前展示窗口的副本（视图渲染与复制用）。
func (b *outputBuffer) linesSnapshot() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.lines)
}

// fullSnapshot 返回「展开」后的完整输出：更早的转存行在前，当前窗口在后。
func (b *outputBuffer) fullSnapshot() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]string, 0, len(b.archive)+len(b.lines))
	out = append(out, b.archive...)
	out = append(out, b.lines...)
	return out
}

// hiddenCount 返回被挤出展示窗口、仍可展开回看的行数。
func (b *outputBuffer) hiddenCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.archive)
}

// text 返回整段输出的纯文本，供复制到剪贴板（含被折叠的更早输出）。
func (b *outputBuffer) text() string {
	return strings.Join(b.fullSnapshot(), "\n")
}

// reset 清空输出，连同转存的历史一起丢弃。
func (b *outputBuffer) reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lines, b.archive = nil, nil
}

// execRun 是一次运行的状态（未运行过也有输出区状态）。
type execRun struct {
	session    platform.Session // 运行中的会话；结束或被停止后为 nil
	out        outputBuffer     // 输出缓冲（读取协程写入，视图读取）
	list       ui.ListState     // 输出列表（跟随末尾）
	status     runStatus        // 运行状态
	code       int              // 退出码（被停止时为 -1）
	started    time.Time        // 开始时刻
	ended      time.Time        // 结束时刻；运行中为零值
	runErr     string           // 启动失败的原因
	showHidden bool             // 是否已展开被折叠的更早输出
	retryNote  string           // 等待自动重试时的状态说明；空表示不在等待
	retryTimer *time.Timer      // 待触发的重试定时器；nil 表示没有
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

// runRecordMeta 描述一次运行归属的任务，用于结束后写入历史；零值表示不记录。
type runRecordMeta struct {
	projectID string // 所属项目 ID
	taskID    string // 所属任务 ID；为空时不写历史（如服务器页的远端命令）
	taskName  string // 运行时的任务名快照
	attempt   int    // 第几次尝试：0 或 1 表示首次，大于 1 表示失败后的重试
}

// execFinish 控制一次运行结束后的收尾方式。
type execFinish struct {
	notify bool                         // 本次结束是否发系统通知（重试中间态不打扰）
	done   func(code int, stopped bool) // 主线程上的额外收尾（如安排重试）；可为 nil
}

// historyCapture 在运行期间收集要写入历史的输出行，只保留末尾 HistoryLineLimit 行。
// 读取协程写入、主线程在退出回调里取快照，因此自带互斥保护。
type historyCapture struct {
	mu      sync.Mutex
	lines   []string
	dropped int
}

// append 追加一行；超过上限时按批丢弃最早的行，并累加省略行数。
func (h *historyCapture) append(line string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.lines) >= storage.HistoryLineLimit {
		drop := storage.HistoryLineLimit / 4
		if drop < 1 {
			drop = 1
		}
		h.dropped += drop
		h.lines = append(h.lines[:0], h.lines[drop:]...)
	}
	h.lines = append(h.lines, line)
}

// snapshot 返回输出行副本与已省略的行数。
func (h *historyCapture) snapshot() ([]string, int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.lines), h.dropped
}

// startExecRun 记录一次运行的开始状态，并接线共用回调后交给 start 启动：
// 输出行进缓冲并按 outputPaintInterval 节流重绘，结束时回主线程更新状态与退出码；
// meta 带有任务标识时，同时把本次运行写入任务历史。
//
// 参数：
//   - run：本次运行的状态对象（会先清空输出、写入「$ 命令」回显）；
//   - command：用于回显的命令原文；
//   - meta：历史归属；taskID 为空表示不写历史；
//   - finish：结束后的收尾方式（是否通知、额外回调）；
//   - start：具体执行器的启动函数（本地 shell 或远端 ssh），入参为两个共用回调。
//
// 返回启动错误；此时 run 已标记为「启动失败」，调用方只需提示用户。
func (a *App) startExecRun(run *execRun, command string, meta runRecordMeta, finish execFinish,
	start func(onLine func(line string), onExit func(code int, stopped bool)) (platform.Session, error)) error {

	run.out.reset()
	run.out.append("$ " + command)
	run.status, run.code, run.runErr = statusRunning, 0, ""
	run.started, run.ended = time.Now(), time.Time{}
	run.list.FollowEnd = true // 新一次运行从末尾开始跟随输出
	run.showHidden = false    // 新一次运行的折叠状态重新开始

	started := run.started
	var capture *historyCapture
	if meta.taskID != "" {
		capture = &historyCapture{}
	}

	var lastPaint time.Time
	session, err := start(
		func(line string) {
			run.out.append(line)
			if capture != nil {
				capture.append(line)
			}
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
				} else {
					run.status = statusExited
				}
				if capture != nil {
					lines, dropped := capture.snapshot()
					a.recordTaskRun(meta, command, started, run.ended, code, stopped, lines, dropped)
				}
				if finish.notify {
					a.notifyTaskRun(meta, run)
				}
				if finish.done != nil {
					finish.done(code, stopped)
				}
			})
		})
	if err != nil {
		run.status, run.runErr = statusFailed, err.Error()
		return err
	}
	run.session = session
	return nil
}

// recordTaskRun 把一次结束的运行写入任务历史并立即落盘。
// 任务或项目已被删除时直接跳过，避免留下无法再从界面进入的孤儿记录；
// 落盘失败时提示用户，但本次运行的界面状态不受影响。
func (a *App) recordTaskRun(meta runRecordMeta, command string, started, ended time.Time,
	code int, stopped bool, lines []string, dropped int) {
	p, ok := a.store.ByID(meta.projectID)
	if !ok {
		return
	}
	if _, ok := taskByID(p, meta.taskID); !ok {
		return
	}
	status := storage.RunStatusExited
	if stopped {
		status = storage.RunStatusStopped
	}
	a.store.AppendRun(storage.RunRecord{
		ID:        storage.NewID(),
		ProjectID: meta.projectID,
		TaskID:    meta.taskID,
		TaskName:  meta.taskName,
		Command:   command,
		StartedAt: started,
		EndedAt:   ended,
		Status:    status,
		Code:      code,
		Attempt:   meta.attempt,
		Lines:     lines,
		Dropped:   dropped,
	})
	a.saveHistory()
}

// statusMarker 返回状态标记与颜色：○ 未运行、● 运行中、✓ 成功退出、
// ✗ 非零退出、■ 已停止、! 启动失败。
func statusMarker(t *ui.Theme, run *execRun) (string, ui.Color) {
	if run == nil {
		return "○", t.TextMuted
	}
	switch {
	case run.retryNote != "":
		return "↻", t.Warning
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
	if run.retryNote != "" {
		return run.retryNote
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
	// 用户点过「展开」后，把被折叠的更早输出一起取回。
	lines := run.out.linesSnapshot()
	if run.showHidden {
		lines = run.out.fullSnapshot()
	}
	if len(lines) == 0 {
		outputHintPanel(c, outputHint(run))
		return
	}
	outputTextPanel(c, &run.out, &run.list, &run.showHidden, lines, label)
}

// outputHintPanel 渲染输出面板的空态提示。
func outputHintPanel(c *ui.Context, hint string) {
	t := c.Theme()
	widget.Card(ui.Column(c).Grow(1).Padding(8), t).Children(func() {
		ui.Text(c, hint).FontSize(12).TextColor(t.TextMuted)
	})
}

// outputTextPanel 渲染输出面板的正文：等宽、逐行、跟随末尾。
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
func outputTextPanel(c *ui.Context, out *outputBuffer, list *ui.ListState, showHidden *bool,
	lines []string, label string) {
	t := c.Theme()
	widget.Card(ui.Column(c).Grow(1).Padding(8), t).Children(func() {
		if !*showHidden {
			if hidden := out.hiddenCount(); hidden > 0 {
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
	})
}

// outputLine 渲染一行输出：行内的 http/https 链接以强调色显示，双击用默认浏览器打开；
// 没有链接的行仍按原来的等宽文本渲染，保持列对齐。
//
// 参数：
//   - c：绘制上下文；
//   - line：本行的原始输出文本。
//
// 返回：无。
func outputLine(c *ui.Context, line string) {
	segs := platform.SplitLinks(line)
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
