package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/exec"
	remotepkg "cc.banmao.portal/portal/internal/ui/remotestate"
)

// serverTabView 打开项目的「服务器」页签并返回无窗口测试器。
func serverTabView(t *testing.T, app *App, id string) *ui.Tester {
	t.Helper()
	app.router.Push(projectRoute(id, "servers"))
	return ui.NewTester(app.View, 1100, 720)
}

// serverTabApp 构造带假远端执行器的应用、一个项目与两台服务器（第一台已引用）。
func serverTabApp(t *testing.T, remote *fakeRemote, cfg config) (*App, string, string) {
	t.Helper()
	app, pid, sid := remoteTestApp(t, remote, cfg)
	addServer(t, app, "备用机") // 全局库里另有未引用的服务器
	return app, pid, sid
}

// TestServerTabEmptyAndAddRef 验证空态、「引用服务器」候选清单与加入引用。
func TestServerTabEmptyAndAddRef(t *testing.T) {
	remote := &fakeRemote{}
	app, s := testApp(t, config{remote: remote})
	app.AddProject(mkProject(t, "proj"))
	pid := s.Projects()[0].ID
	s.AddServer(domain.Server{Name: "生产 web 1", Host: "dev-box"})
	tt := serverTabView(t, app, pid)

	if tt.HasText("即将实现") {
		t.Errorf("服务器页签不应再有占位页：%q", tt.Texts())
	}
	if !tt.HasText("还没有引用服务器，点「引用服务器」添加") || !tt.HasText("引用服务器后，这里执行远端命令与部署") {
		t.Fatalf("空态提示缺失：%q", tt.Texts())
	}
	if tt.HasText("点左侧选择服务器") {
		t.Errorf("一条引用都没有时，不应再让人去点左侧：%q", tt.Texts())
	}

	if err := tt.Click("引用服务器"); err != nil {
		t.Fatalf("展开候选清单：%v", err)
	}
	if !tt.HasText("选择要引用的服务器") || !tt.HasText("生产 web 1") {
		t.Fatalf("候选清单应列出未引用的服务器：%q", tt.Texts())
	}
	if err := tt.Click("引用 生产 web 1"); err != nil {
		t.Fatalf("引用服务器：%v", err)
	}

	p, _ := s.ByID(pid)
	if len(p.Servers) != 1 || p.Servers[0].ServerID != s.Servers()[0].ID {
		t.Fatalf("项目应引用该服务器：%+v", p.Servers)
	}
	if !tt.HasText("已引用服务器：生产 web 1") {
		t.Errorf("应有引用成功提示：%q", tt.Texts())
	}
	if !tt.HasText("dev-box") {
		t.Errorf("信息条应显示目标：%q", tt.Texts())
	}
	if !tt.HasText("暂无历史") {
		t.Errorf("历史为空时下拉应显示不可用提示：%q", tt.Texts())
	}
}

// TestServerTabRunAndOutput 验证页签上的执行：输出、状态、清空与复制。
func TestServerTabRunAndOutput(t *testing.T) {
	remote := &fakeRemote{lines: []string{"Already up to date."}, code: 0}
	app, pid, sid := serverTabApp(t, remote, config{})
	tt := serverTabView(t, app, pid)

	st := app.remoteCtl.StateOf(pid)
	st.Cmd = "git pull"
	if err := tt.Click("运行"); err != nil {
		t.Fatalf("点击运行：%v", err)
	}
	for _, want := range []string{"$ git pull", "Already up to date.", "退出 0"} {
		if !tt.HasText(want) {
			t.Errorf("运行后应显示 %q：%q", want, tt.Texts())
		}
	}
	if len(remote.calls) != 1 || remote.calls[0].Dir != "/srv/app" {
		t.Errorf("应以项目引用的目录执行：%+v", remote.calls)
	}
	if got := st.History[sid]; len(got) != 1 || got[0] != "git pull" {
		t.Errorf("历史应记录命令：%q", got)
	}

	if err := tt.Click("复制"); err != nil {
		t.Fatalf("点击复制：%v", err)
	}
	if got := tt.Clipboard(); !strings.Contains(got, "Already up to date.") {
		t.Errorf("剪贴板应含输出，得到 %q", got)
	}

	if err := tt.Click("清空"); err != nil {
		t.Fatalf("点击清空：%v", err)
	}
	if tt.HasText("Already up to date.") {
		t.Errorf("清空后不应显示旧输出：%q", tt.Texts())
	}
	if !tt.HasText("运行结束，没有输出") {
		t.Errorf("清空后应显示空态提示：%q", tt.Texts())
	}
}

