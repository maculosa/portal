// 文件：ui/shell/deployhistory_test.go
// 功能：部署历史的记录时机、参数快照、重试与界面入口测试。
// 作者：Portal
// 日期：2026-11-08

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	remotepkg "cc.banmao.portal/portal/internal/ui/remotestate"
	"slices"
	"strings"
	"testing"
)

// deploySteps 把记录里的阶段标识按顺序取出，便于断言。
func deploySteps(rec domain.DeployRecord) []string {
	out := make([]string, 0, len(rec.Stages))
	for _, st := range rec.Stages {
		out = append(out, st.Step)
	}
	return out
}

// TestDeployHistoryRecordsSuccess 验证部署成功后写入一条完整记录：
// 结果、参数快照、各阶段耗时与输出都会保留。
func TestDeployHistoryRecordsSuccess(t *testing.T) {
	runner := &fakeRunner{lines: []string{"building…"}}
	remote := &fakeRemote{}
	sync := &fakeSync{lines: []string{"sending incremental file list"}}
	app, pid, sid := deployTestApp(t, runner, remote, sync, config{})

	app.remoteCtl.StartDeploy(pid, sid)

	runs := app.store.DeployRuns(pid, sid)
	if len(runs) != 1 {
		t.Fatalf("成功后应写入 1 条记录，得到 %d", len(runs))
	}
	rec := runs[0]
	if rec.Status != domain.DeployStatusSucceeded {
		t.Errorf("状态应为成功，得到 %q", rec.Status)
	}
	if rec.ServerName != "生产 web 1" {
		t.Errorf("应记录服务器名快照，得到 %q", rec.ServerName)
	}
	if rec.StartedAt.IsZero() || rec.EndedAt.IsZero() {
		t.Errorf("应记录开始与结束时刻：%+v", rec)
	}
	if rec.Config.Dir != "/srv/app" || rec.Config.Source != "dist" ||
		rec.Config.Build != "npm run build" || rec.Config.Post != "systemctl --user restart portal" {
		t.Errorf("参数快照不完整：%+v", rec.Config)
	}
	if want := []string{"build", "prepare", "sync", "switch", "post"}; !slices.Equal(deploySteps(rec), want) {
		t.Errorf("阶段顺序应为 %q，得到 %q", want, deploySteps(rec))
	}
	if rec.Release == "" || !strings.Contains(rec.Config.Dir, "/srv/app") {
		t.Errorf("应记录发布版本与基目录：release=%q config=%+v", rec.Release, rec.Config)
	}
	if !slices.Contains(rec.Lines, "== 上传 ==") {
		t.Errorf("应保留部署输出：%q", rec.Lines)
	}
}

// TestDeployHistoryRecordsFailure 验证阶段失败时记录失败阶段与退出码。
func TestDeployHistoryRecordsFailure(t *testing.T) {
	runner := &fakeRunner{code: 1}
	app, pid, sid := deployTestApp(t, runner, &fakeRemote{}, &fakeSync{}, config{})

	app.remoteCtl.StartDeploy(pid, sid)

	runs := app.store.DeployRuns(pid, sid)
	if len(runs) != 1 {
		t.Fatalf("失败后应写入 1 条记录，得到 %d", len(runs))
	}
	rec := runs[0]
	if rec.Status != domain.DeployStatusFailed || rec.Stage != "build" || rec.Code != 1 {
		t.Errorf("应记录构建失败与退出码：%+v", rec)
	}
	if want := []string{"build"}; !slices.Equal(deploySteps(rec), want) {
		t.Errorf("只应记录已执行的构建阶段，得到 %q", deploySteps(rec))
	}
}

// TestDeployHistoryRecordsStop 验证用户停止后记录为已停止，且失败阶段为空。
func TestDeployHistoryRecordsStop(t *testing.T) {
	runner, remote := &fakeRunner{}, &fakeRemote{}
	sync := &fakeSync{hold: true}
	app, pid, sid := deployTestApp(t, runner, remote, sync, config{})
	app.store.Update(pid, func(p *domain.Project) { p.Servers[0].Build, p.Servers[0].Post = "", "" })

	app.remoteCtl.StartDeploy(pid, sid)
	app.remoteCtl.StopDeploy(pid, sid)
	sync.finish(-1, true)

	runs := app.store.DeployRuns(pid, sid)
	if len(runs) != 1 {
		t.Fatalf("停止后应写入 1 条记录，得到 %d", len(runs))
	}
	rec := runs[0]
	if rec.Status != domain.DeployStatusStopped || rec.Stage != "" {
		t.Errorf("应记录为已停止且没有失败阶段：%+v", rec)
	}
	if want := []string{"prepare", "sync"}; !slices.Equal(deploySteps(rec), want) {
		t.Errorf("应记录已执行的阶段，得到 %q", deploySteps(rec))
	}
}

