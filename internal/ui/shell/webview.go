// 文件：webview.go
// 功能：通用应用内网页窗口：按业务键复用窗口，并在用户显式点击「登录」时
//       把账号与密码填入页面（只填不提交，域名不一致时跳过）。
//       账号域名与服务器面板共用这套窗口管理。
// 作者：Portal
// 日期：2026-11-15

package shell

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"strings"

	"github.com/egoist/mygo"

	"cc.banmao.portal/portal/internal/domain"
)

// 应用内网页窗口的默认尺寸（DIP）。
const (
	accountWebWidth     = 1100
	accountWebHeight    = 780
	accountWebMinWidth  = 520
	accountWebMinHeight = 420
)

// webWindow 是一个应用内网页窗口。
type webWindow struct {
	win *mygo.Window // 原生窗口；关闭后从映射删除
}

// webFill 是一次待执行的登录填充。
// 成员：username 登录账号（可空）；password 钥匙串读出的密码；
// host 目标 URL 的 host（小写、不含端口），用于校验页面域名；done 防止重复注入。
type webFill struct {
	username string
	password string
	host     string
	done     bool // 只在主线程读写
}

// openAccountWindow 打开或复用账号的应用内网页窗口。
//
// 参数：
//   - acc：要打开的账号；
//   - fill：登录填充任务；nil 表示只打开页面。
func (a *App) openAccountWindow(acc domain.Account, fill *webFill) {
	a.openWebWindow("account:"+acc.ID, acc.Name, acc.URL, fill)
}

// openWebWindow 打开或复用某个业务对象的应用内网页窗口。
//
// 参数：
//   - key：复用键（如 account:<ID>、panel:<服务器ID>:<面板ID>）；
//   - title：窗口标题；
//   - rawURL：要打开的网址（协议由 normalizeAddr 补齐）；
//   - fill：登录填充任务；nil 表示只打开页面。
func (a *App) openWebWindow(key, title, rawURL string, fill *webFill) {
	if w := a.webviewOf(key); w != nil {
		w.Show()
		w.Focus()
		if fill != nil {
			a.startFill(w, fill) // 窗口已加载，立即尝试填充
		}
		return
	}
	// 不在渲染回调里创建原生窗口：交给本帧之后的主线程轮次。
	a.postMain(func() { a.newWebWindow(key, title, rawURL, fill) })
}

// webviewOf 返回某个业务对象当前有效的应用内窗口；没有或已关闭时返回 nil。
//
// 参数：
//   - key：复用键。
//
// 返回：仍可用的窗口。
func (a *App) webviewOf(key string) *mygo.Window {
	v := a.webviews[key]
	if v == nil || v.win == nil || v.win.IsDestroyed() {
		return nil
	}
	return v.win
}

// newWebWindow 在主线程创建网页窗口，并挂好关闭清理与首个 DOMReady 填充。
// 先建隐藏窗口、注册回调，再加载 URL 并显示，避免首个 DOMReady 早于回调注册。
//
// 参数：
//   - key：复用键；
//   - title：窗口标题；
//   - rawURL：要打开的网址；
//   - fill：登录填充任务；nil 表示只打开页面。
//
// 返回：创建好的窗口。
func (a *App) newWebWindow(key, title, rawURL string, fill *webFill) *mygo.Window {
	if a.win == nil {
		return nil // 无窗口环境（单元测试）不创建原生窗口
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:     title,
		Hidden:    true,
		Width:     accountWebWidth,
		Height:    accountWebHeight,
		MinWidth:  accountWebMinWidth,
		MinHeight: accountWebMinHeight,
	})
	if a.webviews == nil {
		a.webviews = map[string]*webWindow{}
	}
	a.webviews[key] = &webWindow{win: w}
	w.OnClosed(func() {
		if v := a.webviews[key]; v != nil && v.win == w {
			delete(a.webviews, key)
		}
	})
	page := w.Page()
	page.OnDidFailLoad(func(err *mygo.LoadError) {
		// 使用空白源，避免错误页被当作目标站点触发凭据填充。
		page.LoadHTML(webLoadErrorHTML(rawURL, err), "")
	})
	if fill != nil {
		page.OnDOMReady(func() { a.startFill(w, fill) })
	}
	if err := page.LoadURL(normalizeAddr(rawURL)); err != nil {
		w.Destroy()
		a.notifyError("打开网页失败：" + err.Error())
		return w
	}
	w.Show()
	return w
}

