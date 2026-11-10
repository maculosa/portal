// 文件：ui/shell/taskgroup_test.go
// 功能：任务分组与组内排序的单元测试：显示行排序、未分组置后、折叠状态、
//      组内上移 / 下移以及分组字段的保存与落盘。
// 作者：Portal
// 日期：2026-11-08

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"testing"

	"cc.banmao.portal/portal/internal/storage"
)

// TestTaskGroupEntries 验证分组按名称排序、未分组置后、组内保持保存顺序与折叠。
func TestTaskGroupEntries(t *testing.T) {
	tasks := []domain.Task{
		{ID: "t1", Name: "构建", Group: "后端"},
		{ID: "t2", Name: "部署", Group: " 前端 "},
		{ID: "t3", Name: "杂项"},
		{ID: "t4", Name: "测试", Group: "后端"},
	}
	entries := domain.GroupEntries(tasks, nil)
	want := []string{"header:前端", "t2", "header:后端", "t1", "t4", "header:未分组", "t3"}
	if got := entryKeys(entries); !equalLines(got, want) {
		t.Fatalf("显示顺序为 %v，期望 %v", got, want)
	}
	if entries[0].Count != 1 || entries[2].Count != 2 || entries[5].Count != 1 {
		t.Errorf("分组任务数异常：%d / %d / %d", entries[0].Count, entries[2].Count, entries[5].Count)
	}

	// 折叠「后端」后只保留它的标题行，其他分组不受影响
	collapsed := domain.GroupEntries(tasks, map[string]bool{"后端": true})
	wantCollapsed := []string{"header:前端", "t2", "header:后端", "header:未分组", "t3"}
	if got := entryKeys(collapsed); !equalLines(got, wantCollapsed) {
		t.Fatalf("折叠后显示顺序为 %v，期望 %v", got, wantCollapsed)
	}

	// 没有任务时不产生任何行（空列表另有引导文案）
	if got := domain.GroupEntries(nil, nil); got != nil {
		t.Errorf("空任务应返回 nil，得到 %+v", got)
	}
}

// TestMoveTaskInGroup 验证组内上移 / 下移跳过其他分组，并在组内首尾停住。
func TestMoveTaskInGroup(t *testing.T) {
	p := &domain.Project{Tasks: []domain.Task{
		{ID: "a", Group: "g"},
		{ID: "b", Group: "other"},
		{ID: "c", Group: "g"},
		{ID: "d", Group: "g"},
	}}
	if !domain.MoveInGroup(p, "d", -1) {
		t.Fatal("d 应能上移")
	}
	if got := taskIDs(p.Tasks); !equalLines(got, []string{"a", "b", "d", "c"}) {
		t.Fatalf("上移后顺序为 %v", got)
	}
	if !domain.MoveInGroup(p, "d", -1) {
		t.Fatal("d 应能继续上移到组首")
	}
	if got := taskIDs(p.Tasks); !equalLines(got, []string{"d", "b", "a", "c"}) {
		t.Fatalf("再次上移后顺序为 %v", got)
	}
	if domain.MoveInGroup(p, "d", -1) {
		t.Error("d 已在组首，不应再上移")
	}
	if domain.MoveInGroup(p, "c", 1) {
		t.Error("c 已在组尾，不应再下移")
	}
	if domain.MoveInGroup(p, "missing", 1) {
		t.Error("不存在的任务不应移动")
	}

	// 单独分组的任务没有同组邻居，上移 / 下移都不可用
	if prev, next := domain.Neighbors(p.Tasks, "b"); prev || next {
		t.Errorf("b 不应有同组邻居：prev=%v next=%v", prev, next)
	}
	if prev, next := domain.Neighbors(p.Tasks, "d"); prev || !next {
		t.Errorf("d 应为组首：prev=%v next=%v", prev, next)
	}
}

