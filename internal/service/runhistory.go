// 文件：runhistory.go
// 功能：任务运行历史的共用规则：输出捕获、记录构造、任务定位与同步历史保存。
//       GUI 异步运行和 CLI 同步运行都通过这里写入一致的 history.json 记录。
// 作者：Portal
// 日期：2026-12-05

package service

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/storage"
)

// HistoryCapture 收集一次运行要写入历史的输出，只保留末尾 storage.HistoryLineLimit 行。
// 读取协程写入、退出回调取快照，因此使用互斥保护。
type HistoryCapture struct {
	mu      sync.Mutex // 保护 lines 与 dropped
	lines   []string   // 当前保留的输出行
	dropped int        // 因批次裁剪省略的行数
}

// Append 追加一行；达到上限时按批丢弃最早行并累计省略数量。
//
// 参数：
//   - line：输出行（不含行尾换行）。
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

// Snapshot 返回输出行副本和已省略行数。
//
// 返回：保留行的独立副本与省略行数。
func (h *HistoryCapture) Snapshot() ([]string, int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.lines), h.dropped
}

// TaskRef 是一次任务运行所需的项目与任务快照。
type TaskRef struct {
	Project *domain.Project // 项目只读视图
	Task    domain.Task     // 任务值副本，避免运行期间受 UI 修改影响
}

// ResolveTask 按 ID 或项目内唯一名称定位项目与任务。
//
// 参数：
//   - projectRef：项目 ID 或唯一名称；
//   - taskRef：任务 ID 或同项目内唯一名称。
//
// 返回：任务快照；项目/任务不存在、重名或命令为空时返回明确错误。
func (c *Core) ResolveTask(projectRef, taskRef string) (TaskRef, error) {
	projectRef = strings.TrimSpace(projectRef)
	taskRef = strings.TrimSpace(taskRef)
	if projectRef == "" || taskRef == "" {
		return TaskRef{}, fmt.Errorf("项目和任务不能为空")
	}
	project, err := c.findProject(projectRef)
	if err != nil {
		return TaskRef{}, err
	}
	// ID 是稳定主键，即使它恰好等于另一个任务的名称，也应优先精确命中。
	for _, task := range project.Tasks {
		if task.ID == taskRef {
			return validatedTaskRef(project, task)
		}
	}
	var matches []domain.Task
	for _, task := range project.Tasks {
		if task.Name == taskRef {
			matches = append(matches, task)
		}
	}
	if len(matches) == 0 {
		return TaskRef{}, fmt.Errorf("项目 %s 中未找到任务 %q", project.Name, taskRef)
	}
	if len(matches) > 1 {
		return TaskRef{}, fmt.Errorf("任务名称 %q 在项目 %s 中不唯一，请使用任务 ID", taskRef, project.Name)
	}
	return validatedTaskRef(project, matches[0])
}

// validatedTaskRef 校验任务命令并构造运行快照。
//
// 参数：
//   - project：已定位项目；
//   - task：按 ID 或唯一名称命中的任务。
//
// 返回：可执行任务快照；命令为空时返回明确错误。
func validatedTaskRef(project *domain.Project, task domain.Task) (TaskRef, error) {
	if strings.TrimSpace(task.Command) == "" {
		return TaskRef{}, fmt.Errorf("任务 %s 的命令为空，请先编辑任务", task.Name)
	}
	return TaskRef{Project: project, Task: task}, nil
}

// findProject 按 ID 或唯一名称查找项目。
//
// 参数：
//   - ref：项目 ID 或名称。
//
// 返回：项目只读指针；名称重复时返回歧义错误。
func (c *Core) findProject(ref string) (*domain.Project, error) {
	if project, ok := c.store.ByID(ref); ok {
		return project, nil
	}
	projects := c.store.Projects()
	var match *domain.Project
	nameMatches := 0
	for i := range projects {
		if projects[i].Name == ref {
			nameMatches++
			match = &projects[i]
		}
	}
	if nameMatches == 0 {
		return nil, fmt.Errorf("项目不存在：%s", ref)
	}
	if nameMatches > 1 {
		return nil, fmt.Errorf("项目名称 %q 不唯一，请使用项目 ID", ref)
	}
	project, ok := c.store.ByID(match.ID)
	if !ok {
		return nil, fmt.Errorf("项目不存在：%s", ref)
	}
	return project, nil
}

// RecordTaskRun 构造并追加一条任务历史，然后立即保存 history.json。
// 项目或任务已被删除时跳过，避免产生无法从 UI 进入的孤儿记录。
//
// 参数：
//   - projectID、taskID、taskName：运行归属；
//   - command：执行的命令原文；
//   - attempt：从 1 开始的尝试序号；
//   - started、ended：运行起止时间；
//   - code：退出码；
//   - stopped：是否由用户取消或超时停止；
//   - capture：本次输出捕获。
//
// 返回：历史保存错误；项目或任务已不存在时返回 nil。
func (c *Core) RecordTaskRun(projectID, taskID, taskName, command string, attempt int,
	started, ended time.Time, code int, stopped bool, capture *HistoryCapture) error {

	project, ok := c.store.ByID(projectID)
	if !ok {
		return nil
	}
	if _, ok := domain.ByID(project, taskID); !ok {
		return nil
	}
	lines, dropped := capture.Snapshot()
	status := domain.RunStatusExited
	if stopped {
		status = domain.RunStatusStopped
	}
	c.store.AppendRun(domain.RunRecord{
		ID:        storage.NewID(),
		ProjectID: projectID,
		TaskID:    taskID,
		TaskName:  taskName,
		Command:   command,
		StartedAt: started,
		EndedAt:   ended,
		Status:    status,
		Code:      code,
		Attempt:   attempt,
		Lines:     lines,
		Dropped:   dropped,
	})
	return c.store.SaveHistory()
}
