// 文件：enrich_test.go
// 功能：验证书签信息识别服务：网页元数据抓取、大模型分类（成功 / 归一化 / 代码块 /
//       非 JSON 单行）、大模型失败与未配置时的本地规则降级、抓取失败原因映射与纯函数。
// 作者：Portal
// 日期：2026-12-31

package bookmark

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/platform/llm"
	"cc.banmao.portal/portal/internal/platform/webmeta"
)

// enrichTestServer 起一个同时充当「网页」与「大模型接口」的本地服务：
// 路径 /v1/chat/completions 返回 modelReply，其余路径返回网页 pageHTML。
func enrichTestServer(t *testing.T, pageHTML string, modelReply func(w http.ResponseWriter)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/chat/completions" {
			modelReply(w)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(pageHTML))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// replyWithContent 返回一条 OpenAI 兼容的补全响应。
func replyWithContent(w http.ResponseWriter, content string) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"choices": []map[string]any{{"message": map[string]any{"content": content}}},
	})
}

// newTestEnricher 用本地服务构造抓取器与大模型客户端。
func newTestEnricher(srv *httptest.Server) *Enricher {
	fetcher := &webmeta.Fetcher{Client: srv.Client(), Timeout: 2 * time.Second}
	client := llm.New(srv.URL+"/v1", "gpt-test", "sk-test", srv.Client(), 2*time.Second)
	return NewEnricher(fetcher, client)
}

// TestEnrichWithLLMAndMeta 验证完整链路：抓取网页标题 / 摘要，大模型从现有分类中挑选，
// 请求体包含地址、标题、摘要与现有分类，结果来源标记为 llm。
func TestEnrichWithLLMAndMeta(t *testing.T) {
	var gotReq struct {
		Model    string `json:"model"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	page := `<html><head><title>Go 官方文档</title>` +
		`<meta name="description" content="Go 语言的官方文档与教程"></head></html>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/chat/completions" {
			_ = json.NewDecoder(r.Body).Decode(&gotReq)
			replyWithContent(w, `{"category":"学习"}`)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	}))
	defer srv.Close()
	res := newTestEnricher(srv).Enrich(context.Background(), EnrichInput{
		URL: srv.URL + "/doc", Categories: []string{"工作", "学习", "工具"},
	})
	if !res.FetchOK || res.FetchNote != "" {
		t.Fatalf("网页应抓取成功：%+v", res)
	}
	if res.Title != "Go 官方文档" || res.Summary != "Go 语言的官方文档与教程" {
		t.Errorf("标题 / 摘要应来自网页元数据：%+v", res)
	}
	if res.Category != "学习" || res.CategorySource != CategorySourceLLM {
		t.Errorf("分类应来自大模型：%+v", res)
	}
	if res.LLMNote != "" {
		t.Errorf("大模型成功时不应有失败说明：%q", res.LLMNote)
	}
	if len(gotReq.Messages) != 2 || gotReq.Messages[0].Role != "system" || gotReq.Messages[1].Role != "user" {
		t.Fatalf("应发送 system + user 两条消息：%+v", gotReq.Messages)
	}
	if gotReq.Model != "gpt-test" {
		t.Errorf("模型名应为 gpt-test，得到 %q", gotReq.Model)
	}
	for _, want := range []string{srv.URL + "/doc", "Go 官方文档", "Go 语言的官方文档与教程", "学习"} {
		if !strings.Contains(gotReq.Messages[1].Content, want) {
			t.Errorf("用户消息应包含 %q：%q", want, gotReq.Messages[1].Content)
		}
	}
}

