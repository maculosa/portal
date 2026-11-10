package shell

import (
	"slices"
	"testing"

	"cc.banmao.portal/portal/internal/domain"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/storage"
)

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
