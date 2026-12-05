// 文件：taskrun_test.go
// 功能：验证 CLI 同步任务执行的目录、环境、重试、取消、超时、历史与错误映射。
// 作者：Portal
// 日期：2026-12-05

package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"
	execpkg "cc.banmao.portal/portal/internal/platform/exec"
	"cc.banmao.portal/portal/internal/storage"
)

// fakeRunner 按预设退出码模拟进程，并记录工作目录、命令、环境和输出回调。
type fakeRunner struct {
	mu       sync.Mutex     // 保护调用记录
	codes    []int          // 每次启动依次使用的退出码
	started  int            // 启动次数
	dirs     []string       // 每次工作目录
	commands []string       // 每次命令
	envs     [][]string     // 每次环境变量
	onLine   func(string)   // 可选：启动时产生一行输出
	delay    time.Duration  // 可选：退出前等待，用于超时测试
	sessions []*fakeSession // 创建的会话
}

// Start 实现 execpkg.Runner。
func (r *fakeRunner) Start(dir, command string, env []string,
	onLine func(string), onExit func(int, bool)) (execpkg.Session, error) {

	r.mu.Lock()
	index := r.started
	r.started++
	r.dirs = append(r.dirs, dir)
	r.commands = append(r.commands, command)
	r.envs = append(r.envs, append([]string(nil), env...))
	code := 0
	if index < len(r.codes) {
		code = r.codes[index]
	}
	session := &fakeSession{onExit: onExit, code: code}
	r.sessions = append(r.sessions, session)
	r.mu.Unlock()

	if r.onLine != nil {
		r.onLine("hello")
	} else {
		onLine("hello")
	}
	if r.delay > 0 {
		go func() {
			time.Sleep(r.delay)
			if !session.stopped.Load() {
				onExit(code, false)
			}
		}()
		return session, nil
	}
	if !session.stopped.Load() {
		onExit(code, false)
	}
	return session, nil
}

// fakeSession 模拟可停止进程会话。
type fakeSession struct {
	onExit  func(int, bool) // 退出回调
	code    int             // 正常退出码
	stopped atomicBool      // 是否已停止
}

// Stop 实现 execpkg.Session。
func (s *fakeSession) Stop() {
	if s.stopped.compareAndSet(false, true) {
		s.onExit(-1, true)
	}
}

// Done 实现 execpkg.Session；测试不依赖等待通道。
func (s *fakeSession) Done() <-chan struct{} {
	ch := make(chan struct{})
	close(ch)
	return ch
}

// Kill 实现 execpkg.Session。
func (s *fakeSession) Kill() error { s.Stop(); return nil }

// Wait 实现 execpkg.Session。
func (s *fakeSession) Wait() error { return nil }

// calls 返回启动次数。
func (r *fakeRunner) calls() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.started
}

// TestRunTaskSuccessAndHistory 验证成功执行、目录/env 传递、实时输出与历史落盘。
func TestRunTaskSuccessAndHistory(t *testing.T) {
	core, dir := newTaskRunCore(t, domain.Task{
		ID: "task-1", Name: "build", Command: "echo ok", Dir: "sub",
		Env: []string{"TOKEN=abc"},
	})
	runner := &fakeRunner{codes: []int{0}}
	var lines []string
	result, err := core.RunTask(context.Background(), runner, TaskRunRequest{
		ProjectRef: "p1", TaskRef: "build",
	}, func(line string) { lines = append(lines, line) })
	if err != nil {
		t.Fatal(err)
	}
	if result.Code != 0 || result.Status != "exited" || result.Attempts != 1 {
		t.Fatalf("结果错误：%+v", result)
	}
	if runner.calls() != 1 || len(runner.dirs) != 1 || runner.dirs[0] != filepath.Join(dir, "sub") {
		t.Fatalf("工作目录错误：%+v", runner.dirs)
	}
	if len(runner.envs[0]) != 1 || runner.envs[0][0] != "TOKEN=abc" {
		t.Fatalf("环境变量未传递：%+v", runner.envs)
	}
	if len(lines) != 1 || lines[0] != "hello" {
		t.Fatalf("实时输出错误：%v", lines)
	}
	history := mustReloadHistory(t, dir)
	if len(history) != 1 || history[0].TaskID != "task-1" || history[0].Attempt != 1 ||
		history[0].ProjectID != "p1" || history[0].Status != domain.RunStatusExited ||
		history[0].Code != 0 || len(history[0].Lines) != 1 || history[0].Lines[0] != "hello" {
		t.Fatalf("历史记录错误：%+v", history)
	}
}

