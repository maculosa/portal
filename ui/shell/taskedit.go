// 文件：taskedit.go
// 功能：任务的新建 / 编辑 / 删除与草稿解析。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"fmt"
	"strconv"
	"strings"

	"portal/internal/platform"
	"portal/internal/storage"
)

// importSuggestion 把一条建议导入为任务并选中它。
func (a *App) importSuggestion(projectID string, sg platform.Suggestion) {
	if sg.Command == "" {
		return
	}
	if a.hasTaskCommand(projectID, sg.Command) {
		a.notifyError("已有命令相同的任务：" + sg.Command)
		return
	}
	task := storage.Task{ID: storage.NewID(), Name: sg.Name, Command: sg.Command}
	if !a.store.Update(projectID, func(p *storage.Project) { p.Tasks = append(p.Tasks, task) }) {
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
	s.edit = &storage.Task{ID: storage.NewID()}
	s.envDraft = ""
	s.everyDraft = ""
	s.retryDraft = ""
	s.delayDraft = ""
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
	s.retryDraft, s.delayDraft = "", ""
	if task.RetryCount > 0 {
		s.retryDraft = strconv.Itoa(task.RetryCount)
	}
	if task.RetryDelay > 0 {
		s.delayDraft = strconv.Itoa(task.RetryDelay)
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
	draft.Group = strings.TrimSpace(draft.Group)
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
	if !a.normalizeTaskRetry(&draft, s) {
		return
	}

	saved := a.store.Update(projectID, func(p *storage.Project) {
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

// normalizeTaskRetry 校验并写入草稿的重试配置；输入留空按 0 处理。
// 校验失败会提示用户并返回 false，此时调用方应放弃保存。
//
// 参数：
//   - draft：任务草稿（会就地写入 RetryCount / RetryDelay）；
//   - s：任务页状态（读取两个输入框草稿）。
//
// 返回：配置合法时返回 true。
func (a *App) normalizeTaskRetry(draft *storage.Task, s *tasksState) bool {
	count, err := parseOptionalDraftInt(s.retryDraft)
	if err != nil || count < 0 || count > taskMaxRetry {
		a.notifyError(fmt.Sprintf("重试次数需为 0–%d", taskMaxRetry))
		return false
	}
	delay, err := parseOptionalDraftInt(s.delayDraft)
	if err != nil || delay < 0 || delay > taskMaxRetryDelay {
		a.notifyError(fmt.Sprintf("重试间隔需为 0–%d 秒", taskMaxRetryDelay))
		return false
	}
	draft.RetryCount, draft.RetryDelay = count, delay
	return true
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
	removed := a.store.Update(projectID, func(p *storage.Project) {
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
func taskByID(p *storage.Project, id string) (storage.Task, bool) {
	for _, t := range p.Tasks {
		if t.ID == id {
			return t, true
		}
	}
	return storage.Task{}, false
}
