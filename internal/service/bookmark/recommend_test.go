// 文件：recommend_test.go
// 功能：验证每日推荐服务：大模型成功 / 解析失败 / 网络失败时的降级、离线规则稳定性、
//       新书签去重与非法地址处理、海报卡片内容组装。
// 作者：Portal
// 日期：2026-12-31

package bookmark

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/llm"
)

// sampleExisting 返回两条已有书签，供推荐输入使用。
func sampleExisting() []domain.Bookmark {
	return []domain.Bookmark{
		{ID: "b1", Title: "Go 文档", URL: "https://go.dev/doc/", Summary: "官方文档", Frequent: true, VisitCount: 8},
		{ID: "b2", Title: "MDN", URL: "https://developer.mozilla.org/zh-CN/", Summary: "Web 参考", Favorite: true},
	}
}

// newLLM 用给定服务地址构造一个可用的大模型客户端。
func newLLM(t *testing.T, endpoint string) *llm.Client {
	t.Helper()
	return llm.New(endpoint, "gpt-test", "sk-test", http.DefaultClient, 2*time.Second)
}

// TestGenerateLLMSuccess 验证大模型返回合法 JSON 时采用其推荐与文案，并标记来源为 llm。
func TestGenerateLLMSuccess(t *testing.T) {
	var gotAuth, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		content := `{"added":{"id":"b2","title":"MDN","url":"https://developer.mozilla.org/zh-CN/","copy":"今天读读 MDN 的新特性。"},` +
			`"new":{"title":"Go Blog","url":"https://go.dev/blog/","summary":"官方博客","category":"学习","copy":"官方博客值得一读。"}}`
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":` + quoteJSON(content) + `}}]}`))
	}))
	defer srv.Close()

	rec := NewRecommender(newLLM(t, srv.URL+"/v1")).Generate(context.Background(), Input{
		Date: "2026-12-31", Existing: sampleExisting(), Categories: []string{"学习", "工具"},
	})
	if rec.Source != domain.RecommendSourceLLM {
		t.Fatalf("来源应为 llm，得到 %q", rec.Source)
	}
	if rec.Date != "2026-12-31" || rec.GeneratedAt.IsZero() {
		t.Fatalf("日期或生成时间缺失：%+v", rec)
	}
	if rec.AddedID != "b2" || rec.AddedTitle != "MDN" || rec.CopyAdded != "今天读读 MDN 的新特性。" {
		t.Fatalf("已添加推荐不符：%+v", rec)
	}
	if rec.NewTitle != "Go Blog" || rec.NewURL != "https://go.dev/blog/" || rec.NewSummary != "官方博客" || rec.CopyNew != "官方博客值得一读。" {
		t.Fatalf("新书签推荐不符：%+v", rec)
	}
	if gotAuth != "Bearer sk-test" || gotPath != "/v1/chat/completions" {
		t.Fatalf("请求未按 OpenAI 兼容格式发出：auth=%q path=%q", gotAuth, gotPath)
	}
}

// quoteJSON 把一段 JSON 文本转成可作为 JSON 字符串内嵌的形式。
func quoteJSON(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	s = strings.ReplaceAll(s, "\r", `\r`)
	s = strings.ReplaceAll(s, "\t", `\t`)
	return `"` + s + `"`
}

// TestGenerateLLMCodeFence 验证回复带 ```json 代码块包裹时也能解析。
func TestGenerateLLMCodeFence(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		content := "```json\n{\"added\":{\"id\":\"b1\",\"copy\":\"重温 Go 文档\"},\"new\":{\"title\":\"Awesome Go\",\"url\":\"https://github.com/avelino/awesome-go\",\"copy\":\"精选 Go 资源\"}}\n```"
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":` + quoteJSON(content) + `}}]}`))
	}))
	defer srv.Close()
	rec := NewRecommender(newLLM(t, srv.URL)).Generate(context.Background(), Input{
		Date: "2026-12-31", Existing: sampleExisting(),
	})
	if rec.Source != domain.RecommendSourceLLM {
		t.Fatalf("代码块包裹也应视为大模型结果，来源 %q", rec.Source)
	}
	if rec.AddedID != "b1" || rec.NewURL != "https://github.com/avelino/awesome-go" {
		t.Fatalf("解析结果不符：%+v", rec)
	}
}