// TestServerTabHistorySelect 验证历史下拉：选中即填入命令，再运行可重跑。
func TestServerTabHistorySelect(t *testing.T) {
	remote := &fakeRemote{}
	app, pid, _ := serverTabApp(t, remote, config{})
	tt := serverTabView(t, app, pid)

	st := app.remoteCtl.StateOf(pid)
	st.Cmd = "第一命令"
	if err := tt.Click("运行"); err != nil {
		t.Fatalf("点击运行：%v", err)
	}
	st.Cmd = "" // 清空输入，避免与下拉项文本重名

	if err := tt.Click("历史命令"); err != nil {
		t.Fatalf("展开历史下拉：%v", err)
	}
	if err := tt.Click("第一命令"); err != nil {
		t.Fatalf("选择历史命令：%v", err)
	}
	if st.Cmd != "第一命令" {
		t.Fatalf("选中历史应填入命令输入，得到 %q", st.Cmd)
	}

	before := remote.started
	if err := tt.Click("运行"); err != nil {
		t.Fatalf("点击运行：%v", err)
	}
	if remote.started != before+1 || remote.cmds[len(remote.cmds)-1] != "第一命令" {
		t.Errorf("重跑应执行历史命令，得到 %v", remote.cmds)
	}
}

// TestServerTabStatusMarker 验证状态标记：退出码 255 记为连接失败。
func TestServerTabStatusMarker(t *testing.T) {
	remote := &fakeRemote{code: 255}
	app, pid, _ := serverTabApp(t, remote, config{})
	tt := serverTabView(t, app, pid)

	st := app.remoteCtl.StateOf(pid)
	st.Cmd = "uname -a"
	if err := tt.Click("运行"); err != nil {
		t.Fatalf("点击运行：%v", err)
	}
	if !tt.HasText("连接失败 · ") {
		t.Errorf("255 应显示连接失败：%q", tt.Texts())
	}
	if !tt.HasText("!") {
		t.Errorf("连接失败应有 ! 标记：%q", tt.Texts())
	}
	if !tt.HasText("确认 ssh 免密可用") {
		t.Errorf("应提示免密与终端入口：%q", tt.Texts())
	}
}

