package core

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestGitcodeUpdaterParsesArray 验证 GitLab 风格的数组响应：取第一项的
// tag_name / html_url / description / created_at。
func TestGitcodeUpdaterParsesArray(t *testing.T) {
	body := `[
		{"tag_name":"v0.3.0","html_url":"https://gitcode.com/x/releases/3","description":"版本说明","created_at":"2026-01-02T03:04:05Z"},
		{"tag_name":"v0.2.0","html_url":"https://gitcode.com/x/releases/2","created_at":"2025-12-01T00:00:00Z"}
	]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	got, err := NewGitcodeUpdater(srv.URL, "").Latest(context.Background())
	if err != nil {
		t.Fatalf("Latest 出错：%v", err)
	}
	if got.Version != "v0.3.0" {
		t.Errorf("版本应为 v0.3.0，得到 %q", got.Version)
	}
	if got.URL != "https://gitcode.com/x/releases/3" {
		t.Errorf("发布页地址不对：%q", got.URL)
	}
	if got.Notes != "版本说明" {
		t.Errorf("发布说明不对：%q", got.Notes)
	}
	want := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if !got.At.Equal(want) {
		t.Errorf("发布时间应为 %v，得到 %v", want, got.At)
	}
}

// TestGitcodeUpdaterWrappedAndFallback 验证被包一层的响应（{"releases":[...]}），
// 以及 tag_name 缺失时回落 name、html_url 缺失时回落 web_url。
func TestGitcodeUpdaterWrappedAndFallback(t *testing.T) {
	body := `{"releases":[{"name":"0.1.0","web_url":"https://gitcode.com/x/releases/1"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	got, err := NewGitcodeUpdater(srv.URL, "").Latest(context.Background())
	if err != nil {
		t.Fatalf("Latest 出错：%v", err)
	}
	if got.Version != "0.1.0" {
		t.Errorf("tag_name 缺失时应回落 name，得到 %q", got.Version)
	}
	if got.URL != "https://gitcode.com/x/releases/1" {
		t.Errorf("html_url 缺失时应回落 web_url，得到 %q", got.URL)
	}
	if !got.At.IsZero() {
		t.Errorf("没有时间字段时应为零值，得到 %v", got.At)
	}
}

// TestGitcodeUpdaterAuthHeaders 验证带令牌时会同时设置 GitLab 与 GitHub 两种鉴权头。
func TestGitcodeUpdaterAuthHeaders(t *testing.T) {
	var private, bearer string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		private = r.Header.Get("PRIVATE-TOKEN")
		bearer = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`[{"tag_name":"v1.0.0"}]`))
	}))
	defer srv.Close()

	if _, err := NewGitcodeUpdater(srv.URL, "tok-123").Latest(context.Background()); err != nil {
		t.Fatalf("Latest 出错：%v", err)
	}
	if private != "tok-123" {
		t.Errorf("PRIVATE-TOKEN 应为 tok-123，得到 %q", private)
	}
	if bearer != "Bearer tok-123" {
		t.Errorf("Authorization 应为 Bearer tok-123，得到 %q", bearer)
	}
}

// TestGitcodeUpdaterAuthError 验证 401/403 映射为 ErrUpdateAuth。
func TestGitcodeUpdaterAuthError(t *testing.T) {
	for _, code := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(code)
		}))
		_, err := NewGitcodeUpdater(srv.URL, "").Latest(context.Background())
		srv.Close()
		if !errors.Is(err, ErrUpdateAuth) {
			t.Errorf("HTTP %d 应返回 ErrUpdateAuth，得到 %v", code, err)
		}
	}
}

// TestGitcodeUpdaterNoRelease 验证 404 与空列表都映射为 ErrUpdateNoRelease。
func TestGitcodeUpdaterNoRelease(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{"404", http.StatusNotFound, ""},
		{"空数组", http.StatusOK, `[]`},
		{"空包一层", http.StatusOK, `{"releases":[]}`},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		}))
		_, err := NewGitcodeUpdater(srv.URL, "").Latest(context.Background())
		srv.Close()
		if !errors.Is(err, ErrUpdateNoRelease) {
			t.Errorf("%s 应返回 ErrUpdateNoRelease，得到 %v", c.name, err)
		}
	}
}

// TestGitcodeUpdaterOtherStatus 验证其它 HTTP 状态给出可读错误。
func TestGitcodeUpdaterOtherStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	_, err := NewGitcodeUpdater(srv.URL, "").Latest(context.Background())
	if err == nil || !strings.Contains(err.Error(), "HTTP 500") {
		t.Errorf("500 应给出含状态码的错误，得到 %v", err)
	}
}

// TestParseReleasesBadFormat 验证无法识别的响应体给出可读错误（并截断回显）。
func TestParseReleasesBadFormat(t *testing.T) {
	if _, err := parseReleases([]byte("not json")); err == nil {
		t.Fatal("非法 JSON 应报错")
	}
}

// TestParseReleasesEmptyVersion 验证响应里没有版本号时给出错误。
func TestParseReleasesEmptyVersion(t *testing.T) {
	var list []releasePayload
	if err := json.Unmarshal([]byte(`[{"html_url":"https://x"}]`), &list); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"html_url":"https://x"}]`))
	}))
	defer srv.Close()
	_, err := NewGitcodeUpdater(srv.URL, "").Latest(context.Background())
	if err == nil || !strings.Contains(err.Error(), "版本号") {
		t.Errorf("缺版本号应给出可读错误，得到 %v", err)
	}
}

// TestClip 验证截断：短文本原样、长文本加省略号、多字节字符不被截半。
func TestClip(t *testing.T) {
	if got := clip(" 短文本 ", 20); got != "短文本" {
		t.Errorf("短文本应去空白后原样返回，得到 %q", got)
	}
	long := strings.Repeat("a", 20)
	if got := clip(long, 5); got != "aaaaa…" {
		t.Errorf("长文本应截断并加省略号，得到 %q", got)
	}
	// 每个汉字 3 字节；截到 4 字节会落在字符中间，应退到 3 字节（一个完整汉字）。
	if got := clip("中文内容", 4); got != "中…" {
		t.Errorf("多字节截断应保持字符完整，得到 %q", got)
	}
}
