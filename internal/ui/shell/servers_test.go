package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"slices"
	"strings"
	"testing"

	"cc.banmao.portal/portal/internal/ui/exec"
	remotepkg "cc.banmao.portal/portal/internal/ui/remotestate"
	serverpkg "cc.banmao.portal/portal/internal/ui/serverstate"
)

// remoteTestApp 构造带假远端执行器的应用、一个项目与一台已引用的服务器。
// 返回项目 ID 与服务器 ID。
func remoteTestApp(t *testing.T, remote *fakeRemote, cfg config) (*App, string, string) {
	t.Helper()
	cfg.remote = remote
	app, s := testApp(t, cfg)
	app.AddProject(mkProject(t, "remote-proj"))
	pid := s.Projects()[0].ID
	srv := s.AddServer(domain.Server{Name: "生产 web 1", Host: "dev-box", User: "deploy", Dir: "~/apps"})
	sid := srv.ID
	app.store.Update(pid, func(p *domain.Project) {
		p.Servers = []domain.ProjectServer{{ServerID: sid, Dir: "/srv/app"}}
	})
	return app, pid, sid
}

// TestRunRemoteOutputAndStatus 验证执行 → 逐行输出 → 退出状态与历史记录。
func TestRunRemoteOutputAndStatus(t *testing.T) {
	remote := &fakeRemote{lines: []string{"Already up to date."}, code: 0}
	app, pid, sid := remoteTestApp(t, remote, config{})

	st := app.remoteCtl.StateOf(pid)
	st.Cmd = "git pull"
	app.remoteCtl.RunRemote(pid, sid)

	if remote.started != 1 {
		t.Fatalf("应启动一次远端执行，得到 %d", remote.started)
	}
	// 目标：项目引用的目录（/srv/app）优先于服务器的默认目录（~/apps）。
	if got := remote.calls[0]; got.Host != "dev-box" || got.User != "deploy" || got.Dir != "/srv/app" {
		t.Errorf("执行目标为 %+v，期望 dev-box/deploy//srv/app", got)
	}
	if remote.cmds[0] != "git pull" {
		t.Errorf("命令为 %q，期望 git pull", remote.cmds[0])
	}

	run := st.Runs[sid]
	if want := []string{"$ git pull", "Already up to date."}; !slices.Equal(run.Out.LinesSnapshot(), want) {
		t.Errorf("输出为 %q，期望 %q", run.Out.LinesSnapshot(), want)
	}
	if run.Status != exec.StatusExited || run.Code != 0 {
		t.Errorf("状态为 %v/%d，期望已退出且退出码 0", run.Status, run.Code)
	}
	if st.Selected != sid {
		t.Errorf("运行后应选中该服务器，得到 %q", st.Selected)
	}
	if got := st.History[sid]; !slices.Equal(got, []string{"git pull"}) {
		t.Errorf("历史为 %q，期望 [git pull]", got)
	}
}

// TestRunRemoteDirFallback 验证项目引用目录为空时用服务器的默认目录。
func TestRunRemoteDirFallback(t *testing.T) {
	remote := &fakeRemote{}
	app, pid, sid := remoteTestApp(t, remote, config{})
	app.store.Update(pid, func(p *domain.Project) { p.Servers[0].Dir = "" })

	st := app.remoteCtl.StateOf(pid)
	st.Cmd = "uname -a"
	app.remoteCtl.RunRemote(pid, sid)

	if got := remote.calls[0]; got.Dir != "~/apps" {
		t.Errorf("目录为 %q，期望回落为 ~/apps", got.Dir)
	}
}

// TestStopRemote 验证停止断开连接并提示远端进程可能仍在运行。
func TestStopRemote(t *testing.T) {
	remote := &fakeRemote{hold: true}
	app, pid, sid := remoteTestApp(t, remote, config{})

	st := app.remoteCtl.StateOf(pid)
	st.Cmd = "sleep 30"
	app.remoteCtl.RunRemote(pid, sid)
	if got := st.Runs[sid].Status; got != exec.StatusRunning {
		t.Fatalf("运行中状态应为 running，得到 %v", got)
	}

	app.remoteCtl.StopRemote(pid, sid)
	if remote.stops != 1 {
		t.Errorf("应调用一次停止，得到 %d", remote.stops)
	}
	if !strings.Contains(app.pending, "远端进程可能仍在运行") {
		t.Errorf("停止应提示远端进程可能仍在运行，得到 %q", app.pending)
	}

	remote.finish(-1, true) // 假远端报告被停止
	if got := st.Runs[sid].Status; got != exec.StatusStopped {
		t.Errorf("状态应为已停止，得到 %v", got)
	}
}

