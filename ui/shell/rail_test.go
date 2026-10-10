package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"portal/store"
)

// railView 打开窗口并返回无窗口测试器（启动模块由恢复的路由决定）。
func railView(t *testing.T, app *App) *ui.Tester {
	t.Helper()
	return ui.NewTester(app.View, 1100, 720)
}

// TestModuleRailProjectsDefault 验证默认在项目模块：图标栏两项在场，侧栏是项目列表。
func TestModuleRailProjectsDefault(t *testing.T) {
	app, _ := testApp(t, config{})
	tt := railView(t, app)

	for _, want := range []string{"切换到项目", "切换到服务器", "搜索项目"} {
		if !tt.HasText(want) {
			t.Errorf("应显示 %q：%q", want, tt.Texts())
		}
	}
	if tt.HasText("搜索服务器") {
		t.Errorf("默认模块不应显示服务器侧栏：%q", tt.Texts())
	}
	if got := app.currentModule(); got != moduleProjects {
		t.Errorf("默认模块应为 %q，得到 %q", moduleProjects, got)
	}
}

// TestModuleRailSwitch 验证切换模块：落到服务器页、侧栏换内容，切回项目回到原页面。
func TestModuleRailSwitch(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "proj"))
	pid := s.Projects()[0].ID
	srv := s.AddServer(store.Server{Name: "生产 web 1", Host: "dev-box"})
	tt := railView(t, app)

	projectPath := projectRoute(pid, tabNames[0])
	if got := app.router.Path(); got != projectPath {
		t.Fatalf("启动应恢复项目页 %q，得到 %q", projectPath, got)
	}

	if err := tt.Click("切换到服务器"); err != nil {
		t.Fatalf("切换到服务器：%v", err)
	}
	if got, want := app.router.Path(), serverRoute(srv.ID); got != want {
		t.Fatalf("应落在第一台服务器页 %q，得到 %q", want, got)
	}
	if !tt.HasText("搜索服务器") || tt.HasText("搜索项目") {
		t.Errorf("侧栏应换成服务器列表：%q", tt.Texts())
	}

	if err := tt.Click("切换到项目"); err != nil {
		t.Fatalf("切换回项目：%v", err)
	}
	if got := app.router.Path(); got != projectPath {
		t.Errorf("切回项目应回到 %q，得到 %q", projectPath, got)
	}
	if !tt.HasText("搜索项目") || tt.HasText("搜索服务器") {
		t.Errorf("侧栏应换回项目列表：%q", tt.Texts())
	}
}

// TestModuleRailServersEmpty 验证没有服务器时切到服务器模块落在新建页，侧栏给出空态。
func TestModuleRailServersEmpty(t *testing.T) {
	app, _ := testApp(t, config{})
	tt := railView(t, app)

	if err := tt.Click("切换到服务器"); err != nil {
		t.Fatalf("切换到服务器：%v", err)
	}
	if got := app.router.Path(); got != serverNewRoute {
		t.Errorf("应落在新建服务器页 %q，得到 %q", serverNewRoute, got)
	}
	if !tt.HasText("还没有服务器，点下方新建") {
		t.Errorf("空态应给出提示：%q", tt.Texts())
	}
}

// TestModuleRailRemembersPath 验证模块记忆：模块内换页后切走再切回，回到上次的页面。
func TestModuleRailRemembersPath(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "proj"))
	pid := s.Projects()[0].ID
	first := s.AddServer(store.Server{Name: "生产 web 1", Host: "dev-box"})
	second := s.AddServer(store.Server{Name: "测试机 2", Host: "10.0.0.8"})
	tt := railView(t, app)

	if err := tt.Click("切换到服务器"); err != nil {
		t.Fatalf("切换到服务器：%v", err)
	}
	if got := app.router.Path(); got != serverRoute(first.ID) {
		t.Fatalf("应落在第一台服务器，得到 %q", got)
	}
	// 模块内换到第二台：记忆随路由更新
	if err := tt.Click("测试机 2"); err != nil {
		t.Fatalf("点击第二台服务器：%v", err)
	}
	if got := app.router.Path(); got != serverRoute(second.ID) {
		t.Fatalf("应进入第二台服务器，得到 %q", got)
	}
	if err := tt.Click("切换到项目"); err != nil {
		t.Fatalf("切换回项目：%v", err)
	}
	if got := app.router.Path(); got != projectRoute(pid, tabNames[0]) {
		t.Errorf("应回到项目页，得到 %q", got)
	}
	if err := tt.Click("切换到服务器"); err != nil {
		t.Fatalf("再次切到服务器：%v", err)
	}
	if got := app.router.Path(); got != serverRoute(second.ID) {
		t.Errorf("应回到上次的服务器页 %q，得到 %q", serverRoute(second.ID), got)
	}
}

