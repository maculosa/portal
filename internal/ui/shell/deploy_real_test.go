//go:build unix && !race

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
// 远端地址使用测试在 127.0.0.1 上监听的 TCP 端口：接受连接后立即关闭，
// ssh / rsync 会稳定退出 255。相比 nope.invalid，不依赖 DNS、代理或外网。

// unreachableSSHAddress 返回本机一个「接受后立即断开」的 TCP 地址与端口。
// 监听器在测试结束时关闭；每个用例使用独立端口，避免并行运行时互相占用。
//
// 参数：t 为当前测试上下文。
// 返回：主机名（固定 127.0.0.1）、端口。
func unreachableSSHAddress(t *testing.T) (string, int) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听本地测试端口：%v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			_ = conn.Close() // 不发送 SSH banner，客户端会在握手阶段快速失败
		}
	}()
	_, portText, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("解析监听地址：%v", err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatalf("解析监听端口：%v", err)
	}
	return "127.0.0.1", port
}

// waitDeploy 等待部署离开进行中状态（真实执行是异步的：退出回调在命令结束后才回来）。
func waitDeploy(t *testing.T, app *App, pid, sid string) *remotepkg.DeployRun {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		run := app.remoteCtl.StateOf(pid).Deploys[sid]
		if run != nil && run.Status != exec.StatusRunning {
			return run
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("部署未在 20 秒内结束，当前状态：%s", serverpage.DeployStatusText(app.remoteCtl.StateOf(pid).Deploys[sid]))
	return nil
}

// waitPendingContains 等待目标提示出现。项目探测等后台任务也会写 pending，
// 因此不能假设部署结束时全局只剩部署提示。
//
// 参数：app 为应用实例；want 为目标提示的子串。
func waitPendingContains(t *testing.T, app *App, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(app.pending, want) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("未等到包含 %q 的提示，当前为 %q", want, app.pending)
}

// realDeployApp 用生产依赖（真实 Runner / Remote / Sync）组装应用，
// 并加好一个项目与一台「不可达但配置合法」的服务器，返回项目与服务器 ID。
func realDeployApp(t *testing.T, host string, port int, build string) (*App, string, string) {
	t.Helper()
	app, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	projDir := mkProject(t, "real-deploy")
	app.AddProject(projDir)
	pid := app.store.Projects()[0].ID
	srv := app.store.AddServer(domain.Server{
		Name: "验证机", Host: host, Port: port, Dir: "/tmp/portal-verify",
	})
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
	host, port := unreachableSSHAddress(t)
	app, pid, sid := realDeployApp(t, host, port, "echo 开始构建; exit 1")

	app.remoteCtl.StartDeploy(pid, sid)
	run := waitDeploy(t, app, pid, sid)

	if run.Step != remotepkg.StepBuild || run.Status != exec.StatusFailed || run.Code != 1 {
		t.Fatalf("应停在构建失败：step=%v status=%v code=%d\n%s",
			run.Step, run.Status, run.Code, strings.Join(run.Out.LinesSnapshot(), "\n"))
	}
	if got := serverpage.DeployStatusText(run); !strings.Contains(got, "部署失败：构建（退出码 1）") {
		t.Errorf("状态文案不符：%q", got)
	}
	waitPendingContains(t, app, "部署失败：构建（退出码 1）")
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
	host, port := unreachableSSHAddress(t)
	app, pid, sid := realDeployApp(t, host, port, "") // 无构建命令，从准备阶段开始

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
	host, port := unreachableSSHAddress(t)
	var lines []string
	done := make(chan int, 1)
	_, err := remote.NewSync().Start(
		remote.RemoteTarget{Host: host, Port: port, Dir: "/tmp/portal-verify"},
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