// TestRunTaskRetries 验证非零退出按次数重试，每次尝试独立写历史。
func TestRunTaskRetries(t *testing.T) {
	core, dir := newTaskRunCore(t, domain.Task{
		ID: "task-1", Name: "build", Command: "false",
		RetryCount: 2, RetryDelay: 0,
	})
	runner := &fakeRunner{codes: []int{1, 2, 3}}
	result, err := core.RunTask(context.Background(), runner, TaskRunRequest{
		ProjectRef: "demo", TaskRef: "task-1",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Code != 3 || result.Attempts != 3 || runner.calls() != 3 {
		t.Fatalf("应执行三次并保留最后退出码：%+v calls=%d", result, runner.calls())
	}
	history := mustReloadHistory(t, dir)
	if len(history) != 3 {
		t.Fatalf("每次尝试都应写历史，得到 %d 条", len(history))
	}
	for index, record := range history {
		if record.Attempt != index+1 || record.Code != index+1 {
			t.Fatalf("第 %d 条历史错误：%+v", index, record)
		}
	}
}

// TestRunTaskTimeoutAndCancel 验证超时和外部取消停止进程、返回约定码并写 stopped 历史。
func TestRunTaskTimeoutAndCancel(t *testing.T) {
	tests := []struct {
		name    string        // 子测试名称
		timeout time.Duration // 运行超时
		cancel  bool          // 是否主动取消
		code    int           // 期望退出码
	}{
		{name: "超时", timeout: 30 * time.Millisecond, code: TaskCodeTimeout},
		{name: "取消", cancel: true, code: TaskCodeCanceled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core, dir := newTaskRunCore(t, domain.Task{ID: "task-1", Name: "build", Command: "sleep 10"})
			runner := &fakeRunner{delay: time.Hour}
			ctx, cancel := context.WithCancel(context.Background())
			if tt.cancel {
				go func() { time.Sleep(30 * time.Millisecond); cancel() }()
			}
			result, err := core.RunTask(ctx, runner, TaskRunRequest{
				ProjectRef: "p1", TaskRef: "task-1", Timeout: tt.timeout,
			}, nil)
			cancel()
			if err != nil {
				t.Fatal(err)
			}
			if result.Code != tt.code || result.Status != "stopped" || result.EndedAt.IsZero() {
				t.Fatalf("取消结果错误：%+v", result)
			}
			if result.TimedOut != (tt.code == TaskCodeTimeout) || result.Canceled != (tt.code == TaskCodeCanceled) {
				t.Fatalf("取消标志错误：%+v", result)
			}
			history := mustReloadHistory(t, dir)
			if len(history) != 1 || history[0].Status != domain.RunStatusStopped {
				t.Fatalf("应写 stopped 历史：%+v", history)
			}
		})
	}
}

// TestRunTaskTerminationDuringRetryDelay 验证等待重试时超时/取消的最终结果与退出码一致，
// 同时已结束 attempt 的 history 保留真实退出状态，不伪造第二条记录。
func TestRunTaskTerminationDuringRetryDelay(t *testing.T) {
	tests := []struct {
		name     string        // 子测试名称
		timeout  time.Duration // 整体超时；0 表示使用主动取消
		cancel   bool          // 是否在首次失败后主动取消
		code     int           // 期望最终退出码
		timedOut bool          // 是否期望超时标志
	}{
		{name: "超时", timeout: 40 * time.Millisecond, code: TaskCodeTimeout, timedOut: true},
		{name: "取消", cancel: true, code: TaskCodeCanceled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core, dir := newTaskRunCore(t, domain.Task{
				ID: "task-1", Name: "build", Command: "false", RetryCount: 3, RetryDelay: 3600,
			})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tt.cancel {
				go func() { time.Sleep(30 * time.Millisecond); cancel() }()
			}
			runner := &fakeRunner{codes: []int{7}}
			result, err := core.RunTask(ctx, runner, TaskRunRequest{
				ProjectRef: "p1", TaskRef: "task-1", Timeout: tt.timeout,
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if runner.calls() != 1 || result.Attempts != 1 || result.Code != tt.code ||
				result.Status != "stopped" || result.TimedOut != tt.timedOut ||
				result.Canceled != (!tt.timedOut) || result.EndedAt.IsZero() {
				t.Fatalf("重试等待终止结果错误：calls=%d result=%+v", runner.calls(), result)
			}
			history := mustReloadHistory(t, dir)
			if len(history) != 1 || history[0].Status != domain.RunStatusExited || history[0].Code != 7 {
				t.Fatalf("已结束 attempt 应保留真实 exited/7，且不新增记录：%+v", history)
			}
		})
	}
}

// TestHistoryCaptureMatchesLimit 验证共用捕获器保留末尾输出并记录省略行数。
func TestHistoryCaptureMatchesLimit(t *testing.T) {
	capture := &HistoryCapture{}
	for index := 0; index < storage.HistoryLineLimit+1; index++ {
		capture.Append(fmt.Sprintf("line-%d", index))
	}
	lines, dropped := capture.Snapshot()
	if len(lines) != storage.HistoryLineLimit-storage.HistoryLineLimit/4+1 {
		t.Fatalf("应按批裁剪，得到 %d 行", len(lines))
	}
	if dropped != storage.HistoryLineLimit/4 {
		t.Fatalf("省略行数错误：%d", dropped)
	}
	if lines[len(lines)-1] != fmt.Sprintf("line-%d", storage.HistoryLineLimit) {
		t.Fatal("应保留最新输出")
	}
	lines[0] = "mutated"
	again, _ := capture.Snapshot()
	if again[0] == "mutated" {
		t.Fatal("快照必须是独立副本")
	}
}

// TestRunTaskValidation 验证未知/歧义引用、空命令、非法目录和负超时不会启动进程。
func TestRunTaskValidation(t *testing.T) {
	core, _ := newTaskRunCore(t, domain.Task{ID: "task-1", Name: "build", Command: "echo ok"})
	runner := &fakeRunner{}
	if _, err := core.RunTask(context.Background(), runner, TaskRunRequest{ProjectRef: "missing", TaskRef: "task-1"}, nil); err == nil {
		t.Fatal("未知项目应报错")
	}
	if _, err := core.RunTask(context.Background(), runner, TaskRunRequest{ProjectRef: "p1", TaskRef: "missing"}, nil); err == nil {
		t.Fatal("未知任务应报错")
	}
	if _, err := core.RunTask(context.Background(), runner, TaskRunRequest{ProjectRef: "p1", TaskRef: "task-1", Timeout: -time.Second}, nil); err == nil {
		t.Fatal("负超时应报错")
	}
	if runner.calls() != 0 {
		t.Fatal("校验失败不应启动进程")
	}

	emptyCore, _ := newTaskRunCore(t, domain.Task{ID: "empty", Name: "empty", Command: "  "})
	if _, err := emptyCore.RunTask(context.Background(), runner, TaskRunRequest{ProjectRef: "p1", TaskRef: "empty"}, nil); err == nil || !strings.Contains(err.Error(), "命令为空") {
		t.Fatalf("空命令应明确报错：%v", err)
	}

	badDirCore, _ := newTaskRunCore(t, domain.Task{ID: "task-1", Name: "build", Command: "echo ok", Dir: "missing"})
	if _, err := badDirCore.RunTask(context.Background(), runner, TaskRunRequest{ProjectRef: "p1", TaskRef: "task-1"}, nil); err == nil {
		t.Fatal("不存在的工作目录应报错")
	}
}

// TestResolveTaskIDTakesPrecedenceOverName 验证 ID 与另一任务名称相同时仍优先使用稳定 ID。
func TestResolveTaskIDTakesPrecedenceOverName(t *testing.T) {
	core, _ := newTaskRunCore(t, domain.Task{ID: "stable", Name: "other", Command: "true"})
	core.store.Update("p1", func(project *domain.Project) {
		project.Tasks = append(project.Tasks, domain.Task{ID: "other-id", Name: "stable", Command: "true"})
	})
	resolved, err := core.ResolveTask("p1", "stable")
	if err != nil {
		t.Fatalf("ID 精确命中不应受另一任务同名影响：%v", err)
	}
	if resolved.Task.ID != "stable" {
		t.Fatalf("应返回 ID=stable 的任务，得到 %+v", resolved.Task)
	}
	core.store.Update("p1", func(project *domain.Project) {
		project.Tasks[0].ID = "first-id"
		project.Tasks[0].Name = "stable"
	})
	if _, err := core.ResolveTask("p1", "stable"); err == nil || !strings.Contains(err.Error(), "不唯一") {
		t.Fatalf("没有 ID 命中且两个任务同名时应报歧义：%v", err)
	}
}

// TestRunTaskDuplicateNames 验证项目和任务名称歧义时要求使用 ID。
func TestRunTaskDuplicateNames(t *testing.T) {
	core, _ := newTaskRunCore(t, domain.Task{ID: "task-1", Name: "build", Command: "echo ok"})
	second, err := core.store.Add(t.TempDir(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	core.store.Update(second.ID, func(project *domain.Project) {
		project.ID = "p2"
		project.Name = "demo"
		project.Tasks = []domain.Task{{ID: "task-2", Name: "build", Command: "echo ok"}}
	})
	if _, err := core.ResolveTask("demo", "build"); err == nil || !strings.Contains(err.Error(), "不唯一") {
		t.Fatalf("重复项目名应报歧义：%v", err)
	}
	if _, err := core.ResolveTask("p1", "build"); err != nil {
		t.Fatalf("使用唯一项目 ID 后应能定位：%v", err)
	}

	core.store.Update("p1", func(project *domain.Project) {
		project.Tasks = append(project.Tasks, domain.Task{ID: "task-2", Name: "build", Command: "echo ok"})
	})
	if _, err := core.ResolveTask("p1", "build"); err == nil || !strings.Contains(err.Error(), "不唯一") {
		t.Fatalf("重复任务名应报歧义：%v", err)
	}
}

// TestRunTaskHistorySaveError 验证历史保存失败通过 TaskRunError 暴露，不改变进程结果。
func TestRunTaskHistorySaveError(t *testing.T) {
	core, dir := newTaskRunCore(t, domain.Task{ID: "task-1", Name: "build", Command: "true"})
	if err := os.Mkdir(filepath.Join(dir, "history.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	result, err := core.RunTask(context.Background(), &fakeRunner{codes: []int{0}},
		TaskRunRequest{ProjectRef: "p1", TaskRef: "task-1"}, nil)
	var runErr *TaskRunError
	if !errors.As(err, &runErr) || runErr.Result.Code != 0 || result.Code != 0 {
		t.Fatalf("应返回保留结果的历史错误：result=%+v err=%v", result, err)
	}
}

// newTaskRunCore 创建带一个临时项目和任务的 service.Core。
//
// 参数：
//   - t：测试上下文；
//   - task：加入项目的任务。
//
// 返回：core 与项目目录。
func newTaskRunCore(t *testing.T, task domain.Task) (*Core, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	store, err := storage.LoadReadOnly(dir)
	if err != nil {
		t.Fatal(err)
	}
	project, err := store.Add(dir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	store.Update(project.ID, func(project *domain.Project) {
		project.ID = "p1"
		project.Name = "demo"
		project.Path = dir
		project.Tasks = []domain.Task{task}
	})
	return New(store), dir
}

// mustReloadHistory 从 history.json 重新加载并返回记录。
func mustReloadHistory(t *testing.T, dir string) []domain.RunRecord {
	t.Helper()
	store, err := storage.LoadReadOnly(dir)
	if err != nil {
		t.Fatal(err)
	}
	return store.HistorySnapshot()
}

// atomicBool 是测试用的轻量原子布尔值，避免引入 sync/atomic 泛型版本差异。
type atomicBool struct {
	mu    sync.Mutex // 保护 value
	value bool       // 当前值
}

// compareAndSet 在未设置时标记为 true。
func (b *atomicBool) compareAndSet(old, next bool) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.value != old {
		return false
	}
	b.value = next
	return true
}

// Load 返回当前停止标记。
func (b *atomicBool) Load() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.value
}
