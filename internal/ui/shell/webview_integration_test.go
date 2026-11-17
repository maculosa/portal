//go:build webview_integration

package shell

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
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
	app := &App{win: main}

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