// TestGenerateLLMDegradesToOffline 验证大模型返回非 JSON、HTTP 错误、网络异常或超时都降级为离线推荐。
func TestGenerateLLMDegradesToOffline(t *testing.T) {
	cases := []struct {
		name string
		body string
		code int
	}{
		{"解析失败", `{"choices":[{"message":{"content":"我觉得都挺好"}}]}`, 200},
		{"服务报错", `{"error":{"message":"401 invalid key"}}`, 401},
		{"空响应", `{"choices":[]}`, 200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.code)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			in := Input{Date: "2026-12-31", Existing: sampleExisting()}
			rec := NewRecommender(newLLM(t, srv.URL)).Generate(context.Background(), in)
			if rec.Source != domain.RecommendSourceOffline {
				t.Fatalf("失败时应降级离线，来源 %q", rec.Source)
			}
			if rec.AddedID == "" || rec.NewURL == "" || rec.CopyAdded == "" || rec.CopyNew == "" {
				t.Fatalf("离线推荐内容不完整：%+v", rec)
			}
		})
	}

	// 网络不可达：直接使用一个已关闭的服务地址。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	addr := srv.URL
	srv.Close()
	rec := NewRecommender(newLLM(t, addr)).Generate(context.Background(), Input{Date: "2026-12-31", Existing: sampleExisting()})
	if rec.Source != domain.RecommendSourceOffline {
		t.Fatalf("网络失败时应降级离线，来源 %q", rec.Source)
	}
}

// TestGenerateLLMInvalidNewFallsBackHalf 验证大模型给出的新书签非法或重复时只替换新书签这一半，
// 保留已添加推荐与大模型文案。
func TestGenerateLLMInvalidNewFallsBackHalf(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		content := `{"added":{"id":"b1","copy":"大模型文案"},"new":{"title":"重复站点","url":"https://go.dev/doc","summary":"x","copy":"大模型新站文案"}}`
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":` + quoteJSON(content) + `}}]}`))
	}))
	defer srv.Close()
	rec := NewRecommender(newLLM(t, srv.URL)).Generate(context.Background(), Input{
		Date: "2026-12-31", Existing: sampleExisting(),
	})
	if rec.Source != domain.RecommendSourceLLM {
		t.Fatalf("来源应为 llm，得到 %q", rec.Source)
	}
	if rec.AddedID != "b1" || rec.CopyAdded != "大模型文案" {
		t.Fatalf("已添加推荐与文案应保留大模型结果：%+v", rec)
	}
	if strings.Contains(rec.NewURL, "go.dev/doc") {
		t.Fatalf("重复的新书签应被替换为离线候选，得到 %q", rec.NewURL)
	}
	if rec.NewURL == "" || rec.NewTitle == "" {
		t.Fatalf("降级的新书签不应为空：%+v", rec)
	}
}

// TestGenerateLLMUnknownAddedFallsBack 验证大模型点名的已添加书签不存在时回落为离线挑选。
func TestGenerateLLMUnknownAddedFallsBack(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		content := `{"added":{"id":"missing","title":"不存在"},"new":{"title":"新站","url":"https://example.org/","summary":"s","copy":"c"}}`
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":` + quoteJSON(content) + `}}]}`))
	}))
	defer srv.Close()
	rec := NewRecommender(newLLM(t, srv.URL)).Generate(context.Background(), Input{
		Date: "2026-12-31", Existing: sampleExisting(),
	})
	if rec.Source != domain.RecommendSourceLLM {
		t.Fatalf("来源应为 llm，得到 %q", rec.Source)
	}
	if rec.AddedID != "b1" && rec.AddedID != "b2" {
		t.Fatalf("已添加应回落到已有书签之一，得到 %q", rec.AddedID)
	}
}

