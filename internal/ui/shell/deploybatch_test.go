package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cc.banmao.portal/portal/internal/ui/exec"
	serverpage "cc.banmao.portal/portal/internal/ui/pages/server"
	remotepkg "cc.banmao.portal/portal/internal/ui/remotestate"
)

// batchTestApp 构造带两台已引用服务器的应用：两台各有自己的远端目录，
// 引用顺序即批量部署的先后顺序，项目里建好上传内容目录（dist）。
func batchTestApp(t *testing.T, remote *fakeRemote, sync *fakeSync, cfg config) (*App, string, string, string) {
	t.Helper()
	cfg.runner, cfg.remote, cfg.sync = &fakeRunner{}, remote, sync
	app, s := testApp(t, cfg)
	app.AddProject(mkProject(t, "batch-proj"))
	pid := s.Projects()[0].ID
	one := s.AddServer(domain.Server{Name: "生产 web 1", Host: "dev-box"})
	two := s.AddServer(domain.Server{Name: "生产 web 2", Host: "dev-box"})
	app.store.Update(pid, func(p *domain.Project) {
		p.Servers = []domain.ProjectServer{
			{ServerID: one.ID, Dir: "/srv/one", Source: "dist"},
			{ServerID: two.ID, Dir: "/srv/two", Source: "dist"},
		}
	})
	p, _ := app.store.ByID(pid)
	if err := os.Mkdir(filepath.Join(p.Path, "dist"), 0o755); err != nil {
		t.Fatal(err)
	}
	return app, pid, one.ID, two.ID
}

// TestBatchSequential 验证按引用顺序逐台串行部署，全部成功后批次汇总为成功 2/2，
// 且跟随当前服务器到最后一台。
func TestBatchSequential(t *testing.T) {
	sync := &fakeSync{}
	app, pid, sid1, sid2 := batchTestApp(t, &fakeRemote{}, sync, config{})

	app.remoteCtl.StartDeployBatch(pid)

	s := app.remoteCtl.StateOf(pid)
	b := s.Batch
	if b == nil || !b.Done {
		t.Fatalf("批次应已结束：%+v", b)
	}
	if b.Total != 2 || b.Succeeded != 2 || b.Failed != 0 {
		t.Fatalf("批次结果不符：%+v", b)
	}
	if !strings.Contains(remotepkg.BatchStatusText(b), "成功 2/2") {
		t.Errorf("汇总文案不符：%q", remotepkg.BatchStatusText(b))
	}
	for _, sid := range []string{sid1, sid2} {
		run := deployRunOf(app, pid, sid)
		if run == nil || run.Status != exec.StatusExited || run.Step != remotepkg.StepDone {
			t.Fatalf("服务器 %s 应部署成功：%+v", sid, run)
		}
	}
	if len(sync.targets) != 2 {
		t.Fatalf("应按顺序上传两次，得到 %d", len(sync.targets))
	}
	if !strings.HasPrefix(sync.targets[0].Dir, "/srv/one/releases/") ||
		!strings.HasPrefix(sync.targets[1].Dir, "/srv/two/releases/") {
		t.Errorf("上传顺序或目标目录不符：%+v", sync.targets)
	}
	if s.Selected != sid2 {
		t.Errorf("批次应跟随到最后一台，得到 %q", s.Selected)
	}
}

// TestBatchStopOnFail 验证默认「失败即停」：第一台失败后不再开始第二台。
func TestBatchStopOnFail(t *testing.T) {
	app, pid, sid1, sid2 := batchTestApp(t, &fakeRemote{}, &fakeSync{}, config{})
	app.store.Update(pid, func(p *domain.Project) { p.Servers[0].Source = "nope" }) // 本地内容不存在

	app.remoteCtl.StartDeployBatch(pid)

	b := app.remoteCtl.StateOf(pid).Batch
	if b == nil || !b.Done || b.Failed != 1 || b.Succeeded != 0 || b.Stopped {
		t.Fatalf("失败即停后批次结果不符：%+v", b)
	}
	if deployRunOf(app, pid, sid2) != nil {
		t.Error("失败即停后不应开始第二台")
	}
	runs := app.store.DeployRuns(pid, sid1)
	if len(runs) != 1 || runs[0].Status != domain.DeployStatusFailed {
		t.Fatalf("第一台应写入失败历史：%+v", runs)
	}
	if got := app.store.DeployRuns(pid, sid2); len(got) != 0 {
		t.Errorf("第二台不应有部署历史：%+v", got)
	}
}

// TestBatchContinueOnFail 验证勾选「失败后继续下一台」时，第一台失败后照常部署第二台。
func TestBatchContinueOnFail(t *testing.T) {
	app, pid, _, sid2 := batchTestApp(t, &fakeRemote{}, &fakeSync{}, config{})
	s := app.remoteCtl.StateOf(pid)
	s.BatchContinue = true
	app.store.Update(pid, func(p *domain.Project) { p.Servers[0].Source = "nope" })

	app.remoteCtl.StartDeployBatch(pid)

	b := s.Batch
	if b == nil || !b.Done || b.Failed != 1 || b.Succeeded != 1 {
		t.Fatalf("继续下一台后批次结果不符：%+v", b)
	}
	if run := deployRunOf(app, pid, sid2); run == nil || run.Status != exec.StatusExited {
		t.Fatalf("第二台应部署成功：%+v", run)
	}
	if got := app.store.DeployRuns(pid, sid2); len(got) != 1 ||
		got[0].Status != domain.DeployStatusSucceeded {
		t.Errorf("第二台历史应为成功：%+v", got)
	}
}

