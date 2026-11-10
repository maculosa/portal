package shell

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"

	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/shell/exec"
)

// taskView 打开项目的任务页并返回无窗口测试器。
func taskView(t *testing.T, app *App, id string) *ui.Tester {
	t.Helper()
	app.router.Push(projectRoute(id, "tasks"))
	return ui.NewTester(app.View, 1100, 720)
}

// TestTaskPageRunShowsOutput 验证任务页运行任务：输出逐行出现、状态与退出码更新。
func TestTaskPageRunShowsOutput(t *testing.T) {
	runner := &fakeRunner{lines: []string{"building…", "done"}, code: 0}
	app, pid := tasksTestApp(t, runner)
	taskID := addTask(t, app, pid, "构建", "make build")
	tt := taskView(t, app, pid)

	if !tt.HasText("构建") || !tt.HasText("未运行") {
		t.Fatalf("任务列表应显示任务名与状态：%q", tt.Texts())
	}
	if !tt.HasText("还没有运行过，点「运行」开始") {
		t.Errorf("未运行的输出区应显示空态提示：%q", tt.Texts())
	}

	if err := tt.Click("运行"); err != nil {
		t.Fatalf("点击运行：%v", err)
	}
	for _, want := range []string{"$ make build", "building…", "done", "退出 0"} {
		if !tt.HasText(want) {
			t.Errorf("运行后应显示 %q：%q", want, tt.Texts())
		}
	}
	if run := app.taskCtl.StateOf(pid).RunFor(taskID); run.Status != exec.StatusExited || run.Code != 0 {
		t.Errorf("运行状态异常：status=%v code=%d", run.Status, run.Code)
	}
}

// TestTaskPageEmptyState 验证没有任务与没有选中任务时的提示。
func TestTaskPageEmptyState(t *testing.T) {
	app, pid := tasksTestApp(t, &fakeRunner{})
	tt := taskView(t, app, pid)

	if !tt.HasText("还没有任务，点「新建任务」添加") {
		t.Errorf("任务列表应显示空态提示：%q", tt.Texts())
	}
	if !tt.HasText("任务运行后，这里显示输出与退出码") {
		t.Errorf("输出区应说明这里显示什么：%q", tt.Texts())
	}
	if tt.HasText("点左侧选择任务") {
		t.Errorf("一条任务都没有时，不应再让人去点左侧：%q", tt.Texts())
	}
	if _, ok := tt.Find("运行"); ok {
		t.Errorf("没有任务时不应出现运行按钮：%q", tt.Texts())
	}
}

// TestTaskPageSelectAndRunByKeyboard 验证点选任务后按回车即运行（Submitted）。
func TestTaskPageSelectAndRunByKeyboard(t *testing.T) {
	runner := &fakeRunner{lines: []string{"ok"}, code: 0}
	app, pid := tasksTestApp(t, runner)
	first := addTask(t, app, pid, "构建", "make build")
	addTask(t, app, pid, "测试", "make test")
	tt := taskView(t, app, pid)

	if err := tt.Click("测试"); err != nil {
		t.Fatalf("点选任务：%v", err)
	}
	if got := app.taskCtl.StateOf(pid).Selected; got == first {
		t.Fatalf("应选中「测试」，得到 %q", got)
	}
	tt.Key(0, ui.KeyEnter)
	if runner.started != 1 || !strings.HasSuffix(runner.calls[0], "|make test|") {
		t.Fatalf("回车应运行所选任务，实际调用 %v", runner.calls)
	}
}

// TestTaskPageStopRunningTask 验证运行中的任务显示为停止按钮，点击后请求终止。
func TestTaskPageStopRunningTask(t *testing.T) {
	runner := &fakeRunner{hold: true}
	app, pid := tasksTestApp(t, runner)
	taskID := addTask(t, app, pid, "开发服务", "npm run dev")
	tt := taskView(t, app, pid)

	if err := tt.Click("运行"); err != nil {
		t.Fatalf("点击运行：%v", err)
	}
	if !tt.HasText("运行中") || !tt.HasText("$ npm run dev") {
		t.Errorf("应显示运行中状态与命令回显：%q", tt.Texts())
	}
	if err := tt.Click("停止"); err != nil {
		t.Fatalf("点击停止：%v", err)
	}
	if runner.stops != 1 {
		t.Errorf("应请求停止一次，实际 %d", runner.stops)
	}

	runner.finish(-1, true)
	tt.Frame()
	if !tt.HasText("已停止") {
		t.Errorf("停止后应显示已停止：%q", tt.Texts())
	}
	if run := app.taskCtl.StateOf(pid).RunFor(taskID); run.Status != exec.StatusStopped {
		t.Errorf("停止后状态异常：%v", run.Status)
	}
}

