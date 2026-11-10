// 文件：ui/shell/batch_test.go
// 功能：任务批量运行的单元测试——顺序执行、跳过不可运行项、失败继续、
//      重试完成后才推进、停止整批与勾选辅助方法。
// 作者：Portal
// 日期：2026-11-08

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"testing"

	"cc.banmao.portal/portal/internal/storage"
	taskpkg "cc.banmao.portal/portal/internal/ui/shell/tasks"
)

// addBatchTask 给项目追加一个任务并返回任务 ID。
//
// 参数：
//   - app：应用实例；
//   - projectID：项目 ID；
//   - name、command：任务名与命令；
//   - retries：失败重试次数。
//
// 返回：新任务 ID；项目不存在时直接失败。
func addBatchTask(t *testing.T, app *App, projectID, name, command string, retries int) string {
	t.Helper()
	task := domain.Task{ID: storage.NewID(), Name: name, Command: command, RetryCount: retries}
	if !app.store.Update(projectID, func(p *domain.Project) { p.Tasks = append(p.Tasks, task) }) {
		t.Fatalf("项目 %s 不存在", projectID)
	}
	return task.ID
}

// selectAll 把项目的全部任务标记为批量选中。
func selectAll(app *App, projectID string) {
	s := app.taskCtl.StateOf(projectID)
	s.BatchMode = true
	s.BatchSel = map[string]bool{}
	p, _ := app.store.ByID(projectID)
	for _, task := range p.Tasks {
		s.BatchSel[task.ID] = true
	}
}

// TestBatchRunsInListOrder 验证批量按列表顺序依次运行，全部结束后退出批量状态。
func TestBatchRunsInListOrder(t *testing.T) {
	runner := &scriptedRunner{codes: []int{0}}
	app, pid := tasksTestApp(t, runner)
	addBatchTask(t, app, pid, "构建", "make build", 0)
	addBatchTask(t, app, pid, "测试", "make test", 0)
	addBatchTask(t, app, pid, "发布", "make release", 0)
	selectAll(app, pid)

	app.taskCtl.StartBatch(pid)
	want := []string{"make build", "make test", "make release"}
	if len(runner.commands) != len(want) {
		t.Fatalf("应运行 %d 个任务，实际 %d", len(want), len(runner.commands))
	}
	for i := range want {
		if runner.commands[i] != want[i] {
			t.Errorf("第 %d 个任务命令应为 %q，实际 %q", i+1, want[i], runner.commands[i])
		}
	}
	if s := app.taskCtl.StateOf(pid); s.BatchRunning || len(s.BatchQueue) != 0 {
		t.Errorf("批量应已结束：running=%v queue=%v", s.BatchRunning, s.BatchQueue)
	}
}

// TestBatchSkipsUnrunnable 验证空命令任务会被跳过，其余照常运行。
func TestBatchSkipsUnrunnable(t *testing.T) {
	runner := &scriptedRunner{codes: []int{0}}
	app, pid := tasksTestApp(t, runner)
	addBatchTask(t, app, pid, "空命令", "   ", 0)
	addBatchTask(t, app, pid, "正常", "make test", 0)
	selectAll(app, pid)

	app.taskCtl.StartBatch(pid)
	if runner.started != 1 || runner.commands[0] != "make test" {
		t.Errorf("应只运行正常任务，实际启动 %d 次：%v", runner.started, runner.commands)
	}
}

// TestBatchContinuesAfterFailure 验证单个任务失败不影响后续任务。
func TestBatchContinuesAfterFailure(t *testing.T) {
	runner := &scriptedRunner{codes: []int{1}}
	app, pid := tasksTestApp(t, runner)
	addBatchTask(t, app, pid, "失败", "make fail", 0)
	addBatchTask(t, app, pid, "后续", "make next", 0)
	selectAll(app, pid)

	app.taskCtl.StartBatch(pid)
	if runner.started != 2 {
		t.Errorf("失败后应继续下一个，实际启动 %d 次", runner.started)
	}
}

// TestBatchWaitsForRetryThenAdvances 验证失败重试期间不推进队列，最终成功后再启动下一个。
func TestBatchWaitsForRetryThenAdvances(t *testing.T) {
	runner := &scriptedRunner{codes: []int{1, 0}}
	app, pid := tasksTestApp(t, runner)
	addBatchTask(t, app, pid, "需重试", "make retry", 2)
	addBatchTask(t, app, pid, "后续", "make next", 0)
	selectAll(app, pid)

	app.taskCtl.StartBatch(pid)
	if runner.started != 3 {
		t.Fatalf("首个任务应尝试 2 次再加后续 1 次，共 3 次，实际 %d", runner.started)
	}
	if runner.commands[1] != "make retry" || runner.commands[2] != "make next" {
		t.Errorf("运行顺序异常：%v", runner.commands)
	}
	if s := app.taskCtl.StateOf(pid); s.BatchRunning {
		t.Errorf("批量应已结束")
	}
}

// TestStopBatch 验证停止批量会终止当前任务并清空队列。
func TestStopBatch(t *testing.T) {
	runner := &fakeRunner{hold: true}
	app, pid := tasksTestApp(t, runner)
	addBatchTask(t, app, pid, "长任务", "sleep 60", 0)
	addBatchTask(t, app, pid, "后续", "make next", 0)
	selectAll(app, pid)

	app.taskCtl.StartBatch(pid)
	s := app.taskCtl.StateOf(pid)
	if !s.BatchRunning {
		t.Fatalf("应处于批量运行状态")
	}
	app.taskCtl.StopBatch(pid)
	if runner.stops != 1 {
		t.Errorf("应请求停止当前任务 1 次，实际 %d", runner.stops)
	}
	if s.BatchRunning || len(s.BatchQueue) != 0 {
		t.Errorf("停止后应清空批量：running=%v queue=%v", s.BatchRunning, s.BatchQueue)
	}
}

// TestBatchSelectionHelpers 验证勾选切换与计数。
func TestBatchSelectionHelpers(t *testing.T) {
	s := &taskpkg.State{}
	s.ToggleBatchSel("a")
	if !s.BatchSel["a"] || s.BatchSelectedCount() != 1 {
		t.Errorf("勾选后应为选中：sel=%v count=%d", s.BatchSel, s.BatchSelectedCount())
	}
	s.ToggleBatchSel("a")
	if s.BatchSel["a"] || s.BatchSelectedCount() != 0 {
		t.Errorf("再次点击应取消：sel=%v count=%d", s.BatchSel, s.BatchSelectedCount())
	}
}
