package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"errors"
	"os"
	osexec "os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"cc.banmao.portal/portal/internal/platform/gitx"
	"cc.banmao.portal/portal/internal/ui/exec"
	serverpage "cc.banmao.portal/portal/internal/ui/pages/server"
	remotepkg "cc.banmao.portal/portal/internal/ui/remotestate"
)

// deployTestApp 构造带假本地/远端/上传执行器的应用、一个项目与一台已引用的服务器，
// 引用上带完整部署参数，并在项目里建好上传内容目录（dist）。
func deployTestApp(t *testing.T, runner *fakeRunner, remote *fakeRemote, sync *fakeSync,
	cfg config) (*App, string, string) {

	t.Helper()
	cfg.runner, cfg.remote, cfg.sync = runner, remote, sync
	app, s := testApp(t, cfg)
	app.AddProject(mkProject(t, "deploy-proj"))
	pid := s.Projects()[0].ID
	srv := s.AddServer(domain.Server{Name: "生产 web 1", Host: "dev-box"})
	sid := srv.ID
	app.store.Update(pid, func(p *domain.Project) {
		p.Servers = []domain.ProjectServer{{
			ServerID: sid, Dir: "/srv/app",
			Build: "npm run build", Source: "dist", Post: "systemctl --user restart portal",
		}}
	})
	p, _ := app.store.ByID(pid)
	if err := os.Mkdir(filepath.Join(p.Path, "dist"), 0o755); err != nil {
		t.Fatal(err)
	}
	return app, pid, sid
}

// deployRunOf 返回某台服务器的部署状态（不存在时返回 nil）。
func deployRunOf(app *App, pid, sid string) *remotepkg.DeployRun {
	return app.remoteCtl.StateOf(pid).Deploys[sid]
}