// TestRetryDeployUsesRecordedConfig 验证「重试本次部署」用历史记录里的参数快照执行，
// 不取当前页面上的配置。
func TestRetryDeployUsesRecordedConfig(t *testing.T) {
	runner := &fakeRunner{code: 1} // 首次因构建失败
	app, pid, sid := deployTestApp(t, runner, &fakeRemote{}, &fakeSync{}, config{})

	app.remoteCtl.StartDeploy(pid, sid)
	rec := app.store.DeployRuns(pid, sid)[0]
	app.store.Update(pid, func(p *domain.Project) {
		p.Servers[0].Build, p.Servers[0].Source, p.Servers[0].Post = "", "", ""
	})
	runner.code = 0 // 重试时让构建成功

	app.remoteCtl.RetryDeploy(pid, sid, rec.ID)

	if len(runner.calls) != 2 {
		t.Fatalf("重试应再次执行构建，得到 %d 次", len(runner.calls))
	}
	if !strings.HasSuffix(strings.Split(runner.calls[1], "|")[1], "npm run build") {
		t.Errorf("重试应使用记录里的构建命令：%q", runner.calls[1])
	}
	runs := app.store.DeployRuns(pid, sid)
	if len(runs) != 2 || runs[0].Status != domain.DeployStatusSucceeded {
		t.Fatalf("重试应再写一条成功记录：%+v", runs)
	}
	if runs[0].Config.Source != "dist" || runs[0].Config.Build != "npm run build" {
		t.Errorf("重试记录应沿用参数快照：%+v", runs[0].Config)
	}
}

// TestDeployHistorySkipsRemovedRef 验证部署期间引用被移除后不再写历史，
// 避免留下无法从界面进入的孤儿记录。
func TestDeployHistorySkipsRemovedRef(t *testing.T) {
	sync := &fakeSync{hold: true}
	app, pid, sid := deployTestApp(t, &fakeRunner{}, &fakeRemote{}, sync, config{})
	app.store.Update(pid, func(p *domain.Project) { p.Servers[0].Build, p.Servers[0].Post = "", "" })

	app.remoteCtl.StartDeploy(pid, sid)
	app.remoteCtl.RemoveRemoteRef(pid, sid)
	sync.finish(-1, true)

	if got := app.store.DeployHistoryCount(); got != 0 {
		t.Errorf("引用已移除时不应写入部署历史，得到 %d 条", got)
	}
}

// TestServerTabDeployHistoryFromUI 验证输出区可切到部署历史：列表显示记录，
// 点开可看输出并删除。
func TestServerTabDeployHistoryFromUI(t *testing.T) {
	runner := &fakeRunner{lines: []string{"built"}}
	remote := &fakeRemote{}
	sync := &fakeSync{lines: []string{"sent"}}
	app, pid, sid := serverTabDeployApp(t, runner, remote, sync,
		config{confirm: func(string, string) bool { return true }})
	tt := serverTabView(t, app, pid)

	if err := tt.Click("一键部署"); err != nil {
		t.Fatalf("点击一键部署：%v", err)
	}
	if err := tt.Click("部署历史"); err != nil {
		t.Fatalf("切到部署历史：%v", err)
	}
	if got := app.remoteCtl.StateOf(pid).OutView; got != remotepkg.OutViewDeployHistory {
		t.Errorf("应切到部署历史，得到 %d", got)
	}
	if !tt.HasText("共 1 次，保留最近 20 次") {
		t.Fatalf("应显示历史列表：%q", tt.Texts())
	}
	if err := tt.Click("✓"); err != nil {
		t.Fatalf("点开一条历史记录：%v", err)
	}
	if !tt.HasText("重试本次部署") || !tt.HasText("== 上传 ==") {
		t.Fatalf("记录详情应显示操作与输出：%q", tt.Texts())
	}
	if err := tt.Click("删除这条"); err != nil {
		t.Fatalf("删除记录：%v", err)
	}
	if got := app.store.DeployRuns(pid, sid); len(got) != 0 {
		t.Errorf("确认后应删除记录，得到 %d 条", len(got))
	}
	if !tt.HasText("还没有部署记录，部署一次就会保留在这里") {
		t.Errorf("删除后应回到空列表：%q", tt.Texts())
	}
}
