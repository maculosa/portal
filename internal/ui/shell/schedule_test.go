// 文件：ui/shell/schedule_test.go
// 功能：任务定时运行——到期判断、自动启动、运行中跳过与保存校验测试。
// 作者：Portal
// 日期：2026-11-07

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/shell/exec"
	taskpkg "cc.banmao.portal/portal/internal/ui/shell/tasks"
)

// TestTaskScheduleDue 验证间隔与每天两种计划的到期判断。
func TestTaskScheduleDue(t *testing.T) {
	base := time.Date(2026, 11, 7, 10, 0, 0, 0, time.Local)
	cases := []struct {
		name string
		task domain.Task
		last time.Time
		now  time.Time
		want bool
	}{
		{"未配置计划", domain.Task{}, base, base.Add(time.Hour), false},
		{"间隔首次只登记", domain.Task{ScheduleMode: domain.ScheduleInterval, ScheduleEvery: 10}, time.Time{}, base, false},
		{"间隔未到期", domain.Task{ScheduleMode: domain.ScheduleInterval, ScheduleEvery: 10}, base, base.Add(9 * time.Minute), false},
		{"间隔到期", domain.Task{ScheduleMode: domain.ScheduleInterval, ScheduleEvery: 10}, base, base.Add(10 * time.Minute), true},
		{"间隔非法值", domain.Task{ScheduleMode: domain.ScheduleInterval}, base, base.Add(time.Hour), false},
		{"每天首次只登记", domain.Task{ScheduleMode: domain.ScheduleDaily, ScheduleDailyAt: "09:30"}, time.Time{}, base, false},
		{"每天未到时刻", domain.Task{ScheduleMode: domain.ScheduleDaily, ScheduleDailyAt: "11:00"}, base, base.Add(30 * time.Minute), false},
		{"每天到点", domain.Task{ScheduleMode: domain.ScheduleDaily, ScheduleDailyAt: "10:30"}, base, base.Add(30 * time.Minute), true},
		{"每天已跑过", domain.Task{ScheduleMode: domain.ScheduleDaily, ScheduleDailyAt: "10:30"}, base.Add(30 * time.Minute), base.Add(40 * time.Minute), false},
		{"每天时间非法", domain.Task{ScheduleMode: domain.ScheduleDaily, ScheduleDailyAt: "9点半"}, base, base.Add(6 * time.Hour), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			due, _ := domain.ScheduleDue(tc.task, tc.last, tc.now)
			if due != tc.want {
				t.Errorf("到期判断应为 %v，得到 %v", tc.want, due)
			}
		})
	}
}

// TestTaskSchedulerStartsDueTask 验证调度器登记基准后按间隔自动运行任务，且同一时刻不重复启动。
func TestTaskSchedulerStartsDueTask(t *testing.T) {
	runner := &fakeRunner{lines: []string{"ok"}}
	app, pid := tasksTestApp(t, runner)
	taskID := addTask(t, app, pid, "巡检", "true")
	app.store.Update(pid, func(p *domain.Project) {
		p.Tasks[0].ScheduleMode = domain.ScheduleInterval
		p.Tasks[0].ScheduleEvery = 5
	})

	base := time.Date(2026, 11, 7, 10, 0, 0, 0, time.Local)
	if n := app.taskCtl.RunDueTasks(base); n != 0 {
		t.Fatalf("首次检查只登记基准，不应启动，得到 %d", n)
	}
	if n := app.taskCtl.RunDueTasks(base.Add(4 * time.Minute)); n != 0 {
		t.Fatalf("未到间隔不应启动，得到 %d", n)
	}
	if n := app.taskCtl.RunDueTasks(base.Add(5 * time.Minute)); n != 1 {
		t.Fatalf("到间隔应启动 1 次，得到 %d", n)
	}
	if n := app.taskCtl.RunDueTasks(base.Add(5 * time.Minute)); n != 0 {
		t.Fatalf("同一时刻不应重复启动，得到 %d", n)
	}
	if runs := app.store.TaskRuns(pid, taskID); len(runs) != 1 {
		t.Errorf("自动运行应写入 1 条历史，得到 %d", len(runs))
	}
}