// TestTaskPageClearAndCopyOutput 验证清空输出与复制整段输出。
func TestTaskPageClearAndCopyOutput(t *testing.T) {
	runner := &fakeRunner{lines: []string{"line a", "line b"}, code: 0}
	app, pid := tasksTestApp(t, runner)
	addTask(t, app, pid, "构建", "make build")
	tt := taskView(t, app, pid)

	if err := tt.Click("运行"); err != nil {
		t.Fatalf("点击运行：%v", err)
	}
	if err := tt.Click("复制"); err != nil {
		t.Fatalf("点击复制：%v", err)
	}
	copied := tt.Clipboard()
	if !strings.Contains(copied, "line a") || !strings.Contains(copied, "line b") {
		t.Errorf("剪贴板应含整段输出，得到 %q", copied)
	}
	if !tt.HasText("已复制输出到剪贴板") {
		t.Errorf("复制后应有提示：%q", tt.Texts())
	}

	if err := tt.Click("清空"); err != nil {
		t.Fatalf("点击清空：%v", err)
	}
	if tt.HasText("line a") || tt.HasText("line b") {
		t.Errorf("清空后不应显示旧输出：%q", tt.Texts())
	}
	if !tt.HasText("运行结束，没有输出") {
		t.Errorf("清空后应显示空态提示：%q", tt.Texts())
	}
}

// TestTaskPageSuggestionImport 验证建议区的渲染与「导入」按钮。
func TestTaskPageSuggestionImport(t *testing.T) {
	dir := mkProject(t, "suggest-page")
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app, s := testApp(t, config{runner: &fakeRunner{}})
	app.AddProject(dir)
	pid := s.Projects()[0].ID
	tt := taskView(t, app, pid)

	if !tt.HasText("建议（探测到）") || !tt.HasText("go test ./...") {
		t.Fatalf("建议区应列出探测结果：%q", tt.Texts())
	}
	if !tt.HasText("3 条") {
		t.Errorf("建议区标题行应显示条数：%q", tt.Texts())
	}
	if err := tt.Click("导入 测试"); err != nil {
		t.Fatalf("点击导入：%v", err)
	}
	p, _ := app.store.ByID(pid)
	if len(p.Tasks) != 1 || p.Tasks[0].Command != "go test ./..." || p.Tasks[0].Name != "测试" {
		t.Fatalf("建议未导入为任务：%+v", p.Tasks)
	}
	if !tt.HasText("已导入任务：测试") {
		t.Errorf("导入后应有提示：%q", tt.Texts())
	}
}

// TestTaskPageEmptyCommandDisablesRun 验证命令为空时运行按钮不可用。
func TestTaskPageEmptyCommandDisablesRun(t *testing.T) {
	runner := &fakeRunner{}
	app, pid := tasksTestApp(t, runner)
	addTask(t, app, pid, "空的", "   ")
	tt := taskView(t, app, pid)

	if err := tt.Click("运行"); err != nil {
		t.Fatalf("点击运行：%v", err)
	}
	if runner.started != 0 {
		t.Errorf("空命令不应启动任务，实际启动 %d 次", runner.started)
	}
}

// TestTaskPageCreateTaskForm 验证新建任务表单：填写、保存与取消。
func TestTaskPageCreateTaskForm(t *testing.T) {
	app, pid := tasksTestApp(t, &fakeRunner{})
	tt := taskView(t, app, pid)

	if err := tt.Click("新建任务"); err != nil {
		t.Fatalf("点击新建任务：%v", err)
	}
	if !tt.HasText("新建任务") || !tt.HasText("保存") {
		t.Fatalf("应显示新建表单：%q", tt.Texts())
	}
	if _, ok := tt.Find("更多任务操作"); ok {
		t.Error("新建的草稿不应有 ⋯ 菜单")
	}

	if err := tt.Click("名称"); err != nil {
		t.Fatalf("聚焦名称：%v", err)
	}
	tt.Type("开发服务")
	if err := tt.Click("命令"); err != nil {
		t.Fatalf("聚焦命令：%v", err)
	}
	tt.Type("npm run dev")
	app.taskCtl.StateOf(pid).EnvDraft = "PORT=3000" // 多行输入直接给草稿，避免在测试里敲换行
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}

	p, _ := app.store.ByID(pid)
	if len(p.Tasks) != 1 {
		t.Fatalf("应保存出 1 个任务：%+v", p.Tasks)
	}
	task := p.Tasks[0]
	if task.Name != "开发服务" || task.Command != "npm run dev" || len(task.Env) != 1 {
		t.Errorf("任务未按表单保存：%+v", task)
	}
	if _, ok := tt.Find("保存"); ok || app.taskCtl.StateOf(pid).Edit != nil {
		t.Errorf("保存后应退出编辑态：%q", tt.Texts())
	}

	// 取消不落盘
	if err := tt.Click("新建任务"); err != nil {
		t.Fatalf("再次点击新建任务：%v", err)
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消：%v", err)
	}
	if len(p.Tasks) != 1 || app.taskCtl.StateOf(pid).Edit != nil {
		t.Errorf("取消后不应新增任务：%+v", p.Tasks)
	}
}

