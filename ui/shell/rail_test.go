package shell

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"portal/internal/storage"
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
	srv := s.AddServer(storage.Server{Name: "生产 web 1", Host: "dev-box"})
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
	if !tt.HasText("还没有服务器") {
		t.Errorf("空态应给出提示：%q", tt.Texts())
	}
}

// TestModuleRailRemembersPath 验证模块记忆：模块内换页后切走再切回，回到上次的页面。
func TestModuleRailRemembersPath(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "proj"))
	pid := s.Projects()[0].ID
	first := s.AddServer(storage.Server{Name: "生产 web 1", Host: "dev-box"})
	second := s.AddServer(storage.Server{Name: "测试机 2", Host: "10.0.0.8"})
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
	srv := s.AddServer(storage.Server{Name: "生产 web 1", Host: "dev-box"})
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

// TestServerSidebarCard 验证列表卡片：名称一行、IP 与状态在下一行；
// IP 为空时只显示状态。
func TestServerSidebarCard(t *testing.T) {
	app, s := testApp(t, config{})
	s.AddServer(storage.Server{
		Name: "生产 web 1", Host: "8.140.53.83", Status: storage.ServerStatusMaintenance,
	})
	s.AddServer(storage.Server{Name: "无地址", Status: storage.ServerStatusStopped}) // 外部改动数据才能出现
	tt := railView(t, app)

	if err := tt.Click("切换到服务器"); err != nil {
		t.Fatalf("切换到服务器：%v", err)
	}
	// 内容区回到 Welcome，避免页面文本干扰侧栏断言（模块粘住在服务器）
	app.router.Replace(pathWelcome)
	tt.Frame()

	name, ok := tt.Find("生产 web 1")
	if !ok {
		t.Fatalf("找不到卡片名称：%q", tt.Texts())
	}
	ip, ok := tt.Find("8.140.53.83")
	if !ok {
		t.Fatalf("卡片应显示 IP：%q", tt.Texts())
	}
	if ip.Y <= name.Y {
		t.Errorf("IP 应在名称下方：name=%+v ip=%+v", name, ip)
	}
	assertSameRow(t, tt, "8.140.53.83", "维护中")
	if !tt.HasText("维护中") || !tt.HasText("已停止") {
		t.Errorf("卡片应显示状态：%q", tt.Texts())
	}
	if got := countText(tt, "无地址"); got != 1 {
		t.Errorf("Host 为空时不应额外渲染 IP 文本，得到 %d 次：%q", got, tt.Texts())
	}
}

// TestServerSidebarGroupsByCompany 验证按公司分组：公司名排序、「未填公司」最后；搜索时平铺。
func TestServerSidebarGroupsByCompany(t *testing.T) {
	app, s := testApp(t, config{})
	s.AddServer(storage.Server{Name: "front-1", Host: "10.0.0.1", Company: "跃莱"})
	s.AddServer(storage.Server{Name: "api-2", Host: "10.0.0.2", Company: "宸阳"})
	s.AddServer(storage.Server{Name: "spare", Host: "10.0.0.3"})
	tt := railView(t, app)

	if err := tt.Click("切换到服务器"); err != nil {
		t.Fatalf("切换到服务器：%v", err)
	}
	app.router.Replace(pathWelcome)
	tt.Frame()

	for _, want := range []string{"宸阳", "跃莱", "未填公司", "front-1", "api-2", "spare"} {
		if !tt.HasText(want) {
			t.Fatalf("应显示分组与条目 %q：%q", want, tt.Texts())
		}
	}
	chenyang, ok1 := tt.Find("宸阳")
	yuelai, ok2 := tt.Find("跃莱")
	none, ok3 := tt.Find("未填公司")
	if !ok1 || !ok2 || !ok3 {
		t.Fatalf("找不到分组标题：%q", tt.Texts())
	}
	if !(chenyang.Y < yuelai.Y && yuelai.Y < none.Y) {
		t.Errorf("分组应按公司名排序、未填公司在最后：%+v %+v %+v", chenyang, yuelai, none)
	}

	// 搜索时平铺为「搜索结果」，不再按公司分组
	app.serverQuery = "api"
	tt.Frame()
	if !tt.HasText("搜索结果") || !tt.HasText("api-2") {
		t.Fatalf("搜索时应平铺结果：%q", tt.Texts())
	}
	for _, absent := range []string{"未填公司", "宸阳", "跃莱", "front-1", "spare"} {
		if tt.HasText(absent) {
			t.Errorf("搜索结果里不应出现 %q：%q", absent, tt.Texts())
		}
	}
}

