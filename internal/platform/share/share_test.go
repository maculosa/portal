// 文件：share_test.go
// 功能：验证本地分享服务的路由、成功页与失效页、转义防注入、停服与未启动行为。
// 作者：Portal
// 日期：2026-12-31

package share

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// mapResolver 是测试用解析器：按 token 返回预设结果。
type mapResolver map[string]func() (Target, error)

// Resolve 实现 Resolver。
func (m mapResolver) Resolve(token string, _ time.Time) (Target, error) {
	fn, ok := m[token]
	if !ok {
		return Target{}, ErrNotFound
	}
	return fn()
}

// get 发起 GET 请求并返回状态码与响应体。
func get(t *testing.T, rawURL string) (int, string, http.Header) {
	t.Helper()
	resp, err := http.Get(rawURL)
	if err != nil {
		t.Fatalf("GET %s: %v", rawURL, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("读取响应：%v", err)
	}
	return resp.StatusCode, string(body), resp.Header
}

// TestShareServerServesPages 验证成功页、失效页、不存在页与转义。
func TestShareServerServesPages(t *testing.T) {
	res := mapResolver{
		"ok-token": func() (Target, error) {
			return Target{
				Title:     "示例 <书签>",
				Summary:   "一段摘要",
				Category:  "学习",
				URL:       "https://example.com/a?b=1&c=2",
				ExpiresAt: time.Now().Add(time.Hour),
				MaxVisits: 3,
				Visits:    1,
			}, nil
		},
		"gone-token": func() (Target, error) { return Target{}, ErrGone },
	}
	srv := New(res)
	addr, err := srv.Start("127.0.0.1", 0)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Stop()
	if !srv.Running() {
		t.Fatal("Start 后应处于运行状态")
	}
	if srv.Port() == 0 {
		t.Fatal("端口不应为 0")
	}
	if srv.Addr() != addr {
		t.Fatalf("Addr 应为 %q，得到 %q", addr, srv.Addr())
	}
	urls := srv.URLs("ok-token")
	if len(urls) == 0 || !strings.HasPrefix(urls[0], "http://127.0.0.1:") || !strings.HasSuffix(urls[0], "/s/ok-token") {
		t.Fatalf("URLs 首项应为本机链接，得到 %q", urls)
	}
	if srv.URLs("") != nil {
		t.Fatal("空 token 应返回 nil")
	}

	// 重复 Start 返回当前地址。
	again, err := srv.Start("127.0.0.1", 0)
	if err != nil || again != addr {
		t.Fatalf("重复 Start 应返回同一地址，得到 %q, %v", again, err)
	}

	// 成功页：转义用户内容、带跳转链接与安全头。
	code, body, header := get(t, "http://"+addr+"/s/ok-token")
	if code != http.StatusOK {
		t.Fatalf("成功页状态应为 200，得到 %d", code)
	}
	if !strings.Contains(body, "示例 &lt;书签&gt;") || strings.Contains(body, "示例 <书签>") {
		t.Fatalf("标题应被 HTML 转义：%s", body)
	}
	if !strings.Contains(body, `href="https://example.com/a?b=1&amp;c=2"`) {
		t.Fatalf("跳转链接应被转义且存在：%s", body)
	}
	if !strings.Contains(body, "学习") || !strings.Contains(body, "一段摘要") || !strings.Contains(body, "example.com") {
		t.Fatalf("页面应展示分类、摘要与域名：%s", body)
	}
	if header.Get("Referrer-Policy") != "no-referrer" || header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("安全头缺失：%v", header)
	}
	if header.Get("Cache-Control") != "no-store" {
		t.Fatalf("不应缓存分享页：%q", header.Get("Cache-Control"))
	}

	// 失效页：410。
	code, body, _ = get(t, "http://"+addr+"/s/gone-token")
	if code != http.StatusGone || !strings.Contains(body, "分享已失效") {
		t.Fatalf("失效链接应返回 410 与提示，得到 %d %s", code, body)
	}
	// 不存在：404。
	code, _, _ = get(t, "http://"+addr+"/s/no-such-token")
	if code != http.StatusNotFound {
		t.Fatalf("未知 token 应返回 404，得到 %d", code)
	}
	// 空 token 与超长 token：404。
	code, _, _ = get(t, "http://"+addr+"/s/")
	if code != http.StatusNotFound {
		t.Fatalf("空 token 应返回 404，得到 %d", code)
	}
	code, _, _ = get(t, "http://"+addr+"/s/"+strings.Repeat("a", maxTokenLen+1))
	if code != http.StatusNotFound {
		t.Fatalf("超长 token 应返回 404，得到 %d", code)
	}
	// 根路径：404。
	code, _, _ = get(t, "http://"+addr+"/")
	if code != http.StatusNotFound {
		t.Fatalf("根路径应返回 404，得到 %d", code)
	}
	// 非 GET/HEAD：405。
	resp, err := http.Post("http://"+addr+"/s/ok-token", "text/plain", strings.NewReader("x"))
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST 应返回 405，得到 %d", resp.StatusCode)
	}
	// HEAD：200 且无正文。
	req, _ := http.NewRequest(http.MethodHead, "http://"+addr+"/s/ok-token", nil)
	headResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("HEAD: %v", err)
	}
	headBody, _ := io.ReadAll(headResp.Body)
	headResp.Body.Close()
	if headResp.StatusCode != http.StatusOK || len(headBody) != 0 {
		t.Fatalf("HEAD 应 200 且无正文，得到 %d len=%d", headResp.StatusCode, len(headBody))
	}
}

// TestShareResolverUnexpectedError 验证解析器返回未知错误时按 404 兜底。
func TestShareResolverUnexpectedError(t *testing.T) {
	srv := New(mapResolver{
		"boom": func() (Target, error) { return Target{}, errors.New("db down") },
	})
	addr, err := srv.Start("127.0.0.1", 0)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Stop()
	code, _, _ := get(t, "http://"+addr+"/s/boom")
	if code != http.StatusNotFound {
		t.Fatalf("未知错误应兜底 404，得到 %d", code)
	}
}

// TestShareStartStopAndValidation 验证端口校验、缺少解析器与停止后的状态。
func TestShareStartStopAndValidation(t *testing.T) {
	if _, err := New(nil).Start("127.0.0.1", 0); err == nil {
		t.Fatal("缺少解析器应报错")
	}
	srv := New(mapResolver{})
	if _, err := srv.Start("127.0.0.1", 70000); err == nil {
		t.Fatal("非法端口应报错")
	}
	if srv.Running() || srv.Addr() != "" || srv.Port() != 0 || srv.URLs("x") != nil {
		t.Fatal("未启动时状态应为空")
	}
	// Stop 未启动时为空操作。
	srv.Stop()
	addr, err := srv.Start("127.0.0.1", 0)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	srv.Stop()
	if srv.Running() {
		t.Fatal("Stop 后不应运行")
	}
	if _, err := http.Get("http://" + addr + "/s/x"); err == nil {
		t.Fatal("Stop 后端口应已释放")
	}
	// 停止后可再次启动。
	if _, err := srv.Start("127.0.0.1", 0); err != nil {
		t.Fatalf("再次启动失败：%v", err)
	}
	srv.Stop()
}

// TestLanIPv4 验证返回的局域网地址都不为回环地址。
func TestLanIPv4(t *testing.T) {
	for _, ip := range lanIPv4() {
		if strings.HasPrefix(ip, "127.") {
			t.Fatalf("不应包含回环地址：%s", ip)
		}
	}
}
