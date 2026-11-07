package shell

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"portal/store"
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
	srv := s.AddServer(store.Server{Name: "生产 web 1", Host: "dev-box"})
	sid := srv.ID
	app.store.Update(pid, func(p *store.Project) {
		p.Servers = []store.ProjectServer{{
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
func deployRunOf(app *App, pid, sid string) *deployRun {
	return app.remoteStateOf(pid).deploys[sid]
}

// TestDeployPipelineOrder 验证五阶段顺序执行（构建 → 准备 → 上传 → 切换 → 发布）、
// 输出带阶段标题、全部完成后标记成功。
func TestDeployPipelineOrder(t *testing.T) {
	runner := &fakeRunner{lines: []string{"building…"}, code: 0}
	remote := &fakeRemote{lines: []string{"ok"}}
	sync := &fakeSync{lines: []string{"sending incremental file list"}}
	app, pid, sid := deployTestApp(t, runner, remote, sync, config{})

	app.startDeploy(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run == nil || run.status != statusExited || run.step != deployDone {
		t.Fatalf("部署应全部完成：%+v", run)
	}
	if !strings.HasPrefix(app.pending, "部署完成：生产 web 1") {
		t.Errorf("完成应提示：%q", app.pending)
	}
	if got := app.remoteStateOf(pid).outView; got != 1 {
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
	lines := run.out.linesSnapshot()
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
	app.store.Update(pid, func(p *store.Project) { p.Servers[0].Build, p.Servers[0].Post = "", "" })

	app.startDeploy(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run.status != statusExited || run.step != deployDone {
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
	lines := run.out.linesSnapshot()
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

	app.startDeploy(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run.status != statusFailed || run.step != deployBuild || run.code != 1 {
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

	app.startDeploy(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run.status != statusFailed || run.step != deploySync || run.code != 23 {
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
	app.store.Update(pid, func(p *store.Project) { p.Servers[0].Build, p.Servers[0].Post = "", "" })

	app.startDeploy(pid, sid)
	run := deployRunOf(app, pid, sid)
	if run.step != deploySync || run.status != statusRunning {
		t.Fatalf("应停在上传阶段：%+v", run)
	}
	if !strings.Contains(deployStatusText(run), "部署中：上传…") {
		t.Errorf("状态文案不符：%q", deployStatusText(run))
	}

	app.stopDeploy(pid, sid)
	if sync.stops != 1 {
		t.Errorf("应停止上传进程，得到 %d 次", sync.stops)
	}
	if !strings.Contains(app.pending, "已上传的文件不会回滚") {
		t.Errorf("停止应提示不可回滚：%q", app.pending)
	}

	sync.finish(-1, true)
	if run.status != statusStopped {
		t.Errorf("应标记已停止：%+v", run)
	}
}

// TestDeployRejectsNoRemoteDir 验证远端目录未设置时拒绝启动。
func TestDeployRejectsNoRemoteDir(t *testing.T) {
	runner, remote, sync := &fakeRunner{}, &fakeRemote{}, &fakeSync{}
	app, pid, sid := deployTestApp(t, runner, remote, sync, config{})
	app.store.Update(pid, func(p *store.Project) { p.Servers[0].Dir = "" }) // 服务器默认目录也为空

	app.startDeploy(pid, sid)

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
	app.store.Update(pid, func(p *store.Project) { p.Servers[0].Source = "nope" })

	app.startDeploy(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run.status != statusFailed || run.step != deploySync {
		t.Fatalf("应停在上传前：%+v", run)
	}
	if runner.started != 1 || remote.started != 1 {
		t.Errorf("构建与准备应先执行：runner=%d remote=%d", runner.started, remote.started)
	}
	if sync.started != 0 {
		t.Errorf("本地内容不存在不应上传，得到 %d 次", sync.started)
	}
	if !strings.Contains(deployStatusText(run), "本地内容必须是存在的目录") {
		t.Errorf("状态应说明原因：%q", deployStatusText(run))
	}
}

// TestDeployPrepareFailureStops 验证准备阶段失败即停：不上传。
func TestDeployPrepareFailureStops(t *testing.T) {
	runner, sync := &fakeRunner{}, &fakeSync{}
	remote := &fakeRemote{code: 1}
	app, pid, sid := deployTestApp(t, runner, remote, sync, config{})
	app.store.Update(pid, func(p *store.Project) { p.Servers[0].Build, p.Servers[0].Post = "", "" })

	app.startDeploy(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run.status != statusFailed || run.step != deployPrepare || run.code != 1 {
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
	app.store.Update(pid, func(p *store.Project) { p.Servers[0].Build = "" })

	app.startDeploy(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run.status != statusFailed || run.step != deployPost || run.code != 1 {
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
	app.store.Update(pid, func(p *store.Project) { p.Servers[0].DeleteExtraneous = true })

	app.startDeploy(pid, sid)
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
	app2.store.Update(pid2, func(p *store.Project) { p.Servers[0].DeleteExtraneous = true })
	app2.startDeploy(pid2, sid2)
	if len(sync.opts) != 1 || !sync.opts[0].DeleteExtraneous {
		t.Errorf("确认后上传应带 --delete：%+v", sync.opts)
	}
}

// TestDeployIgnoresRepeat 验证同一「项目 × 服务器」重复部署被忽略。
func TestDeployIgnoresRepeat(t *testing.T) {
	runner, remote := &fakeRunner{}, &fakeRemote{}
	sync := &fakeSync{hold: true}
	app, pid, sid := deployTestApp(t, runner, remote, sync, config{})
	app.store.Update(pid, func(p *store.Project) { p.Servers[0].Build, p.Servers[0].Post = "", "" })

	app.startDeploy(pid, sid)
	app.startDeploy(pid, sid)
	if sync.started != 1 {
		t.Errorf("重复部署应被忽略，启动 %d 次", sync.started)
	}
}

// TestFlushStopsDeploys 验证退出应用时中断进行中的部署。
func TestFlushStopsDeploys(t *testing.T) {
	runner, remote := &fakeRunner{}, &fakeRemote{}
	sync := &fakeSync{hold: true}
	app, pid, sid := deployTestApp(t, runner, remote, sync, config{})

	app.startDeploy(pid, sid)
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

	app.askRollback(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run == nil || run.status != statusExited || run.step != deployDone {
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
	if runs[0].Status != store.DeployStatusSucceeded || runs[0].Release != "" {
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
	script := deployRollbackScript(base)

	out, err := exec.Command("sh", "-c", script).CombinedOutput()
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
	err = exec.Command("sh", "-c", script).Run()
	var exitErr *exec.ExitError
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
	app.store.Update(pid, func(p *store.Project) { p.Servers[0].Build, p.Servers[0].Post = "", "" })

	app.startDeploy(pid, sid)

	run := deployRunOf(app, pid, sid)
	if run.status != statusFailed || run.step != deploySync {
		t.Fatalf("应停在上传启动失败：%+v", run)
	}
	if !strings.Contains(deployStatusText(run), "部署失败：启动失败：") {
		t.Errorf("状态文案应含启动失败：%q", deployStatusText(run))
	}
}
