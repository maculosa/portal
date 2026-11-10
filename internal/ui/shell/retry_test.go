// 文件：ui/shell/retry_test.go
// 功能：任务失败自动重试的单元测试——重试次数、尝试序号、停止取消与配置校验。
// 作者：Portal
// 日期：2026-11-07

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"testing"

	execpkg "cc.banmao.portal/portal/internal/platform/exec"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/shell/exec"
)

// scriptedRunner 按预置的退出码序列执行，用于模拟「失败后再重试」的过程。
type scriptedRunner struct {
	codes    []int    // 每次启动依次使用的退出码；不足时重复最后一个
	stopped  bool     // 是否把退出标记为「被停止」
	started  int      // 已启动次数
	commands []string // 已启动的命令，用于断言执行顺序
}

// Start 取出本次退出码并立即回调，返回一个不做任何事的会话。
//
// 参数：
//   - dir、command、env：运行参数（本假实现忽略）；
//   - onLine：输出回调（本假实现不输出）；
//   - onExit：退出回调，按预置码立即调用。
//
// 返回：空会话与 nil 错误。
func (r *scriptedRunner) Start(dir, command string, env []string,
	onLine func(string), onExit func(int, bool)) (execpkg.Session, error) {
	index := r.started
	if index >= len(r.codes) {
		index = len(r.codes) - 1
	}
	r.started++
	r.commands = append(r.commands, command)
	onExit(r.codes[index], r.stopped)
	return retrySession{}, nil
}

// retrySession 是 scriptedRunner 返回的空会话。
type retrySession struct{}

// Stop 是空操作：假运行在 Start 时已结束。
func (retrySession) Stop() {}

// retryTask 给项目添加一条带重试配置的任务并返回任务 ID。
func retryTask(t *testing.T, app *App, projectID string, codes []int, retries, delay int) string {
	t.Helper()
	task := domain.Task{
		ID:         storage.NewID(),
		Name:       "重试任务",
		Command:    "make test",
		RetryCount: retries,
		RetryDelay: delay,
	}
	if !app.store.Update(projectID, func(p *domain.Project) { p.Tasks = append(p.Tasks, task) }) {
		t.Fatalf("项目 %s 不存在", projectID)
	}
	return task.ID
}

// TestTaskRetryUntilSuccess 验证失败后自动重试，成功即停止，且每次尝试都写入历史。
func TestTaskRetryUntilSuccess(t *testing.T) {
	runner := &scriptedRunner{codes: []int{1, 0}}
	app, pid := tasksTestApp(t, runner)
	taskID := retryTask(t, app, pid, runner.codes, 2, 0)

	app.taskCtl.Start(pid, taskID)
	run := app.taskCtl.StateOf(pid).RunFor(taskID)
	if runner.started != 2 {
		t.Fatalf("应运行 2 次（失败 1 次后成功），实际 %d", runner.started)
	}
	if run.Status != exec.StatusExited || run.Code != 0 {
		t.Errorf("最终状态应为成功退出，实际 status=%v code=%d", run.Status, run.Code)
	}
	records := app.store.TaskRuns(pid, taskID) // 最新在前
	if len(records) != 2 {
		t.Fatalf("历史应有 2 条尝试记录，实际 %d", len(records))
	}
	if records[1].Attempt != 1 || records[0].Attempt != 2 {
		t.Errorf("尝试序号异常：%d、%d", records[1].Attempt, records[0].Attempt)
	}
}

// TestTaskRetryExhausted 验证重试次数用尽后不再启动，历史包含全部尝试。
func TestTaskRetryExhausted(t *testing.T) {
	runner := &scriptedRunner{codes: []int{2, 2, 2}}
	app, pid := tasksTestApp(t, runner)
	taskID := retryTask(t, app, pid, runner.codes, 2, 0)

	app.taskCtl.Start(pid, taskID)
	if runner.started != 3 {
		t.Fatalf("2 次重试应共运行 3 次，实际 %d", runner.started)
	}
	if got := len(app.store.TaskRuns(pid, taskID)); got != 3 {
		t.Errorf("历史应有 3 条记录，实际 %d", got)
	}
	if run := app.taskCtl.StateOf(pid).RunFor(taskID); run.Code != 2 {
		t.Errorf("最终退出码应为 2，实际 %d", run.Code)
	}
}