// TestEnrichWithExistingTitleSummary 验证当前草稿里已有标题 / 摘要时传给大模型的是草稿值。
func TestEnrichWithExistingTitleSummary(t *testing.T) {
	var gotUser string
	page := `<html><head><title>网页标题</title></head></html>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/chat/completions" {
			var body struct {
				Messages []struct {
					Content string `json:"content"`
				} `json:"messages"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if len(body.Messages) > 1 {
				gotUser = body.Messages[1].Content
			}
			replyWithContent(w, `{"category":"工具"}`)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	}))
	defer srv.Close()
	res := newTestEnricher(srv).Enrich(context.Background(), EnrichInput{
		URL: srv.URL, Title: "手填标题", Summary: "手填摘要", Categories: []string{"工具"},
	})
	if res.Title != "网页标题" {
		t.Errorf("返回值仍应给出网页标题：%+v", res)
	}
	if !strings.Contains(gotUser, "手填标题") || !strings.Contains(gotUser, "手填摘要") {
		t.Errorf("应把草稿里的标题与摘要传给大模型：%q", gotUser)
	}
}

// TestEnrichLLMFallbackToRule 验证大模型失败（500 / 非 JSON / 回复不合法 / Empty 分类）时
// 降级到本地规则，并记录失败说明。
func TestEnrichLLMFallbackToRule(t *testing.T) {
	cases := []struct {
		name string
		body string
		code int
	}{
		{"服务 500", `{"error":{"message":"boom"}}`, http.StatusInternalServerError},
		{"回复不是 JSON", "抱歉，我无法分类", http.StatusOK},
		{"JSON 缺少 category", `{"foo":"bar"}`, http.StatusOK},
		{"模型返回未分类", `{"category":"未分类"}`, http.StatusOK},
	}
	page := `<html><head><title>Go 官方文档</title></head></html>`
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := enrichTestServer(t, page, func(w http.ResponseWriter) {
				w.WriteHeader(tc.code)
				_, _ = w.Write([]byte(tc.body))
			})
			res := newTestEnricher(srv).Enrich(context.Background(), EnrichInput{
				URL: srv.URL + "/doc", Categories: []string{"工作", "学习", "工具"},
			})
			if res.LLMNote != "大模型调用失败" {
				t.Errorf("应记录大模型失败说明，得到 %q", res.LLMNote)
			}
			if res.CategorySource != CategorySourceRule {
				t.Errorf("应降级为本地规则，得到 %+v", res)
			}
			// 标题里的「Go」命中学习关键词表（go.dev 域名不在 URL 里，标题含「文档」）。
			if res.Category != "学习" {
				t.Errorf("本地规则应命中学习，得到 %q", res.Category)
			}
		})
	}
}