// TestServerTabRemoveRef 验证移除引用：断开运行中的连接并清空列表。
// 引用上带远端目录，移除前会先确认，这里注入恒真确认。
func TestServerTabRemoveRef(t *testing.T) {
	remote := &fakeRemote{hold: true}
	app, pid, sid := serverTabApp(t, remote, config{})
	app.confirm = func(string, string) bool { return true }
	tt := serverTabView(t, app, pid)

	st := app.remoteCtl.StateOf(pid)
	st.Cmd = "sleep 30"
	app.remoteCtl.RunRemote(pid, sid)
	if err := tt.Click("更多远端操作"); err != nil {
		t.Fatalf("打开远端操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("移除引用"); err != nil {
		t.Fatalf("点击移除引用：%v", err)
	}
	if remote.stops != 1 {
		t.Errorf("移除引用应断开连接，停止 %d 次", remote.stops)
	}
	p, _ := app.store.ByID(pid)
	if len(p.Servers) != 0 {
		t.Errorf("引用应被移除：%+v", p.Servers)
	}
	if !tt.HasText("已移除引用") || !tt.HasText("还没有引用服务器") {
		t.Errorf("移除后应提示并回到空态：%q", tt.Texts())
	}
}

// TestServerTabDanglingRef 验证已删除服务器的占位行与一键清理。
func TestServerTabDanglingRef(t *testing.T) {
	remote := &fakeRemote{}
	app, pid, sid := serverTabApp(t, remote, config{})
	// 模拟外部改动：先删服务器再把它塞回引用，绕过 store 的引用清理。
	app.store.RemoveServer(sid)
	app.store.Update(pid, func(p *domain.Project) {
		p.Servers = append(p.Servers, domain.ProjectServer{ServerID: sid})
	})
	tt := serverTabView(t, app, pid)

	if !tt.HasText("已移除的服务器") || !tt.HasText("引用已失效，可一键清理") {
		t.Fatalf("应显示已移除的占位行与说明：%q", tt.Texts())
	}
	if !tt.HasText("清理已移除的引用") || !tt.HasText("清理引用") {
		t.Errorf("应提供两处清理入口：%q", tt.Texts())
	}

	if err := tt.Click("清理已移除的引用"); err != nil {
		t.Fatalf("点击清理：%v", err)
	}
	p, _ := app.store.ByID(pid)
	if len(p.Servers) != 0 || !tt.HasText("已清理已移除服务器的引用") {
		t.Errorf("清理后不应再有引用：%+v %q", p.Servers, tt.Texts())
	}
}

// TestServerTabEmptyHostDisablesRun 验证目标为空时运行按钮不可用、执行被拒。
func TestServerTabEmptyHostDisablesRun(t *testing.T) {
	remote := &fakeRemote{}
	app, s := testApp(t, config{remote: remote})
	app.AddProject(mkProject(t, "proj"))
	pid := s.Projects()[0].ID
	srv := s.AddServer(domain.Server{Name: "未填目标", Host: ""}) // 外部改动数据才能出现
	s.Update(pid, func(p *domain.Project) {
		p.Servers = []domain.ProjectServer{{ServerID: srv.ID}}
	})
	tt := serverTabView(t, app, pid)

	app.remoteCtl.StateOf(pid).Cmd = "uname -a"
	if err := tt.Click("运行"); err != nil {
		t.Fatalf("点击运行：%v", err)
	}
	if remote.started != 0 {
		t.Errorf("目标为空不应执行，实际启动 %d 次", remote.started)
	}
}

// serverTabDeployApp 构造带假本地/远端/上传执行器的「服务器」页签应用：
// 引用上带完整部署参数，并在项目里建好上传内容目录（dist）。
func serverTabDeployApp(t *testing.T, runner *fakeRunner, remote *fakeRemote, sync *fakeSync,
	cfg config) (*App, string, string) {

	t.Helper()
	cfg.runner, cfg.sync = runner, sync
	app, pid, sid := remoteTestApp(t, remote, cfg)
	app.store.Update(pid, func(p *domain.Project) {
		p.Servers[0].Build = "npm run build"
		p.Servers[0].Source = "dist"
		p.Servers[0].Post = "systemctl --user restart portal"
	})
	p, _ := app.store.ByID(pid)
	if err := os.Mkdir(filepath.Join(p.Path, "dist"), 0o755); err != nil {
		t.Fatal(err)
	}
	return app, pid, sid
}

// TestServerTabDeployBlockAndParams 验证部署区：状态、按钮与参数区的折叠。
func TestServerTabDeployBlockAndParams(t *testing.T) {
	app, pid, _ := serverTabDeployApp(t, &fakeRunner{}, &fakeRemote{}, &fakeSync{}, config{})
	tt := serverTabView(t, app, pid)

	if !tt.HasText("未部署") {
		t.Fatalf("应显示未部署状态：%q", tt.Texts())
	}
	if _, ok := tt.Find("构建命令"); ok {
		t.Fatalf("参数区默认应折叠：%q", tt.Texts())
	}

	if err := tt.Click("部署参数"); err != nil {
		t.Fatalf("展开参数：%v", err)
	}
	for _, want := range []string{"构建命令", "上传内容", "排除规则", "发布后命令", "删除远端多余文件"} {
		if !tt.HasText(want) {
			t.Errorf("展开后应显示 %q：%q", want, tt.Texts())
		}
	}

	if err := tt.Click("部署参数"); err != nil {
		t.Fatalf("折叠参数：%v", err)
	}
	if _, ok := tt.Find("构建命令"); ok {
		t.Errorf("再次点击应收起参数区：%q", tt.Texts())
	}
}

// TestServerTabDeployRunsFromUI 验证从界面一键部署：流水线执行、输出切到部署输出。
func TestServerTabDeployRunsFromUI(t *testing.T) {
	runner := &fakeRunner{lines: []string{"built"}, code: 0}
	remote := &fakeRemote{}
	sync := &fakeSync{lines: []string{"sending incremental file list"}}
	app, pid, sid := serverTabDeployApp(t, runner, remote, sync, config{})
	tt := serverTabView(t, app, pid)

	if err := tt.Click("一键部署"); err != nil {
		t.Fatalf("点击一键部署：%v", err)
	}

	run := deployRunOf(app, pid, sid)
	if run == nil || run.Status != exec.StatusExited || run.Step != remotepkg.StepDone {
		t.Fatalf("部署应完成：%+v", run)
	}
	if runner.started != 1 || len(sync.targets) != 1 || len(remote.cmds) != 3 {
		t.Errorf("四个远端相关阶段都应执行：runner=%d sync=%d remote=%d",
			runner.started, len(sync.targets), len(remote.cmds))
	}
	if got := app.remoteCtl.StateOf(pid).OutView; got != 1 {
		t.Errorf("部署应自动切到部署输出，得到 %d", got)
	}
	for _, want := range []string{"== 构建 ==", "built", "== 上传 ==", "sending incremental file list", "部署成功"} {
		if !tt.HasText(want) {
			t.Errorf("部署输出应显示 %q：%q", want, tt.Texts())
		}
	}
}

// TestServerTabDeployStopsFromUI 验证部署进行中按钮变为停止，点击可中断。
func TestServerTabDeployStopsFromUI(t *testing.T) {
	runner, remote := &fakeRunner{}, &fakeRemote{}
	sync := &fakeSync{hold: true}
	app, pid, _ := serverTabDeployApp(t, runner, remote, sync, config{})
	app.store.Update(pid, func(p *domain.Project) { p.Servers[0].Build, p.Servers[0].Post = "", "" })
	tt := serverTabView(t, app, pid)

	if err := tt.Click("一键部署"); err != nil {
		t.Fatalf("点击一键部署：%v", err)
	}
	if !tt.HasText("部署中：上传…") {
		t.Fatalf("应显示进行中的阶段：%q", tt.Texts())
	}
	if err := tt.Click("停止部署"); err != nil {
		t.Fatalf("点击停止部署：%v", err)
	}
	if sync.stops != 1 {
		t.Errorf("应中断上传，得到 %d 次停止", sync.stops)
	}
	sync.finish(-1, true)
	if !tt.HasText("已停止") {
		t.Errorf("应显示已停止：%q", tt.Texts())
	}
}

// TestServerTabDeployParamsPersist 验证参数区就地编辑落盘（构建命令与排除规则）。
func TestServerTabDeployParamsPersist(t *testing.T) {
	app, pid, _ := serverTabDeployApp(t, &fakeRunner{}, &fakeRemote{}, &fakeSync{}, config{})
	tt := serverTabView(t, app, pid)

	if err := tt.Click("部署参数"); err != nil {
		t.Fatalf("展开参数：%v", err)
	}
	if err := tt.Click("构建命令"); err != nil {
		t.Fatalf("聚焦构建命令：%v", err)
	}
	tt.Type(" make build")
	if err := tt.Click("排除规则"); err != nil {
		t.Fatalf("聚焦排除规则：%v", err)
	}
	tt.Type("node_modules\n*.log")
	// 新版 Tester.Click 要求点击点落在控件自身：字段标签框覆盖整行、中心点不落在
	// 复选框上会被判为「不是输入目标」，这里直接点复选框自己的说明文字。
	if err := tt.Click("不可逆：会删掉远端目录里不在本地内容中的文件"); err != nil {
		t.Fatalf("点击删除开关：%v", err)
	}

	p, _ := app.store.ByID(pid)
	if got := p.Servers[0].Build; !strings.Contains(got, "make build") {
		t.Errorf("构建命令未落盘：%q", got)
	}
	want := []string{"node_modules", "*.log"}
	if got := p.Servers[0].Excludes; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("排除规则未按行解析落盘：%q", got)
	}
	if !p.Servers[0].DeleteExtraneous {
		t.Error("删除开关应落盘")
	}
}

