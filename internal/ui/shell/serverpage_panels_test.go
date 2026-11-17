package shell

import (
	"errors"
	"slices"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"

	"github.com/egoist/mygo/ui"
)

func TestServerPageTestConnection(t *testing.T) {
	remote := &fakeRemote{lines: []string{"portal-ok"}}
	app, s := testApp(t, config{remote: remote})
	srv := s.AddServer(domain.Server{Name: "可达", Host: "dev-box"})
	tt := serverView(t, app, srv.ID)

	if err := tt.Click("测试连接"); err != nil {
		t.Fatalf("点击测试连接：%v", err)
	}
	if got := app.serverCtl.TestOf(srv.ID); got == nil || got.Err != "" {
		t.Fatalf("测试结果应成功：%+v", got)
	}
	if !tt.HasText("连接正常 · ") {
		t.Errorf("成功应显示「连接正常 · 耗时」：%q", tt.Texts())
	}

	// 失败：显示可读原因
	remote2 := &fakeRemote{code: 255}
	app2, s2 := testApp(t, config{remote: remote2})
	srv2 := s2.AddServer(domain.Server{Name: "不可达", Host: "bad-host"})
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
	srv := s.AddServer(domain.Server{Name: "调试机", Host: "10.0.0.8", Port: 2222, User: "deploy"})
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

// TestServerPageSecretRow 验证 SSH 密码行：填写后保存写入钥匙串、复制进剪贴板、清除删除。
func TestServerPageSecretRow(t *testing.T) {
	secrets := &fakeSecrets{}
	confirmed := false
	app, s := testApp(t, config{secrets: secrets, confirm: func(string, string) bool { return confirmed }})
	srv := s.AddServer(domain.Server{Name: "生产", Host: "dev-box"})
	tt := serverView(t, app, srv.ID)

	if !tt.HasText("密码保存在系统钥匙串") {
		t.Fatalf("应说明密码存在钥匙串：%q", tt.Texts())
	}

	// 输入并保存：密码进钥匙串，输入框清空（留空表示不改动）
	if err := tt.Click("输入 SSH 密码"); err != nil {
		t.Fatalf("聚焦密码输入：%v", err)
	}
	tt.Type("ssh-pwd")
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	if want := "server:" + srv.ID + ":ssh=ssh-pwd"; !slices.Contains(secrets.sets, want) {
		t.Errorf("写入为 %q，期望含 %q", secrets.sets, want)
	}
	if got := app.serverCtl.DraftFor(srv.ID).SSHPassword; got != "" {
		t.Errorf("保存成功后应清空密码输入，得到 %q", got)
	}

	// 复制：从钥匙串读出并写入剪贴板
	if err := tt.Click("复制 SSH 密码"); err != nil {
		t.Fatalf("点击复制：%v", err)
	}
	if got := app.clipboardText(); got != "ssh-pwd" {
		t.Errorf("剪贴板为 %q，期望 ssh-pwd", got)
	}
	if !tt.HasText("SSH 密码已复制到剪贴板") {
		t.Errorf("复制后应提示：%q", tt.Texts())
	}

	// 清除：先取消确认（不删），再确认（删钥匙串项）；入口在密码行尾的 ⋯ 里
	if err := tt.Click("更多密码操作 SSH 密码"); err != nil {
		t.Fatalf("打开密码操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("清除 SSH 密码"); err != nil {
		t.Fatalf("点击清除：%v", err)
	}
	if len(secrets.deletes) != 0 {
		t.Errorf("取消确认后不应删除钥匙串项：%q", secrets.deletes)
	}
	confirmed = true
	if err := tt.Click("更多密码操作 SSH 密码"); err != nil {
		t.Fatalf("再次打开密码操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("清除 SSH 密码"); err != nil {
		t.Fatalf("再次点击清除：%v", err)
	}
	if want := "server:" + srv.ID + ":ssh"; !slices.Contains(secrets.deletes, want) {
		t.Errorf("删除为 %q，期望含 %q", secrets.deletes, want)
	}
	if !tt.HasText("已清除：SSH 密码") {
		t.Errorf("清除后应提示：%q", tt.Texts())
	}
}

// TestServerPageCopyMissingSecret 验证钥匙串里没有密码时「复制密码」按钮禁用。
func TestServerPageCopyMissingSecret(t *testing.T) {
	app, s := testApp(t, config{secrets: &fakeSecrets{}})
	srv := s.AddServer(domain.Server{Name: "生产", Host: "dev-box"})
	tt := serverView(t, app, srv.ID)

	// 钥匙串里没有密码时复制 / 清除收起：按钮不出现，剪贴板也不变。
	if _, ok := tt.Find("复制 SSH 密码"); ok {
		t.Errorf("钥匙串没有密码时不应显示「复制密码」：%q", tt.Texts())
	}
	if _, ok := tt.Find("清除 SSH 密码"); ok {
		t.Errorf("钥匙串没有密码时不应显示「清除密码」：%q", tt.Texts())
	}
	if app.clipboardText() != "" {
		t.Errorf("未找到时不应写入剪贴板：%q", app.clipboardText())
	}
}

// TestServerPageCopySecretError 验证读取钥匙串失败（如授权被拒）时提示原因。
func TestServerPageCopySecretError(t *testing.T) {
	secrets := &fakeSecrets{err: errors.New("用户拒绝了钥匙串访问")}
	app, s := testApp(t, config{secrets: secrets})
	srv := s.AddServer(domain.Server{Name: "生产", Host: "dev-box"})
	// 预置密码到钥匙串，让 Has 返回 true，按钮可点击。
	secrets.seed(domain.SSHSecretRef(srv.ID), "ssh-pwd")
	tt := serverView(t, app, srv.ID)

	if err := tt.Click("复制 SSH 密码"); err != nil {
		t.Fatalf("点击复制：%v", err)
	}
	if !tt.HasText("读取钥匙串失败：用户拒绝了钥匙串访问") {
		t.Errorf("应提示读取失败原因：%q", tt.Texts())
	}
}

// TestServerPagePanelCard 验证面板卡片：添加、保存（写钥匙串、补 scheme）、打开与删除。
func TestServerPagePanelCard(t *testing.T) {
	secrets := &fakeSecrets{}
	opener := &fakeOpener{}
	app, s := testApp(t, config{secrets: secrets, opener: opener})
	s.SetPanelLinksInBrowser(true) // 本用例验证交给系统浏览器；应用内打开见 TestServerPagePanelOpenInApp
	srv := s.AddServer(domain.Server{Name: "生产", Host: "dev-box"})
	sid := srv.ID
	tt := serverPanelsView(t, app, sid)

	if err := tt.Click("添加面板"); err != nil {
		t.Fatalf("添加面板：%v", err)
	}
	d := app.serverCtl.DraftFor(sid)
	if len(d.Panels) != 1 {
		t.Fatalf("应有 1 张面板卡片：%+v", d.Panels)
	}
	// 地址为空时「打开面板」收起：按钮不出现，也不产生打开调用
	if _, ok := tt.Find("打开面板 宝塔面板"); ok {
		t.Fatalf("地址为空时不应显示「打开面板」：%q", tt.Texts())
	}
	if len(opener.calls) != 0 {
		t.Fatalf("地址为空时不应打开，得到 %q", opener.calls)
	}
	// 直接填草稿（多字段表单在测试里不逐个敲键盘）
	pid := d.Panels[0].ID
	d.Panels[0].URL = "1.2.3.4:8888/abc"
	d.Panels[0].Account = "admin"
	d.Panels[0].Password = "panel-pwd"

	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	got, _ := s.ServerByID(sid)
	if len(got.Panels) != 1 {
		t.Fatalf("面板未落盘：%+v", got.Panels)
	}
	if got.Panels[0].URL != "http://1.2.3.4:8888/abc" {
		t.Errorf("地址应补 scheme：%q", got.Panels[0].URL)
	}
	if want := domain.PanelSecretRef(sid, pid) + "=panel-pwd"; !slices.Contains(secrets.sets, want) {
		t.Errorf("面板密码应写入钥匙串：%q", secrets.sets)
	}

	// 打开面板：走系统浏览器
	if err := tt.Click("打开面板 宝塔面板"); err != nil {
		t.Fatalf("打开面板：%v", err)
	}
	if want := "url:http://1.2.3.4:8888/abc"; !slices.Contains(opener.calls, want) {
		t.Errorf("打开调用为 %q，期望含 %q", opener.calls, want)
	}

	// 移除面板：先确认，只从草稿移除，保存后落盘并清理钥匙串项
	app.confirm = func(string, string) bool { return true }
	if err := tt.Click("更多面板操作 宝塔面板"); err != nil {
		t.Fatalf("打开面板操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("移除面板"); err != nil {
		t.Fatalf("移除面板：%v", err)
	}
	if !tt.HasText("点「保存」后生效") || len(app.serverCtl.DraftFor(sid).Panels) != 0 {
		t.Fatalf("移除应只改草稿并提示：%+v %q", app.serverCtl.DraftFor(sid).Panels, tt.Texts())
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	got, _ = s.ServerByID(sid)
	if len(got.Panels) != 0 {
		t.Errorf("保存后面板应被移除：%+v", got.Panels)
	}
	if !slices.Contains(secrets.deletes, domain.PanelSecretRef(sid, pid)) {
		t.Errorf("被删面板的钥匙串项应被清理：%q", secrets.deletes)
	}
}

// TestServerPagePanelOpenInApp 验证面板默认走应用内窗口（不调用系统浏览器），
// 以及开启自动填充后才出现「登录」按钮。
func TestServerPagePanelOpenInApp(t *testing.T) {
	secrets := &fakeSecrets{}
	opener := &fakeOpener{}
	app, s := testApp(t, config{secrets: secrets, opener: opener})
	srv := s.AddServer(domain.Server{Name: "生产", Host: "dev-box", Panels: []domain.Panel{
		{ID: "p1", Kind: domain.PanelKindBT, URL: "1.2.3.4:8888/abc", Account: "admin"},
	}})
	tt := serverPanelsView(t, app, srv.ID)

	if _, ok := tt.Find("打开并登录 宝塔面板"); ok {
		t.Fatalf("默认关闭自动填充时不应出现「登录」：%q", tt.Texts())
	}
	if err := tt.Click("打开面板 宝塔面板"); err != nil {
		t.Fatalf("打开面板：%v", err)
	}
	if len(opener.calls) != 0 {
		t.Fatalf("默认应在应用内打开，不应调用系统浏览器：%q", opener.calls)
	}

	s.SetAutoFillPassword(true)
	tt = serverPanelsView(t, app, srv.ID)
	if _, ok := tt.Find("打开并登录 宝塔面板"); !ok {
		t.Fatalf("开启自动填充后应出现「登录」：%q", tt.Texts())
	}
	if err := tt.Click("打开并登录 宝塔面板"); err != nil {
		t.Fatalf("打开并登录：%v", err)
	}
	if len(opener.calls) != 0 {
		t.Fatalf("「登录」应走应用内窗口：%q", opener.calls)
	}
}

// TestServerPagePanelSummary 验证面板默认折叠成一行摘要：类型 · 地址 · 账号，缺项显示灰色占位。
func TestServerPagePanelSummary(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(domain.Server{Name: "生产", Host: "dev-box", Panels: []domain.Panel{
		{ID: "p1", Kind: domain.PanelKindBT, URL: "https://1.2.3.4:8888/abc", Account: "admin"},
		{ID: "p2", Kind: domain.PanelKind1Panel},
	}})
	tt := serverPanelsView(t, app, srv.ID)

	for _, want := range []string{"宝塔", "https://1.2.3.4:8888/abc", "账号 admin", "1Panel", "未填地址", "未填账号"} {
		if !tt.HasText(want) {
			t.Errorf("摘要行应显示 %q：%q", want, tt.Texts())
		}
	}
	if _, ok := tt.Find("面板地址 宝塔面板"); ok {
		t.Errorf("默认应折叠字段区：%q", tt.Texts())
	}
}

// TestServerPagePanelExpandCollapse 验证面板字段区的展开 / 收起，新建的面板默认展开。
func TestServerPagePanelExpandCollapse(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(domain.Server{Name: "生产", Host: "dev-box", Panels: []domain.Panel{
		{ID: "p1", Kind: domain.PanelKindBT, URL: "http://a", Account: "admin"},
	}})
	tt := serverPanelsView(t, app, srv.ID)

	if err := tt.Click("编辑 宝塔面板"); err != nil {
		t.Fatalf("展开面板：%v", err)
	}
	if !tt.HasText("显示名") || !tt.HasText("面板地址 宝塔面板") {
		t.Fatalf("展开后应显示字段：%q", tt.Texts())
	}
	if err := tt.Click("收起 宝塔面板"); err != nil {
		t.Fatalf("收起面板：%v", err)
	}
	if tt.HasText("面板地址 宝塔面板") {
		t.Errorf("收起后不应显示字段：%q", tt.Texts())
	}

	if err := tt.Click("添加面板"); err != nil {
		t.Fatalf("添加面板：%v", err)
	}
	if !tt.HasText("面板地址 宝塔面板") || !tt.HasText("收起 宝塔面板") {
		t.Errorf("新建面板应默认展开：%q", tt.Texts())
	}
}

// TestServerPagePanelEditPersists 验证展开后编辑字段并随「保存」落盘。
func TestServerPagePanelEditPersists(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(domain.Server{Name: "生产", Host: "dev-box", Panels: []domain.Panel{
		{ID: "p1", Kind: domain.PanelKindBT, URL: "http://a", Account: "admin"},
	}})
	tt := serverPanelsView(t, app, srv.ID)

	if err := tt.Click("编辑 宝塔面板"); err != nil {
		t.Fatalf("展开面板：%v", err)
	}
	// 字段区有 160ms 的展开动效，无头环境不会自动推进时间，等它落位再点。
	tt.Advance(300 * time.Millisecond)
	clickFieldLabel(t, tt, "面板显示名 宝塔面板")
	tt.Type("现网宝塔")
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	got, _ := s.ServerByID(srv.ID)
	if len(got.Panels) != 1 || got.Panels[0].Label != "现网宝塔" {
		t.Errorf("显示名未落盘：%+v", got.Panels)
	}
}

// TestServerPagePanelCopyPassword 验证摘要行复制密码：有密码进剪贴板，没有时给出可读提示。
func TestServerPagePanelCopyPassword(t *testing.T) {
	secrets := &fakeSecrets{}
	app, s := testApp(t, config{secrets: secrets})
	srv := s.AddServer(domain.Server{Name: "生产", Host: "dev-box", Panels: []domain.Panel{
		{ID: "p1", Kind: domain.PanelKindBT, URL: "http://a", Account: "admin"},
	}})
	secrets.seed(domain.PanelSecretRef(srv.ID, "p1"), "panel-pwd")
	tt := serverPanelsView(t, app, srv.ID)

	if err := tt.Click("复制密码 宝塔面板"); err != nil {
		t.Fatalf("复制密码：%v", err)
	}
	if got := app.clipboardText(); got != "panel-pwd" {
		t.Errorf("剪贴板为 %q，期望 panel-pwd", got)
	}
	if !tt.HasText("宝塔面板的密码已复制到剪贴板") {
		t.Errorf("应提示复制成功：%q", tt.Texts())
	}

	// 钥匙串里没有：按钮禁用，点击不应写入剪贴板
	app2, s2 := testApp(t, config{secrets: &fakeSecrets{}})
	srv2 := s2.AddServer(domain.Server{Name: "生产", Host: "dev-box", Panels: []domain.Panel{
		{ID: "p1", Kind: domain.PanelKindBT},
	}})
	tt2 := serverPanelsView(t, app2, srv2.ID)
	// 钥匙串里没有：按钮收起，剪贴板不变
	if _, ok := tt2.Find("复制密码 宝塔面板"); ok {
		t.Errorf("钥匙串没有密码时不应显示「复制密码」：%q", tt2.Texts())
	}
	if app2.clipboardText() != "" {
		t.Errorf("未找到时不应写剪贴板：%q", app2.clipboardText())
	}
}

// TestServerPagePanelCopyPasswordDisabledOnCreate 验证新建服务器尚未落盘时，摘要行不出现复制密码。
func TestServerPagePanelCopyPasswordDisabledOnCreate(t *testing.T) {
	secrets := &fakeSecrets{}
	app, _ := testApp(t, config{secrets: secrets})
	tt := serverPanelsView(t, app, "new")

	if err := tt.Click("添加面板"); err != nil {
		t.Fatalf("添加面板：%v", err)
	}
	// 尚未落盘没有钥匙串引用：复制密码收起，也不读写钥匙串
	if _, ok := tt.Find("复制密码 宝塔面板"); ok {
		t.Fatalf("新建未落盘时不应显示「复制密码」：%q", tt.Texts())
	}
	if len(secrets.sets)+len(secrets.deletes) != 0 {
		t.Errorf("新建时不应读写钥匙串：%q %q", secrets.sets, secrets.deletes)
	}
}

// TestServerPageCopyPanelAccount 验证复制面板账号进剪贴板。
func TestServerPageCopyPanelAccount(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(domain.Server{Name: "生产", Host: "dev-box", Panels: []domain.Panel{
		{ID: "p1", Kind: domain.PanelKindBT, Label: "宝塔", URL: "http://a", Account: "admin"},
	}})
	tt := serverPanelsView(t, app, srv.ID)

	if err := tt.Click("复制账号 宝塔"); err != nil {
		t.Fatalf("点击复制账号：%v", err)
	}
	if got := tt.Clipboard(); got != "admin" {
		t.Errorf("剪贴板为 %q，期望 admin", got)
	}
	if !tt.HasText("宝塔的账号已复制到剪贴板") {
		t.Errorf("应提示复制成功：%q", tt.Texts())
	}
}

// TestServerPageNotes 验证备注文本区随保存落盘。
func TestServerPageNotes(t *testing.T) {
	app, s := testApp(t, config{})
	srv := s.AddServer(domain.Server{Name: "生产", Host: "dev-box"})
	tt := serverView(t, app, srv.ID)

	if err := tt.Click("服务器备注"); err != nil {
		t.Fatalf("聚焦备注：%v", err)
	}
	tt.Type("面板入口在 8888")
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存：%v", err)
	}
	got, _ := s.ServerByID(srv.ID)
	if got.Notes != "面板入口在 8888" {
		t.Errorf("备注未落盘：%q", got.Notes)
	}
}

// TestServerPageSecretsUnsupported 验证不支持钥匙串时密码控件降级。
func TestServerPageSecretsUnsupported(t *testing.T) {
	secrets := &fakeSecrets{unsupported: true}
	app, s := testApp(t, config{secrets: secrets})
	srv := s.AddServer(domain.Server{Name: "生产", Host: "dev-box"})
	tt := serverView(t, app, srv.ID)

	if !tt.HasText("当前平台不支持系统钥匙串，密码请用系统工具管理") {
		t.Fatalf("应说明平台限制：%q", tt.Texts())
	}
	// 复制 / 清除收起：不支持钥匙串时不放失效按钮
	if _, ok := tt.Find("复制 SSH 密码"); ok {
		t.Fatalf("不支持钥匙串时不应显示「复制密码」：%q", tt.Texts())
	}
	if _, ok := tt.Find("清除 SSH 密码"); ok {
		t.Fatalf("不支持钥匙串时不应显示「清除密码」：%q", tt.Texts())
	}
	if len(secrets.sets)+len(secrets.deletes) != 0 {
		t.Errorf("不支持时不应调用钥匙串：%q %q", secrets.sets, secrets.deletes)
	}
	// 输入框禁用：输入不进入草稿
	if err := tt.Click("输入 SSH 密码"); err != nil {
		t.Fatalf("点击密码输入：%v", err)
	}
	tt.Type("x")
	if got := app.serverCtl.DraftFor(srv.ID).SSHPassword; got != "" {
		t.Errorf("禁用时输入不应进入草稿，得到 %q", got)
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
