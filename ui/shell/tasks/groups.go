// 文件：groups.go
// 功能：任务列表的分组与组内排序：生成带分组标题的显示行、记住分组折叠状态，
//       并支持任务在所属分组内上移 / 下移（顺序写回 portal.json）。
// 作者：Portal
// 日期：2026-11-09

package tasks

import (
	"sort"
	"strings"

	"portal/internal/storage"
)

// UngroupedTitle 是未分组任务的分段标题。
const UngroupedTitle = "未分组"

// Entry 是任务列表中的一行：分组标题或一个任务。
type Entry struct {
	Header   bool   // 为真表示分组标题行（不可选中）
	Title    string // 标题行的显示名（未分组时为 UngroupedTitle）
	Group    string // 分组规范名，未分组为空串
	Count    int    // 该组的任务数（仅标题行有效）
	TaskID   string // 任务 ID（仅任务行有效）
	TaskName string // 任务名（仅任务行有效，供列表无障碍标签使用）
}

// groupName 返回任务的分组名（去掉首尾空白，空白即未分组）。
//
// 参数：
//   - task：任务定义。
//
// 返回：规范化后的分组名；未分组为空串。
func groupName(task storage.Task) string {
	return strings.TrimSpace(task.Group)
}

// groupTitle 返回分组在列表里的显示名；空分组显示为「未分组」。
//
// 参数：
//   - group：分组规范名。
//
// 返回：列表里显示的标题。
func groupTitle(group string) string {
	if group == "" {
		return UngroupedTitle
	}
	return group
}

// GroupEntries 生成任务列表的显示行：分组按名称升序排列，未分组放在最后；
// 组内保持任务在 p.Tasks 里的保存顺序；折叠的分组只保留标题行。
//
// 参数：
//   - tasks：项目里的任务，按保存顺序传入；
//   - collapsed：分组折叠状态，键是分组规范名；nil 表示全部展开。
//
// 返回：可直接交给 ui.List 渲染的行序列；没有任务时返回 nil。
func GroupEntries(tasks []storage.Task, collapsed map[string]bool) []Entry {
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

	entries := make([]Entry, 0, len(tasks)+len(named))
	for _, group := range named {
		count := 0
		for _, task := range tasks {
			if groupName(task) == group {
				count++
			}
		}
		entries = append(entries, Entry{
			Header: true,
			Title:  groupTitle(group),
			Group:  group,
			Count:  count,
		})
		if collapsed[group] {
			continue
		}
		for _, task := range tasks {
			if groupName(task) == group {
				entries = append(entries, Entry{
					Group:    group,
					TaskID:   task.ID,
					TaskName: task.Name,
				})
			}
		}
	}
	return entries
}

// EntryIndex 返回选中任务在显示行里的行号；没有选中或不在列表里时返回 -1。
//
// 参数：
//   - entries：显示行序列；
//   - id：任务 ID。
//
// 返回：任务行的下标；未找到时为 -1。
func EntryIndex(entries []Entry, id string) int {
	if id == "" {
		return -1
	}
	for i, entry := range entries {
		if !entry.Header && entry.TaskID == id {
			return i
		}
	}
	return -1
}

// ToggleGroup 切换某个分组的折叠状态（只记在内存里，不写入 portal.json）。
//
// 参数：
//   - group：分组规范名。
func (s *State) ToggleGroup(group string) {
	if s.Collapsed == nil {
		s.Collapsed = map[string]bool{}
	}
	s.Collapsed[group] = !s.Collapsed[group]
}

// MoveInGroup 把任务在所属分组内前移或后移一位：与最近的同组任务交换位置，
// 跳过中间其他分组的任务。
//
// 参数：
//   - p：所属项目，顺序直接保存在 p.Tasks；
//   - taskID：目标任务 ID；
//   - delta：-1 前移，1 后移。
//
// 返回：发生交换时返回 true；任务不存在或已到组内首 / 尾时返回 false。
func MoveInGroup(p *storage.Project, taskID string, delta int) bool {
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

// Neighbors 报告任务在所属分组内是否还有前一项与后一项，
// 供上移 / 下移按钮决定是否可用。
//
// 参数：
//   - tasks：项目里的任务，按保存顺序传入；
//   - taskID：目标任务 ID。
//
// 返回：
//   - hasPrev：组内是否还有前一项；
//   - hasNext：组内是否还有后一项。
func Neighbors(tasks []storage.Task, taskID string) (hasPrev, hasNext bool) {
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

// ByID 返回项目里指定 ID 的任务。
//
// 参数：
//   - p：所属项目；
//   - id：任务 ID。
//
// 返回：找到的任务与 true；不存在时返回零值与 false。
func ByID(p *storage.Project, id string) (storage.Task, bool) {
	for _, t := range p.Tasks {
		if t.ID == id {
			return t, true
		}
	}
	return storage.Task{}, false
}
