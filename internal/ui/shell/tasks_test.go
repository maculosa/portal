package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	execpkg "cc.banmao.portal/portal/internal/platform/exec"
	"cc.banmao.portal/portal/internal/platform/text"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/shell/exec"
)

// fakeRunner 是同步的假 Runner：Start 立即回调脚本化的输出；
// hold 为真时不回调退出，交给测试用 finish 触发（用于观察运行中状态）。
type fakeRunner struct {
	lines    []string
	code     int
	stopped  bool
	startErr error
	hold     bool

	calls   []string // "dir|command|env"
	stops   int      // Stop 调用次数
	onExit  func(code int, stopped bool)
	started int
}

// Start 记录调用并按脚本回调输出与退出。
func (f *fakeRunner) Start(dir, command string, env []string,
	onLine func(string), onExit func(code int, stopped bool)) (execpkg.Session, error) {
	f.calls = append(f.calls, fmt.Sprintf("%s|%s|%s", dir, command, strings.Join(env, ",")))
	f.started++
	if f.startErr != nil {
		return nil, f.startErr
	}
	for _, line := range f.lines {
		onLine(line)
	}
	if f.hold {
		f.onExit = onExit
		return fakeSession{stops: &f.stops}, nil
	}
	onExit(f.code, f.stopped)
	return fakeSession{stops: &f.stops}, nil
}

// finish 触发等待中的退出回调。
func (f *fakeRunner) finish(code int, stopped bool) {
	if f.onExit != nil {
		f.onExit(code, stopped)
	}
}

// fakeSession 记录 Stop 次数。
type fakeSession struct{ stops *int }

// Stop 记一次停止请求。
func (s fakeSession) Stop() { *s.stops++ }

// tasksTestApp 构造带假 Runner 的应用，并添加一个项目，返回项目 ID。
func tasksTestApp(t *testing.T, runner execpkg.Runner) (*App, string) {
	t.Helper()
	app, s := testApp(t, config{runner: runner})
	app.AddProject(mkProject(t, "task-proj"))
	return app, s.Projects()[0].ID
}

// addTask 给项目加一条任务并返回它的 ID。
func addTask(t *testing.T, app *App, projectID, name, command string) string {
	t.Helper()
	task := domain.Task{ID: storage.NewID(), Name: name, Command: command}
	if !app.store.Update(projectID, func(p *domain.Project) { p.Tasks = append(p.Tasks, task) }) {
		t.Fatalf("项目 %s 不存在", projectID)
	}
	return task.ID
}

// TestTaskRunOutputAndExit 验证运行任务的输出、退出码与状态。
func TestTaskRunOutputAndExit(t *testing.T) {
	runner := &fakeRunner{lines: []string{"building…", "done"}, code: 3}
	app, pid := tasksTestApp(t, runner)
	taskID := addTask(t, app, pid, "构建", "make build")

	app.taskCtl.Start(pid, taskID)
	run := app.taskCtl.StateOf(pid).RunFor(taskID)
	if run.Status != exec.StatusExited || run.Code != 3 {
		t.Fatalf("运行状态异常：status=%v code=%d", run.Status, run.Code)
	}

	lines := run.Out.LinesSnapshot()
	want := []string{"$ make build", "building…", "done"}
	if !equalLines(lines, want) {
		t.Errorf("输出为 %q，期望 %q", lines, want)
	}
	if got := runner.calls[0]; !strings.HasSuffix(got, "|make build|") {
		t.Errorf("启动参数异常：%q", got)
	}
	if run.Elapsed() <= 0 {
		t.Error("应记录运行耗时")
	}
}

// TestTaskRunHoldAndStop 验证运行中状态与停止请求。
func TestTaskRunHoldAndStop(t *testing.T) {
	runner := &fakeRunner{hold: true}
	app, pid := tasksTestApp(t, runner)
	taskID := addTask(t, app, pid, "开发服务", "npm run dev")

	app.taskCtl.Start(pid, taskID)
	run := app.taskCtl.StateOf(pid).RunFor(taskID)
	if run.Status != exec.StatusRunning || run.Session == nil {
		t.Fatalf("应处于运行中：%+v", run)
	}

	app.taskCtl.Stop(pid, taskID)
	if runner.stops != 1 {
		t.Errorf("应请求停止一次，实际 %d", runner.stops)
	}

	runner.finish(-1, true)
	if run.Status != exec.StatusStopped || run.Code != -1 {
		t.Errorf("停止后状态异常：status=%v code=%d", run.Status, run.Code)
	}
	if run.Session != nil {
		t.Error("结束后不应保留会话")
	}
}