// TestOfflineStableAndAvoidsExisting 验证离线推荐对同一天稳定、新书签避开已添加地址。
func TestOfflineStableAndAvoidsExisting(t *testing.T) {
	in := Input{Date: "2026-12-31", Existing: sampleExisting()}
	r := NewRecommender(nil)
	a := r.Generate(context.Background(), in)
	b := r.Generate(context.Background(), in)
	if a.Source != domain.RecommendSourceOffline {
		t.Fatalf("无客户端时应为离线来源，得到 %q", a.Source)
	}
	if a.AddedID != b.AddedID || a.NewURL != b.NewURL || a.CopyAdded != b.CopyAdded || a.CopyNew != b.CopyNew {
		t.Fatalf("同一天离线结果应稳定：\n%+v\n%+v", a, b)
	}
	if a.AddedID != "b1" && a.AddedID != "b2" {
		t.Fatalf("离线已添加应来自现有书签，得到 %q", a.AddedID)
	}
	if a.NewURL == "" || a.CopyNew == "" || a.CopyAdded == "" {
		t.Fatalf("离线推荐不应缺少字段：%+v", a)
	}
	for _, cur := range curatedSites {
		if cur.URL == a.NewURL && (cur.URL == in.Existing[0].URL || cur.URL == in.Existing[1].URL) {
			t.Fatalf("新书签不应与已添加重复：%q", a.NewURL)
		}
	}

	// 把所有内置候选都加进来后，仍会返回候选（界面会提示已添加），但不会崩溃。
	all := make([]domain.Bookmark, 0, len(curatedSites))
	for i, c := range curatedSites {
		all = append(all, domain.Bookmark{ID: "c" + string(rune('a'+i)), URL: c.URL, Title: c.Title})
	}
	rec := r.Generate(context.Background(), Input{Date: "2026-12-31", Existing: all})
	if rec.NewURL == "" {
		t.Fatal("候选全部已添加时仍应返回一个候选地址供界面提示")
	}
}

// TestOfflineNoExisting 验证没有任何书签时，离线推荐只给出新书签、不编造已添加项。
func TestOfflineNoExisting(t *testing.T) {
	rec := NewRecommender(nil).Generate(context.Background(), Input{Date: "2026-12-31"})
	if rec.AddedID != "" || rec.AddedURL != "" || rec.CopyAdded != "" {
		t.Fatalf("无已有书签时不应有已添加推荐：%+v", rec)
	}
	if rec.NewURL == "" || rec.NewTitle == "" || rec.CopyNew == "" {
		t.Fatalf("应给出新书签推荐：%+v", rec)
	}
}

// TestOfflineSkipsBlankURL 验证 URL 为空的隐藏占位不参与推荐。
func TestOfflineSkipsBlankURL(t *testing.T) {
	existing := []domain.Bookmark{
		{ID: "h1", Hidden: true}, // 未解锁占位：URL 为空
		{ID: "b1", Title: "Go 文档", URL: "https://go.dev/doc/"},
	}
	rec := NewRecommender(nil).Generate(context.Background(), Input{Date: "2026-12-31", Existing: existing})
	if rec.AddedID != "b1" {
		t.Fatalf("应跳过空 URL 的占位，选中 b1，得到 %q", rec.AddedID)
	}
}

// TestPosterCard 验证海报卡片字段来自书签与推荐文案，零值日期回落当前时间。
func TestPosterCard(t *testing.T) {
	b := domain.Bookmark{Title: "Go 文档", URL: "https://go.dev/doc/", Summary: "官方文档", Category: "学习"}
	at := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	card := PosterCard(b, "今日推荐", at)
	if card.Title != "Go 文档" || card.Host != "go.dev" || card.Summary != "官方文档" ||
		card.Category != "学习" || card.Copy != "今日推荐" || card.URL != b.URL ||
		!card.Date.Equal(at) || card.Brand == "" {
		t.Fatalf("海报卡片字段不符：%+v", card)
	}
	empty := PosterCard(domain.Bookmark{URL: "https://example.com/path"}, "", time.Time{})
	if empty.Title != "example.com" || empty.Copy != "" || !empty.Date.IsZero() {
		t.Fatalf("空标题应回落域名、零值日期原样传给海报（由渲染层补当前时间）：%+v", empty)
	}
}

// TestGenerateEmptyDate 验证 Date 为空时按生成器时钟补日期。
func TestGenerateEmptyDate(t *testing.T) {
	r := NewRecommender(nil)
	fixed := time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)
	r.now = func() time.Time { return fixed }
	rec := r.Generate(context.Background(), Input{})
	if rec.Date != "2026-12-31" || !rec.GeneratedAt.Equal(fixed) {
		t.Fatalf("空日期应按时钟补齐：%+v", rec)
	}
}