// TestTaskRetrySkippedWhenStopped 验证被手动停止的运行不触发重试。
func TestTaskRetrySkippedWhenStopped(t *testing.T) {
	runner := &scriptedRunner{codes: []int{-1}, stopped: true}
	app, pid := tasksTestApp(t, runner)
	taskID := retryTask(t, app, pid, runner.codes, 3, 0)

	app.taskCtl.Start(pid, taskID)
	if runner.started != 1 {
		t.Errorf("停止后不应重试，实际运行 %d 次", runner.started)
	}
}

// TestTaskRetryDisabled 验证重试次数为 0 时只运行一次。
func TestTaskRetryDisabled(t *testing.T) {
	runner := &scriptedRunner{codes: []int{1}}
	app, pid := tasksTestApp(t, runner)
	taskID := retryTask(t, app, pid, runner.codes, 0, 0)

	app.taskCtl.Start(pid, taskID)
	if runner.started != 1 {
		t.Errorf("未配置重试时应只运行 1 次，实际 %d", runner.started)
	}
}

// TestTaskRetryCancelledByStop 验证等待重试期间点停止会取消后续重试。
func TestTaskRetryCancelledByStop(t *testing.T) {
	runner := &scriptedRunner{codes: []int{1}}
	app, pid := tasksTestApp(t, runner)
	taskID := retryTask(t, app, pid, runner.codes, 2, 60)

	app.taskCtl.Start(pid, taskID)
	run := app.taskCtl.StateOf(pid).RunFor(taskID)
	if run.RetryTimer == nil || run.RetryNote == "" {
		t.Fatalf("应处于等待重试状态：timer=%v note=%q", run.RetryTimer, run.RetryNote)
	}

	app.taskCtl.Stop(pid, taskID)
	if run.RetryTimer != nil || run.RetryNote != "" {
		t.Errorf("停止后应取消重试：timer=%v note=%q", run.RetryTimer, run.RetryNote)
	}
	if run.Status != exec.StatusStopped {
		t.Errorf("停止后状态应为 stopped，实际 %v", run.Status)
	}
}

// TestNormalizeTaskRetry 验证重试配置的范围校验与留空处理。
func TestNormalizeTaskRetry(t *testing.T) {
	cases := []struct {
		name    string
		count   string
		delay   string
		wantOK  bool
		wantNum int
		wantGap int
	}{
		{"留空按不重试", "", "", true, 0, 0},
		{"正常配置", "2", "30", true, 2, 30},
		{"次数超限", "11", "0", false, 0, 0},
		{"次数为负", "-1", "0", false, 0, 0},
		{"间隔超限", "1", "3601", false, 0, 0},
		{"非数字", "abc", "0", false, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			draft := domain.Task{}
			err := domain.NormalizeRetry(&draft, tc.count, tc.delay)
			ok := err == nil
			if ok != tc.wantOK {
				t.Fatalf("校验结果应为 %v，实际 %v（err=%v）", tc.wantOK, ok, err)
			}
			if ok && (draft.RetryCount != tc.wantNum || draft.RetryDelay != tc.wantGap) {
				t.Errorf("写入配置异常：count=%d delay=%d", draft.RetryCount, draft.RetryDelay)
			}
		})
	}
}

// TestAttemptText 验证历史记录里的尝试序号文案。
func TestAttemptText(t *testing.T) {
	if got := attemptText(domain.RunRecord{Attempt: 1}); got != "" {
		t.Errorf("首次运行不应显示尝试序号，实际 %q", got)
	}
	if got := attemptText(domain.RunRecord{Attempt: 3}); got != "第 3 次尝试" {
		t.Errorf("重试序号文案异常：%q", got)
	}
}
