package shell

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"portal/store"
)

// accountsTestApp 构造带一个项目（与可选账号）的应用，并停在账号页签。
func accountsTestApp(t *testing.T, accounts ...store.Account) (*App, string) {
	t.Helper()
	app, s := testApp(t, config{})
	p, err := s.Add(mkProject(t, "demo"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	if len(accounts) > 0 {
		s.Update(p.ID, func(p *store.Project) { p.Accounts = accounts })
	}
	app.router.Push(projectRoute(p.ID, tabNames[accountTabIndex]))
	return app, p.ID
}

// accountView 打开账号页并返回无窗口测试器。
func accountView(t *testing.T, app *App) *ui.Tester {
	t.Helper()
	return ui.NewTester(app.View, 1100, 720)
}

// TestAccountTabNavigation 验证页签能进入账号页，且空库显示空态。
func TestAccountTabNavigation(t *testing.T) {
	app, s := testApp(t, config{})
	p, err := s.Add(mkProject(t, "demo"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	app.router.Push(projectRoute(p.ID, tabNames[0]))
	tt := ui.NewTester(app.View, 1100, 720)

	if !tt.HasText("账号") {
		t.Fatalf("页签栏应出现「账号」：%q", tt.Texts())
	}
	if err := tt.Click("账号"); err != nil {
		t.Fatalf("点击账号页签：%v", err)
	}
	if got, want := app.router.Path(), projectRoute(p.ID, tabNames[accountTabIndex]); got != want {
		t.Errorf("路由为 %q，期望 %q", got, want)
	}
	if !tt.HasText("本项目登记的账号") || !tt.HasText("还没有登记账号，点「＋ 新建账号」添加") {
		t.Errorf("账号页应显示空态：%q", tt.Texts())
	}
}

// TestAccountCreateSave 验证新建账号：填写表单、保存并落盘。
func TestAccountCreateSave(t *testing.T) {
	app, pid := accountsTestApp(t)
	tt := accountView(t, app)

	if err := tt.Click("＋ 新建账号"); err != nil {
		t.Fatalf("点击新建账号：%v", err)
	}
	if !tt.HasText("新建账号") || !tt.HasText("保存") {
		t.Fatalf("应显示新建表单：%q", tt.Texts())
	}
	if _, ok := tt.Find("删除"); ok {
		t.Error("新建的草稿不应有删除按钮")
	}

	for _, step := range []struct{ label, text string }{
		{"账号服务名", "前台"},
		{"账号域名", "admin.example.com"},
		{"账号登录账号", "admin"},
		{"账号子目录", "apps/admin"},
	} {
		if err := tt.Click(step.label); err != nil {
			t.Fatalf("聚焦 %s：%v", step.label, err)
		}
		tt.Type(step.text)
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}

	p, _ := app.store.ByID(pid)
	if len(p.Accounts) != 1 {
		t.Fatalf("应保存出 1 个账号：%+v", p.Accounts)
	}
	acc := p.Accounts[0]
	if acc.ID == "" || acc.Name != "前台" || acc.URL != "admin.example.com" ||
		acc.Account != "admin" || acc.Dir != "apps/admin" {
		t.Errorf("账号未按表单保存：%+v", acc)
	}
	s := app.accountStateOf(pid)
	if s.edit != nil || s.selected != acc.ID {
		t.Errorf("保存后应退出编辑态并选中新账号：%+v", s)
	}
	if !tt.HasText("已保存账号：前台") {
		t.Errorf("保存后应提示：%q", tt.Texts())
	}
}

// TestAccountCreateValidation 验证服务名为空时保存被拒绝。
func TestAccountCreateValidation(t *testing.T) {
	app, pid := accountsTestApp(t)
	tt := accountView(t, app)

	if err := tt.Click("＋ 新建账号"); err != nil {
		t.Fatalf("点击新建账号：%v", err)
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	p, _ := app.store.ByID(pid)
	if len(p.Accounts) != 0 || !tt.HasText("服务名不能为空") {
		t.Errorf("空服务名应被拒绝并提示：%+v %q", p.Accounts, tt.Texts())
	}
}

// TestAccountEditAndCancel 验证编辑已有账号、字段保留与取消丢弃草稿。
func TestAccountEditAndCancel(t *testing.T) {
	acc := store.Account{ID: store.NewID(), Name: "前台", URL: "https://admin.example.com", Account: "admin"}
	app, pid := accountsTestApp(t, acc)
	tt := accountView(t, app)

	// 详情态：清单与动作
	for _, want := range []string{"前台", "域名", "https://admin.example.com", "登录账号", "admin",
		"子目录", "项目根", "密码", "保存在 macOS 钥匙串", "编辑"} {
		if !tt.HasText(want) {
			t.Errorf("详情应显示 %q：%q", want, tt.Texts())
		}
	}

	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("点击编辑：%v", err)
	}
	if !tt.HasText("编辑账号") {
		t.Fatalf("应显示编辑表单：%q", tt.Texts())
	}
	app.accountStateOf(pid).edit.Name = "管理后台" // 直接改草稿，避免在测试里敲中文回退
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	p, _ := app.store.ByID(pid)
	if len(p.Accounts) != 1 || p.Accounts[0].Name != "管理后台" {
		t.Fatalf("编辑未保存：%+v", p.Accounts)
	}
	if p.Accounts[0].URL != "https://admin.example.com" || p.Accounts[0].Account != "admin" {
		t.Errorf("未改动的字段应保留：%+v", p.Accounts[0])
	}

	// 取消不落盘
	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("再次点击编辑：%v", err)
	}
	app.accountStateOf(pid).edit.Account = "root"
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消：%v", err)
	}
	if got := p.Accounts[0].Account; got != "admin" {
		t.Errorf("取消后账号不应被改动：%+v", p.Accounts[0])
	}
	if app.accountStateOf(pid).edit != nil {
		t.Error("取消后应退出编辑态")
	}
}

// TestAccountDelete 验证删除账号并复位选中与草稿状态。
func TestAccountDelete(t *testing.T) {
	acc := store.Account{ID: store.NewID(), Name: "前台"}
	app, pid := accountsTestApp(t, acc)
	tt := accountView(t, app)

	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("点击编辑：%v", err)
	}
	if err := tt.Click("删除"); err != nil {
		t.Fatalf("点击删除：%v", err)
	}
	p, _ := app.store.ByID(pid)
	if len(p.Accounts) != 0 {
		t.Errorf("账号应被删除：%+v", p.Accounts)
	}
	s := app.accountStateOf(pid)
	if s.edit != nil || s.selected != "" {
		t.Errorf("删除后应复位状态：%+v", s)
	}
	if !tt.HasText("已删除账号：前台") {
		t.Errorf("删除后应提示：%q", tt.Texts())
	}
}

// TestAccountPasswordKeychain 验证密码随保存写入钥匙串、可复制、没有时可读提示、删除时清理。
func TestAccountPasswordKeychain(t *testing.T) {
	secrets := &fakeSecrets{}
	app, s := testApp(t, config{secrets: secrets})
	p, err := s.Add(mkProject(t, "demo"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	app.router.Push(projectRoute(p.ID, tabNames[accountTabIndex]))
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.Click("＋ 新建账号"); err != nil {
		t.Fatalf("点击新建账号：%v", err)
	}
	if err := tt.Click("账号服务名"); err != nil {
		t.Fatalf("聚焦服务名：%v", err)
	}
	tt.Type("前台")
	if err := tt.Click("输入 「前台」的密码"); err != nil {
		t.Fatalf("聚焦密码：%v", err)
	}
	tt.Type("pwd-123")
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}

	if len(p.Accounts) != 1 {
		t.Fatalf("应保存出 1 个账号：%+v", p.Accounts)
	}
	ref := accountSecretRef(p.ID, p.Accounts[0].ID)
	if want := ref + "=pwd-123"; !slices.Contains(secrets.sets, want) {
		t.Errorf("密码应写入钥匙串：%q", secrets.sets)
	}

	// 复制密码：从钥匙串读取并写入剪贴板
	if err := tt.Click("复制密码"); err != nil {
		t.Fatalf("点击复制密码：%v", err)
	}
	if got := tt.Clipboard(); got != "pwd-123" {
		t.Errorf("剪贴板应为 pwd-123，得到 %q", got)
	}

	// 删除账号：钥匙串项一并清理
	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("点击编辑：%v", err)
	}
	if err := tt.Click("删除"); err != nil {
		t.Fatalf("点击删除：%v", err)
	}
	if !slices.Contains(secrets.deletes, ref) {
		t.Errorf("删除账号应清理钥匙串项：%q", secrets.deletes)
	}
}

// TestAccountCopyPasswordMissing 验证钥匙串里没有密码时给出可读提示且不写剪贴板。
func TestAccountCopyPasswordMissing(t *testing.T) {
	secrets := &fakeSecrets{missing: true}
	app, s := testApp(t, config{secrets: secrets})
	p, err := s.Add(mkProject(t, "demo"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *store.Project) {
		p.Accounts = []store.Account{{ID: store.NewID(), Name: "前台"}}
	})
	app.router.Push(projectRoute(p.ID, tabNames[accountTabIndex]))
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.Click("复制密码"); err != nil {
		t.Fatalf("点击复制密码：%v", err)
	}
	if tt.Clipboard() != "" {
		t.Errorf("未找到时不应写剪贴板：%q", tt.Clipboard())
	}
	if !tt.HasText("钥匙串里没有 「前台」的密码，先在表单里保存一次") {
		t.Errorf("应给出可读提示：%q", tt.Texts())
	}
}

// TestAccountOpenURLAndCopyAccount 验证打开域名（无协议补 http://）与复制账号，空值禁用。
func TestAccountOpenURLAndCopyAccount(t *testing.T) {
	opener := &fakeOpener{}
	app, s := testApp(t, config{opener: opener})
	p, err := s.Add(mkProject(t, "demo"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *store.Project) {
		p.Accounts = []store.Account{{ID: store.NewID(), Name: "前台", URL: "admin.example.com", Account: "admin"}}
	})
	app.router.Push(projectRoute(p.ID, tabNames[accountTabIndex]))
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.Click("打开域名"); err != nil {
		t.Fatalf("点击打开域名：%v", err)
	}
	if want := "url:http://admin.example.com"; !slices.Contains(opener.calls, want) {
		t.Errorf("打开调用为 %q，期望含 %q", opener.calls, want)
	}
	if err := tt.Click("复制账号"); err != nil {
		t.Fatalf("点击复制账号：%v", err)
	}
	if got := tt.Clipboard(); got != "admin" {
		t.Errorf("剪贴板应为 admin，得到 %q", got)
	}

	// 空域名与空账号：按钮禁用，点击不产生动作
	empty := &fakeOpener{}
	app2, s2 := testApp(t, config{opener: empty})
	p2, err := s2.Add(mkProject(t, "demo2"), "demo2")
	if err != nil {
		t.Fatal(err)
	}
	s2.Update(p2.ID, func(p *store.Project) {
		p.Accounts = []store.Account{{ID: store.NewID(), Name: "宝塔"}}
	})
	app2.router.Push(projectRoute(p2.ID, tabNames[accountTabIndex]))
	tt2 := ui.NewTester(app2.View, 1100, 720)

	if err := tt2.Click("打开域名"); err != nil {
		t.Fatalf("点击打开域名：%v", err)
	}
	if len(empty.calls) != 0 {
		t.Errorf("空域名不应打开，得到 %q", empty.calls)
	}
	if err := tt2.Click("复制账号"); err != nil {
		t.Fatalf("点击复制账号：%v", err)
	}
	if tt2.Clipboard() != "" {
		t.Errorf("空账号不应写剪贴板：%q", tt2.Clipboard())
	}
}

// TestAccountServerSelect 验证服务器下拉只列本项目引用的服务器，选择后落盘。
func TestAccountServerSelect(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(store.Server{Name: "生产 web 1", Host: "dev-box"})
	s.AddServer(store.Server{Name: "闲置机", Host: "idle-box"}) // 未被项目引用
	p, err := s.Add(mkProject(t, "demo"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *store.Project) {
		p.Servers = []store.ProjectServer{{ServerID: srv.ID}}
	})
	app.router.Push(projectRoute(p.ID, tabNames[accountTabIndex]))
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.Click("＋ 新建账号"); err != nil {
		t.Fatalf("点击新建账号：%v", err)
	}
	if err := tt.Click("账号服务器"); err != nil {
		t.Fatalf("打开服务器下拉：%v", err)
	}
	if !tt.HasText("生产 web 1") {
		t.Errorf("下拉应列出已引用的服务器：%q", tt.Texts())
	}
	if tt.HasText("闲置机") {
		t.Errorf("未引用的服务器不应出现在下拉：%q", tt.Texts())
	}
	if err := tt.Click("生产 web 1"); err != nil {
		t.Fatalf("选择服务器：%v", err)
	}
	app.accountStateOf(p.ID).edit.Name = "前台"
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	if len(p.Accounts) != 1 || p.Accounts[0].ServerID != srv.ID {
		t.Errorf("服务器选择应落盘：%+v", p.Accounts)
	}
}

// TestAccountServerNoRefs 验证项目没有引用服务器时的提示与跳转入口。
func TestAccountServerNoRefs(t *testing.T) {
	app, pid := accountsTestApp(t)
	tt := accountView(t, app)

	if err := tt.Click("＋ 新建账号"); err != nil {
		t.Fatalf("点击新建账号：%v", err)
	}
	if !tt.HasText("本项目还没有引用服务器，先到「服务器」页签引用一台") {
		t.Fatalf("应提示先引用服务器：%q", tt.Texts())
	}
	if err := tt.Click("去「服务器」页签"); err != nil {
		t.Fatalf("点击去服务器页签：%v", err)
	}
	if got := app.router.Path(); got != projectRoute(pid, tabNames[4]) {
		t.Errorf("应跳到服务器页签 %q，得到 %q", projectRoute(pid, tabNames[4]), got)
	}
}

// TestAccountServerMissing 验证指向已移除服务器时的详情标注与编辑重置。
func TestAccountServerMissing(t *testing.T) {
	app, s := testApp(t, config{})
	gone := s.AddServer(store.Server{Name: "临时机", Host: "tmp-box"})
	keep := s.AddServer(store.Server{Name: "生产 web 1", Host: "prod-box"})
	p, err := s.Add(mkProject(t, "demo"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *store.Project) {
		p.Servers = []store.ProjectServer{{ServerID: gone.ID}, {ServerID: keep.ID}}
		p.Accounts = []store.Account{{ID: store.NewID(), Name: "前台", ServerID: gone.ID}}
	})
	s.RemoveServer(gone.ID) // 清理了项目的引用，但账号仍指向它
	app.router.Push(projectRoute(p.ID, tabNames[accountTabIndex]))
	tt := ui.NewTester(app.View, 1100, 720)

	if !tt.HasText("已移除的服务器") {
		t.Fatalf("详情应标注服务器已移除：%q", tt.Texts())
	}
	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("点击编辑：%v", err)
	}
	if !tt.HasText("原服务器已移除，已重置为「不指定」") {
		t.Fatalf("编辑时应提示重置：%q", tt.Texts())
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	if len(p.Accounts) != 1 || p.Accounts[0].ServerID != "" {
		t.Errorf("保存应清掉悬空引用：%+v", p.Accounts)
	}
}
