package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/storage"
)

// seedAccounts 把账号装进全局账号库并让项目引用它们（保持传入顺序）。
func seedAccounts(s *storage.Store, projectID string, accounts ...domain.Account) {
	for _, acc := range accounts {
		added := s.AddAccount(acc)
		s.AddAccountRef(projectID, added.ID)
	}
}

// accountsTestApp 构造带一个项目（与可选账号）的应用，并停在账号页签。
// 传入的账号进全局账号库，并被项目引用。
func accountsTestApp(t *testing.T, accounts ...domain.Account) (*App, string) {
	t.Helper()
	app, s := testApp(t, config{})
	p, err := s.Add(mkProject(t, "demo"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	seedAccounts(s, p.ID, accounts...)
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
	// 用 ⌘6 进入账号页签（页签文本与 rail 的「账号」同名，点击按树序会命中 rail）
	tt.Key(ui.Cmd, ui.Key6)
	if got, want := app.router.Path(), projectRoute(p.ID, tabNames[accountTabIndex]); got != want {
		t.Errorf("路由为 %q，期望 %q", got, want)
	}
	if !tt.HasText("本项目引用的账号") || !tt.HasText("还没有引用账号，点「新建账号」或「引用已有账号」添加") {
		t.Errorf("账号页应显示空态：%q", tt.Texts())
	}
	if !tt.HasText("新建账号 ⌘N") {
		t.Errorf("新建按钮应标出快捷键：%q", tt.Texts())
	}
	if tt.HasText("⌘N 新建 · ⌘E 编辑") {
		t.Errorf("不应再有页签行的集中提示（键已标在按钮上）：%q", tt.Texts())
	}
}

// TestAccountShortcuts 验证账号页的键盘快捷键：⌘N 新建、⌘E 编辑、⌘S 保存、Esc 取消。
func TestAccountShortcuts(t *testing.T) {
	acc := domain.Account{ID: storage.NewID(), Name: "前台",
		Credentials: []domain.Credential{{ID: storage.NewID(), Account: "admin"}}}
	app, pid := accountsTestApp(t, acc)
	tt := accountView(t, app)

	// ⌘E：进入选中账号的编辑态
	tt.Key(ui.Cmd, ui.KeyE)
	if s := app.accountCtl.StateOf(pid); s.Edit == nil || s.Edit.ID != acc.ID || !tt.HasText("编辑账号") {
		t.Fatalf("⌘E 应进入编辑态：%+v %q", s, tt.Texts())
	}

	// 编辑态按 ⌘N：被忽略，草稿不被覆盖
	tt.Key(ui.Cmd, ui.KeyN)
	if s := app.accountCtl.StateOf(pid); s.Edit == nil || s.Edit.ID != acc.ID {
		t.Errorf("编辑态 ⌘N 应被忽略：%+v", s.Edit)
	}

	// Esc：取消编辑，回到详情
	tt.Key(0, ui.KeyEscape)
	if app.accountCtl.StateOf(pid).Edit != nil || !tt.HasText("编辑") {
		t.Errorf("Esc 应取消编辑：%+v %q", app.accountCtl.StateOf(pid), tt.Texts())
	}

	// ⌘N：新建
	tt.Key(ui.Cmd, ui.KeyN)
	s := app.accountCtl.StateOf(pid)
	if s.Edit == nil || s.Edit.ID == acc.ID || !tt.HasText("新建账号") {
		t.Fatalf("⌘N 应进入新建态：%+v", s.Edit)
	}
	s.Edit.Name = "宝塔" // 直接改草稿，避免在测试里敲中文回退

	// ⌘S：保存
	tt.Key(ui.Cmd, ui.KeyS)
	if len(app.store.Accounts()) != 2 || app.accountCtl.StateOf(pid).Edit != nil {
		t.Errorf("⌘S 应保存进全局库并退出编辑态：%+v", app.store.Accounts())
	}
	// 新建的账号自动被本项目引用
	p, _ := app.store.ByID(pid)
	if len(p.Accounts) != 2 || p.Accounts[1].AccountID != s.Selected {
		t.Errorf("新建的账号应自动被本项目引用：%+v", p.Accounts)
	}
}

// TestAccountCreateSave 验证新建账号：填写表单、保存到全局库并自动引用本项目，
// 「子目录」在详情里就地编辑并落盘。
func TestAccountCreateSave(t *testing.T) {
	app, pid := accountsTestApp(t)
	tt := accountView(t, app)

	if err := tt.Click("新建账号"); err != nil {
		t.Fatalf("点击新建账号：%v", err)
	}
	if !tt.HasText("新建账号") || !tt.HasText("保存") {
		t.Fatalf("应显示新建表单：%q", tt.Texts())
	}
	if _, ok := tt.Find("删除账号"); ok {
		t.Error("新建的草稿不应有删除按钮")
	}

	for _, step := range []struct{ label, text string }{
		{"账号服务名", "前台"},
		{"账号域名", "admin.example.com"},
		{"凭据账号 1", "admin"},
	} {
		if err := tt.Click(step.label); err != nil {
			t.Fatalf("聚焦 %s：%v", step.label, err)
		}
		tt.Type(step.text)
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}

	accs := app.store.Accounts()
	if len(accs) != 1 {
		t.Fatalf("应保存出 1 个账号：%+v", accs)
	}
	acc := accs[0]
	if acc.ID == "" || acc.Name != "前台" || acc.URL != "admin.example.com" {
		t.Errorf("账号未按表单保存：%+v", acc)
	}
	if len(acc.Credentials) != 1 || acc.Credentials[0].Account != "admin" || acc.Credentials[0].ID == "" {
		t.Errorf("凭据未按表单保存：%+v", acc.Credentials)
	}
	p, _ := app.store.ByID(pid)
	if len(p.Accounts) != 1 || p.Accounts[0].AccountID != acc.ID {
		t.Errorf("新建的账号应自动被本项目引用：%+v", p.Accounts)
	}
	s := app.accountCtl.StateOf(pid)
	if s.Edit != nil || s.Selected != acc.ID {
		t.Errorf("保存后应退出编辑态并选中新账号：%+v", s)
	}
	if !tt.HasText("已保存账号：前台") {
		t.Errorf("保存后应提示：%q", tt.Texts())
	}

	// 详情里的「子目录」就地编辑：改动即落盘（本项目引用上）
	if err := tt.Click("账号子目录"); err != nil {
		t.Fatalf("聚焦子目录：%v", err)
	}
	tt.Type("apps/admin")
	if ref, ok := app.store.AccountRef(pid, acc.ID); !ok || ref.Dir != "apps/admin" {
		t.Errorf("子目录应写到项目引用上：%+v", ref)
	}
}

// TestAccountCreateValidation 验证服务名为空时保存被拒绝。
func TestAccountCreateValidation(t *testing.T) {
	app, pid := accountsTestApp(t)
	tt := accountView(t, app)

	if err := tt.Click("新建账号"); err != nil {
		t.Fatalf("点击新建账号：%v", err)
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	p, _ := app.store.ByID(pid)
	if len(app.store.Accounts()) != 0 || len(p.Accounts) != 0 || !tt.HasText("服务名不能为空") {
		t.Errorf("空服务名应被拒绝并提示：%+v %q", app.store.Accounts(), tt.Texts())
	}
}

// TestAccountEditAndCancel 验证编辑已有账号、字段保留与取消丢弃草稿。
func TestAccountEditAndCancel(t *testing.T) {
	acc := domain.Account{ID: storage.NewID(), Name: "前台", URL: "https://admin.example.com",
		Credentials: []domain.Credential{{ID: storage.NewID(), Account: "admin"}}}
	app, pid := accountsTestApp(t, acc)
	tt := accountView(t, app)

	// 详情态：清单（含本项目子目录）、凭据与动作
	for _, want := range []string{"前台", "域名", "https://admin.example.com", "子目录",
		"相对项目根，留空为项目根",
		"凭据", "admin", "密码保存在 macOS 钥匙串", "编辑"} {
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
	app.accountCtl.StateOf(pid).Edit.Name = "管理后台" // 直接改草稿，避免在测试里敲中文回退
	tt.Frame()                                     // 保存按钮只在有改动时出现，改动后重渲染一帧
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	got, ok := app.store.AccountByID(acc.ID)
	if !ok || got.Name != "管理后台" {
		t.Fatalf("编辑未保存：%+v", got)
	}
	if got.URL != "https://admin.example.com" ||
		len(got.Credentials) != 1 || got.Credentials[0].Account != "admin" {
		t.Errorf("未改动的字段应保留：%+v", got)
	}

	// 取消不落盘
	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("再次点击编辑：%v", err)
	}
	app.accountCtl.StateOf(pid).Edit.Credentials[0].Account = "root"
	tt.Frame() // 草稿变脏会多出「保存」，先重渲染让动作行的位置稳定
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消：%v", err)
	}
	got, _ = app.store.AccountByID(acc.ID)
	if got.Credentials[0].Account != "admin" {
		t.Errorf("取消后账号不应被改动：%+v", got)
	}
	if app.accountCtl.StateOf(pid).Edit != nil {
		t.Error("取消后应退出编辑态")
	}
}

// TestAccountRemoveRef 验证移除引用：引用上没有子目录时直接移除，账号仍在全局库。
func TestAccountRemoveRef(t *testing.T) {
	app, pid := accountsTestApp(t, domain.Account{ID: storage.NewID(), Name: "前台"})
	tt := accountView(t, app)

	if err := tt.Click("更多账号操作"); err != nil {
		t.Fatalf("打开账号操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("移除引用"); err != nil {
		t.Fatalf("点击移除引用：%v", err)
	}
	p, _ := app.store.ByID(pid)
	if len(p.Accounts) != 0 {
		t.Errorf("引用应被移除：%+v", p.Accounts)
	}
	if len(app.store.Accounts()) != 1 {
		t.Errorf("账号本身应保留在全局账号库：%+v", app.store.Accounts())
	}
	if !tt.HasText("已移除引用：前台") {
		t.Errorf("应提示已移除引用：%q", tt.Texts())
	}
}

// TestAccountRemoveRefConfirm 验证引用上带子目录时，移除引用先确认。
func TestAccountRemoveRefConfirm(t *testing.T) {
	acc := domain.Account{ID: storage.NewID(), Name: "前台"}
	app, pid := accountsTestApp(t, acc)
	if ref, ok := app.store.AccountRef(pid, acc.ID); ok {
		ref.Dir = "apps/admin"
	}
	confirmed := false
	app.confirm = func(string, string) bool { return confirmed }
	tt := accountView(t, app)

	if !tt.HasText("更多账号操作") {
		t.Fatalf("详情动作行应提供 ⋯ 菜单：%q", tt.Texts())
	}
	// 取消确认：引用保留
	if err := tt.Click("更多账号操作"); err != nil {
		t.Fatalf("打开账号操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("移除引用"); err != nil {
		t.Fatalf("点击移除引用：%v", err)
	}
	p, _ := app.store.ByID(pid)
	if len(p.Accounts) != 1 {
		t.Fatalf("取消确认后引用应保留：%+v", p.Accounts)
	}
	// 确认后移除
	confirmed = true
	if err := tt.Click("更多账号操作"); err != nil {
		t.Fatalf("再次打开账号操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("移除引用"); err != nil {
		t.Fatalf("再次点击移除引用：%v", err)
	}
	if p, _ = app.store.ByID(pid); len(p.Accounts) != 0 {
		t.Errorf("确认后引用应被移除：%+v", p.Accounts)
	}
}

// TestAccountRefCandidates 验证「引用已有账号」：只列未被引用的账号，点击即引用。
func TestAccountRefCandidates(t *testing.T) {
	app, s := testApp(t, config{})
	p, err := s.Add(mkProject(t, "demo"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	used := s.AddAccount(domain.Account{ID: storage.NewID(), Name: "前台"})
	free := s.AddAccount(domain.Account{ID: storage.NewID(), Name: "宝塔"})
	s.AddAccountRef(p.ID, used.ID)
	app.router.Push(projectRoute(p.ID, tabNames[accountTabIndex]))
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.Click("引用已有账号"); err != nil {
		t.Fatalf("展开候选面板：%v", err)
	}
	if !tt.HasText("选择要引用的账号") || !tt.HasText("引用 宝塔") {
		t.Fatalf("面板应列出未被引用的账号：%q", tt.Texts())
	}
	if tt.HasText("引用 前台") {
		t.Errorf("已引用的账号不应出现在候选里：%q", tt.Texts())
	}
	if err := tt.Click("引用 宝塔"); err != nil {
		t.Fatalf("点击候选账号：%v", err)
	}
	if len(p.Accounts) != 2 || p.Accounts[1].AccountID != free.ID {
		t.Errorf("应追加引用：%+v", p.Accounts)
	}
	if app.accountCtl.StateOf(p.ID).Selected != free.ID {
		t.Errorf("引用后应选中该账号：%+v", app.accountCtl.StateOf(p.ID))
	}
	if app.accountCtl.StateOf(p.ID).RefCand {
		t.Error("引用后候选面板应关闭")
	}
	if !tt.HasText("已引用账号：宝塔") {
		t.Errorf("应提示引用成功：%q", tt.Texts())
	}
}

// TestAccountRefMissing 验证引用指向的账号不存在时：列表显示占位行，详情可移除失效引用。
func TestAccountRefMissing(t *testing.T) {
	app, s := testApp(t, config{})
	p, err := s.Add(mkProject(t, "demo"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *domain.Project) {
		p.Accounts = []domain.ProjectAccount{{AccountID: "gone"}}
	})
	app.router.Push(projectRoute(p.ID, tabNames[accountTabIndex]))
	tt := ui.NewTester(app.View, 1100, 720)

	if !tt.HasText("已移除的账号") || !tt.HasText("引用已失效，可移除引用") {
		t.Fatalf("列表应显示失效占位行：%q", tt.Texts())
	}
	// 首次进入自动选中第一个引用：详情给出移除入口
	if !tt.HasText("这个引用指向的账号已不存在") {
		t.Fatalf("详情应提示账号不存在：%q", tt.Texts())
	}
	if err := tt.Click("更多失效引用操作"); err != nil {
		t.Fatalf("打开失效引用菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("移除引用"); err != nil {
		t.Fatalf("点击移除引用：%v", err)
	}
	if p, _ = app.store.ByID(p.ID); len(p.Accounts) != 0 {
		t.Errorf("失效引用应被移除：%+v", p.Accounts)
	}
}

// TestAccountPasswordKeychain 验证密码随保存写入钥匙串、可复制。
func TestAccountPasswordKeychain(t *testing.T) {
	secrets := &fakeSecrets{}
	app, s := testApp(t, config{secrets: secrets})
	p, err := s.Add(mkProject(t, "demo"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	app.router.Push(projectRoute(p.ID, tabNames[accountTabIndex]))
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.Click("新建账号"); err != nil {
		t.Fatalf("点击新建账号：%v", err)
	}
	if err := tt.Click("账号服务名"); err != nil {
		t.Fatalf("聚焦服务名：%v", err)
	}
	tt.Type("前台")
	if err := tt.Click("凭据账号 1"); err != nil {
		t.Fatalf("聚焦凭据账号：%v", err)
	}
	tt.Type("admin")
	if err := tt.Click("输入 「前台」admin的密码"); err != nil {
		t.Fatalf("聚焦密码：%v", err)
	}
	tt.Type("pwd-123")
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}

	accs := app.store.Accounts()
	if len(accs) != 1 || len(accs[0].Credentials) != 1 {
		t.Fatalf("应保存出 1 个账号与 1 条凭据：%+v", accs)
	}
	ref := accs[0].Credentials[0].SecretRefName()
	if !strings.HasPrefix(ref, "account:") {
		t.Errorf("新凭据的引用名应为 account:<ID>：%q", ref)
	}
	if want := ref + "=pwd-123"; !slices.Contains(secrets.sets, want) {
		t.Errorf("密码应写入钥匙串：%q", secrets.sets)
	}

	// 复制密码：从钥匙串读取并写入剪贴板
	if err := tt.Click("复制密码 admin"); err != nil {
		t.Fatalf("点击复制密码：%v", err)
	}
	if got := app.clipboardText(); got != "pwd-123" {
		t.Errorf("剪贴板应为 pwd-123，得到 %q", got)
	}
}

// TestAccountLegacySecretRefPreserved 验证迁移数据（带 SecretRef）的旧引用名在编辑保存后保留。
func TestAccountLegacySecretRefPreserved(t *testing.T) {
	cred := domain.Credential{ID: "c1", Account: "admin", SecretRef: "project:p1:account:c1"}
	acc := domain.Account{ID: "a1", Name: "前台", Credentials: []domain.Credential{cred}}
	app, pid := accountsTestApp(t, acc)
	tt := accountView(t, app)

	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("点击编辑：%v", err)
	}
	app.accountCtl.StateOf(pid).Edit.URL = "admin.example.com"
	tt.Frame() // 保存按钮只在有改动时出现，改动后重渲染一帧
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	got, ok := app.store.AccountByID("a1")
	if !ok || len(got.Credentials) != 1 {
		t.Fatalf("账号应保存：%+v", got)
	}
	if got.Credentials[0].SecretRef != "project:p1:account:c1" {
		t.Errorf("迁移凭据的旧引用名应保留：%+v", got.Credentials[0])
	}
	if ref := got.Credentials[0].SecretRefName(); ref != "project:p1:account:c1" {
		t.Errorf("钥匙串引用名应沿用旧名：%q", ref)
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
	seedAccounts(s, p.ID, domain.Account{ID: storage.NewID(), Name: "前台",
		Credentials: []domain.Credential{{ID: storage.NewID(), Account: "admin"}}})
	app.router.Push(projectRoute(p.ID, tabNames[accountTabIndex]))
	tt := ui.NewTester(app.View, 1100, 720)

	// 钥匙串里没有密码时按钮应禁用，点击不应写入剪贴板。
	_ = tt.Click("复制密码 admin")
	if app.clipboardText() != "" {
		t.Errorf("未找到时不应写剪贴板：%q", app.clipboardText())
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
	seedAccounts(s, p.ID, domain.Account{ID: storage.NewID(), Name: "前台", URL: "admin.example.com",
		Credentials: []domain.Credential{{ID: storage.NewID(), Account: "admin"}}})
	app.router.Push(projectRoute(p.ID, tabNames[accountTabIndex]))
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.Click("打开域名"); err != nil {
		t.Fatalf("点击打开域名：%v", err)
	}
	if want := "url:http://admin.example.com"; !slices.Contains(opener.calls, want) {
		t.Errorf("打开调用为 %q，期望含 %q", opener.calls, want)
	}
	if err := tt.Click("复制账号 admin"); err != nil {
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
	seedAccounts(s2, p2.ID, domain.Account{ID: storage.NewID(), Name: "宝塔",
		Credentials: []domain.Credential{{ID: storage.NewID()}}})
	app2.router.Push(projectRoute(p2.ID, tabNames[accountTabIndex]))
	tt2 := ui.NewTester(app2.View, 1100, 720)

	if err := tt2.Click("打开域名"); err != nil {
		t.Fatalf("点击打开域名：%v", err)
	}
	if len(empty.calls) != 0 {
		t.Errorf("空域名不应打开，得到 %q", empty.calls)
	}
	if err := tt2.Click("复制账号 第 1 个账号"); err != nil {
		t.Fatalf("点击复制账号：%v", err)
	}
	if tt2.Clipboard() != "" {
		t.Errorf("空账号不应写剪贴板：%q", tt2.Clipboard())
	}
}

// TestAccountServerSelect 验证服务器下拉列出全局服务器库（含未被项目引用的），选择后落盘。
func TestAccountServerSelect(t *testing.T) {
	app, s := testApp(t, config{})
	s.AddServer(domain.Server{Name: "生产 web 1", Host: "dev-box"})
	idle := s.AddServer(domain.Server{Name: "闲置机", Host: "idle-box"}) // 未被任何项目引用
	p, err := s.Add(mkProject(t, "demo"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	app.router.Push(projectRoute(p.ID, tabNames[accountTabIndex]))
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.Click("新建账号"); err != nil {
		t.Fatalf("点击新建账号：%v", err)
	}
	if err := tt.Click("账号服务器"); err != nil {
		t.Fatalf("打开服务器下拉：%v", err)
	}
	if !tt.HasText("生产 web 1") || !tt.HasText("闲置机") {
		t.Errorf("下拉应列出全局服务器库（含未被项目引用的）：%q", tt.Texts())
	}
	if err := tt.Click("闲置机"); err != nil {
		t.Fatalf("选择服务器：%v", err)
	}
	app.accountCtl.StateOf(p.ID).Edit.Name = "前台"
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	accs := app.store.Accounts()
	if len(accs) != 1 || accs[0].ServerID != idle.ID {
		t.Errorf("服务器选择应落盘（未被项目引用的也可选）：%+v", accs)
	}
}

// TestAccountServerMissing 验证指向已移除服务器时的详情标注与编辑重置。
func TestAccountServerMissing(t *testing.T) {
	app, s := testApp(t, config{})
	gone := s.AddServer(domain.Server{Name: "临时机", Host: "tmp-box"})
	s.AddServer(domain.Server{Name: "生产 web 1", Host: "prod-box"})
	p, err := s.Add(mkProject(t, "demo"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	seedAccounts(s, p.ID, domain.Account{ID: storage.NewID(), Name: "前台", ServerID: gone.ID})
	s.RemoveServer(gone.ID)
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
	accs := app.store.Accounts()
	if len(accs) != 1 || accs[0].ServerID != "" {
		t.Errorf("保存应清掉悬空引用：%+v", accs)
	}
}

// TestAccountMultiCredentialsDetail 验证详情里逐条渲染凭据（含备注），并可逐条复制账号 / 复制密码。
func TestAccountMultiCredentialsDetail(t *testing.T) {
	cred1 := domain.Credential{ID: storage.NewID(), Account: "admin", Notes: "仅后台使用"}
	cred2 := domain.Credential{ID: storage.NewID(), Account: "ops"}
	cred3 := domain.Credential{ID: storage.NewID()} // 空账号
	secrets := &fakeSecrets{}
	app, s := testApp(t, config{secrets: secrets})
	p, err := s.Add(mkProject(t, "demo"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	seedAccounts(s, p.ID, domain.Account{ID: storage.NewID(), Name: "前台", URL: "admin.example.com",
		Credentials: []domain.Credential{cred1, cred2, cred3}})
	secrets.seed(cred1.SecretRefName(), "pwd-1")
	secrets.seed(cred2.SecretRefName(), "pwd-2")
	app.router.Push(projectRoute(p.ID, tabNames[accountTabIndex]))
	tt := ui.NewTester(app.View, 1100, 720)

	for _, want := range []string{"凭据", "admin", "ops", "未填账号", "仅后台使用"} {
		if !tt.HasText(want) {
			t.Fatalf("详情应显示 %q：%q", want, tt.Texts())
		}
	}

	// 逐条复制账号
	if err := tt.Click("复制账号 ops"); err != nil {
		t.Fatalf("点击复制 ops 账号：%v", err)
	}
	if got := tt.Clipboard(); got != "ops" {
		t.Errorf("剪贴板应为 ops，得到 %q", got)
	}
	// 空账号：禁用，点击不写剪贴板
	if err := tt.Click("复制账号 第 3 个账号"); err != nil {
		t.Fatalf("点击复制空账号：%v", err)
	}
	if got := tt.Clipboard(); got != "ops" {
		t.Errorf("禁用按钮不应改写剪贴板：%q", got)
	}

	// 逐条复制密码
	if err := tt.Click("复制密码 admin"); err != nil {
		t.Fatalf("点击复制 admin 密码：%v", err)
	}
	if got := app.clipboardText(); got != "pwd-1" {
		t.Errorf("剪贴板应为 pwd-1，得到 %q", got)
	}
	if err := tt.Click("复制密码 ops"); err != nil {
		t.Fatalf("点击复制 ops 密码：%v", err)
	}
	if got := app.clipboardText(); got != "pwd-2" {
		t.Errorf("剪贴板应为 pwd-2，得到 %q", got)
	}
}

// TestAccountAddAndRemoveCredential 验证编辑态添加与移除凭据，保存后生效。
func TestAccountAddAndRemoveCredential(t *testing.T) {
	app, pid := accountsTestApp(t)
	tt := accountView(t, app)

	if err := tt.Click("新建账号"); err != nil {
		t.Fatalf("点击新建账号：%v", err)
	}
	if err := tt.Click("账号服务名"); err != nil {
		t.Fatalf("聚焦服务名：%v", err)
	}
	tt.Type("前台")
	if err := tt.Click("凭据账号 1"); err != nil {
		t.Fatalf("聚焦凭据账号 1：%v", err)
	}
	tt.Type("admin")

	// 添加第二条凭据
	if err := tt.Click("添加凭据"); err != nil {
		t.Fatalf("添加凭据：%v", err)
	}
	if got := len(app.accountCtl.StateOf(pid).Edit.Credentials); got != 2 {
		t.Fatalf("草稿应有 2 条凭据，得到 %d", got)
	}
	if err := tt.Click("凭据账号 2"); err != nil {
		t.Fatalf("聚焦凭据账号 2：%v", err)
	}
	tt.Type("ops")

	// 移除第一条：草稿剩 ops，且保存按钮仍可点击（移除前先确认）
	app.confirm = func(string, string) bool { return true }
	if err := tt.Click("更多凭据操作 1"); err != nil {
		t.Fatalf("打开凭据 1 的菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("移除凭据 1"); err != nil {
		t.Fatalf("移除凭据 1：%v", err)
	}
	creds := app.accountCtl.StateOf(pid).Edit.Credentials
	if len(creds) != 1 || creds[0].Account != "ops" {
		t.Fatalf("移除后草稿应只剩 ops：%+v", creds)
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	accs := app.store.Accounts()
	if len(accs) != 1 || len(accs[0].Credentials) != 1 || accs[0].Credentials[0].Account != "ops" {
		t.Errorf("保存后应只剩 ops 一条凭据：%+v", accs)
	}
}

// TestAccountCredentialPasswordsWritten 验证保存时逐条把密码写入各自的钥匙串引用。
func TestAccountCredentialPasswordsWritten(t *testing.T) {
	secrets := &fakeSecrets{}
	app, s := testApp(t, config{secrets: secrets})
	p, err := s.Add(mkProject(t, "demo"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	app.router.Push(projectRoute(p.ID, tabNames[accountTabIndex]))
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.Click("新建账号"); err != nil {
		t.Fatalf("点击新建账号：%v", err)
	}
	if err := tt.Click("账号服务名"); err != nil {
		t.Fatalf("聚焦服务名：%v", err)
	}
	tt.Type("前台")
	if err := tt.Click("凭据账号 1"); err != nil {
		t.Fatalf("聚焦凭据账号 1：%v", err)
	}
	tt.Type("admin")
	if err := tt.Click("输入 「前台」admin的密码"); err != nil {
		t.Fatalf("聚焦密码 1：%v", err)
	}
	tt.Type("pwd-1")
	if err := tt.Click("添加凭据"); err != nil {
		t.Fatalf("添加凭据：%v", err)
	}
	if err := tt.Click("凭据账号 2"); err != nil {
		t.Fatalf("聚焦凭据账号 2：%v", err)
	}
	tt.Type("ops")
	if err := tt.Click("输入 「前台」ops的密码"); err != nil {
		t.Fatalf("聚焦密码 2：%v", err)
	}
	tt.Type("pwd-2")
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}

	creds := app.store.Accounts()[0].Credentials
	if len(creds) != 2 {
		t.Fatalf("应有 2 条凭据：%+v", creds)
	}
	for i, password := range []string{"pwd-1", "pwd-2"} {
		ref := creds[i].SecretRefName()
		if got := ref + "=" + password; !slices.Contains(secrets.sets, got) {
			t.Errorf("第 %d 条密码应写入钥匙串：期望 %q，得到 %q", i+1, got, secrets.sets)
		}
	}
	if len(secrets.sets) != 2 {
		t.Errorf("应恰好写入 2 条密码：%q", secrets.sets)
	}
}

// TestAccountRemovedCredentialCleansKeychain 验证移除凭据后保存，其钥匙串项被清理。
func TestAccountRemovedCredentialCleansKeychain(t *testing.T) {
	cred1 := domain.Credential{ID: storage.NewID(), Account: "admin"}
	cred2 := domain.Credential{ID: storage.NewID(), Account: "ops"}
	secrets := &fakeSecrets{}
	app, s := testApp(t, config{secrets: secrets})
	p, err := s.Add(mkProject(t, "demo"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	seedAccounts(s, p.ID, domain.Account{ID: storage.NewID(), Name: "前台",
		Credentials: []domain.Credential{cred1, cred2}})
	secrets.seed(cred2.SecretRefName(), "pwd-2")
	app.router.Push(projectRoute(p.ID, tabNames[accountTabIndex]))
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("点击编辑：%v", err)
	}
	app.confirm = func(string, string) bool { return true }
	if err := tt.Click("更多凭据操作 2"); err != nil {
		t.Fatalf("打开凭据 2 的菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("移除凭据 2"); err != nil {
		t.Fatalf("移除凭据 2：%v", err)
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	got := app.store.Accounts()[0].Credentials
	if len(got) != 1 || got[0].Account != "admin" {
		t.Fatalf("保存后应只剩 admin：%+v", got)
	}
	if ref := cred2.SecretRefName(); !slices.Contains(secrets.deletes, ref) {
		t.Errorf("被移除凭据的钥匙串项应被清理 %q：%q", ref, secrets.deletes)
	}
	if ref := cred1.SecretRefName(); slices.Contains(secrets.deletes, ref) {
		t.Errorf("保留凭据的钥匙串项不应被清理：%q", secrets.deletes)
	}
}

// TestAccountCredentialNotes 验证凭据备注可填写、保存（去首尾空白）并在详情显示、重进编辑仍在。
func TestAccountCredentialNotes(t *testing.T) {
	app, pid := accountsTestApp(t)
	tt := accountView(t, app)

	if err := tt.Click("新建账号"); err != nil {
		t.Fatalf("点击新建账号：%v", err)
	}
	if err := tt.Click("账号服务名"); err != nil {
		t.Fatalf("聚焦服务名：%v", err)
	}
	tt.Type("前台")
	if err := tt.Click("凭据账号 1"); err != nil {
		t.Fatalf("聚焦凭据账号：%v", err)
	}
	tt.Type("admin")
	if err := tt.Click("凭据备注 1"); err != nil {
		t.Fatalf("聚焦凭据备注：%v", err)
	}
	tt.Type("  仅后台使用  ")
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}

	accs := app.store.Accounts()
	if len(accs) != 1 || len(accs[0].Credentials) != 1 {
		t.Fatalf("应保存出 1 条凭据：%+v", accs)
	}
	if got := accs[0].Credentials[0].Notes; got != "仅后台使用" {
		t.Errorf("备注应落盘并去掉首尾空白：%q", got)
	}
	if !tt.HasText("仅后台使用") {
		t.Errorf("详情应显示备注：%q", tt.Texts())
	}

	// 重进编辑：备注仍在草稿里
	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("点击编辑：%v", err)
	}
	if got := app.accountCtl.StateOf(pid).Edit.Credentials[0].Notes; got != "仅后台使用" {
		t.Errorf("编辑态应装载备注：%q", got)
	}
}

// TestAccountNotesOnlyCredentialDropped 验证只有备注、没有账号与密码的行被丢弃。
func TestAccountNotesOnlyCredentialDropped(t *testing.T) {
	app, _ := accountsTestApp(t)
	tt := accountView(t, app)

	if err := tt.Click("新建账号"); err != nil {
		t.Fatalf("点击新建账号：%v", err)
	}
	if err := tt.Click("账号服务名"); err != nil {
		t.Fatalf("聚焦服务名：%v", err)
	}
	tt.Type("前台")
	if err := tt.Click("凭据备注 1"); err != nil {
		t.Fatalf("聚焦凭据备注：%v", err)
	}
	tt.Type("只读")
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	accs := app.store.Accounts()
	if len(accs) != 1 || len(accs[0].Credentials) != 0 {
		t.Errorf("只有备注的行应被丢弃：%+v", accs)
	}
}

// TestAccountBlankCredentialDropped 验证完全空白的凭据行在保存时被丢弃。
func TestAccountBlankCredentialDropped(t *testing.T) {
	app, _ := accountsTestApp(t)
	tt := accountView(t, app)

	if err := tt.Click("新建账号"); err != nil {
		t.Fatalf("点击新建账号：%v", err)
	}
	if err := tt.Click("账号服务名"); err != nil {
		t.Fatalf("聚焦服务名：%v", err)
	}
	tt.Type("前台")
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	accs := app.store.Accounts()
	if len(accs) != 1 || len(accs[0].Credentials) != 0 {
		t.Errorf("空白凭据行应被丢弃：%+v", accs)
	}
	if !tt.HasText("未填账号") {
		t.Errorf("详情应显示未填账号占位：%q", tt.Texts())
	}
}
