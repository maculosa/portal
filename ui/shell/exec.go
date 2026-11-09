// 文件：exec.go
// 功能：运行输出缓冲、运行状态与耗时计算。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
	"portal/internal/storage"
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