// TestEnrichNoLLM 验证未配置大模型（nil 客户端 / 空 Key）时直接走本地规则；
// 规则匹配不到时不给出分类，同时记录未配置说明。
func TestEnrichNoLLM(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<html><head><title>个人主页</title></head></html>`))
	}))
	defer srv.Close()
	fetcher := &webmeta.Fetcher{Client: srv.Client(), Timeout: 2 * time.Second}

	t.Run("命中规则", func(t *testing.T) {
		enr := NewEnricher(fetcher, nil)
		// 本地服务返回的标题是「个人主页」；规则应凭地址里的 learn 命中学习。
		res := enr.Enrich(context.Background(), EnrichInput{
			URL: srv.URL + "/learn", Categories: []string{"工作", "学习", "工具"},
		})
		if res.LLMNote != "未配置或未启用大模型" {
			t.Errorf("应记录未配置说明，得到 %q", res.LLMNote)
		}
		if res.Category != "学习" || res.CategorySource != CategorySourceRule {
			t.Errorf("含 learn 的地址应命中学习：%+v", res)
		}
	})

	t.Run("空 Key 的客户端按未配置处理", func(t *testing.T) {
		enr := NewEnricher(fetcher, llm.New("http://example.invalid/v1", "m", "", srv.Client(), time.Second))
		res := enr.Enrich(context.Background(), EnrichInput{URL: srv.URL, Categories: []string{"工作"}})
		if res.LLMNote != "未配置或未启用大模型" {
			t.Errorf("空 Key 应按未配置处理：%+v", res)
		}
	})

	t.Run("未命中不给分类", func(t *testing.T) {
		enr := NewEnricher(fetcher, nil)
		res := enr.Enrich(context.Background(), EnrichInput{
			URL: srv.URL + "/about", Categories: []string{"工作", "学习"},
		})
		if res.Category != "" || res.CategorySource != "" {
			t.Errorf("匹配不到时不应给分类：%+v", res)
		}
	})

	t.Run("无现有分类", func(t *testing.T) {
		enr := NewEnricher(fetcher, nil)
		res := enr.Enrich(context.Background(), EnrichInput{URL: srv.URL + "/learn"})
		if res.Category != "" {
			t.Errorf("没有现有分类时不应建议分类：%+v", res)
		}
	})
}

// TestEnrichFetchFailures 验证抓取失败时的原因映射，且仍会尝试分类（本地规则）。
func TestEnrichFetchFailures(t *testing.T) {
	t.Run("404", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.NotFound(w, r)
		}))
		defer srv.Close()
		enr := NewEnricher(&webmeta.Fetcher{Client: srv.Client(), Timeout: time.Second}, nil)
		res := enr.Enrich(context.Background(), EnrichInput{URL: srv.URL + "/docs/tutorial", Categories: []string{"学习"}})
		if res.FetchOK || res.FetchNote != "网页返回 404" {
			t.Errorf("应记录 404：%+v", res)
		}
		if res.Category != "学习" {
			t.Errorf("抓取失败仍应按地址规则分类：%+v", res)
		}
	})

	t.Run("超时", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
		}))
		defer srv.Close()
		enr := NewEnricher(&webmeta.Fetcher{Client: srv.Client(), Timeout: 30 * time.Millisecond}, nil)
		res := enr.Enrich(context.Background(), EnrichInput{URL: srv.URL})
		if res.FetchNote != "请求超时" {
			t.Errorf("应记录超时：%+v", res)
		}
	})

	t.Run("非网页", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write([]byte("%PDF"))
		}))
		defer srv.Close()
		enr := NewEnricher(&webmeta.Fetcher{Client: srv.Client(), Timeout: time.Second}, nil)
		res := enr.Enrich(context.Background(), EnrichInput{URL: srv.URL})
		if res.FetchNote != "不是网页" {
			t.Errorf("应记录不是网页：%+v", res)
		}
	})

	t.Run("地址无效", func(t *testing.T) {
		enr := NewEnricher(nil, nil)
		res := enr.Enrich(context.Background(), EnrichInput{URL: "ftp://example.com", Categories: []string{"工具"}})
		if res.FetchNote != "地址无效" || res.Category != "" || res.LLMNote != "" {
			t.Errorf("地址无效应直接返回：%+v", res)
		}
	})

	t.Run("无抓取器", func(t *testing.T) {
		enr := NewEnricher(nil, nil)
		res := enr.Enrich(context.Background(), EnrichInput{URL: "https://go.dev/doc/", Categories: []string{"学习"}})
		if res.FetchOK || res.FetchNote != "" {
			t.Errorf("未注入抓取器时不报告抓取错误：%+v", res)
		}
		if res.Category != "学习" {
			t.Errorf("仍应做本地规则分类：%+v", res)
		}
	})
}

// TestParseCategoryResult 验证分类回复的解析：JSON、代码块、前后多余文字与纯文本单行。
func TestParseCategoryResult(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{`{"category":"学习"}`, "学习", true},
		{"```json\n{\"category\":\"工具\"}\n```", "工具", true},
		{`好的，结果是 {"category":"阅读"}。`, "阅读", true},
		{`{"category":"  "}`, "", false},
		{`{"category":1}`, "", false},
		{`{"foo":"bar"}`, "", false},
		{"阅读", "阅读", true},
		{"  工具  ", "工具", true},
		{`"学习"`, "学习", true},
		{"", "", false},
		{"\n\n第一行\n第二行", "第一行", true},
		{strings.Repeat("长", 40), "", false},
	}
	for _, tc := range cases {
		got, ok := parseCategoryResult(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("parseCategoryResult(%q) = (%q, %v)，期望 (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

// TestNormalizeSuggestedCategory 验证分类名归一化：占位词丢弃、现有分类沿用原写法、新分类按上限截断。
func TestNormalizeSuggestedCategory(t *testing.T) {
	cats := []string{"工作", "Learning"}
	cases := []struct {
		raw, want string
	}{
		{" 学习 ", "学习"},
		{"learning", "Learning"},
		{"未分类", ""},
		{"无", ""},
		{"", ""},
		{"「工具」", "工具"},
		{strings.Repeat("类", 40), strings.Repeat("类", 32)},
	}
	for _, tc := range cases {
		if got := normalizeSuggestedCategory(tc.raw, cats); got != tc.want {
			t.Errorf("normalizeSuggestedCategory(%q) = %q，期望 %q", tc.raw, got, tc.want)
		}
	}
}

// TestLocalCategory 验证本地规则：现有分类名命中优先、默认关键词表映射、大小写与无匹配。
func TestLocalCategory(t *testing.T) {
	cats := []string{"工作", "学习", "工具", "阅读"}
	cases := []struct {
		name             string
		url, title, summ string
		categories       []string
		want             string
	}{
		{"地址关键字", "https://go.dev/doc/", "", "", cats, "学习"},
		{"标题里的现有分类名", "https://example.com", "学习计划", "", cats, "学习"},
		{"摘要关键字", "https://example.com", "", "一个在线转换工具", cats, "工具"},
		{"大小写匹配", "https://example.com", "My LEARNING notes", "", []string{"learning"}, "learning"},
		{"不匹配", "https://example.com", "随便看看", "", cats, ""},
		{"无现有分类", "https://go.dev/doc/", "", "", nil, ""},
		{"规则分类不存在于现有清单", "https://go.dev/doc/", "", "", []string{"杂项"}, ""},
		{"空输入", "", "", "", cats, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := localCategory(tc.url, tc.title, tc.summ, tc.categories); got != tc.want {
				t.Errorf("localCategory = %q，期望 %q", got, tc.want)
			}
		})
	}
}

// TestFetchErrText 验证抓取错误到可读原因的映射与兜底。
func TestFetchErrText(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{webmeta.ErrInvalidURL, "地址无效"},
		{webmeta.ErrTimeout, "请求超时"},
		{webmeta.ErrNotHTML, "不是网页"},
		{webmeta.ErrStatus, "网页返回错误状态"},
		{errors.New("boom"), "无法连接网站"},
	}
	for _, tc := range cases {
		if got := fetchErrText(tc.err); got != tc.want {
			t.Errorf("fetchErrText(%v) = %q，期望 %q", tc.err, got, tc.want)
		}
	}
	// 带状态码时展示具体码。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad", http.StatusBadGateway)
	}))
	defer srv.Close()
	_, err := (&webmeta.Fetcher{Client: srv.Client(), Timeout: time.Second}).Fetch(context.Background(), srv.URL)
	if got := fetchErrText(err); got != "网页返回 502" {
		t.Errorf("状态错误应带码，得到 %q", got)
	}
}

// TestItoaAndClipRunes 验证状态码转换与按字符裁剪。
func TestItoaAndClipRunes(t *testing.T) {
	if itoa(0) != "0" || itoa(404) != "404" || itoa(-7) != "-7" {
		t.Errorf("itoa 结果不符：%s %s %s", itoa(0), itoa(404), itoa(-7))
	}
	if got := clipRunes("  你好世界  ", 2); got != "你好" {
		t.Errorf("clipRunes 应截断到 2 个字符：%q", got)
	}
	if got := clipRunes("短", 5); got != "短" {
		t.Errorf("未超长应原样返回：%q", got)
	}
	if got := clipRunes("abc", 0); got != "abc" {
		t.Errorf("上限为 0 时不截断：%q", got)
	}
}