// TestTaskGroupSaveAndPersist 验证分组字段的清洗、编辑回填，以及上移后写入 portal.json。
func TestTaskGroupSaveAndPersist(t *testing.T) {
	dir := t.TempDir()
	app, _ := testAppDir(t, dir, config{runner: &fakeRunner{}})
	app.AddProject(mkProject(t, "group-proj"))
	pid := app.store.Projects()[0].ID

	// 新建时分组去除首尾空白
	app.taskCtl.BeginCreate(pid)
	s := app.taskCtl.StateOf(pid)
	s.Edit.Name = "构建"
	s.Edit.Command = "make build"
	s.Edit.Group = "  后端 "
	app.taskCtl.Save(pid)

	p, _ := app.store.ByID(pid)
	if len(p.Tasks) != 1 || p.Tasks[0].Group != "后端" {
		t.Fatalf("分组未清洗后保存：%+v", p.Tasks)
	}
	first := p.Tasks[0]

	// 编辑态回填分组
	app.taskCtl.BeginEdit(pid, first.ID)
	if s.Edit == nil || s.Edit.Group != "后端" {
		t.Fatalf("编辑态未装载分组：%+v", s.Edit)
	}
	app.taskCtl.CancelEdit(pid)

	// 追加同组任务后上移，顺序应交换并落盘
	second := domain.Task{ID: storage.NewID(), Name: "测试", Command: "make test", Group: "后端"}
	app.store.Update(pid, func(p *domain.Project) { p.Tasks = append(p.Tasks, second) })
	app.persist()
	app.taskCtl.Move(pid, second.ID, -1)

	reloaded, err := storage.Load(dir)
	if err != nil {
		t.Fatalf("重新加载：%v", err)
	}
	tasks := reloaded.Projects()[0].Tasks
	if got := taskIDs(tasks); !equalLines(got, []string{second.ID, first.ID}) {
		t.Fatalf("上移后落盘顺序为 %v，期望 %v", got, []string{second.ID, first.ID})
	}
}

// TestBatchFollowsGroupOrder 验证批量队列按分组展示顺序排队，而不是项目里的保存顺序。
func TestBatchFollowsGroupOrder(t *testing.T) {
	app, pid := tasksTestApp(t, &fakeRunner{hold: true})
	// 保存顺序是「未分组 → b → a」，展示顺序应为 a、b、未分组
	ungrouped := addGroupedTask(t, app, pid, domain.Task{Name: "未分组", Command: "sleep 1"})
	groupB := addGroupedTask(t, app, pid, domain.Task{Name: "b 组", Command: "sleep 1", Group: "b"})
	groupA := addGroupedTask(t, app, pid, domain.Task{Name: "a 组", Command: "sleep 1", Group: "a"})

	s := app.taskCtl.StateOf(pid)
	s.BatchSel = map[string]bool{ungrouped: true, groupB: true, groupA: true}
	app.taskCtl.StartBatch(pid)

	if !s.BatchRunning {
		t.Fatal("批量应已开始")
	}
	if got := s.BatchQueue; !equalLines(got, []string{groupA, groupB, ungrouped}) {
		t.Errorf("批量队列为 %v，期望按分组顺序 %v", got, []string{groupA, groupB, ungrouped})
	}
	app.Flush()
}

// addGroupedTask 直接把带分组的任务追加到项目里并返回它的 ID。
func addGroupedTask(t *testing.T, app *App, projectID string, task domain.Task) string {
	t.Helper()
	task.ID = storage.NewID()
	if !app.store.Update(projectID, func(p *domain.Project) { p.Tasks = append(p.Tasks, task) }) {
		t.Fatalf("项目 %s 不存在", projectID)
	}
	return task.ID
}

// entryKeys 把显示行转成便于比较的键：标题行为 "header:名称"，任务行为任务 ID。
func entryKeys(entries []domain.Entry) []string {
	keys := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.Header {
			keys = append(keys, "header:"+entry.Title)
			continue
		}
		keys = append(keys, entry.TaskID)
	}
	return keys
}

// taskIDs 返回任务切片里的 ID 顺序。
func taskIDs(tasks []domain.Task) []string {
	ids := make([]string, 0, len(tasks))
	for _, task := range tasks {
		ids = append(ids, task.ID)
	}
	return ids
}