// TestServerTabDeployParamsInputVisible 防回归：三个单行输入框必须有可见宽度。
// 做法是点击字段标签右侧 60pt（输入框左段应覆盖的区域）后输入并逐项断言——
// 修复前 Field 内的 Grow(1) 会让宽度塌陷为 0，该处没有输入框，输入不会落进字段。
func TestServerTabDeployParamsInputVisible(t *testing.T) {
	app, pid, _ := serverTabDeployApp(t, &fakeRunner{}, &fakeRemote{}, &fakeSync{}, config{})
	tt := serverTabView(t, app, pid)

	if err := tt.Click("部署参数"); err != nil {
		t.Fatalf("展开参数：%v", err)
	}

	for _, tc := range []struct {
		label string // 字段标签，用于定位其右侧的输入框区域
		text  string // 键入内容，落盘后据此断言
		read  func(p *domain.Project) string
	}{
		{"构建命令", "make-visible", func(p *domain.Project) string { return p.Servers[0].Build }},
		{"上传内容", "dist-visible", func(p *domain.Project) string { return p.Servers[0].Source }},
		{"发布后命令", "restart-visible", func(p *domain.Project) string { return p.Servers[0].Post }},
	} {
		r, ok := tt.Find(tc.label)
		if !ok {
			t.Fatalf("找不到字段标签 %q", tc.label)
		}
		tt.ClickAt(r.X+r.W+60, r.Y+r.H/2)
		tt.Type(tc.text)
		p, _ := app.store.ByID(pid)
		if got := tc.read(p); !strings.Contains(got, tc.text) {
			t.Errorf("%q 右侧的输入框不可见或未接收输入：落盘值 %q", tc.label, got)
		}
	}
}