// TestRunRemoteIgnoresRepeat 验证同一台服务器重复运行被忽略。
func TestRunRemoteIgnoresRepeat(t *testing.T) {
	remote := &fakeRemote{hold: true}
	app, pid, sid := remoteTestApp(t, remote, config{})

	st := app.remoteCtl.StateOf(pid)
	st.Cmd = "uname -a"
	app.remoteCtl.RunRemote(pid, sid)
	app.remoteCtl.RunRemote(pid, sid)
	if remote.started != 1 {
		t.Errorf("重复运行应被忽略，得到启动 %d 次", remote.started)
	}
}

// addServer 往全局库加一台服务器并返回其 ID。
func addServer(t *testing.T, app *App, name string) string {
	t.Helper()
	srv := app.store.AddServer(domain.Server{Name: name, Host: "host-" + name})
	return srv.ID
}

// TestRunRemoteConcurrentLimit 验证同一项目的远端执行并发上限（4）。
func TestRunRemoteConcurrentLimit(t *testing.T) {
	remote := &fakeRemote{hold: true}
	app, pid, _ := remoteTestApp(t, remote, config{})

	var ids []string
	for i := 0; i < 5; i++ {
		ids = append(ids, addServer(t, app, "机器"+string(rune('A'+i))))
	}
	app.store.Update(pid, func(p *domain.Project) {
		for _, id := range ids {
			p.Servers = append(p.Servers, domain.ProjectServer{ServerID: id})
		}
	})

	st := app.remoteCtl.StateOf(pid)
	st.Cmd = "uname -a"
	for _, id := range ids {
		app.remoteCtl.RunRemote(pid, id)
	}
	if remote.started != remotepkg.MaxConcurrent {
		t.Errorf("并发上限 %d，实际启动 %d 次", remotepkg.MaxConcurrent, remote.started)
	}
	if want := "同时执行的远端命令已达上限 4"; app.pending != want {
		t.Errorf("超限提示为 %q，期望 %q", app.pending, want)
	}
}

// TestRemoteHistory 验证历史记录：去重置顶、上限 10 条、可重跑。
func TestRemoteHistory(t *testing.T) {
	remote := &fakeRemote{}
	app, pid, sid := remoteTestApp(t, remote, config{})
	st := app.remoteCtl.StateOf(pid)

	run := func(cmd string) {
		st.Cmd = cmd
		app.remoteCtl.RunRemote(pid, sid)
	}
	run("uname -a")
	run("df -h")
	run("uname -a") // 重复命令应置顶而不是新增
	if got := st.History[sid]; !slices.Equal(got, []string{"uname -a", "df -h"}) {
		t.Errorf("历史为 %q，期望 [uname -a df -h]", got)
	}

	for i := 0; i < remotepkg.HistoryLimit+2; i++ {
		run("cmd-" + string(rune('a'+i)))
	}
	if got := len(st.History[sid]); got != remotepkg.HistoryLimit {
		t.Errorf("历史应保留 %d 条，得到 %d", remotepkg.HistoryLimit, got)
	}

	// 重跑：把历史里的命令填回输入框再执行。
	st.Cmd = st.History[sid][0]
	before := remote.started
	app.remoteCtl.RunRemote(pid, sid)
	if remote.started != before+1 || remote.cmds[len(remote.cmds)-1] != st.Cmd {
		t.Errorf("重跑应再次执行历史命令，得到 %q", remote.cmds[len(remote.cmds)-1])
	}
}

