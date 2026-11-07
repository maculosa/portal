package shell

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"portal/core"
	"portal/store"
)

// 任务页的运行参数与上限（输出相关上限见 exec.go）。
const (
	taskMaxConcurrent    = 4   // 同一项目同时运行的任务数上限
	defaultTaskPaneWidth = 280 // 任务列表默认宽度，可拖拽调整
)

// tasksState 是一个项目在任务页的状态。
type tasksState struct {
	runs       map[string]*execRun // 任务 ID → 运行状态
	selected   string              // 当前查看的任务
	edit       *store.Task         // 编辑草稿；nil 表示不在编辑态
	envDraft   string              // 环境变量输入框草稿（每行一条 KEY=VALUE）
	everyDraft string              // 定时间隔（分钟）输入框草稿
	sugg       []core.Suggestion   // 探测到的建议
	suggErr    string              // 建议探测的失败说明（文件损坏等）
	suggLoaded bool                // 建议是否已探测过
	list       ui.ListState        // 任务列表
	listRow    int                 // 任务列表的选中行（每帧由 selected 推出）

	histOpen  bool         // 右侧是否显示运行历史（false 时显示实时输出）
	histRunID string       // 正在查看的历史记录 ID；空表示停在历史列表
	histQuery string       // 历史列表的过滤关键词（匹配命令与输出）
	histList  ui.ListState // 历史记录列表
	histRow   int          // 历史列表的选中行
	histOut   ui.ListState // 历史输出的滚动状态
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
		a.notifyError("任务命令为空，先编辑任务再运行")
		return
	}
	s := a.taskStateOf(projectID)
	run := s.runFor(taskID)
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
	err := a.startExecRun(run, task.Command, runRecordMeta{projectID: projectID, taskID: taskID, taskName: task.Name},
		func(onLine func(string), onExit func(int, bool)) (core.Session, error) {
			return a.runner.Start(dir, task.Command, task.Env, onLine, onExit)
		})
	if err != nil {
		a.notifyError("启动任务失败：" + err.Error())
		return
	}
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
		a.notifyError("已有命令相同的任务：" + sg.Command)
		return
	}
	task := store.Task{ID: store.NewID(), Name: sg.Name, Command: sg.Command}
	if !a.store.Update(projectID, func(p *store.Project) { p.Tasks = append(p.Tasks, task) }) {
		return
	}
	a.persist()
	a.taskStateOf(projectID).selected = task.ID
	a.notifySuccess("已导入任务：" + task.Name)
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
	s.everyDraft = ""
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
	s.everyDraft = ""
	if task.ScheduleEvery > 0 {
		s.everyDraft = strconv.Itoa(task.ScheduleEvery)
	}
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
		a.notifyError("命令不能为空")
		return
	}
	if draft.Name == "" {
		draft.Name = draft.Command
	}
	if !a.normalizeTaskSchedule(&draft, s.everyDraft) {
		return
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
	a.notifySuccess("已保存任务：" + draft.Name)
}

// askDeleteTask 二次确认后删除任务。
func (a *App) askDeleteTask(projectID, taskID string) {
	p, ok := a.store.ByID(projectID)
	if !ok {
		return
	}
	task, ok := taskByID(p, taskID)
	if !ok {
		return
	}
	a.askConfirm("删除任务", "确定删除任务「"+task.Name+"」吗？", "删除", func() {
		a.deleteTask(projectID, taskID)
	})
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
	if a.store.RemoveTaskRuns(projectID, taskID) > 0 {
		a.saveHistory() // 任务没了，历史也不该继续占着
	}
	a.persist()
	a.notifySuccess("已删除任务")
}

// askDeleteRun 二次确认后删除一条运行历史；删除后回到历史列表。
func (a *App) askDeleteRun(projectID, taskID, runID string) {
	a.askConfirm("删除运行记录", "确定删除这条运行记录吗？删除后无法恢复。", "删除", func() {
		if !a.store.DeleteRun(projectID, taskID, runID) {
			return
		}
		a.saveHistory()
		s := a.taskStateOf(projectID)
		s.histRunID = ""
		s.histRow = -1
		a.notifySuccess("已删除运行记录")
	})
}

// askClearTaskHistory 二次确认后清空某任务的全部运行历史。
//
// 参数：
//   - projectID：任务所属项目 ID
//   - taskID：任务 ID
//   - taskName：任务名，用于确认文案
//   - count：当前保留的记录条数，用于确认文案
func (a *App) askClearTaskHistory(projectID, taskID, taskName string, count int) {
	message := fmt.Sprintf("确定清空任务「%s」的全部 %d 条运行记录吗？此操作无法恢复。", taskName, count)
	a.askConfirm("清空运行历史", message, "清空", func() {
		removed := a.store.RemoveTaskRuns(projectID, taskID)
		if removed == 0 {
			return
		}
		a.saveHistory()
		s := a.taskStateOf(projectID)
		s.histRunID = ""
		s.histRow = -1
		a.notifySuccess(fmt.Sprintf("已清空 %d 条运行记录", removed))
	})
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
