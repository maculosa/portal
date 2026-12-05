// 文件：taskrun.go
// 功能：CLI 可等待的任务执行用例，复用 GUI 的目录、环境变量、重试与历史记录规则。
//       执行器不依赖 UI；取消、超时和历史保存错误均通过结果与 error 明确返回。
// 作者：Portal
// 日期：2026-12-05

package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"cc.banmao.portal/portal/internal/domain"
	execpkg "cc.banmao.portal/portal/internal/platform/exec"
)

const (
	// TaskCodeTimeout 是任务整体超时的约定退出码。
	TaskCodeTimeout = 124
	// TaskCodeCanceled 是调用方主动取消的约定退出码。
	TaskCodeCanceled = 130
)

// TaskRunRequest 是一次 CLI 任务运行请求。
type TaskRunRequest struct {
	ProjectRef string        // 项目 ID 或唯一名称
	TaskRef    string        // 任务 ID 或项目内唯一名称
	Timeout    time.Duration // 整体超时；0 表示不限制
}

// TaskRunResult 是整个重试序列的最终结果，可直接序列化为 CLI JSON。
type TaskRunResult struct {
	ProjectID   string    `json:"projectId"`
	ProjectName string    `json:"projectName"`
	TaskID      string    `json:"taskId"`
	TaskName    string    `json:"taskName"`
	Status      string    `json:"status"`
	Code        int       `json:"code"`
	Attempts    int       `json:"attempts"`
	StartedAt   time.Time `json:"startedAt"`
	EndedAt     time.Time `json:"endedAt"`
	TimedOut    bool      `json:"timedOut"`
	Canceled    bool      `json:"canceled"`
}

// TaskRunError 表示任务已执行但历史保存失败；保留结果供 CLI 输出和退出码映射。
type TaskRunError struct {
	Result TaskRunResult // 已完成的运行结果
	Err    error         // 历史保存错误
}

// Error 实现 error。
func (e *TaskRunError) Error() string { return e.Err.Error() }

// Unwrap 返回底层错误。
func (e *TaskRunError) Unwrap() error { return e.Err }

// RunLocalTask 使用系统 shell Runner 同步执行任务，供 portalctl 等非 GUI 调用方使用。
//
// 参数与返回同 RunTask；本函数只负责装配 platform/exec 的生产实现。
func (c *Core) RunLocalTask(ctx context.Context, request TaskRunRequest,
	onLine func(string)) (TaskRunResult, error) {
	return c.RunTask(ctx, execpkg.NewRunner(), request, onLine)
}

// RunTask 同步执行任务及其自动重试，并把每次尝试写入 history。
//
// 参数：
//   - ctx：取消整个运行；取消等待重试或当前进程；
//   - runner：平台进程启动器；
//   - request：项目/任务引用与超时；
//   - onLine：实时输出回调，通常写入 stderr；nil 表示丢弃实时输出。
//
// 返回：最终结果；任务启动、目录或历史错误通过 error 返回。
func (c *Core) RunTask(ctx context.Context, runner execpkg.Runner, request TaskRunRequest,
	onLine func(string)) (TaskRunResult, error) {

	if request.Timeout < 0 {
		return TaskRunResult{}, fmt.Errorf("timeout 不能为负数：%s", request.Timeout)
	}
	target, err := c.ResolveTask(request.ProjectRef, request.TaskRef)
	if err != nil {
		return TaskRunResult{}, err
	}
	project, task := target.Project, target.Task
	dir := project.Path
	if task.Dir != "" {
		dir = filepath.Join(project.Path, task.Dir)
	}
	if err := ensureTaskDir(dir); err != nil {
		return TaskRunResult{}, err
	}

	runCtx, cancel := context.WithCancel(ctx)
	if request.Timeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, request.Timeout)
	}
	defer cancel()

	retries := max(task.RetryCount, 0)
	result := TaskRunResult{
		ProjectID: project.ID, ProjectName: project.Name,
		TaskID: task.ID, TaskName: task.Name,
		Status: "failed", StartedAt: time.Now(),
	}
	for attempt := 1; ; attempt++ {
		if err := runCtx.Err(); err != nil {
			result.EndedAt = time.Now()
			applyCancellation(&result, runCtx)
			return result, nil
		}
		result.Attempts = attempt
		attemptResult, runErr := c.runTaskAttempt(runCtx, runner, dir, project.ID, task, attempt, onLine)
		result.Code = attemptResult.code
		result.Status = attemptResult.status
		result.EndedAt = attemptResult.ended
		result.TimedOut = errors.Is(runCtx.Err(), context.DeadlineExceeded)
		result.Canceled = errors.Is(runCtx.Err(), context.Canceled) && !result.TimedOut

		if attemptResult.historyErr != nil {
			return result, &TaskRunError{Result: result, Err: attemptResult.historyErr}
		}
		if runErr != nil {
			return result, runErr
		}
		if attemptResult.stopped || runCtx.Err() != nil {
			applyCancellation(&result, runCtx)
			return result, nil
		}
		if attemptResult.code == 0 || attempt > retries {
			return result, nil
		}
		if err := waitRetryContext(runCtx, time.Duration(max(task.RetryDelay, 0))*time.Second); err != nil {
			// 终止发生在命令之间，没有正在运行的进程可记录为 stopped；
			// 但最终结果仍统一表达本次运行因超时/取消结束，与 CLI 退出码一致。
			result.EndedAt = time.Now()
			applyCancellation(&result, runCtx)
			return result, nil
		}
	}
}

