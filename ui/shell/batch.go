// 文件：ui/shell/batch.go
// 功能：任务批量运行——勾选多个任务后按列表顺序依次执行，支持中途停止。
//      批量只在内存中排队，单个任务照常写入运行历史、发通知并执行失败重试。
// 作者：Portal
// 日期：2026-11-08

package shell

import (
	"fmt"
	"strings"

	"portal/internal/storage"
)

// toggleBatchSel 切换某个任务是否在批量选中集合内。
//
// 参数：
//   - id：任务 ID。
func (s *tasksState) toggleBatchSel(id string) {
	if s.batchSel == nil {
		s.batchSel = map[string]bool{}
	}
	if s.batchSel[id] {
		delete(s.batchSel, id) // 取消勾选时删除键，避免计数包含 false 项
		return
	}
	s.batchSel[id] = true
}

// batchSelectedCount 返回当前勾选的任务数。
func (s *tasksState) batchSelectedCount() int {
	n := 0
	for _, on := range s.batchSel {
		if on {
			n++
		}
	}
	return n
}

// batchProgressText 返回批量运行时的进度说明，如「批量运行 2/3 · 构建」。
//
// 参数：
//   - p：所属项目，用于取任务名。
//
// 返回：进度文案；不在批量运行或队列为空时返回空串。
func batchProgressText(p *storage.Project, s *tasksState) string {
	if !s.batchRunning || s.batchIndex <= 0 || s.batchIndex > len(s.batchQueue) {
		return ""
	}
	id := s.batchQueue[s.batchIndex-1]
	for _, task := range p.Tasks {
		if task.ID == id {
			return fmt.Sprintf("批量运行 %d/%d · %s", s.batchIndex, len(s.batchQueue), task.Name)
		}
	}
	return ""
}

// startBatch 按任务列表的展示顺序（分组排序后的段内顺序）依次运行勾选的任务。
// 空命令、正在运行或已删除的任务会被跳过；没有任何可运行项时给出提示。
//
// 参数：
//   - projectID：项目 ID。
func (a *App) startBatch(projectID string) {
	s := a.taskStateOf(projectID)
	if s.batchRunning {
		return
	}
	p, ok := a.store.ByID(projectID)
	if !ok {
		return
	}
	queue := make([]string, 0, len(s.batchSel))
	for _, entry := range taskGroupEntries(p.Tasks, nil) {
		if entry.header || !s.batchSel[entry.taskID] {
			continue
		}
		task, ok := taskByID(p, entry.taskID)
		if !ok {
			continue
		}
		if strings.TrimSpace(task.Command) == "" {
			continue
		}
		if run := s.runs[task.ID]; run != nil && run.status == statusRunning {
			continue
		}
		queue = append(queue, task.ID)
	}
	if len(queue) == 0 {
		a.notifyError("先勾选可运行的任务")
		return
	}
	s.batchQueue = queue
	s.batchIndex = 0
	s.batchRunning = true
	s.batchMode = false
	s.batchSel = map[string]bool{}
	a.runBatchNext(projectID)
	a.invalidate()
}

// runBatchNext 启动队列里的下一个任务；队列耗尽时结束批量。
// 任务已被删除时继续向后找，直到找到可运行项或队列结束。
//
// 参数：
//   - projectID：项目 ID。
func (a *App) runBatchNext(projectID string) {
	s := a.taskStateOf(projectID)
	for s.batchIndex < len(s.batchQueue) {
		id := s.batchQueue[s.batchIndex]
		s.batchIndex++
		p, ok := a.store.ByID(projectID)
		if !ok {
			break
		}
		if _, ok := taskByID(p, id); !ok {
			continue // 排队期间任务被删除
		}
		a.runTaskAttempt(projectID, id, 1)
		return
	}
	s.batchRunning = false
	s.batchQueue = nil
	s.batchIndex = 0
	a.invalidate()
}

// advanceBatch 在当前任务最终结束后启动下一个。
// 只有批量仍在进行且结束的正是当前项时才推进，避免停止批量后误触发。
//
// 参数：
//   - projectID：项目 ID；
//   - taskID：刚刚结束的任务 ID。
func (a *App) advanceBatch(projectID, taskID string) {
	s := a.taskStateOf(projectID)
	if !s.batchRunning || s.batchIndex <= 0 || s.batchIndex > len(s.batchQueue) {
		return
	}
	if s.batchQueue[s.batchIndex-1] != taskID {
		return
	}
	a.runBatchNext(projectID)
}

// stopBatch 停止整批：终止当前任务（含等待中的重试）并清空剩余队列。
//
// 参数：
//   - projectID：项目 ID。
func (a *App) stopBatch(projectID string) {
	s := a.taskStateOf(projectID)
	if !s.batchRunning {
		return
	}
	if s.batchIndex > 0 && s.batchIndex <= len(s.batchQueue) {
		a.stopTask(projectID, s.batchQueue[s.batchIndex-1])
	}
	s.batchRunning = false
	s.batchQueue = nil
	s.batchIndex = 0
	a.invalidate()
}
