package shell

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"portal/core"
	"portal/store"
)

// 任务页的运行参数与上限。
const (
	taskOutputLimit      = 5000                   // 每个任务保留的输出行数上限
	taskOutputDrop       = 1000                   // 达到上限时一次丢弃的旧行数（摊销开销）
	taskPaintInterval    = 100 * time.Millisecond // 输出写入触发的重绘间隔
	taskMaxConcurrent    = 4                      // 同一项目同时运行的任务数上限
	defaultTaskPaneWidth = 280                    // 任务列表默认宽度，可拖拽调整
)

// runStatus 是任务的运行状态。
type runStatus int

const (
	statusIdle    runStatus = iota // 未运行
	statusRunning                  // 运行中
	statusExited                   // 已退出（看退出码区分成功与否）
	statusStopped                  // 被主动停止
	statusFailed                   // 启动失败
)

// outputBuffer 是一个任务运行输出的环形缓冲，读取协程与视图共用。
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

// read 在锁内把当前输出交给 fn，供视图渲染（避免整段复制）。
func (b *outputBuffer) read(fn func(lines []string)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	fn(b.lines)
}

// linesSnapshot 返回输出行的副本（测试与复制用；视图渲染走 read，不做复制）。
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

// taskRun 是一个任务当前的运行状态（未运行过也有输出区状态）。
type taskRun struct {
	session core.Session
	out     outputBuffer
	list    ui.ListState // 输出列表（跟随末尾）
	status  runStatus
	code    int
	started time.Time
	ended   time.Time
	runErr  string
}

// elapsed 返回运行耗时：运行中算到此刻，结束后算到结束时刻。
func (r *taskRun) elapsed() time.Duration {
	if r.started.IsZero() {
		return 0
	}
	end := r.ended
	if end.IsZero() {
		end = time.Now()
	}
	if end.Before(r.started) {
		return 0
	}
	return end.Sub(r.started)
}

// tasksState 是一个项目在任务页的状态。
type tasksState struct {
	runs       map[string]*taskRun // 任务 ID → 运行状态
	selected   string              // 当前查看的任务
	edit       *store.Task         // 编辑草稿；nil 表示不在编辑态
	envDraft   string              // 环境变量输入框草稿（每行一条 KEY=VALUE）
	sugg       []core.Suggestion   // 探测到的建议
	suggErr    string              // 建议探测的失败说明（文件损坏等）
	suggLoaded bool                // 建议是否已探测过
	list       ui.ListState        // 任务列表
	listRow    int                 // 任务列表的选中行（每帧由 selected 推出）
}