// taskAttemptResult 是单次进程尝试的内部结果。
type taskAttemptResult struct {
	code       int       // 进程退出码
	stopped    bool      // 是否由停止/取消引起
	status     string    // exited 或 stopped
	ended      time.Time // 退出时间
	historyErr error     // 历史保存错误
}

// runTaskAttempt 启动并等待一次任务进程，同时处理 ctx 取消和历史记录。
//
// 参数：
//   - ctx：整体运行上下文；
//   - runner：进程启动器；
//   - dir：任务工作目录；
//   - projectID：项目 ID；
//   - task：任务快照；
//   - attempt：尝试序号；
//   - onLine：实时输出回调。
//
// 返回：本次退出结果与历史保存错误；启动失败直接返回 error。
func (c *Core) runTaskAttempt(ctx context.Context, runner execpkg.Runner, dir, projectID string,
	task domain.Task, attempt int, onLine func(string)) (taskAttemptResult, error) {

	started := time.Now()
	capture := &HistoryCapture{}
	if onLine == nil {
		onLine = func(string) {}
	}
	type exitEvent struct {
		code    int  // 退出码
		stopped bool // 是否被停止
	}
	exitCh := make(chan exitEvent, 1)
	session, err := runner.Start(dir, task.Command, task.Env, func(line string) {
		capture.Append(line)
		onLine(line)
	}, func(code int, stopped bool) {
		exitCh <- exitEvent{code: code, stopped: stopped}
	})
	if err != nil {
		return taskAttemptResult{}, fmt.Errorf("启动任务失败：%w", err)
	}

	var stopOnce sync.Once
	stop := func() { stopOnce.Do(func() { session.Stop() }) }
	// 进程正常退出后撤销取消回调，避免 context.Background() 下每次尝试遗留监听协程。
	stopWatching := context.AfterFunc(ctx, stop)
	defer stopWatching()

	var event exitEvent
	select {
	case event = <-exitCh:
	case <-ctx.Done():
		stop()
		event = <-exitCh
	}
	ended := time.Now()
	status := "exited"
	if event.stopped {
		status = "stopped"
	}
	historyErr := c.RecordTaskRun(projectID, task.ID, task.Name, task.Command,
		attempt, started, ended, event.code, event.stopped, capture)
	return taskAttemptResult{
		code: event.code, stopped: event.stopped, status: status,
		ended: ended, historyErr: historyErr,
	}, nil
}

// applyCancellation 把取消/超时映射为统一状态与约定退出码。
//
// 参数：
//   - result：待更新的最终结果；
//   - ctx：已结束的运行上下文。
func applyCancellation(result *TaskRunResult, ctx context.Context) {
	if ctx.Err() == nil {
		return
	}
	result.Status = "stopped"
	result.TimedOut = errors.Is(ctx.Err(), context.DeadlineExceeded)
	result.Canceled = errors.Is(ctx.Err(), context.Canceled) && !result.TimedOut
	if result.TimedOut {
		result.Code = TaskCodeTimeout
	} else {
		result.Code = TaskCodeCanceled
	}
}

// waitRetryContext 等待重试间隔；ctx 结束时立即返回。
func waitRetryContext(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			return nil
		}
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ensureTaskDir 验证任务工作目录存在且为目录。
//
// 参数：
//   - dir：项目目录或 task.Dir 解析后的绝对/相对路径。
//
// 返回：目录不可访问或不是目录时返回错误。
func ensureTaskDir(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("任务工作目录不可访问 %s：%w", dir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("任务工作目录不是目录：%s", dir)
	}
	return nil
}