// TestBatchPreflightAborts 验证任一目标不合法时整批不开始：不建批次、不执行任何阶段。
func TestBatchPreflightAborts(t *testing.T) {
	remote, sync := &fakeRemote{}, &fakeSync{}
	app, pid, sid1, _ := batchTestApp(t, remote, sync, config{})
	app.store.Update(pid, func(p *domain.Project) { p.Servers[1].ServerID = "gone" }) // 引用已删除的服务器

	app.remoteCtl.StartDeployBatch(pid)

	if app.remoteCtl.StateOf(pid).Batch != nil {
		t.Error("预检失败不应创建批次")
	}
	if deployRunOf(app, pid, sid1) != nil {
		t.Error("预检失败不应开始任何一台")
	}
	if remote.started+sync.started != 0 {
		t.Errorf("预检失败不应执行远端或上传：remote=%d sync=%d", remote.started, sync.started)
	}
	if !strings.Contains(app.pending, "批量部署未开始") {
		t.Errorf("应提示整批未开始：%q", app.pending)
	}
}

// TestBatchStopClearsQueue 验证「停止批量」会停当前会话并清空剩余队列，不再开始后续服务器。
func TestBatchStopClearsQueue(t *testing.T) {
	sync := &fakeSync{hold: true}
	app, pid, sid1, sid2 := batchTestApp(t, &fakeRemote{}, sync, config{})

	app.remoteCtl.StartDeployBatch(pid)
	s := app.remoteCtl.StateOf(pid)
	b := s.Batch
	if b == nil || b.Done || b.Current != sid1 || b.Index != 1 || len(b.Plans) != 2 {
		t.Fatalf("批次应停在第一台：%+v", b)
	}

	app.remoteCtl.StopDeployBatch(pid)
	if sync.stops != 1 {
		t.Errorf("应停止当前上传，得到 %d 次", sync.stops)
	}
	if len(b.Plans) != 1 {
		t.Errorf("剩余队列应被清空：%+v", b.Plans)
	}
	sync.finish(-1, true)

	if !b.Done || !b.Stopped {
		t.Fatalf("批次应标记已停止并结束：%+v", b)
	}
	if deployRunOf(app, pid, sid2) != nil {
		t.Error("停止后不应开始第二台")
	}
	if !strings.Contains(remotepkg.BatchStatusText(b), "已停止") {
		t.Errorf("汇总应说明已停止：%q", remotepkg.BatchStatusText(b))
	}
}

// TestBatchConflict 验证单台部署与批量部署互斥。
func TestBatchConflict(t *testing.T) {
	sync := &fakeSync{hold: true}
	app, pid, sid1, _ := batchTestApp(t, &fakeRemote{}, sync, config{})

	// 单台部署进行中时不能开始批量
	app.remoteCtl.StartDeploy(pid, sid1)
	app.remoteCtl.StartDeployBatch(pid)
	if app.remoteCtl.StateOf(pid).Batch != nil {
		t.Error("有部署进行中时不应开始批次")
	}
	if !strings.Contains(app.pending, "有部署正在进行") {
		t.Errorf("应提示等待部署结束：%q", app.pending)
	}

	// 结束单台部署后开始批量，再单独部署 / 回滚都被拒绝
	sync.finish(0, false)
	app.remoteCtl.StartDeployBatch(pid)
	if b := app.remoteCtl.StateOf(pid).Batch; b == nil || b.Done {
		t.Fatalf("批次应已开始：%+v", b)
	}
	started := sync.started
	app.remoteCtl.StartDeploy(pid, sid1)
	if sync.started != started {
		t.Error("批次进行中不应开始单台部署")
	}
	if !strings.Contains(app.pending, "批量部署进行中") {
		t.Errorf("应提示批量在运行：%q", app.pending)
	}
	app.remoteCtl.StartRollback(pid, sid1)
	if sync.started != started {
		t.Error("批次进行中不应回滚")
	}
}

// TestBatchHistoryTag 验证批量部署的每条历史都带批次号与台号，详情文案可读。
func TestBatchHistoryTag(t *testing.T) {
	app, pid, sid1, sid2 := batchTestApp(t, &fakeRemote{}, &fakeSync{}, config{})

	app.remoteCtl.StartDeployBatch(pid)

	b := app.remoteCtl.StateOf(pid).Batch
	if b == nil {
		t.Fatal("应创建批次")
	}
	first := app.store.DeployRuns(pid, sid1)
	second := app.store.DeployRuns(pid, sid2)
	if len(first) != 1 || len(second) != 1 {
		t.Fatalf("每台应各写入 1 条历史：%d / %d", len(first), len(second))
	}
	if first[0].Batch != b.ID || first[0].BatchIndex != 1 || first[0].BatchTotal != 2 {
		t.Errorf("第一台的批次信息不符：%+v", first[0])
	}
	if second[0].Batch != b.ID || second[0].BatchIndex != 2 || second[0].BatchTotal != 2 {
		t.Errorf("第二台的批次信息不符：%+v", second[0])
	}
	if text := serverpage.DeployBatchText(second[0]); !strings.Contains(text, b.ID) ||
		!strings.Contains(text, "第 2 台") {
		t.Errorf("详情应显示批次与台号：%q", text)
	}
	if text := serverpage.DeployBatchText(first[0]); !strings.Contains(text, "第 1 台") {
		t.Errorf("详情的台号不符：%q", text)
	}
}