// TestTaskRunGuards 验证空命令、重复运行与并发上限。
func TestTaskRunGuards(t *testing.T) {
	runner := &fakeRunner{hold: true}
	app, pid := tasksTestApp(t, runner)
	empty := addTask(t, app, pid, "空的", "   ")

	app.pending = ""
	app.taskCtl.Start(pid, empty)
	if runner.started != 0 || app.pending == "" {
		t.Errorf("空命令不应启动：started=%d pending=%q", runner.started, app.pending)
	}

	first := addTask(t, app, pid, "一", "sleep 1")
	app.taskCtl.Start(pid, first)
	app.taskCtl.Start(pid, first) // 重复运行应忽略
	if runner.started != 1 {
		t.Errorf("重复运行应被忽略，实际启动 %d 次", runner.started)
	}

	// 填满并发上限，再多一个应被拒绝
	for i := 0; i < taskMaxConcurrent-1; i++ {
		app.taskCtl.Start(pid, addTask(t, app, pid, fmt.Sprintf("任务%d", i), "sleep 1"))
	}
	if got := app.taskCtl.StateOf(pid).RunningCount(); got != taskMaxConcurrent {
		t.Fatalf("运行中应为 %d 个，得到 %d", taskMaxConcurrent, got)
	}
	app.pending = ""
	app.taskCtl.Start(pid, addTask(t, app, pid, "超出", "sleep 1"))
	if runner.started != taskMaxConcurrent || app.pending == "" {
		t.Errorf("超限应被拒绝并提示：started=%d pending=%q", runner.started, app.pending)
	}

	// 退出前应把所有运行中的任务停掉
	app.Flush()
	if runner.stops != taskMaxConcurrent {
		t.Errorf("退出前应停止 %d 个任务，实际 %d", taskMaxConcurrent, runner.stops)
	}
}

// TestTaskClearOutput 验证清空输出。
func TestTaskClearOutput(t *testing.T) {
	app, pid := tasksTestApp(t, &fakeRunner{lines: []string{"a"}, code: 0})
	taskID := addTask(t, app, pid, "任务", "echo a")
	app.taskCtl.Start(pid, taskID)

	app.taskCtl.ClearOutput(pid, taskID)
	if lines := app.taskCtl.StateOf(pid).RunFor(taskID).Out.LinesSnapshot(); len(lines) != 0 {
		t.Errorf("清空后不应有输出：%q", lines)
	}
}

// TestOutputBufferArchive 验证超限丢行时把更早的行转存起来，供「展开」回看。
func TestOutputBufferArchive(t *testing.T) {
	var buf exec.Buffer
	total := exec.OutputLimit + exec.OutputDrop
	for i := 0; i < total; i++ {
		buf.Append(fmt.Sprintf("line %d", i))
	}
	if got := buf.HiddenCount(); got != exec.OutputDrop {
		t.Errorf("应转存 %d 行更早输出，得到 %d", exec.OutputDrop, got)
	}
	full := buf.FullSnapshot()
	if len(full) != total {
		t.Fatalf("展开后应回到全部 %d 行，得到 %d", total, len(full))
	}
	if full[0] != "line 0" || full[len(full)-1] != fmt.Sprintf("line %d", total-1) {
		t.Errorf("展开后的首尾行异常：%q … %q", full[0], full[len(full)-1])
	}
	if text := buf.Text(); !strings.Contains(text, "line 0") {
		t.Error("复制的整段输出应包含被折叠的更早行")
	}
	buf.Reset()
	if got := buf.HiddenCount(); got != 0 {
		t.Errorf("清空后不应再有转存行，得到 %d", got)
	}
}

// TestOutputBufferArchiveLimit 验证转存区自身也有上限，不会无限增长。
func TestOutputBufferArchiveLimit(t *testing.T) {
	var buf exec.Buffer
	total := exec.OutputLimit + exec.OutputDrop*10 // 丢弃 10 批，远超转存上限
	for i := 0; i < total; i++ {
		buf.Append(fmt.Sprintf("line %d", i))
	}
	if got := buf.HiddenCount(); got != exec.OutputArchive {
		t.Errorf("转存行数应停在 %d，得到 %d", exec.OutputArchive, got)
	}
	full := buf.FullSnapshot()
	if full[len(full)-1] != fmt.Sprintf("line %d", total-1) {
		t.Errorf("最后一行异常：%q", full[len(full)-1])
	}
}

// TestOutputBufferLimit 验证输出上限：超出后按批丢弃最早的行。
func TestOutputBufferLimit(t *testing.T) {
	var buf exec.Buffer
	for i := 0; i < exec.OutputLimit+exec.OutputDrop; i++ {
		buf.Append(fmt.Sprintf("line %d", i))
	}
	lines := buf.LinesSnapshot()
	if len(lines) > exec.OutputLimit {
		t.Fatalf("输出行数应不超过上限 %d，得到 %d", exec.OutputLimit, len(lines))
	}
	if lines[0] == "line 0" {
		t.Error("最早的行应已被丢弃")
	}
	if last := lines[len(lines)-1]; last != fmt.Sprintf("line %d", exec.OutputLimit+exec.OutputDrop-1) {
		t.Errorf("最后一行异常：%q", last)
	}
}

