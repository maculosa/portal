// 文件：webview_test.go
// 功能：应用内网页窗口的纯逻辑测试：域名解析与校验、注入脚本生成、
//       打开方式分流与设置持久化。
// 作者：Portal
// 日期：2026-11-15

package shell

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/storage"
)

func TestWebLoadErrorHTML(t *testing.T) {
	page := webLoadErrorHTML(`http://user:secret@127.0.0.1:8888/login?a=1&b=2`, &mygo.LoadError{
		Code: -1202, Description: `<script>alert("unsafe")</script>`,
	})
	for _, want := range []string{
		"无法打开网页", "错误码：-1202", "服务器证书", "重试",
		`href="http://127.0.0.1:8888/login?a=1&amp;b=2"`,
		"&lt;script&gt;", "default-src 'none'",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("错误页缺少 %q", want)
		}
	}
	for _, unwanted := range []string{"user:secret", "<script>", "<input", "<form"} {
		if strings.Contains(page, unwanted) {
			t.Errorf("错误页不应包含 %q", unwanted)
		}
	}
}

func TestWebLoadErrorRetryURL(t *testing.T) {
	for _, raw := range []string{"127.0.0.1:8888/login", "https://example.com/panel"} {
		page := webLoadErrorHTML(raw, &mygo.LoadError{Description: "connection failed"})
		if !strings.Contains(page, `href="`+normalizeAddr(raw)+`"`) {
			t.Errorf("未提供规范化重试地址：%s", raw)
		}
	}
	for _, raw := range []string{"", "javascript://alert(1)", "file:///tmp/panel.html", `https://[::1`} {
		page := webLoadErrorHTML(raw, &mygo.LoadError{})
		if strings.Contains(page, "href=") {
			t.Errorf("非法地址不应生成链接：%s", raw)
		}
	}
}

// TestWebHost 验证网址到 host 的解析：补协议、大小写、端口与非 http/https 的处理。
func TestWebHost(t *testing.T) {
	cases := []struct {
		raw   string
		want  string
		valid bool
	}{
		{"example.com", "example.com", true},
		{"Admin.Example.COM", "admin.example.com", true},
		{"https://admin.example.com:8443/login", "admin.example.com", true},
		{"http://1.2.3.4:8888/abc", "1.2.3.4", true},
		{"ftp://example.com", "", false},
		{"", "", false},
		{"http://[::1", "", false},
	}
	for _, tc := range cases {
		got, ok := webHost(tc.raw)
		if ok != tc.valid || got != tc.want {
			t.Errorf("webHost(%q) = (%q, %v)，期望 (%q, %v)", tc.raw, got, ok, tc.want, tc.valid)
		}
	}
}

// TestSameWebHost 验证页面地址与目标 host 的一致性判断：忽略端口与大小写，空值不匹配。
func TestSameWebHost(t *testing.T) {
	cases := []struct {
		pageURL string
		target  string
		want    bool
	}{
		{"https://admin.example.com/login", "admin.example.com", true},
		{"http://admin.example.com:8080/", "admin.example.com", true},
		{"https://ADMIN.example.com", "admin.example.com", true},
		{"https://sso.example.com/login", "admin.example.com", false},
		{"", "admin.example.com", false},
		{"https://admin.example.com", "", false},
	}
	for _, tc := range cases {
		if got := sameWebHost(tc.pageURL, tc.target); got != tc.want {
			t.Errorf("sameWebHost(%q, %q) = %v，期望 %v", tc.pageURL, tc.target, got, tc.want)
		}
	}
}

// TestAccountFillScript 验证注入脚本：凭据被 JSON 转义、使用原生 setter 与事件，
// 且只填不提交。
func TestAccountFillScript(t *testing.T) {
	script := accountFillScript("admin\"\n<script>", "p@ss\"word")

	for _, want := range []string{
		`Object.getOwnPropertyDescriptor`,
		`HTMLInputElement.prototype`,
		`input[type="password"]`,
		`dispatchEvent(new Event('input'`,
		`dispatchEvent(new Event('change'`,
		`getClientRects`,
		`admin\"\n\u003cscript\u003e`, // JSON 转义：引号、换行与尖括号不会截断脚本
	} {
		if !strings.Contains(script, want) {
			t.Errorf("脚本缺少 %q：\n%s", want, script)
		}
	}
	for _, unwanted := range []string{".submit(", ".click("} {
		if strings.Contains(script, unwanted) {
			t.Errorf("脚本不应包含 %q（只填不提交）：\n%s", unwanted, script)
		}
	}
}

// fakeDevToolsPage 记录 DevTools 调用，替代真实页面断言平台分支。
type fakeDevToolsPage struct {
	opens   int // OpenDevTools 调用次数
	toggles int // ToggleDevTools 调用次数
}

// OpenDevTools 记录一次打开。
func (f *fakeDevToolsPage) OpenDevTools() { f.opens++ }

// ToggleDevTools 记录一次切换。
func (f *fakeDevToolsPage) ToggleDevTools() { f.toggles++ }