// TestServerSidebarSearch 验证服务器侧栏搜索：按名称 / IP / 公司 / 厂商 / 标签过滤，
// 无结果有可读占位。
func TestServerSidebarSearch(t *testing.T) {
	app, s := testApp(t, config{})
	s.AddServer(storage.Server{
		Name: "生产 web 1", Host: "dev-box", Vendor: "阿里云", Region: "华东1（杭州）",
		Company: "宸阳", Tags: []string{"生产", "核心"},
	})
	s.AddServer(storage.Server{Name: "测试机 2", Host: "10.0.0.8", Vendor: "腾讯云", Company: "跃莱"})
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

// TestServerSidebarCreate 验证服务器侧栏底部「新建服务器」进入新建页。
func TestServerSidebarCreate(t *testing.T) {
	app, s := testApp(t, config{})
	s.AddServer(storage.Server{Name: "生产 web 1", Host: "dev-box"})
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

// serverMenuView 进入服务器模块并返回无窗口测试器（侧栏列出服务器卡片）。
func serverMenuView(t *testing.T, app *App) *ui.Tester {
	t.Helper()
	tt := railView(t, app)
	if err := tt.Click("切换到服务器"); err != nil {
		t.Fatalf("切换到服务器：%v", err)
	}
	return tt
}

// TestServerMenuPanelGroup 验证右键菜单把「打开面板 / 复制账号 / 复制密码」归为一组：
// 三者排在连接动作之后、置顶之前，且复制账号与复制密码都可直接用。
func TestServerMenuPanelGroup(t *testing.T) {
	secrets := &fakeSecrets{}
	opener := &fakeOpener{}
	app, s := testApp(t, config{secrets: secrets, opener: opener})
	srv := s.AddServer(storage.Server{Name: "生产机", Host: "dev-box", Panels: []storage.Panel{
		{ID: "p1", Kind: storage.PanelKindBT, URL: "1.2.3.4:8888/abc", Account: "admin"},
	}})
	secrets.seed(storage.PanelSecretRef(srv.ID, "p1"), "panel-pwd")
	tt := serverMenuView(t, app)

	if err := tt.RightClick("生产机"); err != nil {
		t.Fatalf("右键服务器：%v", err)
	}
	want := []string{
		"测试连接", "在终端中打开", "-",
		"打开面板", "复制账号", "复制密码", "-",
		"置顶", "-", "删除服务器",
	}
	if got := tt.Menu(); !slices.Equal(got, want) {
		t.Fatalf("菜单分组不符：\n得到 %q\n期望 %q", got, want)
	}

	if err := tt.ChooseMenuItem("复制账号"); err != nil {
		t.Fatalf("复制账号：%v", err)
	}
	if got := tt.Clipboard(); got != "admin" {
		t.Errorf("剪贴板应为账号 admin，得到 %q", got)
	}
	if !tt.HasText("宝塔面板的账号已复制到剪贴板") {
		t.Errorf("应提示账号已复制：%q", tt.Texts())
	}

	if err := tt.RightClick("生产机"); err != nil {
		t.Fatalf("右键服务器：%v", err)
	}
	if err := tt.ChooseMenuItem("复制密码"); err != nil {
		t.Fatalf("复制密码：%v", err)
	}
	if got := app.clipboardText(); got != "panel-pwd" {
		t.Errorf("剪贴板应为面板密码，得到 %q", got)
	}

	if err := tt.RightClick("生产机"); err != nil {
		t.Fatalf("右键服务器：%v", err)
	}
	if err := tt.ChooseMenuItem("打开面板"); err != nil {
		t.Fatalf("打开面板：%v", err)
	}
	if want := "url:http://1.2.3.4:8888/abc"; !slices.Contains(opener.calls, want) {
		t.Errorf("打开调用为 %q，期望含 %q", opener.calls, want)
	}
}

// TestServerMenuPanelGroupMultiple 验证多面板时三个动作各自展开子菜单，
// 逐面板按可用性禁用（缺地址 / 缺账号 / 没有密码）。
func TestServerMenuPanelGroupMultiple(t *testing.T) {
	secrets := &fakeSecrets{}
	app, s := testApp(t, config{secrets: secrets})
	srv := s.AddServer(storage.Server{Name: "生产机", Host: "dev-box", Panels: []storage.Panel{
		{ID: "p1", Kind: storage.PanelKindBT, URL: "https://1.2.3.4:8888/abc", Account: "admin"},
		{ID: "p2", Kind: storage.PanelKind1Panel},
	}})
	secrets.seed(storage.PanelSecretRef(srv.ID, "p1"), "panel-pwd")
	tt := serverMenuView(t, app)

	if err := tt.RightClick("生产机"); err != nil {
		t.Fatalf("右键服务器：%v", err)
	}
	for _, label := range []string{"打开面板", "复制账号", "复制密码"} {
		if !slices.Contains(tt.Menu(), label) {
			t.Errorf("多面板时 %q 应作为子菜单出现：%q", label, tt.Menu())
		}
	}

	// 第一个面板可用：复制账号可从子菜单找到并执行。
	if err := tt.ChooseMenuItem("复制账号", "宝塔面板"); err != nil {
		t.Fatalf("复制账号（宝塔面板）：%v", err)
	}
	if got := tt.Clipboard(); got != "admin" {
		t.Errorf("剪贴板应为账号 admin，得到 %q", got)
	}

	// 第二个面板缺账号：子菜单项禁用。
	if err := tt.RightClick("生产机"); err != nil {
		t.Fatalf("右键服务器：%v", err)
	}
	if err := tt.ChooseMenuItem("复制账号", "1Panel"); err == nil {
		t.Error("缺账号的面板不应能复制账号")
	}

	// 第二个面板也没有密码：复制密码项同样禁用。
	if err := tt.RightClick("生产机"); err != nil {
		t.Fatalf("右键服务器：%v", err)
	}
	if err := tt.ChooseMenuItem("复制密码", "1Panel"); err == nil {
		t.Error("没有密码的面板不应能复制密码")
	}
}

// TestServerMenuNoPanels 验证没有面板时只保留禁用的「打开面板」提示，不出现复制项。
func TestServerMenuNoPanels(t *testing.T) {
	app, s := testApp(t, config{})
	s.AddServer(storage.Server{Name: "生产机", Host: "dev-box"})
	tt := serverMenuView(t, app)

	if err := tt.RightClick("生产机"); err != nil {
		t.Fatalf("右键服务器：%v", err)
	}
	want := []string{"测试连接", "在终端中打开", "-", "打开面板", "-", "置顶", "-", "删除服务器"}
	if got := tt.Menu(); !slices.Equal(got, want) {
		t.Fatalf("没有面板时菜单不符：\n得到 %q\n期望 %q", got, want)
	}
	if err := tt.ChooseMenuItem("打开面板"); err == nil {
		t.Error("没有面板时「打开面板」应禁用")
	}
}