// TestDangerousCommandConfirm 验证危险命令必须确认：取消则不执行也不写历史。
func TestDangerousCommandConfirm(t *testing.T) {
	var titles []string
	remote := &fakeRemote{}
	app, pid, sid := remoteTestApp(t, remote, config{confirm: func(title, message string) bool {
		titles = append(titles, title)
		if !strings.Contains(message, "rm -rf /tmp/x") {
			t.Errorf("确认正文应含命令原文，得到 %q", message)
		}
		return false // 拒绝
	}})

	st := app.remoteCtl.StateOf(pid)
	st.Cmd = "rm -rf /tmp/x"
	app.remoteCtl.RunRemote(pid, sid)
	if remote.started != 0 {
		t.Errorf("取消确认后不应执行，得到启动 %d 次", remote.started)
	}
	if len(st.History[sid]) != 0 || st.Runs[sid] != nil {
		t.Errorf("取消确认后不应写历史或建运行状态：history=%q runs=%v", st.History[sid], st.Runs[sid])
	}
	if len(titles) != 1 || !strings.Contains(titles[0], "生产 web 1") {
		t.Errorf("确认标题应含服务器名，得到 %q", titles)
	}
}

// TestDangerousCommandConfirmed 验证确认后按原命令执行。
func TestDangerousCommandConfirmed(t *testing.T) {
	remote := &fakeRemote{}
	app, pid, sid := remoteTestApp(t, remote, config{confirm: func(string, string) bool { return true }})

	st := app.remoteCtl.StateOf(pid)
	st.Cmd = "systemctl restart portal"
	app.remoteCtl.RunRemote(pid, sid)
	if remote.started != 1 || remote.cmds[0] != "systemctl restart portal" {
		t.Errorf("确认后应执行原命令，得到 %v", remote.cmds)
	}
}

// TestNormalCommandSkipsConfirm 验证普通命令不弹确认。
func TestNormalCommandSkipsConfirm(t *testing.T) {
	called := false
	remote := &fakeRemote{}
	app, pid, sid := remoteTestApp(t, remote, config{confirm: func(string, string) bool {
		called = true
		return false
	}})

	st := app.remoteCtl.StateOf(pid)
	st.Cmd = "uname -a"
	app.remoteCtl.RunRemote(pid, sid)
	if called {
		t.Error("普通命令不应弹确认")
	}
	if remote.started != 1 {
		t.Errorf("普通命令应直接执行，得到启动 %d 次", remote.started)
	}
}

// TestTestConnection 验证测试连接：成功记录耗时，失败记录原因。
func TestTestConnection(t *testing.T) {
	remote := &fakeRemote{lines: []string{"portal-ok"}, code: 0}
	app, _, sid := remoteTestApp(t, remote, config{})

	app.serverCtl.TestConnection(sid)
	got := app.serverCtl.TestOf(sid)
	if got == nil || got.Running {
		t.Fatalf("测试结果应已写入且不在进行中：%+v", got)
	}
	if got.Err != "" {
		t.Errorf("成功时不应有失败原因，得到 %q", got.Err)
	}
	if remote.cmds[0] != serverpkg.TestCommand {
		t.Errorf("测试命令为 %q，期望 %q", remote.cmds[0], serverpkg.TestCommand)
	}
	if !strings.Contains(app.pending, "连接正常") {
		t.Errorf("成功应提示连接正常，得到 %q", app.pending)
	}

	// 失败：非 0 退出码记录为可读原因。
	remote2 := &fakeRemote{code: 255}
	app2, _, sid2 := remoteTestApp(t, remote2, config{})
	app2.serverCtl.TestConnection(sid2)
	if got := app2.serverCtl.TestOf(sid2); got.Err != "退出码 255" {
		t.Errorf("失败原因应为「退出码 255」，得到 %q", got.Err)
	}
	if !strings.Contains(app2.pending, "连接失败") {
		t.Errorf("失败应提示连接失败，得到 %q", app2.pending)
	}
}

// TestFlushStopsRemotes 验证退出应用终止所有远端连接并写回宽度。
func TestFlushStopsRemotes(t *testing.T) {
	remote := &fakeRemote{hold: true}
	app, pid, sid := remoteTestApp(t, remote, config{})

	st := app.remoteCtl.StateOf(pid)
	st.Cmd = "sleep 30"
	app.remoteCtl.RunRemote(pid, sid)
	app.layoutCtl.Remote = 300
	app.Flush()

	if remote.stops != 1 {
		t.Errorf("退出应断开 %d 个连接，实际停止 %d 次", 1, remote.stops)
	}
	if got := app.store.Settings().RemotePaneWidth; got != 300 {
		t.Errorf("宽度应写回设置，得到 %v", got)
	}
}
