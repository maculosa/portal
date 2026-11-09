// 文件：controller.go
// 功能：任务页的处理器：运行 / 停止 / 失败重试、批量队列、编辑草稿与运行历史维护。
//       进程内的异步投递与运行状态都收敛在这里，页面只读取 State。
// 作者：Portal
// 日期：2026-11-09

package tasks

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"portal/internal/platform"
	"portal/internal/storage"
	"portal/ui/shell/exec"
)

// Host 是控制器依赖的宿主能力。由 ui/shell 的 App 实现。
type Host interface {
	// AsyncRun 在后台执行 work，完成（或失败）后在主线程调用 apply。
	AsyncRun(work func() error, apply func(error))
	// PostMain 把 fn 交给主线程执行并重绘。
	PostMain(fn func())
	// Invalidate 请求窗口重绘。
	Invalidate()
	// ProjectByID 返回项目的只读视图；项目不存在时 ok 为 false。
	ProjectByID(id string) (*storage.Project, bool)
	// Projects 返回全部项目的只读视图（定时任务检查用）。
	Projects() []storage.Project
	// UpdateProject 就地修改项目；项目不存在时返回 false。
	UpdateProject(id string, fn func(*storage.Project)) bool
	// Persist 把数据写入磁盘，失败时提示用户并返回 false。
	Persist() bool
	// SaveHistory 把任务运行历史写入磁盘，失败时提示用户。
	SaveHistory()
	// NotifySuccess 以成功样式提示一条消息。
	NotifySuccess(msg string)
	// NotifyError 以错误样式提示一条消息。
	NotifyError(msg string)
	// AskConfirm 弹出二次确认；用户确认后执行 fn。
	AskConfirm(title, message, action string, fn func())
	// Runner 返回任务进程启停句柄。
	Runner() platform.Runner
	// StartRun 记录一次运行的开始状态，并接线共用回调后交给 start 启动。
	StartRun(run *exec.Run, command string, meta exec.RecordMeta, finish exec.Finish,
		start func(onLine func(string), onExit func(int, bool)) (platform.Session, error)) error
	// RemoveTaskRuns 删除某任务的全部运行记录，返回删除的条数。
	RemoveTaskRuns(projectID, taskID string) int
	// DeleteRun 删除一条运行记录，返回是否删除成功。
	DeleteRun(projectID, taskID, runID string) bool
}

// Controller 管理各项目的任务页状态与运行流程。
type Controller struct {
	host   Host              // 宿主能力
	states map[string]*State // 项目 ID → 任务页状态
	sched  scheduler         // 定时运行：检查循环与每任务上次运行基准
}

// NewController 创建控制器。
//
// 参数：
//   - host：宿主能力实现，通常为 *App。
//
// 返回：初始化完成的控制器。
func NewController(host Host) *Controller {
	return &Controller{host: host, states: map[string]*State{}}
}

// StateOf 返回项目的任务页状态，必要时创建。
//
// 参数：
//   - id：项目 ID。
//
// 返回：该项目在任务页的状态。
func (c *Controller) StateOf(id string) *State {
	if s := c.states[id]; s != nil {
		return s
	}
	s := &State{Runs: map[string]*exec.Run{}}
	c.states[id] = s
	return s
}

// Forget 释放项目的任务页状态（项目被移除时调用）。
//
// 参数：
//   - id：项目 ID。
func (c *Controller) Forget(id string) {
	delete(c.states, id)
}

// Reset 清空全部项目的状态（从云端恢复后调用）。
func (c *Controller) Reset() {
	c.states = map[string]*State{}
}

// Len 返回当前缓存了状态的项目数（仅用于诊断与测试）。
//
// 返回：已创建状态的个数。
func (c *Controller) Len() int {
	return len(c.states)
}