// TestDeployPipelineOrder 验证五阶段顺序执行（构建 → 准备 → 上传 → 切换 → 发布）、
// 输出带阶段标题、全部完成后标记成功。
func TestDeployPipelineOrder(t *testing.T) {
	runner := &fakeRunner{lines: []string{"building…"}, code: 0}
	remote := &fakeRemote{lines: []string{"ok"}}
	sync := &fakeSync{lines: []string{"sending incremental file list"}}
	app, pid, sid := deployTestApp(t, runner, remote, sync, config{})

	app.remoteCtl.StartDeploy(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run == nil || run.Status != exec.StatusExited || run.Step != remotepkg.StepDone {
		t.Fatalf("部署应全部完成：%+v", run)
	}
	if !strings.HasPrefix(app.pending, "部署完成：生产 web 1") {
		t.Errorf("完成应提示：%q", app.pending)
	}
	if got := app.remoteCtl.StateOf(pid).OutView; got != 1 {
		t.Errorf("部署时应切到部署输出，得到 %d", got)
	}

	// 本地构建在项目根、用引用上的命令
	p, _ := app.store.ByID(pid)
	if len(runner.calls) != 1 || !strings.HasPrefix(runner.calls[0], p.Path+"|npm run build|") {
		t.Errorf("构建调用不符：%q", runner.calls)
	}
	// 远端：建版本目录、切 current 软链（都在 /srv/app 下），最后执行发布后命令
	if len(remote.cmds) != 3 {
		t.Fatalf("远端应执行 3 条命令（准备 / 切换 / 发布），得到 %q", remote.cmds)
	}
	if !strings.HasPrefix(remote.cmds[0], "mkdir -p '/srv/app/releases/") {
		t.Errorf("准备阶段应建版本目录：%q", remote.cmds[0])
	}
	if !strings.HasPrefix(remote.cmds[1], "ln -sfn '/srv/app/releases/") ||
		!strings.HasSuffix(remote.cmds[1], "'/srv/app/current'") {
		t.Errorf("切换阶段应把 current 指向本次版本：%q", remote.cmds[1])
	}
	if remote.cmds[2] != "systemctl --user restart portal" {
		t.Errorf("发布阶段命令不符：%q", remote.cmds[2])
	}
	// 上传目标是本次版本目录（不是基目录），本地上传内容不变
	if len(sync.targets) != 1 || !strings.HasPrefix(sync.targets[0].Dir, "/srv/app/releases/") ||
		sync.targets[0].Host != "dev-box" {
		t.Errorf("上传目标不符：%+v", sync.targets)
	}
	if len(sync.locals) != 1 || sync.locals[0] != filepath.Join(p.Path, "dist") {
		t.Errorf("上传内容不符：%q", sync.locals)
	}

	// 输出：阶段标题按顺序出现，且含各阶段输出
	lines := run.Out.LinesSnapshot()
	order := []string{"== 构建 ==", "$ npm run build", "building…",
		"== 准备远端目录 ==", "== 上传 ==", "== 切换版本 ==", "== 发布 ==",
		"$ systemctl --user restart portal"}
	at := 0
	for _, want := range order {
		i := slices.Index(lines, want)
		if i < 0 {
			t.Fatalf("输出缺少 %q：%q", want, lines)
		}
		if i < at {
			t.Errorf("输出顺序不符：%q", lines)
		}
		at = i
	}
	if !slices.Contains(lines, "sending incremental file list") {
		t.Errorf("上传输出未汇入面板：%q", lines)
	}
}

// TestDeploySkipsEmptySteps 验证没有构建命令与发布后命令时跳过对应阶段。
func TestDeploySkipsEmptySteps(t *testing.T) {
	runner := &fakeRunner{}
	remote := &fakeRemote{}
	sync := &fakeSync{}
	app, pid, sid := deployTestApp(t, runner, remote, sync, config{})
	app.store.Update(pid, func(p *domain.Project) { p.Servers[0].Build, p.Servers[0].Post = "", "" })

	app.remoteCtl.StartDeploy(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run.Status != exec.StatusExited || run.Step != remotepkg.StepDone {
		t.Fatalf("应部署成功：%+v", run)
	}
	if runner.started != 0 {
		t.Errorf("没有构建命令不应执行构建，得到 %d 次", runner.started)
	}
	if len(remote.cmds) != 2 ||
		!strings.HasPrefix(remote.cmds[0], "mkdir -p '/srv/app/releases/") ||
		!strings.HasPrefix(remote.cmds[1], "ln -sfn '/srv/app/releases/") {
		t.Errorf("远端只应建目录并切换版本，得到 %q", remote.cmds)
	}
	lines := run.Out.LinesSnapshot()
	for _, gone := range []string{"== 构建 ==", "== 发布 =="} {
		if slices.Contains(lines, gone) {
			t.Errorf("跳过的阶段不应出现标题 %q：%q", gone, lines)
		}
	}
	if !slices.Contains(lines, "== 上传 ==") {
		t.Errorf("上传阶段应执行：%q", lines)
	}
}

// TestDeployBuildFailureStops 验证构建失败即停：不上传、不发布。
func TestDeployBuildFailureStops(t *testing.T) {
	runner := &fakeRunner{code: 1}
	remote := &fakeRemote{}
	sync := &fakeSync{}
	app, pid, sid := deployTestApp(t, runner, remote, sync, config{})

	app.remoteCtl.StartDeploy(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run.Status != exec.StatusFailed || run.Step != remotepkg.StepBuild || run.Code != 1 {
		t.Fatalf("应停在构建失败：%+v", run)
	}
	if sync.started != 0 || remote.started != 0 {
		t.Errorf("构建失败后不应继续：sync=%d remote=%d", sync.started, remote.started)
	}
	if !strings.Contains(app.pending, "部署失败：构建（退出码 1）") {
		t.Errorf("应提示失败阶段：%q", app.pending)
	}
}

// TestDeploySyncFailureStops 验证上传失败即停：不执行发布后命令。
func TestDeploySyncFailureStops(t *testing.T) {
	runner := &fakeRunner{}
	remote := &fakeRemote{}
	sync := &fakeSync{code: 23}
	app, pid, sid := deployTestApp(t, runner, remote, sync, config{})

	app.remoteCtl.StartDeploy(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run.Status != exec.StatusFailed || run.Step != remotepkg.StepSync || run.Code != 23 {
		t.Fatalf("应停在上传失败：%+v", run)
	}
	if len(remote.cmds) != 1 || !strings.HasPrefix(remote.cmds[0], "mkdir -p '/srv/app/releases/") {
		t.Errorf("上传失败后不应切换版本或执行发布后命令：%q", remote.cmds)
	}
	if !strings.Contains(app.pending, "部署失败：上传（退出码 23）") {
		t.Errorf("应提示失败阶段：%q", app.pending)
	}
}

// TestDeployStop 验证停止中断当前阶段并标记已停止。
func TestDeployStop(t *testing.T) {
	runner := &fakeRunner{}
	remote := &fakeRemote{}
	sync := &fakeSync{hold: true}
	app, pid, sid := deployTestApp(t, runner, remote, sync, config{})
	app.store.Update(pid, func(p *domain.Project) { p.Servers[0].Build, p.Servers[0].Post = "", "" })

	app.remoteCtl.StartDeploy(pid, sid)
	run := deployRunOf(app, pid, sid)
	if run.Step != remotepkg.StepSync || run.Status != exec.StatusRunning {
		t.Fatalf("应停在上传阶段：%+v", run)
	}
	if !strings.Contains(serverpage.DeployStatusText(run), "部署中：上传…") {
		t.Errorf("状态文案不符：%q", serverpage.DeployStatusText(run))
	}

	app.remoteCtl.StopDeploy(pid, sid)
	if sync.stops != 1 {
		t.Errorf("应停止上传进程，得到 %d 次", sync.stops)
	}
	if !strings.Contains(app.pending, "已上传的文件不会回滚") {
		t.Errorf("停止应提示不可回滚：%q", app.pending)
	}

	sync.finish(-1, true)
	if run.Status != exec.StatusStopped {
		t.Errorf("应标记已停止：%+v", run)
	}
}

// TestDeployRejectsNoRemoteDir 验证远端目录未设置时拒绝启动。
func TestDeployRejectsNoRemoteDir(t *testing.T) {
	runner, remote, sync := &fakeRunner{}, &fakeRemote{}, &fakeSync{}
	app, pid, sid := deployTestApp(t, runner, remote, sync, config{})
	app.store.Update(pid, func(p *domain.Project) { p.Servers[0].Dir = "" }) // 服务器默认目录也为空

	app.remoteCtl.StartDeploy(pid, sid)

	if deployRunOf(app, pid, sid) != nil {
		t.Error("拒绝启动时不应创建部署状态")
	}
	if !strings.Contains(app.pending, "先在「远端目录」里设置部署目标目录") {
		t.Errorf("应提示设置远端目录：%q", app.pending)
	}
	if runner.started+remote.started+sync.started != 0 {
		t.Errorf("拒绝启动后不应执行任何阶段")
	}
}

// TestDeployMissingSourceFailsBeforeSync 验证本地内容不存在时在上传前失败：
// 构建与准备照常执行（构建命令常会生成上传内容），检查在它们之后。
func TestDeployMissingSourceFailsBeforeSync(t *testing.T) {
	runner, remote, sync := &fakeRunner{}, &fakeRemote{}, &fakeSync{}
	app, pid, sid := deployTestApp(t, runner, remote, sync, config{})
	app.store.Update(pid, func(p *domain.Project) { p.Servers[0].Source = "nope" })

	app.remoteCtl.StartDeploy(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run.Status != exec.StatusFailed || run.Step != remotepkg.StepSync {
		t.Fatalf("应停在上传前：%+v", run)
	}
	if runner.started != 1 || remote.started != 1 {
		t.Errorf("构建与准备应先执行：runner=%d remote=%d", runner.started, remote.started)
	}
	if sync.started != 0 {
		t.Errorf("本地内容不存在不应上传，得到 %d 次", sync.started)
	}
	if !strings.Contains(serverpage.DeployStatusText(run), "本地内容必须是存在的目录") {
		t.Errorf("状态应说明原因：%q", serverpage.DeployStatusText(run))
	}
}

// TestDeployPrepareFailureStops 验证准备阶段失败即停：不上传。
func TestDeployPrepareFailureStops(t *testing.T) {
	runner, sync := &fakeRunner{}, &fakeSync{}
	remote := &fakeRemote{code: 1}
	app, pid, sid := deployTestApp(t, runner, remote, sync, config{})
	app.store.Update(pid, func(p *domain.Project) { p.Servers[0].Build, p.Servers[0].Post = "", "" })

	app.remoteCtl.StartDeploy(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run.Status != exec.StatusFailed || run.Step != remotepkg.StepPrepare || run.Code != 1 {
		t.Fatalf("应停在准备失败：%+v", run)
	}
	if sync.started != 0 {
		t.Errorf("准备失败不应上传，得到 %d 次", sync.started)
	}
	if !strings.Contains(app.pending, "部署失败：准备远端目录（退出码 1）") {
		t.Errorf("应提示失败阶段：%q", app.pending)
	}
}

// TestDeployPostFailure 验证发布阶段失败：上传已完成，状态停在发布。
func TestDeployPostFailure(t *testing.T) {
	runner, sync := &fakeRunner{}, &fakeSync{}
	remote := &fakeRemote{codes: []int{0, 0, 1}} // 建目录、切版本成功，发布失败
	app, pid, sid := deployTestApp(t, runner, remote, sync, config{})
	app.store.Update(pid, func(p *domain.Project) { p.Servers[0].Build = "" })

	app.remoteCtl.StartDeploy(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run.Status != exec.StatusFailed || run.Step != remotepkg.StepPost || run.Code != 1 {
		t.Fatalf("应停在发布失败：%+v", run)
	}
	if sync.started != 1 {
		t.Errorf("上传应已完成，得到 %d 次", sync.started)
	}
	if !strings.Contains(app.pending, "部署失败：发布（退出码 1）") {
		t.Errorf("应提示失败阶段：%q", app.pending)
	}
}

// TestDeployDeleteConfirmation 验证勾选删除远端多余文件时先确认，取消则什么都不跑。
func TestDeployDeleteConfirmation(t *testing.T) {
	var messages []string
	runner, remote, sync := &fakeRunner{}, &fakeRemote{}, &fakeSync{}
	app, pid, sid := deployTestApp(t, runner, remote, sync, config{confirm: func(title, message string) bool {
		messages = append(messages, title+"|"+message)
		return false // 取消
	}})
	app.store.Update(pid, func(p *domain.Project) { p.Servers[0].DeleteExtraneous = true })

	app.remoteCtl.StartDeploy(pid, sid)
	if sync.started != 0 || runner.started != 0 || remote.started != 0 {
		t.Fatalf("取消确认后不应执行：sync=%d runner=%d remote=%d", sync.started, runner.started, remote.started)
	}
	if len(messages) != 1 || !strings.Contains(messages[0], "部署到 生产 web 1？") ||
		!strings.Contains(messages[0], "/srv/app") {
		t.Fatalf("确认内容不符：%q", messages)
	}

	// 确认后执行，且上传带 --delete
	app2, pid2, sid2 := deployTestApp(t, &fakeRunner{}, &fakeRemote{}, sync,
		config{confirm: func(string, string) bool { return true }})
	app2.store.Update(pid2, func(p *domain.Project) { p.Servers[0].DeleteExtraneous = true })
	app2.remoteCtl.StartDeploy(pid2, sid2)
	if len(sync.opts) != 1 || !sync.opts[0].DeleteExtraneous {
		t.Errorf("确认后上传应带 --delete：%+v", sync.opts)
	}
}

// TestDeployIgnoresRepeat 验证同一「项目 × 服务器」重复部署被忽略。
func TestDeployIgnoresRepeat(t *testing.T) {
	runner, remote := &fakeRunner{}, &fakeRemote{}
	sync := &fakeSync{hold: true}
	app, pid, sid := deployTestApp(t, runner, remote, sync, config{})
	app.store.Update(pid, func(p *domain.Project) { p.Servers[0].Build, p.Servers[0].Post = "", "" })

	app.remoteCtl.StartDeploy(pid, sid)
	app.remoteCtl.StartDeploy(pid, sid)
	if sync.started != 1 {
		t.Errorf("重复部署应被忽略，启动 %d 次", sync.started)
	}
}

// TestFlushStopsDeploys 验证退出应用时中断进行中的部署。
func TestFlushStopsDeploys(t *testing.T) {
	runner, remote := &fakeRunner{}, &fakeRemote{}
	sync := &fakeSync{hold: true}
	app, pid, sid := deployTestApp(t, runner, remote, sync, config{})

	app.remoteCtl.StartDeploy(pid, sid)
	app.Flush()
	if sync.stops != 1 {
		t.Errorf("退出应中断部署，得到 %d 次停止", sync.stops)
	}
}

// TestRollbackSwitchesRelease 验证回滚只切 current 并重跑发布后命令：
// 不构建、不上传，并写入一条阶段为 rollback / post 的成功历史。
func TestRollbackSwitchesRelease(t *testing.T) {
	runner, sync := &fakeRunner{}, &fakeSync{}
	remote := &fakeRemote{}
	app, pid, sid := deployTestApp(t, runner, remote, sync,
		config{confirm: func(string, string) bool { return true }})

	app.remoteCtl.AskRollback(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run == nil || run.Status != exec.StatusExited || run.Step != remotepkg.StepDone {
		t.Fatalf("回滚应成功：%+v", run)
	}
	if runner.started != 0 || sync.started != 0 {
		t.Errorf("回滚不应构建或上传：runner=%d sync=%d", runner.started, sync.started)
	}
	if len(remote.cmds) != 2 {
		t.Fatalf("回滚应执行切换与发布后命令，得到 %q", remote.cmds)
	}
	if !strings.Contains(remote.cmds[0], "readlink current") ||
		!strings.Contains(remote.cmds[0], "已回滚到") {
		t.Errorf("回滚脚本不符：%q", remote.cmds[0])
	}
	if remote.cmds[1] != "systemctl --user restart portal" {
		t.Errorf("回滚后应执行发布后命令：%q", remote.cmds[1])
	}

	runs := app.store.DeployRuns(pid, sid)
	if len(runs) != 1 {
		t.Fatalf("回滚应写入 1 条历史，得到 %d", len(runs))
	}
	if runs[0].Status != domain.DeployStatusSucceeded || runs[0].Release != "" {
		t.Errorf("回滚记录应为成功且不带版本号：%+v", runs[0])
	}
	if want := []string{"rollback", "post"}; !slices.Equal(deploySteps(runs[0]), want) {
		t.Errorf("阶段应为 %q，得到 %q", want, deploySteps(runs[0]))
	}
}

// TestDeployRollbackScript 在本地用 sh 执行回滚脚本，验证切换到更早的最新版本，
// 以及没有更早版本时以退出码 3 失败且不改变 current。
func TestDeployRollbackScript(t *testing.T) {
	base := t.TempDir()
	for _, id := range []string{"20260101-000000", "20260202-000000"} {
		if err := os.MkdirAll(filepath.Join(base, "releases", id), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	current := filepath.Join(base, "current")
	if err := os.Symlink(filepath.Join(base, "releases", "20260202-000000"), current); err != nil {
		t.Fatal(err)
	}
	script := remotepkg.RollbackScript(base)

	out, err := osexec.Command("sh", "-c", script).CombinedOutput()
	if err != nil {
		t.Fatalf("回滚脚本应成功：%v\n%s", err, out)
	}
	if !strings.Contains(string(out), "已回滚到 20260101-000000") {
		t.Errorf("应输出回滚到的版本：%q", out)
	}
	target, err := os.Readlink(current)
	if err != nil {
		t.Fatalf("current 应仍是软链：%v", err)
	}
	if filepath.Base(target) != "20260101-000000" {
		t.Errorf("current 应指向上一版本，得到 %q", target)
	}

	// 再回滚一次：已经没有更早的版本，应以退出码 3 失败并保持 current 不变
	err = osexec.Command("sh", "-c", script).Run()
	var exitErr *osexec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 3 {
		t.Fatalf("没有更早版本时应以退出码 3 结束，得到 %v", err)
	}
	if again, _ := os.Readlink(current); again != target {
		t.Errorf("失败时不应改动 current：%q", again)
	}
}

// TestDeployStageStartError 验证阶段启动失败（如 rsync 不存在）时停止并提示。
func TestDeployStageStartError(t *testing.T) {
	runner := &fakeRunner{}
	remote := &fakeRemote{}
	sync := &fakeSync{startErr: os.ErrNotExist}
	app, pid, sid := deployTestApp(t, runner, remote, sync, config{})
	app.store.Update(pid, func(p *domain.Project) { p.Servers[0].Build, p.Servers[0].Post = "", "" })

	app.remoteCtl.StartDeploy(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run.Status != exec.StatusFailed || run.Step != remotepkg.StepSync {
		t.Fatalf("应停在上传启动失败：%+v", run)
	}
	if !strings.Contains(serverpage.DeployStatusText(run), "部署失败：启动失败：") {
		t.Errorf("状态文案应含启动失败：%q", serverpage.DeployStatusText(run))
	}
}

// TestDeployHealthFailureAutoRollback 验证健康检查失败且开启自动回滚时：
// 先执行检查，失败后执行回滚脚本，本次部署仍记为失败且阶段为 health。
func TestDeployHealthFailureAutoRollback(t *testing.T) {
	runner := &fakeRunner{}
	// prepare / switch / post 成功，健康检查失败，回滚成功
	remote := &fakeRemote{codes: []int{0, 0, 0, 1, 0}}
	app, pid, sid := deployTestApp(t, runner, remote, &fakeSync{}, config{})
	app.store.Update(pid, func(p *domain.Project) {
		p.Servers[0].Health = "curl -fsS http://127.0.0.1:8080/health"
		p.Servers[0].AutoRollback = true
	})

	app.remoteCtl.StartDeploy(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run == nil || run.Status != exec.StatusFailed || run.Step != remotepkg.StepHealth || run.Code != 1 {
		t.Fatalf("应停在健康检查失败：%+v", run)
	}
	if !strings.Contains(run.Err, "已自动回滚到上一版本") {
		t.Errorf("失败原因应说明已自动回滚：%q", run.Err)
	}
	if len(remote.cmds) != 5 {
		t.Fatalf("应依次执行准备 / 切换 / 发布 / 检查 / 回滚，得到 %d 条：%q", len(remote.cmds), remote.cmds)
	}
	if remote.cmds[3] != "curl -fsS http://127.0.0.1:8080/health" {
		t.Errorf("健康检查命令不符：%q", remote.cmds[3])
	}
	if !strings.Contains(remote.cmds[4], "readlink current") {
		t.Errorf("失败后应执行回滚脚本：%q", remote.cmds[4])
	}

	runs := app.store.DeployRuns(pid, sid)
	if len(runs) != 1 || runs[0].Status != domain.DeployStatusFailed ||
		runs[0].Stage != "health" || runs[0].Code != 1 {
		t.Fatalf("历史应记录健康检查失败：%+v", runs)
	}
	want := []string{"build", "prepare", "sync", "switch", "post", "health", "rollback"}
	if !slices.Equal(deploySteps(runs[0]), want) {
		t.Errorf("阶段应为 %q，得到 %q", want, deploySteps(runs[0]))
	}
}

// TestDeployHealthFailureNoRollback 验证未开启自动回滚时健康检查失败直接结束，
// 不再执行回滚；失败阶段为 health 且没有额外原因。
func TestDeployHealthFailureNoRollback(t *testing.T) {
	runner := &fakeRunner{}
	remote := &fakeRemote{codes: []int{0, 0, 0, 1}}
	app, pid, sid := deployTestApp(t, runner, remote, &fakeSync{}, config{})
	app.store.Update(pid, func(p *domain.Project) {
		p.Servers[0].Health = "curl -fsS http://127.0.0.1:8080/health"
	})

	app.remoteCtl.StartDeploy(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run == nil || run.Status != exec.StatusFailed || run.Step != remotepkg.StepHealth {
		t.Fatalf("应停在健康检查失败：%+v", run)
	}
	if run.Err != "" {
		t.Errorf("未自动回滚时不应写原因：%q", run.Err)
	}
	if len(remote.cmds) != 4 {
		t.Errorf("不应执行回滚，得到 %d 条命令：%q", len(remote.cmds), remote.cmds)
	}
}

// TestDeployPruneRunsAfterSuccess 验证配置了保留版本数时，部署成功后执行清理阶段。
func TestDeployPruneRunsAfterSuccess(t *testing.T) {
	runner := &fakeRunner{}
	remote := &fakeRemote{codes: []int{0, 0, 0, 0}}
	app, pid, sid := deployTestApp(t, runner, remote, &fakeSync{}, config{})
	app.store.Update(pid, func(p *domain.Project) { p.Servers[0].KeepReleases = 3 })

	app.remoteCtl.StartDeploy(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run == nil || run.Status != exec.StatusExited {
		t.Fatalf("清理成功时部署应成功：%+v", run)
	}
	if len(remote.cmds) != 4 {
		t.Fatalf("应依次执行准备 / 切换 / 发布 / 清理，得到 %q", remote.cmds)
	}
	if !strings.Contains(remote.cmds[3], "keep=3") || !strings.Contains(remote.cmds[3], "rm -rf") {
		t.Errorf("清理脚本应带保留数与删除动作：%q", remote.cmds[3])
	}
	runs := app.store.DeployRuns(pid, sid)
	if want := "prune"; len(runs) != 1 || !slices.Contains(deploySteps(runs[0]), want) {
		t.Errorf("历史阶段应包含 %s：%+v", want, runs)
	}
}

// TestDeployPruneFailureKeepsSuccess 验证清理旧版本失败只提示警告，不改变部署结果。
func TestDeployPruneFailureKeepsSuccess(t *testing.T) {
	runner := &fakeRunner{}
	remote := &fakeRemote{codes: []int{0, 0, 0, 1}}
	app, pid, sid := deployTestApp(t, runner, remote, &fakeSync{}, config{})
	app.store.Update(pid, func(p *domain.Project) { p.Servers[0].KeepReleases = 2 })

	app.remoteCtl.StartDeploy(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run == nil || run.Status != exec.StatusExited {
		t.Fatalf("清理失败不应改变部署结果：%+v", run)
	}
	lines := run.Out.FullSnapshot()
	if !slices.Contains(lines, "警告：清理旧版本失败（退出码 1），线上版本不受影响") {
		t.Errorf("输出应给出清理失败警告：%q", lines)
	}
	runs := app.store.DeployRuns(pid, sid)
	if len(runs) != 1 || runs[0].Status != domain.DeployStatusSucceeded {
		t.Errorf("历史应仍为成功：%+v", runs)
	}
}

// TestDeployRecordsCommit 验证部署记录关联本地 HEAD 的提交号与标题。
func TestDeployRecordsCommit(t *testing.T) {
	git := &fakeGit{commits: []gitx.Commit{{Short: "abc1234", Subject: "feat: 上线新首页"}}}
	app, pid, sid := deployTestApp(t, &fakeRunner{}, &fakeRemote{}, &fakeSync{}, config{gitReader: git})

	app.remoteCtl.StartDeploy(pid, sid)

	runs := app.store.DeployRuns(pid, sid)
	if len(runs) != 1 {
		t.Fatalf("应写入 1 条历史，得到 %d", len(runs))
	}
	if runs[0].Commit != "abc1234" || runs[0].CommitSubject != "feat: 上线新首页" {
		t.Errorf("历史应关联 HEAD 提交：%+v", runs[0])
	}
	if text := serverpage.DeployCommitText(runs[0]); !strings.Contains(text, "abc1234") ||
		!strings.Contains(text, "feat: 上线新首页") {
		t.Errorf("详情文案应展示提交信息：%q", text)
	}
}

// TestDeployPruneScript 在本地用 sh 执行清理脚本：保留最近 keep 个版本，
// 且不删除 current 与它的上一个版本（回滚目标）。
func TestDeployPruneScript(t *testing.T) {
	base := t.TempDir()
	versions := []string{"20260101-000000", "20260202-000000", "20260303-000000", "20260404-000000"}
	for _, id := range versions {
		if err := os.MkdirAll(filepath.Join(base, "releases", id), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// current 指向第三个版本：最近的 04 与它自己 03 在保留数内，
	// 上一版本 02 为回滚目标必须保留，只有最早的 01 会被删除。
	current := filepath.Join(base, "current")
	if err := os.Symlink(filepath.Join(base, "releases", "20260303-000000"), current); err != nil {
		t.Fatal(err)
	}

	out, err := osexec.Command("sh", "-c", remotepkg.PruneScript(base, 2)).CombinedOutput()
	if err != nil {
		t.Fatalf("清理脚本应成功：%v\n%s", err, out)
	}
	if !strings.Contains(string(out), "已清理旧版本 20260101-000000") {
		t.Errorf("应输出被清理的版本：%q", out)
	}
	for _, id := range versions[1:] {
		if _, err := os.Stat(filepath.Join(base, "releases", id)); err != nil {
			t.Errorf("版本 %s 应保留：%v", id, err)
		}
	}
	if _, err := os.Stat(filepath.Join(base, "releases", versions[0])); !os.IsNotExist(err) {
		t.Errorf("最早的版本应被删除，得到 %v", err)
	}
	if target, err := os.Readlink(current); err != nil || filepath.Base(target) != "20260303-000000" {
		t.Errorf("current 不应被改动：%q %v", target, err)
	}
}
