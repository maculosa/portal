// 文件：ui/shell/notify_test.go
// 功能：任务结束系统通知的内容、开关与持久化测试。
// 作者：Portal
// 日期：2026-11-07

package shell

import (
	"strings"
	"testing"

	"cc.banmao.portal/portal/internal/storage"
)

// fakeNotify 记录发过的系统通知，供用例断言内容。
type fakeNotify struct {
	titles []string
	bodies []string
}

// send 实现 notifyFunc：把标题与正文各存一份。
func (f *fakeNotify) send(title, body string) error {
	f.titles = append(f.titles, title)
	f.bodies = append(f.bodies, body)
	return nil
}

// notifyTestApp 构造带通知记录器的应用，并返回项目 ID 与记录器。
func notifyTestApp(t *testing.T, runner *fakeRunner) (*App, string, *fakeNotify) {
	t.Helper()
	rec := &fakeNotify{}
	app, s := testApp(t, config{runner: runner, notify: rec.send})
	app.AddProject(mkProject(t, "notify-proj"))
	return app, s.Projects()[0].ID, rec
}

// TestTaskNotifyOnFinish 验证成功、失败与被停止三种结束方式都会发通知，
// 且标题区分结果、正文带退出码与耗时。
func TestTaskNotifyOnFinish(t *testing.T) {
	cases := []struct {
		name    string
		code    int
		stopped bool
		title   string
		body    string
	}{
		{name: "成功", code: 0, title: "任务完成：构建", body: "退出 0"},
		{name: "失败", code: 3, title: "任务失败：构建", body: "退出 3"},
		{name: "被停止", code: 0, stopped: true, title: "任务已停止：构建", body: "已停止"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runner := &fakeRunner{code: tc.code, stopped: tc.stopped, hold: tc.stopped}
			app, pid, rec := notifyTestApp(t, runner)
			taskID := addTask(t, app, pid, "构建", "make build")

			app.taskCtl.Start(pid, taskID)
			if tc.stopped {
				runner.finish(tc.code, true)
			}

			if len(rec.titles) != 1 {
				t.Fatalf("应发 1 条通知，得到 %d", len(rec.titles))
			}
			if rec.titles[0] != tc.title {
				t.Errorf("通知标题为 %q，期望 %q", rec.titles[0], tc.title)
			}
			if !strings.Contains(rec.bodies[0], tc.body) {
				t.Errorf("通知正文应含 %q，得到 %q", tc.body, rec.bodies[0])
			}
		})
	}
}

// TestTaskNotifyOffPersists 验证关闭开关后不再通知，且开关写入数据文件。
func TestTaskNotifyOffPersists(t *testing.T) {
	dir := t.TempDir()
	rec := &fakeNotify{}
	app, s := testAppDir(t, dir, config{runner: &fakeRunner{}, notify: rec.send})
	app.AddProject(mkProject(t, "notify-off"))
	pid := s.Projects()[0].ID
	taskID := addTask(t, app, pid, "构建", "make build")

	if app.store.Settings().TaskNotifyOff {
		t.Fatal("默认应开启任务通知")
	}
	app.setTaskNotify(false)
	app.taskCtl.Start(pid, taskID)
	if len(rec.titles) != 0 {
		t.Fatalf("关闭后不应通知，得到 %d 条", len(rec.titles))
	}

	reloaded, err := storage.Load(dir)
	if err != nil {
		t.Fatalf("重新加载：%v", err)
	}
	if !reloaded.Settings().TaskNotifyOff {
		t.Error("关闭状态应写入数据文件")
	}
}

// TestTaskNotifySettingShown 验证设置页「个人偏好」包含任务通知开关与说明。
func TestTaskNotifySettingShown(t *testing.T) {
	app, _ := testApp(t, config{})
	tt := newSettingsTester(app)
	openSettingsSection(t, tt, "个人偏好")
	if !tt.HasText("任务通知") || !tt.HasText("任务结束时发送系统通知") {
		t.Errorf("设置页应展示任务通知开关：%q", tt.Texts())
	}
}