// runFor 返回任务的运行状态，必要时创建。
func (s *tasksState) runFor(taskID string) *taskRun {
	if r := s.runs[taskID]; r != nil {
		return r
	}
	r := &taskRun{}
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

// taskStateOf 返回项目的任务页状态，必要时创建。
func (a *App) taskStateOf(id string) *tasksState {
	if s := a.taskStates[id]; s != nil {
		return s
	}
	s := &tasksState{runs: map[string]*taskRun{}}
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
	var sugg []core.Suggestion
	var suggErr string
	a.asyncRun(func() error {
		var err error
		sugg, err = core.Suggest(p.Path)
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
	p, ok := a.store.ByID(projectID)
	if !ok {
		return
	}
	task, ok := taskByID(p, taskID)
	if !ok {
		return
	}
	if strings.TrimSpace(task.Command) == "" {
		a.notify("任务命令为空，先编辑任务再运行")
		return
	}
	s := a.taskStateOf(projectID)
	run := s.runFor(taskID)
	if run.status == statusRunning {
		return // 已在运行
	}
	if s.runningCount() >= taskMaxConcurrent {
		a.notify(fmt.Sprintf("同时运行的任务已达上限 %d", taskMaxConcurrent))
		return
	}

	dir := p.Path
	if task.Dir != "" {
		dir = filepath.Join(p.Path, task.Dir)
	}
	run.out.reset()
	run.out.append("$ " + task.Command)
	run.status, run.code, run.runErr = statusRunning, 0, ""
	run.started, run.ended = time.Now(), time.Time{}
	run.list.FollowEnd = true // 新一次运行从末尾开始跟随输出

	var lastPaint time.Time
	session, err := a.runner.Start(dir, task.Command, task.Env,
		func(line string) {
			run.out.append(line)
			if time.Since(lastPaint) >= taskPaintInterval {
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
		a.notify("启动任务失败：" + err.Error())
		return
	}
	run.session = session
	s.selected = taskID
}

// stopTask 请求终止任务；未在运行时是空操作。
func (a *App) stopTask(projectID, taskID string) {
	s := a.taskStateOf(projectID)
	run := s.runFor(taskID)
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
func taskPaneWidth(s *store.Store) float32 {
	if w := s.Settings().TaskPaneWidth; w > 0 {
		return w
	}
	return defaultTaskPaneWidth
}

// importSuggestion 把一条建议导入为任务并选中它。
func (a *App) importSuggestion(projectID string, sg core.Suggestion) {
	if sg.Command == "" {
		return
	}
	if a.hasTaskCommand(projectID, sg.Command) {
		a.notify("已有命令相同的任务：" + sg.Command)
		return
	}
	task := store.Task{ID: store.NewID(), Name: sg.Name, Command: sg.Command}
	if !a.store.Update(projectID, func(p *store.Project) { p.Tasks = append(p.Tasks, task) }) {
		return
	}
	a.persist()
	a.taskStateOf(projectID).selected = task.ID
	a.notify("已导入任务：" + task.Name)
}

// hasTaskCommand 报告项目里是否已有同样命令的任务。
func (a *App) hasTaskCommand(projectID, command string) bool {
	p, ok := a.store.ByID(projectID)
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

// beginCreateTask 进入新建任务的编辑态。
func (a *App) beginCreateTask(projectID string) {
	s := a.taskStateOf(projectID)
	s.edit = &store.Task{ID: store.NewID()}
	s.envDraft = ""
}

// beginEditTask 进入已有任务的编辑态。
func (a *App) beginEditTask(projectID, taskID string) {
	p, ok := a.store.ByID(projectID)
	if !ok {
		return
	}
	task, ok := taskByID(p, taskID)
	if !ok {
		return
	}
	s := a.taskStateOf(projectID)
	s.edit = &task // 副本：取消即丢弃
	s.envDraft = strings.Join(task.Env, "\n")
}

// cancelTaskEdit 退出编辑态，丢弃草稿。
func (a *App) cancelTaskEdit(projectID string) {
	s := a.taskStateOf(projectID)
	s.edit, s.envDraft = nil, ""
}

// saveTask 保存编辑草稿（新建或更新）；命令为空时拒绝。
func (a *App) saveTask(projectID string) {
	s := a.taskStateOf(projectID)
	if s.edit == nil {
		return
	}
	draft := *s.edit
	draft.Name = strings.TrimSpace(draft.Name)
	draft.Command = strings.TrimSpace(draft.Command)
	draft.Dir = strings.TrimSpace(draft.Dir)
	draft.Env = parseEnvLines(s.envDraft)
	if draft.Command == "" {
		a.notify("命令不能为空")
		return
	}
	if draft.Name == "" {
		draft.Name = draft.Command
	}

	saved := a.store.Update(projectID, func(p *store.Project) {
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
	a.persist()
	s.selected, s.edit, s.envDraft = draft.ID, nil, ""
	a.notify("已保存任务：" + draft.Name)
}

// deleteTask 删除任务及其运行状态。
func (a *App) deleteTask(projectID, taskID string) {
	removed := a.store.Update(projectID, func(p *store.Project) {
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
	s := a.taskStateOf(projectID)
	delete(s.runs, taskID)
	if s.selected == taskID {
		s.selected = ""
	}
	if s.edit != nil && s.edit.ID == taskID {
		s.edit = nil
	}
	a.persist()
	a.notify("已删除任务")
}

// parseEnvLines 把「每行一条 KEY=VALUE」的输入解析成环境变量列表，忽略空行。
func parseEnvLines(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// taskByID 返回项目里指定 ID 的任务。
func taskByID(p *store.Project, id string) (store.Task, bool) {
	for _, t := range p.Tasks {
		if t.ID == id {
			return t, true
		}
	}
	return store.Task{}, false
}
