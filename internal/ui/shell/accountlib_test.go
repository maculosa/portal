package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/storage"
)

// TestAccountLibEntry 验证 rail 入口：点击「切换到账号」进入第一个账号的详情。
func TestAccountLibEntry(t *testing.T) {
	app, s := testApp(t, config{})
	acc := s.AddAccount(domain.Account{ID: storage.NewID(), Name: "前台"})
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.Click("切换到账号"); err != nil {
		t.Fatalf("点击 rail 账号入口：%v", err)
	}
	if got, want := app.router.Path(), accountRoute(acc.ID); got != want {
		t.Errorf("应进入第一个账号 %q，得到 %q", want, got)
	}
	// 侧栏：搜索框、两行列表与新建入口；内容区是账号详情
	for _, want := range []string{"搜索账号", "前台", "未填域名", "新建账号 ⌘N", "未被任何项目引用", "更多账号操作"} {
		if !tt.HasText(want) {
			t.Errorf("账号管理页应显示 %q：%q", want, tt.Texts())
		}
	}
}

// TestAccountLibEmpty 验证没有任何账号时落地到新建页。
func TestAccountLibEmpty(t *testing.T) {
	app, _ := testApp(t, config{})
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.Click("切换到账号"); err != nil {
		t.Fatalf("点击 rail 账号入口：%v", err)
	}
	if got := app.router.Path(); got != accountNewRoute {
		t.Errorf("空库应落地新建页，得到 %q", got)
	}
	if !tt.HasText("新建账号") || !tt.HasText("保存") {
		t.Errorf("应显示新建表单：%q", tt.Texts())
	}
}

// TestAccountLibShortcut 验证 ⌘⇧A 进入账号管理，且已在模块内时不重复入栈。
func TestAccountLibShortcut(t *testing.T) {
	app, s := testApp(t, config{})
	acc := s.AddAccount(domain.Account{ID: storage.NewID(), Name: "前台"})
	tt := ui.NewTester(app.View, 1100, 720)

	tt.Key(ui.Cmd|ui.Shift, ui.KeyA)
	if got, want := app.router.Path(), accountRoute(acc.ID); got != want {
		t.Errorf("⌘⇧A 应进入账号管理 %q，得到 %q", want, got)
	}
	// 已在模块内：再按不应改变路由（不重复入栈）
	tt.Key(ui.Cmd|ui.Shift, ui.KeyA)
	if got, want := app.router.Path(), accountRoute(acc.ID); got != want {
		t.Errorf("已在账号模块时 ⌘⇧A 不应重复入栈，得到 %q", got)
	}
}

// TestAccountLibSearch 验证侧栏搜索：命中 服务名 / 域名 / 凭据账号 / 凭据备注。
func TestAccountLibSearch(t *testing.T) {
	app, s := testApp(t, config{})
	first := s.AddAccount(domain.Account{ID: storage.NewID(), Name: "前台", URL: "admin.example.com",
		Credentials: []domain.Credential{{ID: storage.NewID(), Account: "ops", Notes: "只读"}}})
	s.AddAccount(domain.Account{ID: storage.NewID(), Name: "宝塔"})
	app.router.Push(accountRoute(first.ID))
	tt := ui.NewTester(app.View, 1100, 720)

	// 命中凭据账号
	if err := tt.Click("搜索账号"); err != nil {
		t.Fatalf("聚焦搜索框：%v", err)
	}
	tt.Type("ops")
	if !tt.HasText("前台") || tt.HasText("宝塔") {
		t.Errorf("搜索 ops 应只留前台：%q", tt.Texts())
	}
	// 无匹配
	app.navCtl.Account = "zzz"
	tt.Frame()
	if !tt.HasText("没有匹配的账号") {
		t.Errorf("无匹配时应提示：%q", tt.Texts())
	}
}

// TestAccountLibCreate 验证在账号管理页新建：落全局库、不关联任何项目、切到详情。
// 先入路由再建测试器（与服务器页测试同一约定）：切换后的首帧布局还在收敛，
// 紧接的点击可能因按下与松开之间位移而丢；输入后的保存改用 ⌘S。
func TestAccountLibCreate(t *testing.T) {
	app, s := testApp(t, config{})
	app.router.Push(accountNewRoute)
	tt := ui.NewTester(app.View, 1100, 720)

	// 先用按钮保存一次空表单：验证「保存」按钮与校验都已接上
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	if !tt.HasText("服务名不能为空") {
		t.Fatalf("空表单应被拒绝并提示：%q", tt.Texts())
	}
	if err := tt.Click("账号服务名"); err != nil {
		t.Fatalf("聚焦服务名：%v", err)
	}
	tt.Type("前台")
	if err := tt.Click("凭据账号 1"); err != nil {
		t.Fatalf("聚焦凭据账号：%v", err)
	}
	tt.Type("admin")
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Frame()

	accs := s.Accounts()
	if len(accs) != 1 || accs[0].Name != "前台" || len(accs[0].Credentials) != 1 {
		t.Fatalf("应保存出 1 个账号：%+v", accs)
	}
	if got, want := app.router.Path(), accountRoute(accs[0].ID); got != want {
		t.Errorf("保存后应切到详情 %q，得到 %q", want, got)
	}
	if app.accountCtl.Lib().Draft != nil {
		t.Error("保存后应退出编辑态")
	}
	if !tt.HasText("已保存账号：前台") || !tt.HasText("未被任何项目引用") {
		t.Errorf("应提示保存并显示未关联：%q", tt.Texts())
	}
}