// TestApplyWebDevTools 验证平台分支：Windows 只调 OpenDevTools 且从不调
// ToggleDevTools；macOS 与 Linux 调 ToggleDevTools；nil 页面不 panic。
func TestApplyWebDevTools(t *testing.T) {
	win := &fakeDevToolsPage{}
	applyWebDevTools("windows", win)
	if win.opens != 1 || win.toggles != 0 {
		t.Errorf("Windows 应只调用 OpenDevTools 一次，实际 opens=%d toggles=%d", win.opens, win.toggles)
	}
	for _, goos := range []string{"darwin", "linux"} {
		fake := &fakeDevToolsPage{}
		applyWebDevTools(goos, fake)
		if fake.toggles != 1 || fake.opens != 0 {
			t.Errorf("%s 应调用 ToggleDevTools 一次，实际 opens=%d toggles=%d", goos, fake.opens, fake.toggles)
		}
	}
	applyWebDevTools("windows", nil)
	applyWebDevTools("darwin", nil)
}

// TestWebWindowKeyOf 验证窗口到内置浏览器复用键的反查：nil、未登记窗口、
// 空映射返回 false；登记后可各自命中，多窗口时只返回对应键。
func TestWebWindowKeyOf(t *testing.T) {
	app := &App{}
	if key, ok := app.webWindowKeyOf(nil); ok || key != "" {
		t.Errorf("nil 窗口应返回 (\"\", false)，实际 (%q, %v)", key, ok)
	}
	// 映射为 nil 时不 panic。
	if key, ok := app.webWindowKeyOf(&mygo.Window{}); ok || key != "" {
		t.Errorf("未登记窗口应返回 (\"\", false)，实际 (%q, %v)", key, ok)
	}

	accountWin := &mygo.Window{}
	panelWin := &mygo.Window{}
	app.webviews = map[string]*webWindow{
		"account:1":     {win: accountWin},
		"panel:1:2":     {win: panelWin},
		"account:empty": nil, // 空条目不得影响匹配
	}
	for _, tc := range []struct {
		name string
		win  *mygo.Window
		want string
	}{
		{"账号窗口", accountWin, "account:1"},
		{"面板窗口", panelWin, "panel:1:2"},
	} {
		key, ok := app.webWindowKeyOf(tc.win)
		if !ok || key != tc.want {
			t.Errorf("%s 应返回 (%q, true)，实际 (%q, %v)", tc.name, tc.want, key, ok)
		}
	}
	if key, ok := app.webWindowKeyOf(&mygo.Window{}); ok || key != "" {
		t.Errorf("未知窗口应返回 (\"\", false)，实际 (%q, %v)", key, ok)
	}
}

// TestToggleWebDevToolsNoop 验证非内置浏览器窗口触发时静默无操作且不 panic：
// nil 窗口、未登记窗口、菜单项以 nil 参数回调都安全。
func TestToggleWebDevToolsNoop(t *testing.T) {
	app := &App{}
	app.toggleWebDevTools(nil)
	app.toggleWebDevTools(&mygo.Window{})

	// 登记过的窗口若拿不到页面也直接返回（零值窗口的 Page() 为 nil）。
	registered := &mygo.Window{}
	app.webviews = map[string]*webWindow{"account:1": {win: registered}}
	app.toggleWebDevTools(registered)

	menu := app.Menu()
	item := menu.ItemByID("view.devtools")
	if item == nil || item.Click == nil {
		t.Fatal("菜单中找不到带 Click 的「开发者工具」")
	}
	item.Click(nil, nil)
	item.Click(nil, &mygo.Window{})
}

// TestOpenAccountURLHonorsSetting 验证「打开域名」按设置分流：默认应用内不调用系统浏览器，
// 切换后交给系统浏览器。
func TestOpenAccountURLHonorsSetting(t *testing.T) {
	opener := &fakeOpener{}
	app, s := testApp(t, config{opener: opener})
	acc := s.AddAccount(domain.Account{ID: storage.NewID(), Name: "前台", URL: "admin.example.com"})

	app.OpenAccountURL(acc.ID)
	if len(opener.calls) != 0 {
		t.Fatalf("默认应在应用内打开，不应调用系统浏览器：%q", opener.calls)
	}

	s.SetLinksInBrowser(true)
	app.OpenAccountURL(acc.ID)
	if want := "url:http://admin.example.com"; !slices.Contains(opener.calls, want) {
		t.Errorf("切换后调用为 %q，期望含 %q", opener.calls, want)
	}
}

// TestLinkOpenSettingsPersist 验证两个设置开关写入后立即生效并落盘。
func TestLinkOpenSettingsPersist(t *testing.T) {
	dir := t.TempDir()
	app, s := testAppDir(t, dir, config{})

	if app.AutoFillAllowed() {
		t.Fatal("默认不应允许自动填充")
	}
	app.setLinksInBrowser(true)
	app.setAutoFillPassword(true)
	if !s.Settings().LinksInBrowser || !s.Settings().AutoFillPassword {
		t.Fatalf("内存设置未更新：%+v", s.Settings())
	}
	if !app.AutoFillAllowed() {
		t.Error("开启后 AutoFillAllowed 应为 true")
	}

	_, again := testAppDir(t, dir, config{})
	if !again.Settings().LinksInBrowser || !again.Settings().AutoFillPassword {
		t.Errorf("设置未落盘：%+v", again.Settings())
	}
}