// TestTaskPageEditAndDeleteTask 验证编辑已有任务、空命令拦截与删除。
func TestTaskPageEditAndDeleteTask(t *testing.T) {
	app, pid := tasksTestApp(t, &fakeRunner{})
	taskID := addTask(t, app, pid, "构建", "make build")
	tt := taskView(t, app, pid)

	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("点击编辑：%v", err)
	}
	if !tt.HasText("编辑任务") {
		t.Fatalf("应显示编辑表单：%q", tt.Texts())
	}
	if st := app.taskCtl.StateOf(pid); st.Edit == nil || st.Edit.Name != "构建" {
		t.Fatalf("编辑草稿应装载任务：%+v", st.Edit)
	}

	// 命令清空后保存被拒，仍留在编辑态
	app.taskCtl.StateOf(pid).Edit.Command = "   "
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	if !tt.HasText("命令不能为空") || !tt.HasText("编辑任务") {
		t.Errorf("空命令应被拒绝并留在编辑态：%q", tt.Texts())
	}

	// 改名后保存生效
	app.taskCtl.StateOf(pid).Edit.Name = "开发"
	app.taskCtl.StateOf(pid).Edit.Command = "make build"
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	p, _ := app.store.ByID(pid)
	if got, _ := domain.ByID(p, taskID); got.Name != "开发" || len(p.Tasks) != 1 {
		t.Fatalf("更新未生效：%+v", p.Tasks)
	}

	// 删除：先取消确认（任务保留），再确认（删除）
	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("点击编辑：%v", err)
	}
	app.confirm = func(string, string) bool { return false }
	if err := tt.Click("更多任务操作"); err != nil {
		t.Fatalf("打开任务操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("删除任务"); err != nil {
		t.Fatalf("点击删除任务：%v（当前文本：%q）", err, tt.Texts())
	}
	if len(p.Tasks) != 1 {
		t.Fatalf("取消确认后任务不应被删除：%+v", p.Tasks)
	}
	app.confirm = func(string, string) bool { return true }
	if err := tt.Click("更多任务操作"); err != nil {
		t.Fatalf("再次打开任务操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("删除任务"); err != nil {
		t.Fatalf("再次点击删除任务：%v", err)
	}
	if len(p.Tasks) != 0 || app.taskCtl.StateOf(pid).Edit != nil {
		t.Fatalf("删除后应为空：%+v", p.Tasks)
	}
	if !tt.HasText("已删除任务") {
		t.Errorf("删除后应有提示：%q", tt.Texts())
	}
}

// TestTaskPageSuggestionError 验证建议探测失败时只显示一行说明，不影响任务列表。
func TestTaskPageSuggestionError(t *testing.T) {
	dir := mkProject(t, "broken-pkg")
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte("{ 不是 JSON"), 0o644); err != nil {
		t.Fatal(err)
	}
	app, s := testApp(t, config{runner: &fakeRunner{}})
	app.AddProject(dir)
	pid := s.Projects()[0].ID
	addTask(t, app, pid, "构建", "make build")
	tt := taskView(t, app, pid)

	if !tt.HasText("package.json 解析失败") {
		t.Fatalf("建议区应显示探测失败说明：%q", tt.Texts())
	}
	if !tt.HasText("构建") || !tt.HasText("未运行") {
		t.Errorf("任务列表不应受影响：%q", tt.Texts())
	}
}

// TestTaskPageStartFailure 验证启动失败时显示状态、原因与提示。
func TestTaskPageStartFailure(t *testing.T) {
	runner := &fakeRunner{startErr: errors.New("fork/exec /bin/sh: 权限不足")}
	app, pid := tasksTestApp(t, runner)
	addTask(t, app, pid, "构建", "make build")
	tt := taskView(t, app, pid)

	if err := tt.Click("运行"); err != nil {
		t.Fatalf("点击运行：%v", err)
	}
	if !tt.HasText("启动失败") || !tt.HasText("权限不足") {
		t.Errorf("应显示启动失败与原因：%q", tt.Texts())
	}
	if !tt.HasText("启动任务失败") {
		t.Errorf("应有提示：%q", tt.Texts())
	}
}

