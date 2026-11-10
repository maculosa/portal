// 文件：ui/shell/taskhistory_test.go
// 功能：任务运行历史在界面上的记录、查看、重启还原与清理测试。
// 作者：Portal
// 日期：2026-11-07

package shell

import (
	"cc.banmao.portal/portal/internal/domain"

	"strings"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/storage"
)

// TestTaskHistoryRecordedAndViewed 验证任务结束后写入历史，并能在历史面板查看与复制。
func TestTaskHistoryRecordedAndViewed(t *testing.T) {
	runner := &fakeRunner{lines: []string{"building…", "done"}, code: 0}
	app, pid := tasksTestApp(t, runner)
	taskID := addTask(t, app, pid, "构建", "make build")
	tt := taskView(t, app, pid)

	if err := tt.Click("运行"); err != nil {
		t.Fatalf("点击运行：%v", err)
	}
	runs := app.store.TaskRuns(pid, taskID)
	if len(runs) != 1 {
		t.Fatalf("运行结束应写入 1 条历史，得到 %d", len(runs))
	}
	rec := runs[0]
	if rec.TaskName != "构建" || rec.Command != "make build" || rec.Status != domain.RunStatusExited || rec.Code != 0 {
		t.Errorf("历史记录字段异常：%+v", rec)
	}
	if got := strings.Join(rec.Lines, ","); got != "building…,done" {
		t.Errorf("历史应保留本次输出，得到 %q", got)
	}

	if err := tt.Click("历史"); err != nil {
		t.Fatalf("打开历史：%v", err)
	}
	if !tt.HasText("运行历史") || !tt.HasText("共 1 条") {
		t.Fatalf("应显示历史列表与条数：%q", tt.Texts())
	}
	if err := tt.Click("make build"); err != nil {
		t.Fatalf("点选历史记录：%v（当前文本：%q）", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("building…") || !tt.HasText("done") {
		t.Errorf("应显示该次运行的完整输出：%q", tt.Texts())
	}

	if err := tt.Click("复制输出"); err != nil {
		t.Fatalf("复制历史输出：%v", err)
	}
	if copied := tt.Clipboard(); !strings.Contains(copied, "building…") {
		t.Errorf("剪贴板应含历史输出，得到 %q", copied)
	}
	if !tt.HasText("已复制历史输出到剪贴板") {
		t.Errorf("复制后应有提示：%q", tt.Texts())
	}

	if err := tt.Click("返回历史"); err != nil {
		t.Fatalf("返回历史列表：%v", err)
	}
	if !tt.HasText("运行历史") {
		t.Errorf("应回到历史列表：%q", tt.Texts())
	}
}

// TestTaskHistorySurvivesRestart 验证历史落盘：重启后仍能查看上一次运行的输出。
func TestTaskHistorySurvivesRestart(t *testing.T) {
	dataDir := t.TempDir()
	projectDir := mkProject(t, "history-proj")
	app := startApp(t, dataDir, &fakeRunner{lines: []string{"hello from last run"}, code: 0})
	app.AddProject(projectDir)
	pid := app.store.Projects()[0].ID
	addTask(t, app, pid, "构建", "make build")
	app.persist() // 任务定义手动落盘，模拟一次正常使用

	tt := taskView(t, app, pid)
	if err := tt.Click("运行"); err != nil {
		t.Fatalf("点击运行：%v", err)
	}

	// 重启：重新加载同一数据目录，历史应从 history.json 还原。
	restarted := startApp(t, dataDir, &fakeRunner{})
	tt2 := taskView(t, restarted, pid)
	if err := tt2.Click("历史"); err != nil {
		t.Fatalf("重启后打开历史：%v", err)
	}
	if !tt2.HasText("共 1 条") {
		t.Fatalf("重启后应保留 1 条历史：%q", tt2.Texts())
	}
	if err := tt2.Click("make build"); err != nil {
		t.Fatalf("点选历史记录：%v（当前文本：%q）", err, tt2.Texts())
	}
	tt2.Frame()
	if !tt2.HasText("hello from last run") {
		t.Errorf("重启后应能查看历史输出：%q", tt2.Texts())
	}
}

// TestTaskHistoryShowsTruncationHint 验证输出被裁剪时界面显式提示省略的行数。
func TestTaskHistoryShowsTruncationHint(t *testing.T) {
	app, pid := tasksTestApp(t, &fakeRunner{})
	taskID := addTask(t, app, pid, "构建", "make build")
	now := time.Now()
	app.store.AppendRun(domain.RunRecord{
		ProjectID: pid,
		TaskID:    taskID,
		TaskName:  "构建",
		Command:   "make build",
		StartedAt: now,
		EndedAt:   now.Add(2 * time.Second),
		Status:    domain.RunStatusExited,
		Lines:     []string{"tail line"},
		Dropped:   12,
	})
	tt := taskView(t, app, pid)

	if err := tt.Click("历史"); err != nil {
		t.Fatalf("打开历史：%v", err)
	}
	if !tt.HasText("已省略更早 12 行") {
		t.Errorf("列表行应提示被省略的行数：%q", tt.Texts())
	}
	if err := tt.Click("make build · 已省略更早 12 行"); err != nil {
		t.Fatalf("点选历史记录：%v（当前文本：%q）", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("输出过长，已省略更早 12 行") {
		t.Errorf("输出面板应显式提示截断：%q", tt.Texts())
	}
	if !tt.HasText("tail line") {
		t.Errorf("应显示保留的末尾输出：%q", tt.Texts())
	}
}

// TestTaskHistoryClearedWithTask 验证删除任务时一并清理它的历史。
func TestTaskHistoryClearedWithTask(t *testing.T) {
	app, pid := tasksTestApp(t, &fakeRunner{lines: []string{"ok"}, code: 0})
	taskID := addTask(t, app, pid, "构建", "make build")
	tt := taskView(t, app, pid)
	if err := tt.Click("运行"); err != nil {
		t.Fatalf("点击运行：%v", err)
	}
	if got := len(app.store.TaskRuns(pid, taskID)); got != 1 {
		t.Fatalf("运行后应有 1 条历史，得到 %d", got)
	}

	app.taskCtl.Delete(pid, taskID)
	if got := len(app.store.TaskRuns(pid, taskID)); got != 0 {
		t.Errorf("删除任务后历史应清空，得到 %d 条", got)
	}
}

// TestTaskHistoryEmptyState 验证没有运行记录时的空态提示。
func TestTaskHistoryEmptyState(t *testing.T) {
	app, pid := tasksTestApp(t, &fakeRunner{})
	addTask(t, app, pid, "构建", "make build")
	tt := taskView(t, app, pid)

	if err := tt.Click("历史"); err != nil {
		t.Fatalf("打开历史：%v", err)
	}
	if !tt.HasText("还没有运行记录，运行一次就会保留在这里") {
		t.Errorf("应显示历史空态：%q", tt.Texts())
	}
	if err := tt.Click("实时输出"); err != nil {
		t.Fatalf("切回实时输出：%v", err)
	}
	if !tt.HasText("还没有运行过，点「运行」开始") {
		t.Errorf("切回后应显示实时输出空态：%q", tt.Texts())
	}
}

// TestTaskHistoryFilter 验证按命令或输出过滤历史列表，并给出匹配条数与空结果提示。
func TestTaskHistoryFilter(t *testing.T) {
	app, pid := tasksTestApp(t, &fakeRunner{})
	taskID := addTask(t, app, pid, "构建", "make a")
	now := time.Now()
	app.store.AppendRun(domain.RunRecord{
		ProjectID: pid, TaskID: taskID, TaskName: "构建", Command: "make a",
		StartedAt: now, EndedAt: now, Status: domain.RunStatusExited, Lines: []string{"all good"},
	})
	app.store.AppendRun(domain.RunRecord{
		ProjectID: pid, TaskID: taskID, TaskName: "构建", Command: "make b",
		StartedAt: now.Add(time.Second), EndedAt: now.Add(time.Second), Status: domain.RunStatusExited,
		Lines: []string{"compile failed"},
	})
	tt := taskView(t, app, pid)

	if err := tt.Click("历史"); err != nil {
		t.Fatalf("打开历史：%v", err)
	}
	if !tt.HasText("共 2 条") {
		t.Fatalf("过滤前应显示全部条数：%q", tt.Texts())
	}
	if err := tt.Click("过滤历史"); err != nil {
		t.Fatalf("聚焦过滤框：%v", err)
	}
	tt.Type("failed") // 只命中第二条记录的输出行
	if !tt.HasText("匹配 1 / 共 2 条") {
		t.Errorf("应显示匹配条数：%q", tt.Texts())
	}
	if _, ok := tt.Find("make a"); ok {
		t.Errorf("未命中的记录不应显示：%q", tt.Texts())
	}
	if _, ok := tt.Find("make b"); !ok {
		t.Errorf("命中的记录应保留：%q", tt.Texts())
	}

	tt.Type("zzz") // 关键词变成 failedzzz，无命中
	if !tt.HasText("没有匹配的运行记录") {
		t.Errorf("无命中时应给出空结果提示：%q", tt.Texts())
	}
}

// TestTaskHistoryDeleteRun 验证删除单条记录：列表回到空态，且删除结果已落盘。
func TestTaskHistoryDeleteRun(t *testing.T) {
	dir := t.TempDir()
	app, _ := testAppDir(t, dir, config{
		runner:  &fakeRunner{lines: []string{"done"}, code: 0},
		confirm: func(string, string) bool { return true },
	})
	app.AddProject(mkProject(t, "task-proj"))
	pid := app.store.Projects()[0].ID
	taskID := addTask(t, app, pid, "构建", "make build")
	tt := taskView(t, app, pid)

	if err := tt.Click("运行"); err != nil {
		t.Fatalf("点击运行：%v", err)
	}
	if err := tt.Click("历史"); err != nil {
		t.Fatalf("打开历史：%v", err)
	}
	if err := tt.Click("make build"); err != nil {
		t.Fatalf("打开历史记录：%v（当前文本：%q）", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Click("删除这条"); err != nil {
		t.Fatalf("删除记录：%v（当前文本：%q）", err, tt.Texts())
	}
	if got := len(app.store.TaskRuns(pid, taskID)); got != 0 {
		t.Fatalf("删除后应没有历史，得到 %d 条", got)
	}
	if !tt.HasText("已删除运行记录") {
		t.Errorf("删除后应有提示：%q", tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("还没有运行记录，运行一次就会保留在这里") {
		t.Errorf("应回到历史空态：%q", tt.Texts())
	}

	reloaded, err := storage.Load(dir)
	if err != nil {
		t.Fatalf("重新加载：%v", err)
	}
	if got := len(reloaded.TaskRuns(pid, taskID)); got != 0 {
		t.Errorf("删除结果应已落盘，得到 %d 条", got)
	}
}

// TestTaskHistoryClearAll 验证一键清空该任务的全部历史，并确认清空结果已落盘。
func TestTaskHistoryClearAll(t *testing.T) {
	dir := t.TempDir()
	app, _ := testAppDir(t, dir, config{
		runner:  &fakeRunner{lines: []string{"ok"}, code: 0},
		confirm: func(string, string) bool { return true },
	})
	app.AddProject(mkProject(t, "task-proj"))
	pid := app.store.Projects()[0].ID
	taskID := addTask(t, app, pid, "构建", "make build")
	tt := taskView(t, app, pid)

	for i := 0; i < 2; i++ {
		if err := tt.Click("运行"); err != nil {
			t.Fatalf("第 %d 次运行：%v", i+1, err)
		}
	}
	if got := len(app.store.TaskRuns(pid, taskID)); got != 2 {
		t.Fatalf("应有 2 条历史，得到 %d", got)
	}
	if err := tt.Click("历史"); err != nil {
		t.Fatalf("打开历史：%v", err)
	}
	if !tt.HasText("共 2 条") {
		t.Fatalf("应显示 2 条历史：%q", tt.Texts())
	}
	if err := tt.Click("清空全部"); err != nil {
		t.Fatalf("清空历史：%v（当前文本：%q）", err, tt.Texts())
	}
	if got := len(app.store.TaskRuns(pid, taskID)); got != 0 {
		t.Fatalf("清空后应没有历史，得到 %d 条", got)
	}
	if !tt.HasText("已清空 2 条运行记录") {
		t.Errorf("清空后应有提示：%q", tt.Texts())
	}

	reloaded, err := storage.Load(dir)
	if err != nil {
		t.Fatalf("重新加载：%v", err)
	}
	if got := len(reloaded.TaskRuns(pid, taskID)); got != 0 {
		t.Errorf("清空结果应已落盘，得到 %d 条", got)
	}
}
