// 文件：tasks.go
// 功能：任务运行状态、并发控制与运行记录写入。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
	"portal/internal/storage"
)

// 任务页的运行参数与上限（输出相关上限见 exec.go）。
const (
	taskMaxConcurrent    = 4   // 同一项目同时运行的任务数上限
	defaultTaskPaneWidth = 280 // 任务列表默认宽度，可拖拽调整
)

// tasksState 是一个项目在任务页的状态。
type tasksState struct {
	runs       map[string]*execRun   // 任务 ID → 运行状态
	selected   string                // 当前查看的任务
	edit       *storage.Task         // 编辑草稿；nil 表示不在编辑态
	envDraft   string                // 环境变量输入框草稿（每行一条 KEY=VALUE）
	everyDraft string                // 定时间隔（分钟）输入框草稿
	retryDraft string                // 失败重试次数输入框草稿
	delayDraft string                // 重试间隔秒数输入框草稿
	sugg       []platform.Suggestion // 探测到的建议
	suggErr    string                // 建议探测的失败说明（文件损坏等）
	suggLoaded bool                  // 建议是否已探测过
	list       ui.ListState          // 任务列表
	listRow    int                   // 任务列表的选中行（每帧由 selected 推出）
	collapsed  map[string]bool       // 分组折叠状态（按分组名记，只存在内存里）

	histOpen  bool         // 右侧是否显示运行历史（false 时显示实时输出）
	histRunID string       // 正在查看的历史记录 ID；空表示停在历史列表
	histQuery string       // 历史列表的过滤关键词（匹配命令与输出）
	histList  ui.ListState // 历史记录列表
	histRow   int          // 历史列表的选中行
	histOut   ui.ListState // 历史输出的滚动状态

	batchMode    bool            // 是否处于批量勾选模式
	batchSel     map[string]bool // 已勾选的任务 ID
	batchQueue   []string        // 正在执行的批量队列（按列表顺序）
	batchIndex   int             // 队列中当前运行项的下标 +1；0 表示未开始
	batchRunning bool            // 批量是否正在执行
}

// runFor 返回任务的运行状态，必要时创建。
func (s *tasksState) runFor(taskID string) *execRun {
	if r := s.runs[taskID]; r != nil {
		return r
	}
	r := &execRun{}
	s.runs[taskID] = r
	return r
}

// runningCount 返回正在运行的任务数。
func (s *tasksState) runningCount() int {
	n := 0
	for _, r := range s.runs {
		if r.status == statusRunning {
			n++
		}
	}
	return n
}

// toggleHistory 在实时输出与运行历史之间切换；切换时回到历史列表顶部并清空过滤，
// 避免上次的过滤条件把记录隐藏起来。histRow 置 -1 表示不预选，
// 避免只有一条记录时首次点击不产生选中变化。
func (s *tasksState) toggleHistory() {
	s.histOpen = !s.histOpen
	s.histRunID = ""
	s.histQuery = ""
	s.histRow = -1
}

// taskStateOf 返回项目的任务页状态，必要时创建。
func (a *App) taskStateOf(id string) *tasksState {
	if s := a.taskStates[id]; s != nil {
		return s
	}
	s := &tasksState{runs: map[string]*execRun{}}
	a.taskStates[id] = s
	return s
}

// ensureTasksLoaded 首次进入任务页时探测建议（每个项目只探一次）。
func (a *App) ensureTasksLoaded(id string) {
	s := a.taskStateOf(id)
	if s.suggLoaded {
		return
	}
	s.suggLoaded = true
	p, ok := a.store.ByID(id)
	if !ok {
		return
	}
	var sugg []platform.Suggestion
	var suggErr string
	a.asyncRun(func() error {
		var err error
		sugg, err = platform.Suggest(p.Path)
		if err != nil {
			suggErr = err.Error()
		}
		return nil
	}, func(error) {
		s.sugg, s.suggErr = sugg, suggErr
	})
}

// startTask 运行一个任务：输出实时进入该任务的缓冲，结束后状态与退出码回主线程。
func (a *App) startTask(projectID, taskID string) {
	a.runTaskAttempt(projectID, taskID, 1)
}