// TestModuleRailFollowsRoute 验证模块跟随路由：直接进入服务器页时自动切到服务器模块。
func TestModuleRailFollowsRoute(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(store.Server{Name: "生产 web 1", Host: "dev-box"})
	tt := railView(t, app)

	app.router.Push(serverRoute(srv.ID))
	tt.Frame()
	if got := app.currentModule(); got != moduleServers {
		t.Errorf("当前模块应跟随路由为 %q，得到 %q", moduleServers, got)
	}
	if !tt.HasText("搜索服务器") || tt.HasText("搜索项目") {
		t.Errorf("侧栏应切到服务器列表：%q", tt.Texts())
	}
}

// TestServerSidebarShowsIP 验证服务器列表项显示 IP（Host 为空时不显示）。
func TestServerSidebarShowsIP(t *testing.T) {
	app, s := testApp(t, config{})
	s.AddServer(store.Server{Name: "生产 web 1", Host: "8.140.53.83"})
	s.AddServer(store.Server{Name: "别名机", Host: "dev-box"})
	s.AddServer(store.Server{Name: "未填地址"}) // 外部改动数据才能出现
	tt := railView(t, app)

	if err := tt.Click("切换到服务器"); err != nil {
		t.Fatalf("切换到服务器：%v", err)
	}
	// 内容区回到 Welcome，避免页面文本干扰侧栏断言（模块粘住在服务器）
	app.router.Replace(pathWelcome)
	tt.Frame()

	for _, want := range []string{"8.140.53.83", "dev-box", "未填地址"} {
		if !tt.HasText(want) {
			t.Errorf("列表应显示 %q：%q", want, tt.Texts())
		}
	}
	if got := countText(tt, "未填地址"); got != 1 {
		t.Errorf("Host 为空时不应额外渲染 IP 文本，得到 %d 次：%q", got, tt.Texts())
	}
}

// TestServerSidebarSearch 验证服务器侧栏搜索：按名称 / IP / 公司 / 厂商 / 标签过滤，
// 无结果有可读占位。
func TestServerSidebarSearch(t *testing.T) {
	app, s := testApp(t, config{})
	s.AddServer(store.Server{
		Name: "生产 web 1", Host: "dev-box", Vendor: "阿里云", Region: "华东1（杭州）",
		Company: "宸阳", Tags: []string{"生产", "核心"},
	})
	s.AddServer(store.Server{Name: "测试机 2", Host: "10.0.0.8", Vendor: "腾讯云", Company: "跃莱"})
	tt := railView(t, app)

	if err := tt.Click("切换到服务器"); err != nil {
		t.Fatalf("切换到服务器：%v", err)
	}
	// 内容区回到 Welcome，避免页面文本干扰侧栏断言（模块粘住在服务器）
	app.router.Replace(pathWelcome)
	tt.Frame()
	for _, want := range []string{"生产 web 1", "测试机 2"} {
		if !tt.HasText(want) {
			t.Fatalf("侧栏应列出 %q：%q", want, tt.Texts())
		}
	}

	// 按名称过滤（走输入框）
	if err := tt.Click("搜索服务器"); err != nil {
		t.Fatalf("聚焦搜索：%v", err)
	}
	tt.Type("web")
	if !tt.HasText("生产 web 1") || tt.HasText("测试机 2") {
		t.Fatalf("按名称过滤不符：%q", tt.Texts())
	}

	// 其余字段：IP / 厂商 / 公司 / 标签
	for _, tc := range []struct{ query, want, other string }{
		{"10.0.0", "测试机 2", "生产 web 1"},
		{"阿里云", "生产 web 1", "测试机 2"},
		{"宸阳", "生产 web 1", "测试机 2"},
		{"跃莱", "测试机 2", "生产 web 1"},
		{"核心", "生产 web 1", "测试机 2"},
	} {
		app.serverQuery = tc.query
		tt.Frame()
		if !tt.HasText(tc.want) || tt.HasText(tc.other) {
			t.Errorf("搜索 %q 应只命中 %q：%q", tc.query, tc.want, tt.Texts())
		}
	}

	// 无结果给占位
	app.serverQuery = "不存在的机器"
	tt.Frame()
	if !tt.HasText("没有匹配的服务器") {
		t.Errorf("无结果应给占位：%q", tt.Texts())
	}
}

// TestServerSidebarCreate 验证服务器侧栏底部「＋ 新建服务器」进入新建页。
func TestServerSidebarCreate(t *testing.T) {
	app, s := testApp(t, config{})
	s.AddServer(store.Server{Name: "生产 web 1", Host: "dev-box"})
	tt := railView(t, app)

	if err := tt.Click("切换到服务器"); err != nil {
		t.Fatalf("切换到服务器：%v", err)
	}
	if err := tt.Click("新建服务器"); err != nil {
		t.Fatalf("点击新建服务器：%v", err)
	}
	if got := app.router.Path(); got != serverNewRoute {
		t.Errorf("应进入新建页 %q，得到 %q", serverNewRoute, got)
	}
	if !tt.HasText("新建服务器") {
		t.Errorf("应显示新建页面：%q", tt.Texts())
	}
}