// TestAccountLibEdit 验证在账号管理页编辑：更新全局账号，迁移凭据的旧引用名保留。
func TestAccountLibEdit(t *testing.T) {
	app, s := testApp(t, config{})
	cred := domain.Credential{ID: "c1", Account: "admin", SecretRef: "project:p1:account:c1"}
	acc := s.AddAccount(domain.Account{ID: "a1", Name: "前台", Credentials: []domain.Credential{cred}})
	app.router.Push(accountRoute(acc.ID))
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("点击编辑：%v", err)
	}
	app.accountCtl.Lib().Draft.URL = "admin.example.com" // 直接改草稿，避免在测试里敲中文回退
	tt.Frame()                                           // 保存按钮只在有改动时出现，改动后重渲染一帧
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}

	got, ok := s.AccountByID("a1")
	if !ok || got.URL != "admin.example.com" || got.Name != "前台" {
		t.Fatalf("编辑未保存：%+v", got)
	}
	if len(got.Credentials) != 1 || got.Credentials[0].SecretRef != "project:p1:account:c1" {
		t.Errorf("迁移凭据的旧引用名应保留：%+v", got.Credentials)
	}
	if ref := got.Credentials[0].SecretRefName(); ref != "project:p1:account:c1" {
		t.Errorf("钥匙串引用名应沿用旧名：%q", ref)
	}
}

