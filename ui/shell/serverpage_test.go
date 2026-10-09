package shell

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"portal/store"
)

// serverView 打开全局服务器页并返回无窗口测试器。
func serverView(t *testing.T, app *App, id string) *ui.Tester {
	t.Helper()
	app.router.Push(serverRoute(id))
	return ui.NewTester(app.View, 1100, 720)
}

// TestSidebarShowsServers 验证侧边栏的「服务器」分区渲染全局库与新建入口，且可点入。
func TestSidebarShowsServers(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(store.Server{Name: "生产 web 1", Host: "dev-box"})
	tt := ui.NewTester(app.View, 1100, 720)

	for _, want := range []string{"服务器", "生产 web 1", "＋ 新建服务器"} {
		if !tt.HasText(want) {
			t.Errorf("侧边栏应显示 %q：%q", want, tt.Texts())
		}
	}
	if err := tt.Click("生产 web 1"); err != nil {
		t.Fatalf("点击服务器项：%v", err)
	}
	if got := app.router.Path(); got != serverRoute(srv.ID) {
		t.Errorf("应进入服务器页 %q，得到 %q", serverRoute(srv.ID), got)
	}
}

// TestServerPageCreate 验证新建服务器：填写表单、保存并跳到该服务器页。
func TestServerPageCreate(t *testing.T) {
	app, s := testApp(t, config{})
	tt := serverView(t, app, "new")

	if !tt.HasText("新建服务器") || !tt.HasText("保存") {
		t.Fatalf("新建页应有表单：%q", tt.Texts())
	}
	if _, ok := tt.Find("删除服务器"); ok {
		t.Error("新建时不显示删除按钮")
	}

	// 点输入框自身的无障碍标签聚焦（「目标」一行有三个输入框，字段标签不指向具体控件）。
	if err := tt.Click("服务器名称"); err != nil {
		t.Fatalf("聚焦名称：%v", err)
	}
	tt.Type("测试机")
	if err := tt.Click("服务器目标"); err != nil {
		t.Fatalf("聚焦目标：%v", err)
	}
	tt.Type("dev-box")
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}

	if len(s.Servers()) != 1 {
		t.Fatalf("应保存 1 台服务器：%+v", s.Servers())
	}
	got := s.Servers()[0]
	if got.Name != "测试机" || got.Host != "dev-box" {
		t.Errorf("服务器字段不符：%+v", got)
	}
	if want := serverRoute(got.ID); app.router.Path() != want {
		t.Errorf("保存后应跳到 %q，得到 %q", want, app.router.Path())
	}
	if !tt.HasText("已保存服务器：测试机") {
		t.Errorf("保存后应提示：%q", tt.Texts())
	}
}

// TestServerPageCreateValidation 验证目标不能为空与端口必须合法。
func TestServerPageCreateValidation(t *testing.T) {
	app, s := testApp(t, config{})
	tt := serverView(t, app, "new")

	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	if len(s.Servers()) != 0 || !tt.HasText("目标不能为空") {
		t.Errorf("空目标应被拒绝并提示：%+v %q", s.Servers(), tt.Texts())
	}

	app.serverDraftFor("new").Host = "dev-box"
	app.serverDraftFor("new").Port = "abc"
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	if len(s.Servers()) != 0 || !tt.HasText("端口需为 1-65535 的数字") {
		t.Errorf("非法端口应被拒绝并提示：%+v %q", s.Servers(), tt.Texts())
	}
}

