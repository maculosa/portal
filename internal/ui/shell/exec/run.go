// 文件：ui/shell/exec/run.go
// 功能：运行状态、耗时计算、运行历史归属与结束收尾。
// 作者：Portal
// 日期：2026-11-09

package exec

import (
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	execpkg "cc.banmao.portal/portal/internal/platform/exec"
	"cc.banmao.portal/portal/internal/storage"
)

// Status 是一次运行的状态。
type Status int

const (
	StatusIdle    Status = iota // 未运行
	StatusRunning               // 运行中
	StatusExited                // 已退出（看退出码区分成功与否）
	StatusStopped               // 被主动停止
	StatusFailed                // 启动失败
)

// Run 是一次运行的状态（未运行过也有输出区状态）。
type Run struct {
	Session    execpkg.Session // 运行中的会话；结束或被停止后为 nil
	Out        Buffer          // 输出缓冲（读取协程写入，视图读取）
	List       ui.ListState    // 输出列表（跟随末尾）
	Status     Status          // 运行状态
	Code       int             // 退出码（被停止时为 -1）
	Started    time.Time       // 开始时刻
	Ended      time.Time       // 结束时刻；运行中为零值
	RunErr     string          // 启动失败的原因
	ShowHidden bool            // 是否已展开被折叠的更早输出
	RetryNote  string          // 等待自动重试时的状态说明；空表示不在等待
	RetryTimer *time.Timer     // 待触发的重试定时器；nil 表示没有
}

// Elapsed 返回运行耗时：运行中算到此刻，结束后算到结束时刻。
//
// 返回：运行耗时。
func (r *Run) Elapsed() time.Duration { return ElapsedOf(r.Started, r.Ended) }

// ElapsedOf 返回一段运行的耗时：进行中算到此刻，结束后算到结束时刻。
//
// 参数：
//   - started：开始时刻；零值表示尚未开始；
//   - ended：结束时刻；零值表示仍在进行。
//
// 返回：运行耗时；尚未开始或结束早于开始时为 0。
func ElapsedOf(started, ended time.Time) time.Duration {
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

// RecordMeta 描述一次运行归属的任务，用于结束后写入历史；零值表示不记录。
type RecordMeta struct {
	ProjectID string // 所属项目 ID
	TaskID    string // 所属任务 ID；为空时不写历史（如服务器页的远端命令）
	TaskName  string // 运行时的任务名快照
	Attempt   int    // 第几次尝试：0 或 1 表示首次，大于 1 表示失败后的重试
}

// Finish 控制一次运行结束后的收尾方式。
type Finish struct {
	Notify bool                         // 本次结束是否发系统通知（重试中间态不打扰）
	Done   func(code int, stopped bool) // 主线程上的额外收尾（如安排重试）；可为 nil
}

// HistoryCapture 在运行期间收集要写入历史的输出行，只保留末尾 HistoryLineLimit 行。
// 读取协程写入、主线程在退出回调里取快照，因此自带互斥保护。
type HistoryCapture struct {
	mu      sync.Mutex
	lines   []string
	dropped int
}

// Append 追加一行；超过上限时按批丢弃最早的行，并累加省略行数。
//
// 参数：line 是要追加的一行输出。
// 返回：无。
func (h *HistoryCapture) Append(line string) {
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

// Snapshot 返回输出行副本与已省略的行数。
//
// 返回：输出行副本与已省略的行数。
func (h *HistoryCapture) Snapshot() ([]string, int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.lines), h.dropped
}