// TestAccountLibDelete 验证删除账号：确认文案带引用数与钥匙串说明；
// 确认后账号、项目引用与钥匙串项一并清理，路由回到落地页。
func TestAccountLibDelete(t *testing.T) {
	secrets := &fakeSecrets{}
	app, s := testApp(t, config{secrets: secrets})
	p, err := s.Add(mkProject(t, "demo"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	cred := domain.Credential{ID: storage.NewID(), Account: "admin"}
	acc := s.AddAccount(domain.Account{ID: storage.NewID(), Name: "前台", Credentials: []domain.Credential{cred}})
	s.AddAccountRef(p.ID, acc.ID)
	secrets.seed(cred.SecretRefName(), "pwd")
	confirmed := false
	var message string
	app.confirm = func(_ string, m string) bool { message = m; return confirmed }
	app.router.Push(accountRoute(acc.ID))
	tt := ui.NewTester(app.View, 1100, 720)

	// 取消确认：账号、引用与钥匙串都不动
	if err := tt.Click("更多账号操作"); err != nil {
		t.Fatalf("打开账号操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("删除账号"); err != nil {
		t.Fatalf("点击删除账号：%v", err)
	}
	if len(s.Accounts()) != 1 {
		t.Fatalf("取消确认后账号不应被删除：%+v", s.Accounts())
	}
	if len(secrets.deletes) != 0 {
		t.Errorf("取消确认后不应清理钥匙串：%q", secrets.deletes)
	}

	// 确认删除
	confirmed = true
	if err := tt.Click("更多账号操作"); err != nil {
		t.Fatalf("再次打开账号操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("删除账号"); err != nil {
		t.Fatalf("再次点击删除账号：%v", err)
	}
	if len(s.Accounts()) != 0 {
		t.Errorf("账号应被删除：%+v", s.Accounts())
	}
	if p2, _ := s.ByID(p.ID); len(p2.Accounts) != 0 {
		t.Errorf("项目引用应一并清理：%+v", p2.Accounts)
	}
	if ref := cred.SecretRefName(); !slices.Contains(secrets.deletes, ref) {
		t.Errorf("删除账号应清理凭据钥匙串项 %q：%q", ref, secrets.deletes)
	}
	if !strings.Contains(message, "它被 1 个项目引用") || !strings.Contains(message, "1 条凭据密码") {
		t.Errorf("确认文案应说明引用与钥匙串：%q", message)
	}
	if !tt.HasText("已删除账号：前台") {
		t.Errorf("删除后应提示：%q", tt.Texts())
	}
	// 库已空：回到新建页
	if got := app.router.Path(); got != accountNewRoute {
		t.Errorf("删除后应回到落地页 %q，得到 %q", accountNewRoute, got)
	}
}

// TestAccountLibRefs 验证关联项目：候选面板添加、子目录就地编辑、移除关联。
func TestAccountLibRefs(t *testing.T) {
	app, s := testApp(t, config{})
	p1, err := s.Add(mkProject(t, "一号"), "一号")
	if err != nil {
		t.Fatal(err)
	}
	p2, err := s.Add(mkProject(t, "二号"), "二号")
	if err != nil {
		t.Fatal(err)
	}
	acc := s.AddAccount(domain.Account{ID: storage.NewID(), Name: "前台"})
	app.confirm = func(string, string) bool { return true }
	app.router.Push(accountRoute(acc.ID))
	tt := ui.NewTester(app.View, 1100, 720)

	if !tt.HasText("未被任何项目引用") {
		t.Fatalf("初始应显示未关联：%q", tt.Texts())
	}

	// 添加关联
	if err := tt.Click("添加关联项目"); err != nil {
		t.Fatalf("展开候选面板：%v", err)
	}
	if !tt.HasText("选择要关联的项目") || !tt.HasText("关联 一号") {
		t.Fatalf("面板应列出未关联的项目：%q", tt.Texts())
	}
	if err := tt.Click("关联 一号"); err != nil {
		t.Fatalf("关联到一号：%v", err)
	}
	// 注意：s.Add 的返回值在后续 Add 之后可能失效，断言时按 ID 重新取。
	if pp, _ := s.ByID(p1.ID); len(pp.Accounts) != 1 || pp.Accounts[0].AccountID != acc.ID {
		t.Fatalf("一号应引用该账号：%+v", pp.Accounts)
	}
	if !tt.HasText("已引用账号：前台") {
		t.Errorf("应提示关联成功：%q", tt.Texts())
	}

	// 子目录就地编辑（落在项目引用上）
	if err := tt.Click("关联项目子目录 一号"); err != nil {
		t.Fatalf("聚焦子目录：%v", err)
	}
	tt.Type("apps/admin")
	tt.Frame() // 吸收输入后的布局收敛，避免紧接着的点击被丢
	if ref, ok := s.AccountRef(p1.ID, acc.ID); !ok || ref.Dir != "apps/admin" {
		t.Errorf("子目录应写到引用上：%+v", ref)
	}

	// 再关联二号
	if err := tt.Click("添加关联项目"); err != nil {
		t.Fatalf("再次展开候选面板：%v", err)
	}
	if err := tt.Click("关联 二号"); err != nil {
		t.Fatalf("关联到二号：%v", err)
	}
	if pp, _ := s.ByID(p2.ID); len(pp.Accounts) != 1 {
		t.Fatalf("二号应引用该账号：%+v", pp.Accounts)
	}
	// 添加成功后候选面板自动关闭；再展开时已无候选
	if err := tt.Click("添加关联项目"); err != nil {
		t.Fatalf("再次展开候选面板：%v", err)
	}
	if !tt.HasText("所有项目都已关联") {
		t.Errorf("全部关联后候选面板应提示：%q", tt.Texts())
	}

	// 移除一号的关联（带子目录：先确认）；账号本身保留
	if !tt.HasText("更多关联操作 一号") {
		t.Fatalf("关联行尾应有 ⋯ 菜单：%q", tt.Texts())
	}
	if err := tt.Click("更多关联操作 一号"); err != nil {
		t.Fatalf("打开关联操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("移除关联"); err != nil {
		t.Fatalf("移除关联：%v", err)
	}
	if pp, _ := s.ByID(p1.ID); len(pp.Accounts) != 0 {
		t.Errorf("一号的关联应被移除：%+v", pp.Accounts)
	}
	if len(s.Accounts()) != 1 {
		t.Errorf("账号本身应保留在全局库：%+v", s.Accounts())
	}
}

// TestAccountLibMenu 验证账号列表的右键菜单：条目与快捷键一一对应，选择即执行。
func TestAccountLibMenu(t *testing.T) {
	opener := &fakeOpener{}
	app, s := testApp(t, config{opener: opener, confirm: func(string, string) bool { return true }})
	// 记 ID 字符串而不是 AddAccount 返回的指针：删除会把被删元素的槽位清零。
	firstID, secondID := storage.NewID(), storage.NewID()
	s.AddAccount(domain.Account{ID: firstID, Name: "前台", URL: "admin.example.com"})
	s.AddAccount(domain.Account{ID: secondID, Name: "宝塔"})
	app.router.Push(accountRoute(firstID))
	tt := ui.NewTester(app.View, 1100, 720)

	// 右键账号项：菜单条目固定（分隔线为 "-"）
	if err := tt.RightClick("前台"); err != nil {
		t.Fatalf("右键账号项：%v", err)
	}
	want := []string{"打开域名", "复制域名", "编辑", "复制为新账号", "-", "置顶", "-", "删除账号"}
	if got := tt.Menu(); !slices.Equal(got, want) {
		t.Fatalf("菜单条目为 %q，期望 %q", got, want)
	}

	// 打开域名：无协议补 http://
	if err := tt.ChooseMenuItem("打开域名"); err != nil {
		t.Fatalf("选择打开域名：%v", err)
	}
	if want := "url:http://admin.example.com"; !slices.Contains(opener.calls, want) {
		t.Errorf("打开调用为 %q，期望含 %q", opener.calls, want)
	}

	// 复制域名：写入剪贴板
	if err := tt.RightClick("前台"); err != nil {
		t.Fatalf("再次右键：%v", err)
	}
	if err := tt.ChooseMenuItem("复制域名"); err != nil {
		t.Fatalf("选择复制域名：%v", err)
	}
	if got := tt.Clipboard(); got != "admin.example.com" {
		t.Errorf("剪贴板应为域名，得到 %q", got)
	}

	// 置顶宝塔：落盘、提示，并排到列表最前
	if err := tt.RightClick("宝塔"); err != nil {
		t.Fatalf("右键宝塔：%v", err)
	}
	if err := tt.ChooseMenuItem("置顶"); err != nil {
		t.Fatalf("选择置顶：%v", err)
	}
	if got, _ := s.AccountByID(secondID); got.PinnedAt.IsZero() {
		t.Error("置顶应落盘")
	}
	if !tt.HasText("已置顶：宝塔") {
		t.Errorf("应提示已置顶：%q", tt.Texts())
	}
	if got := app.matchedAccounts(); len(got) != 2 || got[0].ID != secondID {
		t.Errorf("置顶的账号应排在列表最前：%+v", got)
	}

	// 再右键：条目变为「取消置顶」，选择后取消
	if err := tt.RightClick("宝塔"); err != nil {
		t.Fatalf("再次右键宝塔：%v", err)
	}
	if got := tt.Menu(); !slices.Contains(got, "取消置顶") {
		t.Fatalf("已置顶的账号应显示取消置顶：%q", got)
	}
	if err := tt.ChooseMenuItem("取消置顶"); err != nil {
		t.Fatalf("选择取消置顶：%v", err)
	}
	if got, _ := s.AccountByID(secondID); !got.PinnedAt.IsZero() {
		t.Error("取消置顶应清掉置顶时间")
	}
	if !tt.HasText("已取消置顶：宝塔") {
		t.Errorf("应提示已取消置顶：%q", tt.Texts())
	}

	// 删除账号…：确认后删除（确认已注入为同意）
	if err := tt.RightClick("前台"); err != nil {
		t.Fatalf("第三次右键：%v", err)
	}
	if err := tt.ChooseMenuItem("删除账号"); err != nil {
		t.Fatalf("选择删除账号：%v", err)
	}
	if len(s.Accounts()) != 1 {
		t.Errorf("账号应被删除：%+v", s.Accounts())
	}
	if !tt.HasText("已删除账号：前台") {
		t.Errorf("应提示已删除：%q", tt.Texts())
	}
	// 删除当前账号后回到落地页（剩下的宝塔）
	if got, want := app.router.Path(), accountRoute(secondID); got != want {
		t.Errorf("删除后应回到 %q，得到 %q", want, got)
	}
}

// TestAccountLibMenuEdit 验证右键菜单的「编辑」：切到该账号并进入编辑态。
func TestAccountLibMenuEdit(t *testing.T) {
	app, s := testApp(t, config{})
	firstID, secondID := storage.NewID(), storage.NewID()
	s.AddAccount(domain.Account{ID: firstID, Name: "前台"})
	s.AddAccount(domain.Account{ID: secondID, Name: "宝塔"})
	app.router.Push(accountRoute(firstID))
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.RightClick("宝塔"); err != nil {
		t.Fatalf("右键账号项：%v", err)
	}
	if err := tt.ChooseMenuItem("编辑"); err != nil {
		t.Fatalf("选择编辑：%v", err)
	}
	if got, want := app.router.Path(), accountRoute(secondID); got != want {
		t.Errorf("编辑应切到该账号 %q，得到 %q", want, got)
	}
	if d := app.accountCtl.Lib().Draft; d == nil || d.ID != secondID {
		t.Errorf("编辑应进入该账号的编辑态：%+v", d)
	}
	if !tt.HasText("编辑账号") {
		t.Errorf("应显示编辑表单：%q", tt.Texts())
	}
}

// TestAccountLibDuplicate 验证「复制为新账号」：右键复制预填新建表单、保存前不落库；
// 保存后成为新账号（账号与凭据都是新 ID、密码与旧引用名不带、置顶不复制）。
func TestAccountLibDuplicate(t *testing.T) {
	secrets := &fakeSecrets{}
	app, s := testApp(t, config{secrets: secrets})
	srv := s.AddServer(domain.Server{ID: storage.NewID(), Name: "生产 web", Host: "prod"})
	cred := domain.Credential{ID: storage.NewID(), Account: "admin", Notes: "仅后台使用"}
	src := s.AddAccount(domain.Account{
		ID: storage.NewID(), Name: "前台", URL: "admin.example.com",
		Credentials: []domain.Credential{cred}, ServerID: srv.ID,
	})
	s.PinAccount(src.ID)
	secrets.seed(cred.SecretRefName(), "pwd-1")
	app.router.Push(accountRoute(src.ID))
	tt := ui.NewTester(app.View, 1100, 720)

	// 右键「复制为新账号」：进入新建表单并预填，库里仍是 1 个账号
	if err := tt.RightClick("前台"); err != nil {
		t.Fatalf("右键账号项：%v", err)
	}
	if err := tt.ChooseMenuItem("复制为新账号"); err != nil {
		t.Fatalf("选择复制为新账号：%v", err)
	}
	if got, want := app.router.Path(), accountNewRoute; got != want {
		t.Fatalf("复制应进入新建页 %q，得到 %q", want, got)
	}
	d := app.accountCtl.Lib().Draft
	if d == nil || d.ID == src.ID {
		t.Fatalf("复制草稿应是新的账号 ID：%+v", d)
	}
	if d.Name != "前台" || d.URL != "admin.example.com" || d.ServerID != srv.ID {
		t.Errorf("草稿应预填服务名 / 域名 / 服务器：%+v", d)
	}
	if len(d.Credentials) != 1 {
		t.Fatalf("草稿应复制凭据行：%+v", d.Credentials)
	}
	if c := d.Credentials[0]; c.Account != "admin" || c.Notes != "仅后台使用" ||
		c.ID == cred.ID || c.Password != "" || c.SecretRef != "" {
		t.Errorf("凭据应复制账号与备注、换新 ID、不带密码与旧引用名：%+v", c)
	}
	if len(s.Accounts()) != 1 {
		t.Fatalf("保存前不应落库：%+v", s.Accounts())
	}
	if !tt.HasText("新建账号") {
		t.Errorf("应显示新建表单：%q", tt.Texts())
	}

	// 保存：成为库里第 2 个账号；密码不写钥匙串、置顶不复制
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	accs := s.Accounts()
	if len(accs) != 2 {
		t.Fatalf("保存后应有两个账号：%+v", accs)
	}
	got := accs[1]
	if got.ID == src.ID {
		t.Errorf("新账号应是新 ID：%+v", got)
	}
	if len(got.Credentials) != 1 || got.Credentials[0].ID == cred.ID {
		t.Errorf("新凭据应是新 ID：%+v", got.Credentials)
	}
	if got.Name != "前台" || got.URL != "admin.example.com" || got.ServerID != srv.ID {
		t.Errorf("新账号字段应与源一致：%+v", got)
	}
	if !got.PinnedAt.IsZero() {
		t.Error("置顶状态不应复制")
	}
	if len(secrets.sets) != 0 {
		t.Errorf("复制不应写入钥匙串：%q", secrets.sets)
	}
	if want := accountRoute(got.ID); app.router.Path() != want {
		t.Errorf("保存后应停在 %q，得到 %q", want, app.router.Path())
	}
}

// TestAccountLibDuplicateShortcut 验证 ⌘D 复制为新账号：选中账号时等效于菜单；
// 草稿已在（编辑态 / 新建态）时忽略，不替换草稿。
func TestAccountLibDuplicateShortcut(t *testing.T) {
	app, s := testApp(t, config{})
	acc := s.AddAccount(domain.Account{ID: storage.NewID(), Name: "前台", URL: "admin.example.com"})
	app.router.Push(accountRoute(acc.ID))
	tt := ui.NewTester(app.View, 1100, 720)

	tt.Key(ui.Cmd, ui.KeyD)
	if got, want := app.router.Path(), accountNewRoute; got != want {
		t.Fatalf("⌘D 应进入新建页 %q，得到 %q", want, got)
	}
	d := app.accountCtl.Lib().Draft
	if d == nil || d.Name != "前台" || d.ID == acc.ID {
		t.Fatalf("⌘D 应预填一份新草稿：%+v", d)
	}

	// 草稿已在时再按 ⌘D：忽略，草稿与路由都不变
	tt.Key(ui.Cmd, ui.KeyD)
	if app.accountCtl.Lib().Draft != d {
		t.Error("草稿已在时 ⌘D 应被忽略，草稿不应被替换")
	}
	if got := app.router.Path(); got != accountNewRoute {
		t.Errorf("应停留在新建页，得到 %q", got)
	}
}

// TestAccountLibDuplicateCancel 验证复制后 Esc 取消：草稿丢弃、库里不新增账号。
func TestAccountLibDuplicateCancel(t *testing.T) {
	app, s := testApp(t, config{})
	acc := s.AddAccount(domain.Account{ID: storage.NewID(), Name: "前台"})
	app.router.Push(accountRoute(acc.ID))
	tt := ui.NewTester(app.View, 1100, 720)

	tt.Key(ui.Cmd, ui.KeyD)
	if app.accountCtl.Lib().Draft == nil {
		t.Fatal("⌘D 应进入预填的复制草稿")
	}
	tt.Key(0, ui.KeyEscape)
	if app.accountCtl.Lib().Draft != nil {
		t.Errorf("取消后应丢弃草稿：%+v", app.accountCtl.Lib().Draft)
	}
	if len(s.Accounts()) != 1 {
		t.Errorf("取消后不应新增账号：%+v", s.Accounts())
	}
}

// TestAccountLibListShortcuts 验证列表操作的快捷键：⌘P 置顶 / 取消置顶、⌘⇧O 打开域名、
// ⌘⇧C 复制域名、⌘⌫ 删除（与右键菜单同一组动作）。
func TestAccountLibListShortcuts(t *testing.T) {
	opener := &fakeOpener{}
	app, s := testApp(t, config{opener: opener, confirm: func(string, string) bool { return true }})
	acc := s.AddAccount(domain.Account{ID: storage.NewID(), Name: "前台", URL: "admin.example.com"})
	s.AddAccount(domain.Account{ID: storage.NewID(), Name: "宝塔"})
	app.router.Push(accountRoute(acc.ID))
	tt := ui.NewTester(app.View, 1100, 720)

	// ⌘P：置顶选中账号，再按取消
	tt.Key(ui.Cmd, ui.KeyP)
	if got, _ := s.AccountByID(acc.ID); got.PinnedAt.IsZero() {
		t.Error("⌘P 应置顶选中账号")
	}
	if !tt.HasText("已置顶：前台") {
		t.Errorf("应提示已置顶：%q", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyP)
	if got, _ := s.AccountByID(acc.ID); !got.PinnedAt.IsZero() {
		t.Error("再按 ⌘P 应取消置顶")
	}

	// ⌘⇧O：打开域名；⌘⇧C：复制域名
	tt.Key(ui.Cmd|ui.Shift, ui.KeyO)
	if want := "url:http://admin.example.com"; !slices.Contains(opener.calls, want) {
		t.Errorf("⌘⇧O 应打开域名，调用为 %q", opener.calls)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	if got := tt.Clipboard(); got != "admin.example.com" {
		t.Errorf("⌘⇧C 应复制域名，剪贴板为 %q", got)
	}

	// ⌘⌫：删除（确认已注入为同意）
	tt.Key(ui.Cmd, ui.KeyBackspace)
	if len(s.Accounts()) != 1 {
		t.Errorf("⌘⌫ 应删除选中账号：%+v", s.Accounts())
	}
}

// TestAccountLibPinnedFirst 验证置顶账号排在列表最前，模块落地页也落在置顶账号上。
func TestAccountLibPinnedFirst(t *testing.T) {
	app, s := testApp(t, config{})
	firstID, secondID := storage.NewID(), storage.NewID()
	s.AddAccount(domain.Account{ID: firstID, Name: "前台"})
	s.AddAccount(domain.Account{ID: secondID, Name: "宝塔"})
	if !s.PinAccount(secondID) {
		t.Fatal("置顶失败")
	}
	if got := app.matchedAccounts(); len(got) != 2 || got[0].ID != secondID || got[1].ID != firstID {
		t.Errorf("置顶的账号应排在最前：%+v", got)
	}

	// 从欢迎页切到账号模块：落在置顶账号的详情
	app.router.Push(pathWelcome)
	tt := ui.NewTester(app.View, 1100, 720)
	if err := tt.Click("切换到账号"); err != nil {
		t.Fatalf("点击 rail 账号入口：%v", err)
	}
	if got, want := app.router.Path(), accountRoute(secondID); got != want {
		t.Errorf("落地页应是置顶账号 %q，得到 %q", want, got)
	}
}

// TestAccountLibFormHasNoServerHint 验证全局页表单不再提示「先去项目引用服务器」。
func TestAccountLibFormHasNoServerHint(t *testing.T) {
	app, _ := testApp(t, config{})
	app.router.Push(accountNewRoute)
	tt := ui.NewTester(app.View, 1100, 720)

	if tt.HasText("本项目还没有引用服务器，先到「服务器」页签引用一台") {
		t.Errorf("全局账号库不应有项目服务器限制提示：%q", tt.Texts())
	}
	if err := tt.Click("账号服务器"); err != nil {
		t.Fatalf("打开服务器下拉：%v", err)
	}
	if !tt.HasText("不指定") {
		t.Errorf("没有服务器时下拉仍应有「不指定」：%q", tt.Texts())
	}
}

// dragCard 把 from 卡片拖到 (x, y) 后松开（拖拽排序用例共用）。
func dragCard(t *testing.T, tt *ui.Tester, from string, x, y float32) {
	t.Helper()
	r, ok := tt.Find(from)
	if !ok {
		t.Fatalf("找不到卡片 %q：%q", from, tt.Texts())
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	tt.Press(cx, cy)
	tt.Move(cx, cy+8) // 越过 4 DIP 的起拖阈值，进入拖拽
	tt.Move(x, y)
	tt.Release(x, y)
	tt.Frame() // 落点在被拖到的元素下一次构建里经 Drop 读取
}

// centerOf 返回带名字元素的中心坐标（拖拽落点用）。
func centerOf(t *testing.T, tt *ui.Tester, label string) (float32, float32) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("找不到 %q：%q", label, tt.Texts())
	}
	return r.X + r.W/2, r.Y + r.H/2
}

// TestAccountLibDragReorder 验证拖拽换位：卡片拖到另一张卡片上占据它的位置并落盘。
func TestAccountLibDragReorder(t *testing.T) {
	dir := t.TempDir()
	app, s := testAppDir(t, dir, config{})
	first, second := storage.NewID(), storage.NewID()
	s.AddAccount(domain.Account{ID: first, Name: "前台"})
	s.AddAccount(domain.Account{ID: second, Name: "宝塔"})
	app.router.Push(accountRoute(first))
	tt := ui.NewTester(app.View, 1100, 720)

	x, y := centerOf(t, tt, "宝塔")
	dragCard(t, tt, "前台", x, y)

	want := []string{second, first}
	if got := accountOrderOf(s); !slices.Equal(got, want) {
		t.Errorf("拖拽后库内顺序应为 %v，得到 %v", want, got)
	}
	again, err := storage.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := accountOrderOf(again); !slices.Equal(got, want) {
		t.Errorf("顺序应已落盘：%v", got)
	}
}

// TestAccountLibDragCrossSection 验证跨段拖拽无效：置顶项与普通项互拖都不改变顺序。
func TestAccountLibDragCrossSection(t *testing.T) {
	app, s := testApp(t, config{})
	first, second := storage.NewID(), storage.NewID()
	s.AddAccount(domain.Account{ID: first, Name: "前台"})
	s.AddAccount(domain.Account{ID: second, Name: "宝塔"})
	if !s.PinAccount(second) { // 宝塔置顶并移到库首 → 显示 [宝塔, 前台]
		t.Fatal("置顶失败")
	}
	app.router.Push(accountRoute(first))
	tt := ui.NewTester(app.View, 1100, 720)

	x, y := centerOf(t, tt, "前台")
	dragCard(t, tt, "宝塔", x, y)
	if got := accountOrderOf(s); !slices.Equal(got, []string{second, first}) {
		t.Errorf("置顶项拖到普通项上不应改变顺序：%v", got)
	}
	x, y = centerOf(t, tt, "宝塔")
	dragCard(t, tt, "前台", x, y)
	if got := accountOrderOf(s); !slices.Equal(got, []string{second, first}) {
		t.Errorf("普通项拖到置顶项上不应改变顺序：%v", got)
	}
}

// TestAccountLibDragToSectionEnd 验证拖到列表空白：普通项移到普通段末尾，
// 置顶项移到置顶段末尾（不是整表末尾）。
func TestAccountLibDragToSectionEnd(t *testing.T) {
	app, s := testApp(t, config{})
	a, b, c := storage.NewID(), storage.NewID(), storage.NewID()
	s.AddAccount(domain.Account{ID: a, Name: "甲"})
	s.AddAccount(domain.Account{ID: b, Name: "乙"})
	s.AddAccount(domain.Account{ID: c, Name: "丙"})
	app.router.Push(accountRoute(a))
	tt := ui.NewTester(app.View, 1100, 720)

	list, ok := tt.Find("导航")
	if !ok {
		t.Fatalf("找不到账号列表：%q", tt.Texts())
	}
	ex, ey := list.X+list.W/2, list.Y+list.H-20 // 列表底部的空白处

	// 普通段：甲拖到空白 → [乙, 丙, 甲]
	dragCard(t, tt, "甲", ex, ey)
	if got := accountOrderOf(s); !slices.Equal(got, []string{b, c, a}) {
		t.Errorf("普通项应移到普通段末尾：%v", got)
	}

	// 置顶段：丙、乙置顶后显示 [乙, 丙, 甲]；把乙拖到空白 → 置顶段末尾 [丙, 乙, 甲]
	s.PinAccount(c)
	s.PinAccount(b)
	tt.Frame()
	dragCard(t, tt, "乙", ex, ey)
	if got := accountOrderOf(s); !slices.Equal(got, []string{c, b, a}) {
		t.Errorf("置顶项应移到置顶段末尾：%v", got)
	}
}

// TestAccountLibDragDisabledWhileSearching 验证搜索过滤时禁用拖拽（顺序不变）。
func TestAccountLibDragDisabledWhileSearching(t *testing.T) {
	app, s := testApp(t, config{})
	first, second := storage.NewID(), storage.NewID()
	s.AddAccount(domain.Account{ID: first, Name: "前台", URL: "example.com"})
	s.AddAccount(domain.Account{ID: second, Name: "宝塔", URL: "example.com"})
	app.router.Push(accountRoute(first))
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.Click("搜索账号"); err != nil {
		t.Fatalf("聚焦搜索框：%v", err)
	}
	tt.Type("example")
	if got := app.matchedAccounts(); len(got) != 2 {
		t.Fatalf("搜索应命中两个账号：%+v", got)
	}
	x, y := centerOf(t, tt, "宝塔")
	dragCard(t, tt, "前台", x, y)
	if got := accountOrderOf(s); !slices.Equal(got, []string{first, second}) {
		t.Errorf("搜索态拖拽应被禁用：%v", got)
	}
}

// accountOrderOf 取出账号库的 ID 顺序（顺序类用例共用）。
func accountOrderOf(s *storage.Store) []string {
	return accountIDs(s.Accounts())
}

// TestPinnedCardBackground 验证置顶底色的三种组合（项目与账号列表共用）。
func TestPinnedCardBackground(t *testing.T) {
	th := ui.LightTheme()
	if got := pinnedCardBackground(th, true, false); got != th.Accent.Alpha(0.08) {
		t.Errorf("置顶未选中应铺强调色淡底：%+v", got)
	}
	if got := pinnedCardBackground(th, true, true); got != ui.Transparent {
		t.Errorf("置顶但选中不应叠加底色：%+v", got)
	}
	if got := pinnedCardBackground(th, false, false); got != ui.Transparent {
		t.Errorf("未置顶不应铺底色：%+v", got)
	}
}

// TestAccountMoveOrder 验证拖拽落点的顺序计算：同段换位、跨段无效、段末移动。
func TestAccountMoveOrder(t *testing.T) {
	now := time.Now()
	accounts := []domain.Account{
		{ID: "p1", Name: "P1", PinnedAt: now},
		{ID: "p2", Name: "P2", PinnedAt: now.Add(-time.Minute)},
		{ID: "n1", Name: "N1"},
		{ID: "n2", Name: "N2"},
		{ID: "n3", Name: "N3"},
	}
	if got := accountIDs(accountsInListOrder(accounts)); !slices.Equal(got, []string{"p1", "p2", "n1", "n2", "n3"}) {
		t.Fatalf("显示顺序应为置顶（库内顺序）+ 普通：%v", got)
	}
	if got := accountMoveOrder(accounts, "p1", "p2"); !slices.Equal(got, []string{"p2", "p1", "n1", "n2", "n3"}) {
		t.Errorf("置顶段内换位：%v", got)
	}
	if got := accountMoveOrder(accounts, "n3", "n1"); !slices.Equal(got, []string{"p1", "p2", "n3", "n1", "n2"}) {
		t.Errorf("普通段内换位：%v", got)
	}
	if got := accountMoveOrder(accounts, "p1", "n1"); got != nil {
		t.Errorf("跨段拖拽应无效：%v", got)
	}
	if got := accountMoveOrder(accounts, "n1", "n1"); got != nil {
		t.Errorf("落到自己身上应无效：%v", got)
	}
	if got := accountMoveToSectionEnd(accounts, "n1"); !slices.Equal(got, []string{"p1", "p2", "n2", "n3", "n1"}) {
		t.Errorf("普通项应移到普通段末尾：%v", got)
	}
	if got := accountMoveToSectionEnd(accounts, "p1"); !slices.Equal(got, []string{"p2", "p1", "n1", "n2", "n3"}) {
		t.Errorf("置顶项应移到置顶段末尾：%v", got)
	}
	if got := accountMoveToSectionEnd(accounts, "p2"); got != nil {
		t.Errorf("已在段末应无效：%v", got)
	}
	allPinned := []domain.Account{{ID: "a", PinnedAt: now}, {ID: "b", PinnedAt: now}}
	if got := accountMoveToSectionEnd(allPinned, "a"); !slices.Equal(got, []string{"b", "a"}) {
		t.Errorf("全部置顶时末尾即列表末尾：%v", got)
	}
}