func webLoadErrorHTML(rawURL string, loadErr *mygo.LoadError) string {
	address := normalizeAddr(rawURL)
	retry := ""
	if isWebURL(address) {
		u, err := url.Parse(address)
		if err == nil {
			u.User = nil
			address = u.String()
			retry = `<a href="` + html.EscapeString(address) + `">重试</a>`
		}
	}
	return `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">
<title>无法打开网页</title>
<style>
:root { color-scheme: light dark; font: 15px/1.6 system-ui, sans-serif; }
body { margin: 0; padding: 48px 24px; }
main { max-width: 640px; margin: auto; }
h1 { font-size: 24px; }
p { overflow-wrap: anywhere; }
.detail { opacity: .7; }
a { display: inline-block; padding: 8px 24px; border-radius: 8px; color: #fff; background: #1768c5; text-decoration: none; }
</style></head><body><main>
<h1>无法打开网页</h1>
<p>` + html.EscapeString(address) + `</p>
<p class="detail">` + html.EscapeString(loadErr.Description) + fmt.Sprintf("（错误码：%d）", loadErr.Code) + `</p>
<p>请检查面板地址、端口和网络连接。若使用 HTTPS，请确认服务器证书有效且受系统信任。</p>
<p>可将同一地址复制到系统浏览器中检查；也可在「设置 → 个人偏好」中切换为系统浏览器打开链接。</p>
` + retry + `</main></body></html>`
}

// startFill 在主线程启动一次填充：标记已执行后交给后台 goroutine，
// 避免在 DOMReady 回调里同步等待页面脚本。
//
// 参数：
//   - w：目标窗口；
//   - fill：填充任务。
func (a *App) startFill(w *mygo.Window, fill *webFill) {
	if fill == nil || fill.done || w == nil || w.IsDestroyed() {
		return
	}
	page := w.Page()
	if page == nil {
		return
	}
	// 初始空白页或尚未导航到目标页时不消费这次机会，等下一次 DOMReady。
	if !isWebURL(page.URL()) {
		return
	}
	fill.done = true
	go a.fillPage(w, fill)
}

// fillPage 校验页面域名并执行注入；结果回到主线程提示。
//
// 参数：
//   - w：目标窗口；
//   - fill：填充任务。
func (a *App) fillPage(w *mygo.Window, fill *webFill) {
	page := w.Page()
	if page == nil {
		return
	}
	if !sameWebHost(page.URL(), fill.host) {
		a.postMain(func() { a.notifyWarn("页面域名与目标域名不一致，已跳过自动填充") })
		return
	}
	res, err := page.Eval(accountFillScript(fill.username, fill.password))
	if err != nil {
		a.postMain(func() { a.notifyWarn("自动填充失败，请手动输入账号与密码") })
		return
	}
	result, _ := res.(map[string]any)
	if ok, _ := result["ok"].(bool); ok {
		a.postMain(func() { a.notifySuccess("已填入账号与密码，请确认后手动登录") })
		return
	}
	a.postMain(func() { a.notifyWarn("页面里没有找到可填写的登录输入框") })
}

// webHost 解析地址的 host（小写、不含端口）；缺少协议时按 https 处理。
// 只接受 http/https，其他协议返回 false。
//
// 参数：
//   - raw：网址或域名。
//
// 返回：host 与是否可用。
func webHost(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
	default:
		return "", false
	}
	return strings.ToLower(u.Hostname()), true
}

// sameWebHost 判断页面地址的 host 是否与目标 host 一致（忽略端口与大小写）。
//
// 参数：
//   - pageURL：页面当前地址；
//   - targetHost：账号 URL 的 host。
//
// 返回：一致且都是可用的 http/https 地址时为 true。
func sameWebHost(pageURL, targetHost string) bool {
	host, ok := webHost(pageURL)
	target := strings.ToLower(strings.TrimSpace(targetHost))
	return ok && host != "" && target != "" && host == target
}

// accountFillScript 生成登录页注入脚本：轮询查找账号与密码输入框，
// 用原生 setter 写入并派发 input / change 事件；不提交、不点击登录。
//
// 参数：
//   - username：登录账号，可空；
//   - password：密码，可空但不会与账号同时为空。
//
// 返回：可交给 Page.Eval 的 JavaScript。
func accountFillScript(username, password string) string {
	raw, err := json.Marshal([]string{username, password})
	if err != nil {
		raw = []byte(`["",""]`)
	}
	return `
(async () => {
  const [user, pass] = ` + string(raw) + `;
  const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));
  const visible = el => !!el && !el.disabled && !el.readOnly &&
    (el.offsetWidth > 0 || el.offsetHeight > 0 || el.getClientRects().length > 0);
  const setValue = (el, value) => {
    const proto = el.tagName === 'TEXTAREA' ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
    const setter = Object.getOwnPropertyDescriptor(proto, 'value').set;
    setter.call(el, value);
    el.dispatchEvent(new Event('input', { bubbles: true }));
    el.dispatchEvent(new Event('change', { bubbles: true }));
  };
  const userBox = () => Array.from(document.querySelectorAll(
    'input[autocomplete="username"], input[type="email"], input[name*="user" i],' +
    ' input[name*="account" i], input[type="text"], input:not([type])')).find(visible) || null;
  const passBox = () => Array.from(document.querySelectorAll(
    'input[type="password"], input[autocomplete="current-password"]')).find(visible) || null;
  for (let i = 0; i < 20; i++) {
    const u = userBox();
    const p = passBox();
    if (u && user) setValue(u, user);
    if (p && pass) setValue(p, pass);
    if (u || p) return { ok: true, user: !!u, pass: !!p };
    await sleep(250);
  }
  return { ok: false };
})()
`
}