// runTaskAttempt 执行任务的第 attempt 次尝试：attempt 为 1 表示手动或首次运行，
// 大于 1 表示失败后的自动重试。非零退出且还有重试额度时，按任务配置的间隔安排下一次；
// 每次尝试都会独立写入运行历史，历史里带尝试序号。
//
// 参数：
//   - projectID、taskID：目标任务；任务或项目已被删除时静默返回；
//   - attempt：本次是第几次尝试（从 1 起）。
func (a *App) runTaskAttempt(projectID, taskID string, attempt int) {
	run := a.taskStateOf(projectID).runFor(taskID)
	a.cancelTaskRetry(run) // 新一轮开始，作废可能挂着的等待重试

	p, ok := a.store.ByID(projectID)
	if !ok {
		return
	}
	task, ok := taskByID(p, taskID)
	if !ok {
		return
	}
	if strings.TrimSpace(task.Command) == "" {
		a.notifyError("任务命令为空，先编辑任务再运行")
		return
	}
	s := a.taskStateOf(projectID)
	if run.status == statusRunning {
		return // 已在运行
	}
	if s.runningCount() >= taskMaxConcurrent {
		a.notifyError(fmt.Sprintf("同时运行的任务已达上限 %d", taskMaxConcurrent))
		return
	}

	dir := p.Path
	if task.Dir != "" {
		dir = filepath.Join(p.Path, task.Dir)
	}
	retries := task.RetryCount
	if retries < 0 {
		retries = 0
	}
	last := attempt > retries // 重试额度用尽，本次即最终结果
	err := a.startExecRun(run, task.Command,
		runRecordMeta{projectID: projectID, taskID: taskID, taskName: task.Name, attempt: attempt},
		execFinish{
			notify: last, // 中间重试不打扰，只通知最终结果
			done: func(code int, stopped bool) {
				if !stopped && code != 0 && attempt <= retries {
					a.scheduleTaskRetry(projectID, taskID, attempt+1, task.RetryDelay)
					return
				}
				a.advanceBatch(projectID, taskID) // 最终结果出来后推进批量队列
			},
		},
		func(onLine func(string), onExit func(int, bool)) (platform.Session, error) {
			return a.runner.Start(dir, task.Command, task.Env, onLine, onExit)
		})
	if err != nil {
		a.notifyError("启动任务失败：" + err.Error())
		return
	}
	s.selected = taskID
}

// scheduleTaskRetry 在 delay 秒后安排下一次尝试；delay 为 0 时立即重试。
// 等待期间运行状态显示倒计时说明，停止任务或手动运行时会被取消。
func (a *App) scheduleTaskRetry(projectID, taskID string, next, delay int) {
	run := a.taskStateOf(projectID).runFor(taskID)
	if delay <= 0 {
		a.runTaskAttempt(projectID, taskID, next)
		return
	}
	run.retryNote = fmt.Sprintf("第 %d 次失败，%d 秒后重试（第 %d 次）", next-1, delay, next)
	a.invalidate()
	run.retryTimer = time.AfterFunc(time.Duration(delay)*time.Second, func() {
		a.postMain(func() { a.runTaskAttempt(projectID, taskID, next) })
	})
}

// cancelTaskRetry 取消等待中的重试并清除状态说明。
func (a *App) cancelTaskRetry(run *execRun) {
	if run.retryTimer != nil {
		run.retryTimer.Stop()
		run.retryTimer = nil
	}
	run.retryNote = ""
}

// stopTask 请求终止任务；未在运行时是空操作。等待重试时仅取消重试。
func (a *App) stopTask(projectID, taskID string) {
	s := a.taskStateOf(projectID)
	run := s.runFor(taskID)
	if run.retryTimer != nil {
		a.cancelTaskRetry(run)
		run.status = statusStopped
		a.invalidate()
		return
	}
	if run.session == nil {
		return
	}
	run.session.Stop()
}

// clearTaskOutput 清空任务的输出缓冲。
func (a *App) clearTaskOutput(projectID, taskID string) {
	a.taskStateOf(projectID).runFor(taskID).out.reset()
}

// stopTasks 终止指定项目里正在运行的任务。
func (a *App) stopTasks(projectID string) {
	s := a.taskStates[projectID]
	if s == nil {
		return
	}
	for _, run := range s.runs {
		a.cancelTaskRetry(run) // 项目停止时一并取消等待中的自动重试
		if run.session != nil {
			run.session.Stop()
		}
	}
}

// stopAllTasks 终止所有项目里正在运行的任务（退出应用前调用）。
func (a *App) stopAllTasks() {
	for id := range a.taskStates {
		a.stopTasks(id)
	}
}

// taskPaneWidth 返回设置里保存的任务列表宽度，未设置时用默认值。
func taskPaneWidth(s *storage.Store) float32 {
	if w := s.Settings().TaskPaneWidth; w > 0 {
		return w
	}
	return defaultTaskPaneWidth
}

// taskRetryLimits 限制自动重试的配置范围，避免误输入导致长时间反复执行。
const (
	taskMaxRetry      = 10   // 最多自动重试次数
	taskMaxRetryDelay = 3600 // 单次重试前最多等待的秒数
)