// TestTasksSurviveRestart 验证任务定义真实落盘：新建、编辑、删除后重新加载
// 同一个数据目录（模拟重启），还原出的定义完整且可直接运行。
func TestTasksSurviveRestart(t *testing.T) {
	dataDir := t.TempDir()
	projectDir := mkProject(t, "persist-proj")

	// 第一次启动：界面新建任务（名称、命令、工作目录、环境变量）
	app := startApp(t, dataDir, &fakeRunner{})
	app.AddProject(projectDir)
	pid := app.store.Projects()[0].ID
	tt := taskView(t, app, pid)
	if err := tt.Click("新建任务"); err != nil {
		t.Fatalf("点击新建任务：%v", err)
	}
	if err := tt.Click("名称"); err != nil {
		t.Fatalf("聚焦名称：%v", err)
	}
	tt.Type("开发服务")
	if err := tt.Click("命令"); err != nil {
		t.Fatalf("聚焦命令：%v", err)
	}
	tt.Type("npm run dev")
	if err := tt.Click("工作目录"); err != nil {
		t.Fatalf("聚焦工作目录：%v", err)
	}
	tt.Type("web")
	app.taskCtl.StateOf(pid).EnvDraft = "PORT=3000\nTZ=Asia/Shanghai"
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}

	// 重启：重新加载同一数据目录
	runner := &fakeRunner{}
	restarted := startApp(t, dataDir, runner)
	p, ok := restarted.store.ByID(pid)
	if !ok {
		t.Fatal("重启后项目应仍在清单里")
	}
	if len(p.Tasks) != 1 {
		t.Fatalf("重启后应有 1 个任务：%+v", p.Tasks)
	}
	task := p.Tasks[0]
	if task.Name != "开发服务" || task.Command != "npm run dev" || task.Dir != "web" {
		t.Errorf("任务字段未还原：%+v", task)
	}
	if want := "PORT=3000,TZ=Asia/Shanghai"; strings.Join(task.Env, ",") != want {
		t.Errorf("环境变量未还原：%v，期望 %v", task.Env, want)
	}

	// 还原出的任务应能直接运行：命令、工作目录、环境变量都交给 Runner
	tt2 := taskView(t, restarted, pid)
	if !tt2.HasText("开发服务") || !tt2.HasText("未运行") {
		t.Fatalf("重启后的任务页应显示任务：%q", tt2.Texts())
	}
	if err := tt2.Click("运行"); err != nil {
		t.Fatalf("点击运行：%v", err)
	}
	if want := filepath.Join(projectDir, "web") + "|npm run dev|PORT=3000,TZ=Asia/Shanghai"; len(runner.calls) != 1 || runner.calls[0] != want {
		t.Errorf("运行参数为 %v，期望 %q", runner.calls, want)
	}

	// 编辑后重启：新名字应还原
	if err := tt2.Click("编辑"); err != nil {
		t.Fatalf("点击编辑：%v", err)
	}
	restarted.taskCtl.StateOf(pid).Edit.Name = "开发服务（改）"
	if err := tt2.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	edited := startApp(t, dataDir, &fakeRunner{})
	ep, _ := edited.store.ByID(pid)
	if got, _ := domain.ByID(ep, task.ID); got.Name != "开发服务（改）" {
		t.Errorf("编辑未落盘：%+v", got)
	}

	// 删除后重启：应没有任务
	tt3 := taskView(t, edited, pid)
	if err := tt3.Click("编辑"); err != nil {
		t.Fatalf("点击编辑：%v", err)
	}
	edited.confirm = func(string, string) bool { return true }
	if err := tt3.Click("更多任务操作"); err != nil {
		t.Fatalf("打开任务操作菜单：%v", err)
	}
	if err := tt3.ChooseMenuItem("删除任务"); err != nil {
		t.Fatalf("点击删除任务：%v", err)
	}
	deleted := startApp(t, dataDir, &fakeRunner{})
	if p, _ := deleted.store.ByID(pid); len(p.Tasks) != 0 {
		t.Errorf("删除未落盘：%+v", p.Tasks)
	}
}

// startApp 用指定数据目录启动一次应用，模拟一次冷启动。
func startApp(t *testing.T, dataDir string, runner *fakeRunner) *App {
	t.Helper()
	s, err := storage.Load(dataDir)
	if err != nil {
		t.Fatalf("加载数据目录：%v", err)
	}
	return newApp(s, config{runner: runner, gitReader: &fakeGit{}, opener: &fakeOpener{}})
}

// TestElapsedText 验证耗时文案的格式化。
func TestElapsedText(t *testing.T) {
	cases := []struct {
		in   int64 // 毫秒
		want string
	}{
		{400, "0.4s"},
		{12_000, "12s"},
		{200_500, "3m20s"},
	}
	for _, c := range cases {
		if got := elapsedText(time.Duration(c.in) * time.Millisecond); got != c.want {
			t.Errorf("elapsedText(%dms) = %q，期望 %q", c.in, got, c.want)
		}
	}
}
