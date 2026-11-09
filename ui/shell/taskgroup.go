// 文件：ui/shell/taskgroup.go
// 功能：任务列表的分组与组内排序：生成带分组标题的显示行、记住分组折叠状态，
//      并支持任务在所属分组内上移 / 下移（顺序写回 portal.json）。
// 作者：Portal
// 日期：2026-11-08

package shell

import (
	"sort"
	"strings"

	"portal/internal/storage"
)

// ungroupedTitle 是未分组任务的分段标题。
const ungroupedTitle = "未分组"

// taskListEntry 是任务列表中的一行：分组标题或一个任务。
type taskListEntry struct {
	header   bool   // 为真表示分组标题行（不可选中）
	title    string // 标题行的显示名（未分组时为 ungroupedTitle）
	group    string // 分组规范名，未分组为空串
	count    int    // 该组的任务数（仅标题行有效）
	taskID   string // 任务 ID（仅任务行有效）
	taskName string // 任务名（仅任务行有效，供列表无障碍标签使用）
}

// groupName 返回任务的分组名（去掉首尾空白，空白即未分组）。
func groupName(task storage.Task) string {
	return strings.TrimSpace(task.Group)
}

// groupTitle 返回分组在列表里的显示名；空分组显示为「未分组」。
func groupTitle(group string) string {
	if group == "" {
		return ungroupedTitle
	}
	return group
}

// taskGroupEntries 生成任务列表的显示行：分组按名称升序排列，未分组放在最后；
// 组内保持任务在 p.Tasks 里的保存顺序；折叠的分组只保留标题行。
//
// 参数：
//   - tasks：项目里的任务，按保存顺序传入；
//   - collapsed：分组折叠状态，键是分组规范名；nil 表示全部展开。
//
// 返回：可直接交给 ui.List 渲染的行序列；没有任务时返回 nil。
func taskGroupEntries(tasks []storage.Task, collapsed map[string]bool) []taskListEntry {
	if len(tasks) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(tasks))
	named := make([]string, 0, len(tasks))
	hasUngrouped := false
	for _, task := range tasks {
		group := groupName(task)
		if group == "" {
			hasUngrouped = true
			continue
		}
		if seen[group] {
			continue
		}
		seen[group] = true
		named = append(named, group)
	}
	sort.Strings(named)
	if hasUngrouped {
		named = append(named, "") // 未分组始终排在有名字的分组之后
	}

	entries := make([]taskListEntry, 0, len(tasks)+len(named))
	for _, group := range named {
		count := 0
		for _, task := range tasks {
			if groupName(task) == group {
				count++
			}
		}
		entries = append(entries, taskListEntry{
			header: true,
			title:  groupTitle(group),
			group:  group,
			count:  count,
		})
		if collapsed[group] {
			continue
		}
		for _, task := range tasks {
			if groupName(task) == group {
				entries = append(entries, taskListEntry{
					group:    group,
					taskID:   task.ID,
					taskName: task.Name,
				})
			}
		}
	}
	return entries
}

// taskEntryIndex 返回选中任务在显示行里的行号；没有选中或不在列表里时返回 -1。
func taskEntryIndex(entries []taskListEntry, id string) int {
	if id == "" {
		return -1
	}
	for i, entry := range entries {
		if !entry.header && entry.taskID == id {
			return i
		}
	}
	return -1
}

// toggleGroup 切换某个分组的折叠状态（只记在内存里，不写入 portal.json）。
func (s *tasksState) toggleGroup(group string) {
	if s.collapsed == nil {
		s.collapsed = map[string]bool{}
	}
	s.collapsed[group] = !s.collapsed[group]
}

// moveTaskInGroup 把任务在所属分组内前移或后移一位：与最近的同组任务交换位置，
// 跳过中间其他分组的任务。
//
// 参数：
//   - p：所属项目，顺序直接保存在 p.Tasks；
//   - taskID：目标任务 ID；
//   - delta：-1 前移，1 后移。
//
// 返回：发生交换时返回 true；任务不存在或已到组内首 / 尾时返回 false。
func moveTaskInGroup(p *storage.Project, taskID string, delta int) bool {
	idx := -1
	for i, task := range p.Tasks {
		if task.ID == taskID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	group := groupName(p.Tasks[idx])
	for j := idx + delta; j >= 0 && j < len(p.Tasks); j += delta {
		if groupName(p.Tasks[j]) != group {
			continue
		}
		p.Tasks[idx], p.Tasks[j] = p.Tasks[j], p.Tasks[idx]
		return true
	}
	return false
}

// taskGroupNeighbors 报告任务在所属分组内是否还有前一项与后一项，
// 供上移 / 下移按钮决定是否可用。
func taskGroupNeighbors(tasks []storage.Task, taskID string) (hasPrev, hasNext bool) {
	idx := -1
	for i, task := range tasks {
		if task.ID == taskID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false, false
	}
	group := groupName(tasks[idx])
	for j := idx - 1; j >= 0; j-- {
		if groupName(tasks[j]) == group {
			hasPrev = true
			break
		}
	}
	for j := idx + 1; j < len(tasks); j++ {
		if groupName(tasks[j]) == group {
			hasNext = true
			break
		}
	}
	return hasPrev, hasNext
}

// moveTask 把任务在分组内前移或后移一位并落盘；无法移动时静默返回。
//
// 参数：
//   - projectID：项目 ID；
//   - taskID：目标任务 ID；
//   - delta：-1 前移，1 后移。
func (a *App) moveTask(projectID, taskID string, delta int) {
	p, ok := a.store.ByID(projectID)
	if !ok {
		return
	}
	if !moveTaskInGroup(p, taskID, delta) {
		return
	}
	a.persist()
}