// TestServerTabRemoveRefConfirm 验证带部署配置的引用在移除前先二次确认（取消不删）。
func TestServerTabRemoveRefConfirm(t *testing.T) {
	app, pid, _ := serverTabDeployApp(t, &fakeRunner{}, &fakeRemote{}, &fakeSync{}, config{})
	confirmed := false
	app.confirm = func(string, string) bool { return confirmed }
	tt := serverTabView(t, app, pid)

	if err := tt.Click("更多远端操作"); err != nil {
		t.Fatalf("打开远端操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("移除引用"); err != nil {
		t.Fatalf("点击移除引用：%v", err)
	}
	p, _ := app.store.ByID(pid)
	if len(p.Servers) != 1 {
		t.Fatalf("取消确认后引用应保留：%+v", p.Servers)
	}
	confirmed = true
	if err := tt.Click("更多远端操作"); err != nil {
		t.Fatalf("再次打开远端操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("移除引用"); err != nil {
		t.Fatalf("再次点击移除引用：%v", err)
	}
	if len(p.Servers) != 0 {
		t.Errorf("确认后引用应被移除：%+v", p.Servers)
	}
}

// TestServerTabDeploySwitchOutput 验证输出区在命令输出与部署输出间切换。
func TestServerTabDeploySwitchOutput(t *testing.T) {
	app, pid, _ := serverTabDeployApp(t, &fakeRunner{}, &fakeRemote{}, &fakeSync{}, config{})
	tt := serverTabView(t, app, pid)

	if !tt.HasText("还没有运行过，点「运行」开始") {
		t.Fatalf("默认应显示命令输出：%q", tt.Texts())
	}
	if err := tt.Click("部署输出"); err != nil {
		t.Fatalf("切到部署输出：%v", err)
	}
	if got := app.remoteCtl.StateOf(pid).OutView; got != 1 {
		t.Errorf("应切到部署输出，得到 %d", got)
	}
	if !tt.HasText("还没有部署过，点「一键部署」开始") {
		t.Errorf("应显示部署输出空态：%q", tt.Texts())
	}
	if err := tt.Click("命令输出"); err != nil {
		t.Fatalf("切回命令输出：%v", err)
	}
	if got := app.remoteCtl.StateOf(pid).OutView; got != 0 {
		t.Errorf("应切回命令输出，得到 %d", got)
	}
}

// TestServerTabToolbarActions 验证信息条的连接徽章、测试连接与在终端中打开。
func TestServerTabToolbarActions(t *testing.T) {
	remote := &fakeRemote{lines: []string{"portal-ok"}}
	term := &fakeSSHTerminal{}
	app, pid, sid := serverTabApp(t, remote, config{sshTerminal: term})
	tt := serverTabView(t, app, pid)

	if !tt.HasText("未测试") {
		t.Fatalf("信息条应有未测试徽章：%q", tt.Texts())
	}
	if err := tt.Click("测试连接"); err != nil {
		t.Fatalf("点击测试连接：%v", err)
	}
	if got := app.serverCtl.TestOf(sid); got == nil || got.Err != "" {
		t.Errorf("测试连接应成功：%+v", got)
	}
	if !tt.HasText("连接正常 · ") {
		t.Errorf("信息条徽章应显示连接正常：%q", tt.Texts())
	}
	if err := tt.Click("在终端中打开"); err != nil {
		t.Fatalf("点击在终端中打开：%v", err)
	}
	if len(term.calls) != 1 || term.calls[0].Host != "dev-box" {
		t.Errorf("应把目标交给终端打开器：%+v", term.calls)
	}
}

// TestServerTabSectionHeads 验证「远端命令」「部署」两小节的标题与紧贴其右的状态，
// 以及输出区的标题行。
func TestServerTabSectionHeads(t *testing.T) {
	remote := &fakeRemote{}
	app, pid, _ := serverTabApp(t, remote, config{})
	tt := serverTabView(t, app, pid)

	for _, want := range []string{"远端命令", "未运行", "部署", "未部署", "输出", "命令输出", "部署输出"} {
		if !tt.HasText(want) {
			t.Fatalf("应显示 %q：%q", want, tt.Texts())
		}
	}
	assertSameRow(t, tt, "部署", "未部署")
	assertSameRow(t, tt, "输出", "命令输出")
	// 列表行在空闲时不显示状态（去噪），「未运行」只应剩小节标题行这一处。
	title, ok := tt.Find("远端命令")
	if !ok || title.X < 480 {
		t.Fatalf("「远端命令」标题应在右侧详情栏：%+v", title)
	}
	if got := countText(tt, "未运行"); got != 1 {
		t.Errorf("空闲时「未运行」应只出现在小节标题行，得到 %d：%q", got, tt.Texts())
	}

	// 运行后状态仍在「远端命令」小节（耗时随机器而变，这里只断言状态文案在场）
	app.remoteCtl.StateOf(pid).Cmd = "uname -a"
	if err := tt.Click("运行"); err != nil {
		t.Fatalf("点击运行：%v", err)
	}
	if !tt.HasText("退出 0") {
		t.Errorf("运行后应显示退出状态：%q", tt.Texts())
	}
}

// countText 返回最后一帧里文本恰为 s 的节点数（同一文案可能在多处出现）。
func countText(tt *ui.Tester, s string) int {
	n := 0
	for _, text := range tt.Texts() {
		if text == s {
			n++
		}
	}
	return n
}

// assertSameRow 断言 right 与 left 在同一行且位于其右侧（标题行紧贴状态的写法）。
func assertSameRow(t *testing.T, tt *ui.Tester, left, right string) {
	t.Helper()
	lr, ok := tt.Find(left)
	if !ok {
		t.Fatalf("找不到 %q：%q", left, tt.Texts())
	}
	rr, ok := tt.Find(right)
	if !ok {
		t.Fatalf("找不到 %q：%q", right, tt.Texts())
	}
	if rr.X < lr.X+lr.W {
		t.Errorf("%q 应在 %q 右侧：%+v %+v", right, left, rr, lr)
	}
	if rr.Y+rr.H <= lr.Y || rr.Y >= lr.Y+lr.H {
		t.Errorf("%q 应与 %q 同行：%+v %+v", right, left, rr, lr)
	}
}