// TestTaskSchedulerSkipsRunningTask 验证任务正在运行时到点只推进基准、不重复启动。
func TestTaskSchedulerSkipsRunningTask(t *testing.T) {
	app, pid := tasksTestApp(t, &fakeRunner{lines: []string{"ok"}})
	taskID := addTask(t, app, pid, "长任务", "sleep 60")
	app.store.Update(pid, func(p *domain.Project) {
		p.Tasks[0].ScheduleMode = domain.ScheduleDaily
		p.Tasks[0].ScheduleDailyAt = "11:00"
	})

	base := time.Date(2026, 11, 7, 10, 0, 0, 0, time.Local)
	app.taskCtl.RunDueTasks(base) // 登记基准
	app.taskCtl.StateOf(pid).RunFor(taskID).Status = exec.StatusRunning
	if n := app.taskCtl.RunDueTasks(base.Add(time.Hour)); n != 0 {
		t.Fatalf("运行中的任务应跳过，得到启动 %d 次", n)
	}
}

// TestSaveTaskScheduleValidation 验证定时计划的保存校验与规范化。
func TestSaveTaskScheduleValidation(t *testing.T) {
	app, pid := tasksTestApp(t, &fakeRunner{})

	newDraft := func() *taskpkg.State {
		app.taskCtl.BeginCreate(pid)
		s := app.taskCtl.StateOf(pid)
		s.Edit.Command = "make check"
		s.Edit.ScheduleMode = domain.ScheduleInterval
		s.EveryDraft = "0"
		return s
	}

	s := newDraft()
	app.taskCtl.Save(pid)
	if s.Edit == nil {
		t.Fatal("间隔非法时不应保存")
	}
	if app.pending != "定时间隔需为 1–10080 分钟" {
		t.Errorf("应提示间隔非法，得到 %q", app.pending)
	}
	if p, _ := app.store.ByID(pid); len(p.Tasks) != 0 {
		t.Errorf("校验失败不应写入任务，得到 %d 个", len(p.Tasks))
	}

	s = newDraft()
	s.EveryDraft = "90"
	app.taskCtl.Save(pid)
	p, _ := app.store.ByID(pid)
	if len(p.Tasks) != 1 {
		t.Fatalf("合法计划应保存成功，得到 %d 个任务", len(p.Tasks))
	}
	if got := p.Tasks[0]; got.ScheduleMode != domain.ScheduleInterval || got.ScheduleEvery != 90 || got.ScheduleDailyAt != "" {
		t.Errorf("间隔计划保存异常：%+v", got)
	}
	if summary := domain.ScheduleSummary(p.Tasks[0]); summary != "每 90 分钟" {
		t.Errorf("计划说明异常：%q", summary)
	}

	s = newDraft()
	s.Edit.ScheduleMode = domain.ScheduleDaily
	s.Edit.ScheduleDailyAt = "25:00"
	app.taskCtl.Save(pid)
	if s.Edit == nil {
		t.Fatal("每天时刻非法时不应保存")
	}
	if app.pending != "每天运行时间需为 HH:MM，例如 09:30" {
		t.Errorf("应提示时刻非法，得到 %q", app.pending)
	}
}

// TestTaskSchedulePersistsAndRenders 验证计划落盘，并在任务列表显示计划说明。
func TestTaskSchedulePersistsAndRenders(t *testing.T) {
	app, pid := tasksTestApp(t, &fakeRunner{})
	taskID := addTask(t, app, pid, "备份", "make backup")
	app.store.Update(pid, func(p *domain.Project) {
		p.Tasks[0].ScheduleMode = domain.ScheduleDaily
		p.Tasks[0].ScheduleDailyAt = "09:30"
	})
	app.persist()

	reloaded, err := storage.Load(app.store.Dir())
	if err != nil {
		t.Fatalf("重新加载数据：%v", err)
	}
	rp, ok := reloaded.ByID(pid)
	if !ok {
		t.Fatal("重新加载后应仍有该项目")
	}
	task, ok := domain.ByID(rp, taskID)
	if !ok {
		t.Fatal("重新加载后应仍有该任务")
	}
	if task.ScheduleMode != domain.ScheduleDaily || task.ScheduleDailyAt != "09:30" {
		t.Errorf("计划未落盘：%+v", task)
	}

	tt := taskView(t, app, pid)
	if !tt.HasText("每天 09:30") {
		t.Errorf("任务列表应显示计划说明：%q", tt.Texts())
	}
	if err := tt.Click("备份"); err != nil {
		t.Fatalf("选中任务：%v", err)
	}
	tt.Frame()
	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("打开编辑：%v", err)
	}
	if !tt.HasText("定时运行") {
		t.Errorf("编辑表单应包含定时运行设置：%q", tt.Texts())
	}
}
