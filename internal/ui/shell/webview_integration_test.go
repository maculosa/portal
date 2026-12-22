//go:build webview_integration

package shell

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"cc.banmao.portal/portal/internal/ui/onboardstate"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "portal-webview-test-")
	if err != nil {
		panic(err)
	}
	mygo.App.SetName("Portal WebView Test")
	mygo.App.SetPath(mygo.PathUserData, dir)
	mygo.App.OnWindowAllClosed(func() {})
	code := 1
	mygo.App.WhenReady(func() {
		go func() {
			code = m.Run()
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		code = 1
	}
	os.RemoveAll(dir)
	os.Exit(code)
}

func TestWebWindowNative(t *testing.T) {
	closedServer := httptest.NewServer(http.NotFoundHandler())
	closedServer.Close()
	var recovered atomic.Bool
	serve := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/retry" && !recovered.Load() {
			http.Redirect(w, r, closedServer.URL, http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><title>Panel test</title><h1>Panel ready</h1><input autocomplete="username"><input type="password">`)
	})
	server := httptest.NewServer(serve)
	defer server.Close()
	tlsServer := httptest.NewTLSServer(serve)
	defer tlsServer.Close()
	main := mygo.NewWindow(mygo.WindowOptions{Hidden: true})
	defer main.Destroy()
	// onboardCtl 与 shell.New 保持一致：填充成功的提示会走 invalidate，
	// 空控制器会让通知路径空指针。
	app := &App{win: main, onboardCtl: onboardstate.NewController()}

	for _, tc := range []struct {
		name string
		url  string
		want string
	}{
		{"http", strings.TrimPrefix(server.URL, "http://"), "Panel ready"},
		{"connection_refused", closedServer.URL, "无法打开网页"},
		{"untrusted_certificate", tlsServer.URL, "无法打开网页"},
		{"retry", server.URL + "/retry", "无法打开网页"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var fill *webFill
			if tc.name == "retry" {
				host, _ := webHost(tc.url)
				fill = &webFill{username: "demo", password: "test-secret", host: host}
			}
			var w *mygo.Window
			mygo.RunOnMain(func() {
				w = app.newWebWindow(tc.name, tc.name, tc.url, fill)
			})
			defer w.Destroy()
			waitNativeWeb(t, w.Page(), `document.body && document.body.innerText.includes("`+tc.want+`")`)
			if tc.want == "无法打开网页" {
				if sameWebHost(w.Page().URL(), "127.0.0.1") {
					t.Fatal("错误页不应使用目标站点的来源")
				}
			}
			if fill != nil {
				var done bool
				mygo.RunOnMain(func() { done = fill.done })
				if done {
					t.Fatal("错误页不应消费自动填充任务")
				}
				recovered.Store(true)
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				defer cancel()
				if _, err := w.Page().EvalContext(ctx, `document.querySelector('a').click()`); err != nil {
					t.Fatal(err)
				}
				waitNativeWeb(t, w.Page(), `document.querySelector('input[autocomplete="username"]')?.value === "demo" && document.querySelector('input[type="password"]')?.value === "test-secret"`)
			}
		})
	}
}

// TestWebWindowDevTools 用真实窗口验证「开发者工具」路由：焦点不在内置浏览器
// 窗口时不打开检查器；命中内置浏览器窗口时 macOS / Linux 可开可关，Windows 只
// 断言调用不 panic（WebView2 无法由应用关闭，见 webDevToolsOpensOnly）。
func TestWebWindowDevTools(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><title>DevTools test</title><h1>DevTools ready</h1>`)
	}))
	defer server.Close()
	main := mygo.NewWindow(mygo.WindowOptions{Hidden: true})
	defer main.Destroy()
	app := &App{win: main, onboardCtl: onboardstate.NewController()}
	var w *mygo.Window
	mygo.RunOnMain(func() {
		w = app.newWebWindow("devtools", "devtools", strings.TrimPrefix(server.URL, "http://"), nil)
	})
	if w == nil {
		t.Fatal("未能创建内置浏览器窗口")
	}
	defer w.Destroy()
	waitNativeWeb(t, w.Page(), `document.body && document.body.innerText.includes("DevTools ready")`)

	// 主窗口（非内置浏览器窗口）触发时不得打开任何检查器。
	mygo.RunOnMain(func() { app.toggleWebDevTools(main) })
	if w.Page().IsDevToolsOpened() {
		t.Fatal("焦点在主窗口时不应打开内置浏览器的 DevTools")
	}
	// 未登记窗口触发时不 panic。
	mygo.RunOnMain(func() { app.toggleWebDevTools(nil) })
	mygo.RunOnMain(func() { app.toggleWebDevTools(&mygo.Window{}) })

	mygo.RunOnMain(func() { app.toggleWebDevTools(w) })
	if webDevToolsOpensOnly(runtime.GOOS) {
		return // Windows 只断言不 panic，不承诺关闭
	}
	waitDevToolsOpened(t, w.Page(), true)
	mygo.RunOnMain(func() { app.toggleWebDevTools(w) })
	waitDevToolsOpened(t, w.Page(), false)
}

// waitDevToolsOpened 轮询等待 DevTools 的开关状态到达期望值。
func waitDevToolsOpened(t *testing.T, page *mygo.Page, want bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		if page.IsDevToolsOpened() == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("DevTools 状态未变为 %v", want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func waitNativeWeb(t *testing.T, page *mygo.Page, expression string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		value, err := page.EvalContext(ctx, "!!("+expression+")")
		if value == true {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("未满足 %s；结果 %v；错误 %v", expression, value, err)
		case <-ticker.C:
		}
	}
}
