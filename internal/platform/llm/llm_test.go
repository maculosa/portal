// 文件：llm_test.go
// 功能：用本地 httptest 服务验证 OpenAI 兼容客户端：请求体、鉴权头、成功解析与各类错误。
// 作者：Portal
// 日期：2026-12-31

package llm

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

// TestCompleteSuccess 验证请求路径、鉴权头、请求体与回复解析。
func TestCompleteSuccess(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"  你好，推荐这个  "}}]}`))
	}))
	defer srv.Close()

	c := New(srv.URL+"/v1/", "gpt-test", "sk-secret", srv.Client(), 5*time.Second)
	if !c.Configured() {
		t.Fatal("应有配置")
	}
	got, err := c.Complete(context.Background(), []Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "hi"},
	}, 0.4, 300)
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if got != "你好，推荐这个" {
		t.Fatalf("回复应去空白，得到 %q", got)
	}
	if gotPath != "/v1/chat/completions" {
		t.Fatalf("路径应为 /v1/chat/completions，得到 %q", gotPath)
	}
	if gotAuth != "Bearer sk-secret" {
		t.Fatalf("鉴权头不符：%q", gotAuth)
	}
	if gotBody.Model != "gpt-test" || len(gotBody.Messages) != 2 || gotBody.Temperature != 0.4 || gotBody.MaxTokens != 300 {
		t.Fatalf("请求体不符：%+v", gotBody)
	}
}

// TestCompleteEndpointWithSuffix 验证 endpoint 已含 /chat/completions 时原样使用。
func TestCompleteEndpointWithSuffix(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer srv.Close()
	c := New(srv.URL+"/api/chat/completions", "m", "k", srv.Client(), time.Second)
	if _, err := c.Complete(context.Background(), []Message{{Role: "user", Content: "x"}}, 0, 0); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if gotPath != "/api/chat/completions" {
		t.Fatalf("路径不应重复拼接，得到 %q", gotPath)
	}
}

// TestCompleteErrors 验证未配置、超时、状态码、空响应与取消。
func TestCompleteErrors(t *testing.T) {
	if _, err := New("", "m", "k", nil, 0).Complete(context.Background(), []Message{{Role: "user", Content: "x"}}, 0, 0); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("缺 Endpoint 应 ErrNotConfigured，得到 %v", err)
	}
	if _, err := New("http://x", "m", "", nil, 0).Complete(context.Background(), []Message{{Role: "user", Content: "x"}}, 0, 0); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("缺 Key 应 ErrNotConfigured，得到 %v", err)
	}
	if _, err := New("http://x", "m", "k", nil, 0).Complete(context.Background(), nil, 0, 0); !errors.Is(err, ErrEmpty) {
		t.Fatalf("空消息应 ErrEmpty，得到 %v", err)
	}

	var handler http.HandlerFunc
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler(w, r)
	}))
	defer srv.Close()

	// 非 2xx：优先取 error.message。
	handler = func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"invalid api key"}}`))
	}
	_, err := New(srv.URL, "m", "k", srv.Client(), time.Second).Complete(context.Background(), []Message{{Role: "user", Content: "x"}}, 0, 0)
	if !errors.Is(err, ErrStatus) || !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "invalid api key") {
		t.Fatalf("应返回带状态码与说明的 ErrStatus，得到 %v", err)
	}
	var se interface{ HTTPStatus() int }
	if !errors.As(err, &se) || se.HTTPStatus() != http.StatusUnauthorized {
		t.Fatalf("HTTPStatus 应为 401，得到 %v", err)
	}

	// 非 JSON 错误体：截断保留原文。
	handler = func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(strings.Repeat("x", maxErrorBody+50)))
	}
	_, err = New(srv.URL, "m", "k", srv.Client(), time.Second).Complete(context.Background(), []Message{{Role: "user", Content: "x"}}, 0, 0)
	if !errors.Is(err, ErrStatus) || !strings.Contains(err.Error(), "…") {
		t.Fatalf("超长错误体应被截断，得到 %v", err)
	}

	// 空响应与无 choices。
	handler = func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"choices":[]}`)) }
	if _, err := New(srv.URL, "m", "k", srv.Client(), time.Second).Complete(context.Background(), []Message{{Role: "user", Content: "x"}}, 0, 0); !errors.Is(err, ErrEmpty) {
		t.Fatalf("空 choices 应 ErrEmpty，得到 %v", err)
	}
	handler = func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`not json`)) }
	if _, err := New(srv.URL, "m", "k", srv.Client(), time.Second).Complete(context.Background(), []Message{{Role: "user", Content: "x"}}, 0, 0); !errors.Is(err, ErrEmpty) {
		t.Fatalf("坏 JSON 应 ErrEmpty，得到 %v", err)
	}
	handler = func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"   "}}]}`))
	}
	if _, err := New(srv.URL, "m", "k", srv.Client(), time.Second).Complete(context.Background(), []Message{{Role: "user", Content: "x"}}, 0, 0); !errors.Is(err, ErrEmpty) {
		t.Fatalf("空白内容应 ErrEmpty，得到 %v", err)
	}

	// 超时：handler 阻塞直到客户端超时。
	done := make(chan struct{})
	handler = func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-done:
		}
	}
	_, err = New(srv.URL, "m", "k", srv.Client(), 30*time.Millisecond).Complete(context.Background(), []Message{{Role: "user", Content: "x"}}, 0, 0)
	close(done)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("超时应返回 ErrTimeout，得到 %v", err)
	}

	// 请求错误：连接被拒绝的地址。
	if _, err := New("http://127.0.0.1:1", "m", "k", srv.Client(), 300*time.Millisecond).Complete(context.Background(), []Message{{Role: "user", Content: "x"}}, 0, 0); err == nil {
		t.Fatal("不可达地址应返回错误")
	}
}

// TestEndpointValid 验证设置页的地址校验规则。
func TestEndpointValid(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"https://api.openai.com/v1", true},
		{"http://localhost:11434/v1", true},
		{"", false},
		{"ftp://x/v1", false},
		{"api.openai.com/v1", false},
	}
	for _, tc := range cases {
		if got := EndpointValid(tc.in); got != tc.want {
			t.Errorf("EndpointValid(%q)=%v，期望 %v", tc.in, got, tc.want)
		}
	}
}