// EnsureLoaded 首次进入任务页时探测建议（每个项目只探一次）。
//
// 参数：
//   - id：项目 ID。
func (c *Controller) EnsureLoaded(id string) {
	s := c.StateOf(id)
	if s.SuggLoaded {
		return
	}
	s.SuggLoaded = true
	p, ok := c.host.ProjectByID(id)
	if !ok {
		return
	}
	var sugg []platform.Suggestion
	var suggErr string
	c.host.AsyncRun(func() error {
		var err error
		sugg, err = platform.Suggest(p.Path)
		if err != nil {
			suggErr = err.Error()
		}
		return nil
	}, func(error) {
		s.Sugg, s.SuggErr = sugg, suggErr
	})
}

// Start 运行一个任务：输出实时进入该任务的缓冲，结束后状态与退出码回主线程。
//
// 参数：
//   - projectID、taskID：目标任务。
func (c *Controller) Start(projectID, taskID string) {
	c.RunAttempt(projectID, taskID, 1)
}

// RunAttempt 执行任务的第 attempt 次尝试：attempt 为 1 表示手动或首次运行，
// 大于 1 表示失败后的自动重试。非零退出且还有重试额度时，按任务配置的间隔安排下一次；
// 每次尝试都会独立写入运行历史，历史里带尝试序号。
//
// 参数：
//   - projectID、taskID：目标任务；任务或项目已被删除时静默返回；
//   - attempt：本次是第几次尝试（从 1 起）。
func (c *Controller) RunAttempt(projectID, taskID string, attempt int) {
	run := c.StateOf(projectID).RunFor(taskID)
	c.CancelRetry(run) // 新一轮开始，作废可能挂着的等待重试

	p, ok := c.host.ProjectByID(projectID)
	if !ok {
		return
	}
	task, ok := ByID(p, taskID)
	if !ok {
		return
	}
	if strings.TrimSpace(task.Command) == "" {
		c.host.NotifyError("任务命令为空，先编辑任务再运行")
		return
	}
	s := c.StateOf(projectID)
	if run.Status == exec.StatusRunning {
		return // 已在运行
	}
	if s.RunningCount() >= MaxConcurrent {
		c.host.NotifyError(fmt.Sprintf("同时运行的任务已达上限 %d", MaxConcurrent))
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
	err := c.host.StartRun(run, task.Command,
		exec.RecordMeta{ProjectID: projectID, TaskID: taskID, TaskName: task.Name, Attempt: attempt},
		exec.Finish{
			Notify: last, // 中间重试不打扰，只通知最终结果
			Done: func(code int, stopped bool) {
				if !stopped && code != 0 && attempt <= retries {
					c.ScheduleRetry(projectID, taskID, attempt+1, task.RetryDelay)
					return
				}
				c.AdvanceBatch(projectID, taskID) // 最终结果出来后推进批量队列
			},
		},
		func(onLine func(string), onExit func(int, bool)) (platform.Session, error) {
			return c.host.Runner().Start(dir, task.Command, task.Env, onLine, onExit)
		})
	if err != nil {
		c.host.NotifyError("启动任务失败：" + err.Error())
		return
	}
	s.Selected = taskID
}

// ScheduleRetry 在 delay 秒后安排下一次尝试；delay 为 0 时立即重试。
// 等待期间运行状态显示倒计时说明，停止任务或手动运行时会被取消。
//
// 参数：
//   - projectID、taskID：目标任务；
//   - next：下一次尝试的序号；
//   - delay：等待的秒数。
func (c *Controller) ScheduleRetry(projectID, taskID string, next, delay int) {
	run := c.StateOf(projectID).RunFor(taskID)
	if delay <= 0 {
		c.RunAttempt(projectID, taskID, next)
		return
	}
	run.RetryNote = fmt.Sprintf("第 %d 次失败，%d 秒后重试（第 %d 次）", next-1, delay, next)
	c.host.Invalidate()
	run.RetryTimer = time.AfterFunc(time.Duration(delay)*time.Second, func() {
		c.host.PostMain(func() { c.RunAttempt(projectID, taskID, next) })
	})
}

// CancelRetry 取消等待中的重试并清除状态说明。
//
// 参数：
//   - run：目标任务当前的运行状态。
func (c *Controller) CancelRetry(run *exec.Run) {
	if run.RetryTimer != nil {
		run.RetryTimer.Stop()
		run.RetryTimer = nil
	}
	run.RetryNote = ""
}

// Stop 请求终止任务；未在运行时是空操作。等待重试时仅取消重试。
//
// 参数：
//   - projectID、taskID：目标任务。
func (c *Controller) Stop(projectID, taskID string) {
	s := c.StateOf(projectID)
	run := s.RunFor(taskID)
	if run.RetryTimer != nil {
		c.CancelRetry(run)
		run.Status = exec.StatusStopped
		c.host.Invalidate()
		return
	}
	if run.Session == nil {
		return
	}
	run.Session.Stop()
}

// ClearOutput 清空任务的输出缓冲。
//
// 参数：
//   - projectID、taskID：目标任务。
func (c *Controller) ClearOutput(projectID, taskID string) {
	c.StateOf(projectID).RunFor(taskID).Out.Reset()
}

// StopProject 终止指定项目里正在运行的任务。
//
// 参数：
//   - projectID：项目 ID。
func (c *Controller) StopProject(projectID string) {
	s := c.states[projectID]
	if s == nil {
		return
	}
	for _, run := range s.Runs {
		c.CancelRetry(run) // 项目停止时一并取消等待中的自动重试
		if run.Session != nil {
			run.Session.Stop()
		}
	}
}

// StopAll 终止所有项目里正在运行的任务（退出应用前调用）。
func (c *Controller) StopAll() {
	for id := range c.states {
		c.StopProject(id)
	}
}

// StartBatch 按任务列表的展示顺序（分组排序后的段内顺序）依次运行勾选的任务。
// 空命令、正在运行或已删除的任务会被跳过；没有任何可运行项时给出提示。
//
// 参数：
//   - projectID：项目 ID。
func (c *Controller) StartBatch(projectID string) {
	s := c.StateOf(projectID)
	if s.BatchRunning {
		return
	}
	p, ok := c.host.ProjectByID(projectID)
	if !ok {
		return
	}
	queue := make([]string, 0, len(s.BatchSel))
	for _, entry := range GroupEntries(p.Tasks, nil) {
		if entry.Header || !s.BatchSel[entry.TaskID] {
			continue
		}
		task, ok := ByID(p, entry.TaskID)
		if !ok {
			continue
		}
		if strings.TrimSpace(task.Command) == "" {
			continue
		}
		if run := s.Runs[task.ID]; run != nil && run.Status == exec.StatusRunning {
			continue
		}
		queue = append(queue, task.ID)
	}
	if len(queue) == 0 {
		c.host.NotifyError("先勾选可运行的任务")
		return
	}
	s.BatchQueue = queue
	s.BatchIndex = 0
	s.BatchRunning = true
	s.BatchMode = false
	s.BatchSel = map[string]bool{}
	c.RunBatchNext(projectID)
	c.host.Invalidate()
}

// RunBatchNext 启动队列里的下一个任务；队列耗尽时结束批量。
// 任务已被删除时继续向后找，直到找到可运行项或队列结束。
//
// 参数：
//   - projectID：项目 ID。
func (c *Controller) RunBatchNext(projectID string) {
	s := c.StateOf(projectID)
	for s.BatchIndex < len(s.BatchQueue) {
		id := s.BatchQueue[s.BatchIndex]
		s.BatchIndex++
		p, ok := c.host.ProjectByID(projectID)
		if !ok {
			break
		}
		if _, ok := ByID(p, id); !ok {
			continue // 排队期间任务被删除
		}
		c.RunAttempt(projectID, id, 1)
		return
	}
	s.BatchRunning = false
	s.BatchQueue = nil
	s.BatchIndex = 0
	c.host.Invalidate()
}

// AdvanceBatch 在当前任务最终结束后启动下一个。
// 只有批量仍在进行且结束的正是当前项时才推进，避免停止批量后误触发。
//
// 参数：
//   - projectID：项目 ID；
//   - taskID：刚刚结束的任务 ID。
func (c *Controller) AdvanceBatch(projectID, taskID string) {
	s := c.StateOf(projectID)
	if !s.BatchRunning || s.BatchIndex <= 0 || s.BatchIndex > len(s.BatchQueue) {
		return
	}
	if s.BatchQueue[s.BatchIndex-1] != taskID {
		return
	}
	c.RunBatchNext(projectID)
}

// StopBatch 停止整批：终止当前任务（含等待中的重试）并清空剩余队列。
//
// 参数：
//   - projectID：项目 ID。
func (c *Controller) StopBatch(projectID string) {
	s := c.StateOf(projectID)
	if !s.BatchRunning {
		return
	}
	if s.BatchIndex > 0 && s.BatchIndex <= len(s.BatchQueue) {
		c.Stop(projectID, s.BatchQueue[s.BatchIndex-1])
	}
	s.BatchRunning = false
	s.BatchQueue = nil
	s.BatchIndex = 0
	c.host.Invalidate()
}

// Move 把任务在分组内前移或后移一位并落盘；无法移动时静默返回。
//
// 参数：
//   - projectID：项目 ID；
//   - taskID：目标任务 ID；
//   - delta：-1 前移，1 后移。
func (c *Controller) Move(projectID, taskID string, delta int) {
	p, ok := c.host.ProjectByID(projectID)
	if !ok {
		return
	}
	if !MoveInGroup(p, taskID, delta) {
		return
	}
	c.host.Persist()
}

// ImportSuggestion 把一条建议导入为任务并选中它。
//
// 参数：
//   - projectID：项目 ID；
//   - sg：待导入的建议。
func (c *Controller) ImportSuggestion(projectID string, sg platform.Suggestion) {
	if sg.Command == "" {
		return
	}
	if c.hasTaskCommand(projectID, sg.Command) {
		c.host.NotifyError("已有命令相同的任务：" + sg.Command)
		return
	}
	task := storage.Task{ID: storage.NewID(), Name: sg.Name, Command: sg.Command}
	if !c.host.UpdateProject(projectID, func(p *storage.Project) { p.Tasks = append(p.Tasks, task) }) {
		return
	}
	c.host.Persist()
	c.StateOf(projectID).Selected = task.ID
	c.host.NotifySuccess("已导入任务：" + task.Name)
}

// hasTaskCommand 报告项目里是否已有同样命令的任务。
//
// 参数：
//   - projectID：项目 ID；
//   - command：待比较的命令。
//
// 返回：存在相同命令的任务时为 true。
func (c *Controller) hasTaskCommand(projectID, command string) bool {
	p, ok := c.host.ProjectByID(projectID)
	if !ok {
		return false
	}
	for _, t := range p.Tasks {
		if strings.TrimSpace(t.Command) == strings.TrimSpace(command) {
			return true
		}
	}
	return false
}

// BeginCreate 进入新建任务的编辑态。
//
// 参数：
//   - projectID：项目 ID。
func (c *Controller) BeginCreate(projectID string) {
	s := c.StateOf(projectID)
	s.Edit = &storage.Task{ID: storage.NewID()}
	s.EnvDraft = ""
	s.EveryDraft = ""
	s.RetryDraft = ""
	s.DelayDraft = ""
}

// BeginEdit 进入已有任务的编辑态。
//
// 参数：
//   - projectID：项目 ID；
//   - taskID：任务 ID。
func (c *Controller) BeginEdit(projectID, taskID string) {
	p, ok := c.host.ProjectByID(projectID)
	if !ok {
		return
	}
	task, ok := ByID(p, taskID)
	if !ok {
		return
	}
	s := c.StateOf(projectID)
	s.Edit = &task // 副本：取消即丢弃
	s.EnvDraft = strings.Join(task.Env, "\n")
	s.EveryDraft = ""
	if task.ScheduleEvery > 0 {
		s.EveryDraft = strconv.Itoa(task.ScheduleEvery)
	}
	s.RetryDraft, s.DelayDraft = "", ""
	if task.RetryCount > 0 {
		s.RetryDraft = strconv.Itoa(task.RetryCount)
	}
	if task.RetryDelay > 0 {
		s.DelayDraft = strconv.Itoa(task.RetryDelay)
	}
}

// CancelEdit 退出编辑态，丢弃草稿。
//
// 参数：
//   - projectID：项目 ID。
func (c *Controller) CancelEdit(projectID string) {
	s := c.StateOf(projectID)
	s.Edit, s.EnvDraft = nil, ""
}

// Save 保存编辑草稿（新建或更新）；命令为空时拒绝。
//
// 参数：
//   - projectID：项目 ID。
func (c *Controller) Save(projectID string) {
	s := c.StateOf(projectID)
	if s.Edit == nil {
		return
	}
	draft := *s.Edit
	draft.Name = strings.TrimSpace(draft.Name)
	draft.Command = strings.TrimSpace(draft.Command)
	draft.Dir = strings.TrimSpace(draft.Dir)
	draft.Group = strings.TrimSpace(draft.Group)
	draft.Env = ParseEnvLines(s.EnvDraft)
	if draft.Command == "" {
		c.host.NotifyError("命令不能为空")
		return
	}
	if draft.Name == "" {
		draft.Name = draft.Command
	}
	if err := NormalizeSchedule(&draft, s.EveryDraft); err != nil {
		c.host.NotifyError(err.Error())
		return
	}
	if err := NormalizeRetry(&draft, s.RetryDraft, s.DelayDraft); err != nil {
		c.host.NotifyError(err.Error())
		return
	}

	saved := c.host.UpdateProject(projectID, func(p *storage.Project) {
		for i := range p.Tasks {
			if p.Tasks[i].ID == draft.ID {
				p.Tasks[i] = draft
				return
			}
		}
		p.Tasks = append(p.Tasks, draft)
	})
	if !saved {
		return
	}
	c.host.Persist()
	s.Selected, s.Edit, s.EnvDraft = draft.ID, nil, ""
	c.host.NotifySuccess("已保存任务：" + draft.Name)
}

// AskDelete 二次确认后删除任务。
//
// 参数：
//   - projectID：项目 ID；
//   - taskID：任务 ID。
func (c *Controller) AskDelete(projectID, taskID string) {
	p, ok := c.host.ProjectByID(projectID)
	if !ok {
		return
	}
	task, ok := ByID(p, taskID)
	if !ok {
		return
	}
	c.host.AskConfirm("删除任务", "确定删除任务「"+task.Name+"」吗？", "删除", func() {
		c.Delete(projectID, taskID)
	})
}

// Delete 删除任务及其运行状态。
//
// 参数：
//   - projectID：项目 ID；
//   - taskID：任务 ID。
func (c *Controller) Delete(projectID, taskID string) {
	removed := c.host.UpdateProject(projectID, func(p *storage.Project) {
		for i := range p.Tasks {
			if p.Tasks[i].ID == taskID {
				p.Tasks = append(p.Tasks[:i], p.Tasks[i+1:]...)
				return
			}
		}
	})
	if !removed {
		return
	}
	s := c.StateOf(projectID)
	delete(s.Runs, taskID)
	if s.Selected == taskID {
		s.Selected = ""
	}
	if s.Edit != nil && s.Edit.ID == taskID {
		s.Edit = nil
	}
	if c.host.RemoveTaskRuns(projectID, taskID) > 0 {
		c.host.SaveHistory() // 任务没了，历史也不该继续占着
	}
	c.host.Persist()
	c.host.NotifySuccess("已删除任务")
}

// AskDeleteRun 二次确认后删除一条运行历史；删除后回到历史列表。
//
// 参数：
//   - projectID、taskID：任务归属；
//   - runID：运行记录 ID。
func (c *Controller) AskDeleteRun(projectID, taskID, runID string) {
	c.host.AskConfirm("删除运行记录", "确定删除这条运行记录吗？删除后无法恢复。", "删除", func() {
		if !c.host.DeleteRun(projectID, taskID, runID) {
			return
		}
		c.host.SaveHistory()
		s := c.StateOf(projectID)
		s.HistRunID = ""
		s.HistRow = -1
		c.host.NotifySuccess("已删除运行记录")
	})
}

// AskClearHistory 二次确认后清空某任务的全部运行历史。
//
// 参数：
//   - projectID：任务所属项目 ID
//   - taskID：任务 ID
//   - taskName：任务名，用于确认文案
//   - count：当前保留的记录条数，用于确认文案
func (c *Controller) AskClearHistory(projectID, taskID, taskName string, count int) {
	message := fmt.Sprintf("确定清空任务「%s」的全部 %d 条运行记录吗？此操作无法恢复。", taskName, count)
	c.host.AskConfirm("清空运行历史", message, "清空", func() {
		removed := c.host.RemoveTaskRuns(projectID, taskID)
		if removed == 0 {
			return
		}
		c.host.SaveHistory()
		s := c.StateOf(projectID)
		s.HistRunID = ""
		s.HistRow = -1
		c.host.NotifySuccess(fmt.Sprintf("已清空 %d 条运行记录", removed))
	})
}

// NormalizeSchedule 校验并规范化编辑草稿里的定时计划。
//
// 参数：
//   - draft：任务草稿（会被就地修正，清掉与当前模式无关的字段）；
//   - everyDraft：间隔分钟输入框的原始文本。
//
// 返回：配置合法时返回 nil；否则返回与界面提示一致的中文说明。
func NormalizeSchedule(draft *storage.Task, everyDraft string) error {
	draft.ScheduleDailyAt = strings.TrimSpace(draft.ScheduleDailyAt)
	switch draft.ScheduleMode {
	case storage.ScheduleInterval:
		minutes, err := strconv.Atoi(strings.TrimSpace(everyDraft))
		if err != nil || minutes < 1 || minutes > 7*24*60 {
			return fmt.Errorf("定时间隔需为 1–10080 分钟")
		}
		draft.ScheduleEvery, draft.ScheduleDailyAt = minutes, ""
		return nil
	case storage.ScheduleDaily:
		if _, _, ok := ParseDailyAt(draft.ScheduleDailyAt); !ok {
			return fmt.Errorf("每天运行时间需为 HH:MM，例如 09:30")
		}
		draft.ScheduleEvery = 0
		return nil
	default:
		draft.ScheduleMode = ""
		draft.ScheduleEvery, draft.ScheduleDailyAt = 0, ""
		return nil
	}
}

// NormalizeRetry 校验并写入草稿的重试配置；输入留空按 0 处理。
//
// 参数：
//   - draft：任务草稿（会就地写入 RetryCount / RetryDelay）；
//   - retryDraft：重试次数输入框草稿；
//   - delayDraft：重试间隔秒数输入框草稿。
//
// 返回：配置合法时返回 nil；否则返回与界面提示一致的中文说明。
func NormalizeRetry(draft *storage.Task, retryDraft, delayDraft string) error {
	count, err := parseOptionalDraftInt(retryDraft)
	if err != nil || count < 0 || count > MaxRetry {
		return fmt.Errorf("重试次数需为 0–%d", MaxRetry)
	}
	delay, err := parseOptionalDraftInt(delayDraft)
	if err != nil || delay < 0 || delay > MaxRetryDelay {
		return fmt.Errorf("重试间隔需为 0–%d 秒", MaxRetryDelay)
	}
	draft.RetryCount, draft.RetryDelay = count, delay
	return nil
}

// parseOptionalDraftInt 解析可留空的整数输入框。
//
// 参数：
//   - text：输入框原始文本。
//
// 返回：
//   - 解析后的整数，空串视为 0；
//   - 解析失败时的错误。
func parseOptionalDraftInt(text string) (int, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, nil
	}
	return strconv.Atoi(text)
}

// ParseDailyAt 解析 "HH:MM" 形式的每日运行时刻。
//
// 参数：
//   - at：待解析文本，如 "09:30"。
//
// 返回：
//   - hour：小时（0–23）；
//   - minute：分钟（0–59）；
//   - ok：解析是否成功。
func ParseDailyAt(at string) (hour, minute int, ok bool) {
	t, err := time.ParseInLocation("15:04", at, time.Local)
	if err != nil {
		return 0, 0, false
	}
	return t.Hour(), t.Minute(), true
}

// ParseEnvLines 把「每行一条 KEY=VALUE」的输入解析成环境变量列表，忽略空行。
//
// 参数：
//   - text：多行输入文本。
//
// 返回：去掉空白行后的行列表。
func ParseEnvLines(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}