// TestImportSuggestion 验证建议导入与重复拒绝。
func TestImportSuggestion(t *testing.T) {
	app, pid := tasksTestApp(t, &fakeRunner{})

	app.taskCtl.ImportSuggestion(pid, text.Suggestion{Name: "测试", Command: "go test ./...", Source: "惯用命令（Go）"})
	p, _ := app.store.ByID(pid)
	if len(p.Tasks) != 1 || p.Tasks[0].Command != "go test ./..." {
		t.Fatalf("建议未导入：%+v", p.Tasks)
	}
	if app.taskCtl.StateOf(pid).Selected != p.Tasks[0].ID {
		t.Error("导入后应选中该任务")
	}

	app.pending = ""
	app.taskCtl.ImportSuggestion(pid, text.Suggestion{Name: "重复", Command: "go test ./..."})
	if len(p.Tasks) != 1 || app.pending == "" {
		t.Errorf("重复命令应被拒绝并提示：%+v pending=%q", p.Tasks, app.pending)
	}
}

// TestSaveAndDeleteTask 验证编辑表单的保存、更新与删除。
func TestSaveAndDeleteTask(t *testing.T) {
	app, pid := tasksTestApp(t, &fakeRunner{})

	// 新建：名称留空时用命令兜底，环境变量按行解析
	app.taskCtl.BeginCreate(pid)
	app.taskCtl.StateOf(pid).Edit.Name = "  "
	app.taskCtl.StateOf(pid).Edit.Command = " npm run dev "
	app.taskCtl.StateOf(pid).Edit.Dir = " web "
	app.taskCtl.StateOf(pid).EnvDraft = "PORT=3000\n\nTZ=Asia/Shanghai\n"
	app.taskCtl.Save(pid)

	p, _ := app.store.ByID(pid)
	if len(p.Tasks) != 1 {
		t.Fatalf("应保存出 1 个任务：%+v", p.Tasks)
	}
	task := p.Tasks[0]
	if task.Name != "npm run dev" || task.Command != "npm run dev" || task.Dir != "web" {
		t.Errorf("任务字段未清洗：%+v", task)
	}
	if len(task.Env) != 2 || task.Env[0] != "PORT=3000" {
		t.Errorf("环境变量解析异常：%v", task.Env)
	}
	if app.taskCtl.StateOf(pid).Edit != nil {
		t.Error("保存后应退出编辑态")
	}

	// 更新
	app.taskCtl.BeginEdit(pid, task.ID)
	if app.taskCtl.StateOf(pid).EnvDraft != strings.Join(task.Env, "\n") {
		t.Errorf("编辑态应装载环境变量草稿：%q", app.taskCtl.StateOf(pid).EnvDraft)
	}
	app.taskCtl.StateOf(pid).Edit.Name = "开发"
	app.taskCtl.Save(pid)
	if got, _ := domain.ByID(p, task.ID); got.Name != "开发" || len(p.Tasks) != 1 {
		t.Errorf("更新异常：%+v", p.Tasks)
	}

	// 空命令拒绝保存
	app.taskCtl.BeginCreate(pid)
	app.taskCtl.StateOf(pid).Edit.Command = "   "
	app.pending = ""
	app.taskCtl.Save(pid)
	if len(p.Tasks) != 1 || app.pending == "" {
		t.Errorf("空命令应被拒绝：%+v pending=%q", p.Tasks, app.pending)
	}

	// 取消编辑不落盘
	app.taskCtl.CancelEdit(pid)
	if app.taskCtl.StateOf(pid).Edit != nil {
		t.Error("取消后应退出编辑态")
	}

	// 删除
	app.taskCtl.Delete(pid, task.ID)
	if len(p.Tasks) != 0 {
		t.Errorf("删除后应为空：%+v", p.Tasks)
	}
}

// TestEnsureTasksLoaded 验证进入任务页时探测建议（只探一次）。
func TestEnsureTasksLoaded(t *testing.T) {
	dir := mkProject(t, "suggest-proj")
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app, s := testApp(t, config{runner: &fakeRunner{}})
	app.AddProject(dir)
	pid := s.Projects()[0].ID

	app.taskCtl.EnsureLoaded(pid)
	state := app.taskCtl.StateOf(pid)
	if len(state.Sugg) != 3 {
		t.Fatalf("应探测到 3 条 Go 惯用命令，得到 %+v", state.Sugg)
	}
	if !state.SuggLoaded {
		t.Error("应标记已探测，避免每帧重复解析")
	}
}

// equalLines 比较两个字符串切片。
func equalLines(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