// TestServerPageEditCancelAndDelete 验证编辑保存、取消回退与删除（含引用提示）。
func TestServerPageEditCancelAndDelete(t *testing.T) {
	var messages []string
	app, s := testApp(t, config{confirm: func(title, message string) bool {
		messages = append(messages, message)
		return true
	}})
	app.AddProject(mkProject(t, "被引用的项目"))
	pid := s.Projects()[0].ID

	srv := s.AddServer(store.Server{Name: "生产 web 1", Host: "dev-box", Dir: "~/apps"})
	sid := srv.ID
	app.store.Update(pid, func(p *store.Project) {
		p.Servers = []store.ProjectServer{{ServerID: sid, Dir: "/srv/app"}}
	})
	tt := serverView(t, app, sid)

	if !tt.HasText("被引用") || !tt.HasText("被引用的项目（/srv/app）") {
		t.Fatalf("应显示被引用项目与目录：%q", tt.Texts())
	}
	if !tt.HasText("未测试") {
		t.Errorf("未测试时应显示「未测试」：%q", tt.Texts())
	}

	// 编辑保存
	app.serverDraftFor(sid).Host = "dev-box-2"
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	if got, _ := s.ServerByID(sid); got.Host != "dev-box-2" {
		t.Errorf("保存后目标应为 dev-box-2，得到 %q", got.Host)
	}

	// 取消：草稿被丢弃并按已存数据重新装载
	app.serverDraftFor(sid).Host = "会被丢弃"
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消：%v", err)
	}
	if got := app.serverDraftFor(sid).Host; got != "dev-box-2" {
		t.Errorf("取消后草稿应恢复已存值，得到 %q", got)
	}

	// 删除：确认框提示引用数，删除后引用被清理并回到欢迎页
	if err := tt.Click("删除服务器"); err != nil {
		t.Fatalf("点击删除：%v", err)
	}
	if len(messages) != 1 || !strings.Contains(messages[0], "1 个项目正在引用") {
		t.Errorf("确认框应提示引用数，得到 %q", messages)
	}
	if len(s.Servers()) != 0 {
		t.Errorf("删除后不应再有服务器：%+v", s.Servers())
	}
	proj, _ := s.ByID(pid)
	if len(proj.Servers) != 0 {
		t.Errorf("删除后项目引用应被清理：%+v", proj.Servers)
	}
	if app.router.Path() != pathWelcome {
		t.Errorf("删除后应回到欢迎页，得到 %q", app.router.Path())
	}
}

// TestServerPageDeleteCancel 验证取消删除时不删除服务器。
func TestServerPageDeleteCancel(t *testing.T) {
	app, s := testApp(t, config{confirm: func(string, string) bool { return false }})
	srv := s.AddServer(store.Server{Name: "保留", Host: "dev-box"})
	tt := serverView(t, app, srv.ID)

	if err := tt.Click("删除服务器"); err != nil {
		t.Fatalf("点击删除：%v", err)
	}
	if len(s.Servers()) != 1 {
		t.Errorf("取消确认后不应删除服务器：%+v", s.Servers())
	}
}

// TestServerPageTestConnection 验证「测试连接」显示耗时与失败原因。
func TestServerPageTestConnection(t *testing.T) {
	remote := &fakeRemote{lines: []string{"portal-ok"}}
	app, s := testApp(t, config{remote: remote})
	srv := s.AddServer(store.Server{Name: "可达", Host: "dev-box"})
	tt := serverView(t, app, srv.ID)

	if err := tt.Click("测试连接"); err != nil {
		t.Fatalf("点击测试连接：%v", err)
	}
	if got := app.remoteTests[srv.ID]; got == nil || got.err != "" {
		t.Fatalf("测试结果应成功：%+v", got)
	}
	if !tt.HasText("最近一次测试：") || !tt.HasText("耗时") {
		t.Errorf("应显示最近一次测试与耗时：%q", tt.Texts())
	}

	// 失败：显示可读原因
	remote2 := &fakeRemote{code: 255}
	app2, s2 := testApp(t, config{remote: remote2})
	srv2 := s2.AddServer(store.Server{Name: "不可达", Host: "bad-host"})
	tt2 := serverView(t, app2, srv2.ID)
	if err := tt2.Click("测试连接"); err != nil {
		t.Fatalf("点击测试连接：%v", err)
	}
	if !tt2.HasText("失败：退出码 255") {
		t.Errorf("失败应显示原因：%q", tt2.Texts())
	}
}

// TestServerPageOpenTerminal 验证「在终端中打开」把目标交给终端打开器。
func TestServerPageOpenTerminal(t *testing.T) {
	term := &fakeSSHTerminal{}
	app, s := testApp(t, config{sshTerminal: term})
	srv := s.AddServer(store.Server{Name: "调试机", Host: "10.0.0.8", Port: 2222, User: "deploy"})
	tt := serverView(t, app, srv.ID)

	if err := tt.Click("在终端中打开"); err != nil {
		t.Fatalf("点击在终端中打开：%v", err)
	}
	if len(term.calls) != 1 {
		t.Fatalf("应打开一次终端，得到 %d", len(term.calls))
	}
	if got := term.calls[0]; got.Host != "10.0.0.8" || got.Port != 2222 || got.User != "deploy" {
		t.Errorf("打开的目标不符：%+v", got)
	}
}

// TestServerPageMissing 验证路由指向已删除的服务器时显示不存在页。
func TestServerPageMissing(t *testing.T) {
	app, _ := testApp(t, config{})
	app.router.Push(serverRoute("不存在"))
	tt := ui.NewTester(app.View, 1100, 720)

	if !tt.HasText("服务器不存在或已被移除") {
		t.Errorf("应显示服务器不存在页：%q", tt.Texts())
	}
}
