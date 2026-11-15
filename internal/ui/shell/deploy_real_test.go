//go:build unix && !race

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/platform/remote"
	"cc.banmao.portal/portal/internal/ui/exec"
	serverpage "cc.banmao.portal/portal/internal/ui/pages/server"
	remotepkg "cc.banmao.portal/portal/internal/ui/remotestate"
)

// 本文件是部署流水线的真实进程集成测试：不用假件，跑真实的 shell / ssh / rsync。
//
// 构建带 !race：测试里应用没有窗口，退出回调经 postMain 落在执行器的协程上直接写状态，
// 与测试协程的轮询读取没有同步边（生产里回调走主线程，无此问题），
// 因此 `go test -race` 下会误报数据竞争，这里只在非 race 构建下运行。
//
// 远端用保留域名 nope.invalid：永远解析不到，ssh 快速失败但退出码稳定（255），
// 不依赖网络可达性，也不需要真机。

// waitDeploy 等待部署离开进行中状态（真实执行是异步的：退出回调在命令结束后才回来）。
func waitDeploy(t *testing.T, app *App, pid, sid string) *remotepkg.DeployRun {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		run := app.remoteCtl.StateOf(pid).Deploys[sid]
		if run != nil && run.Status != exec.StatusRunning {
			return run
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("部署未在 15 秒内结束，当前状态：%s", serverpage.DeployStatusText(app.remoteCtl.StateOf(pid).Deploys[sid]))
	return nil
}

// realDeployApp 用生产依赖（真实 Runner / Remote / Sync）组装应用，
// 并加好一个项目与一台「不可达但配置合法」的服务器，返回项目与服务器 ID。
func realDeployApp(t *testing.T, host, build string) (*App, string, string) {
	t.Helper()
	app, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	projDir := mkProject(t, "real-deploy")
	app.AddProject(projDir)
	pid := app.store.Projects()[0].ID
	srv := app.store.AddServer(domain.Server{Name: "验证机", Host: host, Dir: "/tmp/portal-verify"})
	sid := srv.ID
	app.store.Update(pid, func(p *domain.Project) {
		p.Servers = []domain.ProjectServer{{
			ServerID: sid, Dir: "/tmp/portal-verify",
			Build: build, Source: "dist", Post: "true",
		}}
	})
	if err := os.Mkdir(filepath.Join(projDir, "dist"), 0o755); err != nil {
		t.Fatal(err)
	}
	return app, pid, sid
}

// TestDeployRealBuildFailure 真实进程验证：构建命令失败时流水线立刻停在上传之前。
func TestDeployRealBuildFailure(t *testing.T) {
	app, pid, sid := realDeployApp(t, "nope.invalid", "echo 开始构建; exit 1")

	app.remoteCtl.StartDeploy(pid, sid)
	run := waitDeploy(t, app, pid, sid)

	if run.Step != remotepkg.StepBuild || run.Status != exec.StatusFailed || run.Code != 1 {
		t.Fatalf("应停在构建失败：step=%v status=%v code=%d\n%s",
			run.Step, run.Status, run.Code, strings.Join(run.Out.LinesSnapshot(), "\n"))
	}
	if got := serverpage.DeployStatusText(run); !strings.Contains(got, "部署失败：构建（退出码 1）") {
		t.Errorf("状态文案不符：%q", got)
	}
	if !strings.Contains(app.pending, "部署失败：构建（退出码 1）") {
		t.Errorf("应提示失败阶段：%q", app.pending)
	}
	lines := run.Out.LinesSnapshot()
	for _, want := range []string{"== 构建 ==", "$ echo 开始构建; exit 1", "开始构建"} {
		if !slices.Contains(lines, want) {
			t.Errorf("输出缺少 %q：%q", want, lines)
		}
	}
	for _, gone := range []string{"== 准备远端目录 ==", "== 上传 ==", "== 发布 =="} {
		if slices.Contains(lines, gone) {
			t.Errorf("构建失败后不应进入 %q：%q", gone, lines)
		}
	}
}

// TestDeployRealPrepareFailure 真实进程验证：远端不可达时准备阶段快速失败，
// 并把 ssh 的真实报错原样留在输出里，且不进入上传。
func TestDeployRealPrepareFailure(t *testing.T) {
	app, pid, sid := realDeployApp(t, "nope.invalid", "") // 无构建命令，从准备阶段开始

	app.remoteCtl.StartDeploy(pid, sid)
	run := waitDeploy(t, app, pid, sid)

	if run.Step != remotepkg.StepPrepare || run.Status != exec.StatusFailed || run.Code != 255 {
		t.Fatalf("应停在准备失败（ssh 255）：step=%v status=%v code=%d\n%s",
			run.Step, run.Status, run.Code, strings.Join(run.Out.LinesSnapshot(), "\n"))
	}
	lines := run.Out.LinesSnapshot()
	hasPrepareCmd := slices.ContainsFunc(lines, func(line string) bool {
		return strings.HasPrefix(line, "$ mkdir -p '/tmp/portal-verify/releases/")
	})
	if !slices.Contains(lines, "== 准备远端目录 ==") || !hasPrepareCmd {
		t.Errorf("输出应含准备阶段的标题与命令：%q", lines)
	}
	if slices.Contains(lines, "== 上传 ==") {
		t.Errorf("准备失败不应上传：%q", lines)
	}
	// 我们的回显之后应还有 ssh 的真实输出（消息随环境不同，只要求它存在）
	if len(lines) <= 2 {
		t.Errorf("ssh 的真实报错应进输出面板：%q", lines)
	}
	t.Logf("ssh 报错：%q", lines[2:])
}

// TestDeployRealSyncArgv 真机 rsync 冒烟：argv 被真实 rsync 接受，
// 失败发生在 ssh 连接层（退出码 255），说明参数合法且错误会进输出。
func TestDeployRealSyncArgv(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "index.html"), []byte("<h1>hi</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	var lines []string
	done := make(chan int, 1)
	_, err := remote.NewSync().Start(
		remote.RemoteTarget{Host: "nope.invalid", Dir: "/tmp/portal-verify"},
		src, remote.SyncOptions{Excludes: []string{"node_modules"}},
		func(line string) { lines = append(lines, line) },
		func(code int, stopped bool) { done <- code })
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	code := <-done
	if code != 255 {
		t.Errorf("远端不可达时 rsync 应以 ssh 的退出码 255 失败，得到 %d（输出：%q）", code, lines)
	}
	t.Logf("rsync 输出：%q", lines)
}
