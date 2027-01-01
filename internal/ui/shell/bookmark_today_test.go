// 文件：internal/ui/shell/bookmark_today_test.go
// 功能：今日页「每日书签推荐」卡片的验收测试：空书签引导、离线推荐展示、打开 / 预览 /
//       添加 / 换一批、推荐书签已被移除、大模型接入成功与失败降级、未配置与密码库锁定的回退。
// 作者：Portal
// 日期：2026-12-31

package shell

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/workstate"
)

// enterToday 把已完成引导的应用落到今日页并返回首帧测试器；
// 首帧渲染会触发当日推荐的生成，所以种子书签要先写入存储再调用它。
func enterToday(t *testing.T, app *App, s *storage.Store) *ui.Tester {
	t.Helper()
	s.SetOnboarded()
	app.router.Replace(startPath(s))
	return ui.NewTester(app.View, 1100, 720)
}

// todayApp 构造一个已完成引导、落在今日页的应用与测试器（空库场景）。
func todayApp(t *testing.T, cfg config) (*App, *storage.Store, *ui.Tester) {
	t.Helper()
	app, s := testApp(t, cfg)
	return app, s, enterToday(t, app, s)
}

// TestBookmarkTodayCardEmptyLibrary 验证书签库为空时：仍展示「离线推荐」的新书签推荐，
// 且不出现「已添加」区块；离线提示指向设置里的大模型配置入口。
func TestBookmarkTodayCardEmptyLibrary(t *testing.T) {
	_, s, tt := todayApp(t, config{})
	tt.Frame()

	for _, want := range []string{"每日书签推荐", "离线推荐", "今日推荐 · 新发现", "添加今日推荐新书签"} {
		if !tt.HasText(want) {
			t.Errorf("空书签时今日页应显示 %q：%q", want, tt.Texts())
		}
	}
	if tt.HasText("今日推荐 · 已添加") {
		t.Errorf("空书签时不应出现已添加区块：%q", tt.Texts())
	}
	rec, ok := s.DailyRecommend(workstate.TodayStr())
	if !ok {
		t.Fatal("首帧应生成当天推荐缓存")
	}
	if rec.AddedID != "" || rec.AddedURL != "" {
		t.Errorf("无书签时不应有已添加推荐：%+v", rec)
	}
	if rec.NewURL == "" || rec.CopyNew == "" {
		t.Errorf("无书签时仍应推荐带文案的新网站：%+v", rec)
	}
	if rec.Source != domain.RecommendSourceOffline {
		t.Errorf("无大模型配置时应为离线推荐，得到 %q", rec.Source)
	}
}

// TestBookmarkTodayCardNoRecommendable 验证只剩未解锁的隐藏占位（没有可推荐的自有书签）
// 且推荐缓存也为空时，卡片给出「先添加几条书签」引导并可跳到书签模块。
func TestBookmarkTodayCardNoRecommendable(t *testing.T) {
	app, s, tt := todayApp(t, config{})
	tt.Frame()
	// 抹掉首帧生成的缓存，只剩一条未解锁的隐藏占位，再重新计算。
	if !s.RemoveDailyRecommend(workstate.TodayStr()) {
		t.Fatal("应能删除当天推荐缓存")
	}
	if _, err := s.AddHiddenBookmark(domain.Bookmark{URL: "https://secret.example.com", Title: "内部后台"}); err != nil {
		t.Fatalf("添加隐藏书签：%v", err)
	}
	app.bookmarkCtl.Recommend.Generating = false
	rec, ok := app.todayBookmarkRecommend()
	if ok || rec.NewURL != "" {
		t.Fatalf("隐藏占位不应被当作可推荐书签：%+v ok=%v", rec, ok)
	}
	// 当前实现里离线推荐始终会给出一个新网站，因此引导分支只会在 NewURL 也为空时出现；
	// 这里手工写入一份全空缓存来覆盖该分支。
	s.SaveDailyRecommend(domain.DailyRecommend{Date: workstate.TodayStr(), Source: domain.RecommendSourceOffline})
	tt.Frame()

	for _, want := range []string{"每日书签推荐", "先添加几条书签", "去书签模块添加书签"} {
		if !tt.HasText(want) {
			t.Errorf("无可推荐书签时应显示引导 %q：%q", want, tt.Texts())
		}
	}
	if err := tt.Click("去书签模块添加书签"); err != nil {
		t.Fatalf("点击去添加书签：%v", err)
	}
	if got := app.router.Path(); got != pathBookmarks {
		t.Errorf("应跳到书签列表 %q，得到 %q", pathBookmarks, got)
	}
	if got := app.currentModule(); got != moduleBookmarks {
		t.Errorf("当前模块应为书签，得到 %q", got)
	}
}

// TestBookmarkTodayCardOfflineFlow 验证有书签时的离线推荐卡片：两个区块与文案、
// 离线提示、打开已添加 / 预览新书签 / 添加新书签 / 换一批，以及重复添加的保护。
func TestBookmarkTodayCardOfflineFlow(t *testing.T) {
	app, s := testApp(t, config{})
	id := seedBookmark(t, s, domain.Bookmark{
		URL: "https://go.dev/doc/", Title: "Go 官方文档", Summary: "Go 语言的官方文档与教程",
		Category: "学习", Frequent: true, Favorite: true,
	})
	tt := enterToday(t, app, s)
	tt.Frame()

	date := workstate.TodayStr()
	rec, ok := s.DailyRecommend(date)
	if !ok {
		t.Fatal("应生成当天推荐缓存")
	}
	if rec.AddedID != id || rec.AddedURL != "https://go.dev/doc/" {
		t.Errorf("已添加推荐应指向已有书签：%+v (id=%s)", rec, id)
	}
	if rec.NewURL == "" || rec.NewURL == rec.AddedURL {
		t.Errorf("应推荐一条未添加的新书签：%+v", rec)
	}
	if rec.Source != domain.RecommendSourceOffline {
		t.Errorf("默认应为离线推荐：%q", rec.Source)
	}
	if rec.CopyAdded == "" || rec.CopyNew == "" {
		t.Errorf("两条推荐都应有推荐文案：%+v", rec)
	}

	for _, want := range []string{
		"每日书签推荐", "离线推荐", "今日推荐 · 已添加", "今日推荐 · 新发现",
		"Go 官方文档", rec.NewTitle, rec.CopyAdded, rec.CopyNew,
		"未配置或未启用大模型，当前为本地规则离线推荐",
	} {
		if !tt.HasText(want) {
			t.Errorf("今日推荐卡片应显示 %q：%q", want, tt.Texts())
		}
	}
	if tt.HasText("AI 推荐") {
		t.Errorf("离线模式不应显示 AI 推荐：%q", tt.Texts())
	}

	// 打开已添加推荐：走应用内网页窗口并累计访问次数（不再交给系统浏览器）。
	web := &fakeWebOpen{}
	app.webOpen = web.record
	opener := app.opener.(*fakeOpener)
	if err := tt.Click("打开今日推荐书签"); err != nil {
		t.Fatalf("打开今日推荐书签：%v", err)
	}
	if key, title, url := web.last(); key != "bookmark:"+id || title != "Go 官方文档" || url != "https://go.dev/doc/" {
		t.Errorf("应在内置浏览器打开已添加书签：key=%q title=%q url=%q", key, title, url)
	}
	if len(opener.calls) != 0 {
		t.Errorf("打开书签不应调用系统浏览器：%v", opener.calls)
	}
	if b, ok := s.BookmarkByID(id); !ok || b.VisitCount != 1 {
		t.Errorf("打开推荐书签应记一次访问：%+v", b)
	}

	// 预览新书签：只打开浏览器，不写入书签库。
	before := len(s.BookmarkList())
	if err := tt.Click("打开今日推荐新书签"); err != nil {
		t.Fatalf("预览新书签：%v", err)
	}
	if len(opener.calls) == 0 || opener.calls[len(opener.calls)-1] != "url:"+rec.NewURL {
		t.Errorf("预览应打开新书签地址：%v", opener.calls)
	}
	if got := len(s.BookmarkList()); got != before {
		t.Errorf("预览不应添加书签：%d → %d", before, got)
	}

	// 添加新书签：写入书签库、出现「已添加到书签」提示与状态、落盘。
	if err := tt.Click("添加今日推荐新书签"); err != nil {
		t.Fatalf("添加今日推荐新书签：%v", err)
	}
	tt.Frame()
	if got := len(s.BookmarkList()); got != before+1 {
		t.Errorf("添加后应有 %d 条书签，得到 %d", before+1, got)
	}
	added, ok := s.BookmarkByURL(rec.NewURL)
	if !ok || added.Title != rec.NewTitle || added.Summary != rec.NewSummary {
		t.Errorf("新添加的书签字段应来自推荐：%+v", added)
	}
	if !tt.HasText("已添加到书签") {
		t.Errorf("添加后应提示已添加：%q", tt.Texts())
	}
	if _, ok := tt.Find("添加今日推荐新书签"); ok {
		t.Errorf("已添加后不应再出现添加按钮：%q", tt.Texts())
	}
	// 重复添加走保护分支：给出已在书签里的提示、不再新增（直接调用以观察同步提示）。
	app.pending = ""
	app.addRecommendedBookmark(rec)
	if !strings.Contains(app.pending, "这个地址已经在书签里了") {
		t.Errorf("重复添加应提示已在书签里：%q", app.pending)
	}
	if got := len(s.BookmarkList()); got != before+1 {
		t.Errorf("重复添加不应新增书签：%d", got)
	}
	app.pending = ""

	// 换一批：清掉缓存重新生成（离线规则下同一天结果稳定，但缓存时间会刷新）。
	oldGen := rec.GeneratedAt
	if err := tt.Click("刷新今日书签推荐"); err != nil {
		t.Fatalf("换一批：%v", err)
	}
	tt.Frame()
	if app.bookmarkCtl.Recommend.Generating {
		t.Errorf("换一批后不应仍在生成")
	}
	next, ok := s.DailyRecommend(date)
	if !ok {
		t.Fatal("换一批后应有新缓存")
	}
	if next.Source != domain.RecommendSourceOffline {
		t.Errorf("仍应为离线推荐：%q", next.Source)
	}
	if next.GeneratedAt.Before(oldGen) {
		t.Errorf("换一批应重新生成：%v → %v", oldGen, next.GeneratedAt)
	}
	if !tt.HasText("今日推荐 · 已添加") {
		t.Errorf("换一批后卡片仍应显示：%q", tt.Texts())
	}
}

// TestBookmarkTodayCardRemovedAdded 验证推荐缓存里的已添加书签被删除后，
// 卡片显示「这条书签已被移除」且不再提供打开按钮。
func TestBookmarkTodayCardRemovedAdded(t *testing.T) {
	app, s := testApp(t, config{})
	id := seedBookmark(t, s, domain.Bookmark{URL: "https://go.dev/doc/", Title: "Go 官方文档"})
	tt := enterToday(t, app, s)
	rec, ok := s.DailyRecommend(workstate.TodayStr())
	if !ok || rec.AddedID != id {
		t.Fatalf("推荐应指向已添加书签：%+v", rec)
	}
	// 删掉书签，但保留推荐缓存（不重新生成），模拟缓存指向已删除书签。
	if !s.RemoveBookmark(id) {
		t.Fatal("删除书签失败")
	}
	app.invalidate()
	tt.Frame()

	if !tt.HasText("这条书签已被移除") {
		t.Errorf("应提示推荐书签已被移除：%q", tt.Texts())
	}
	if _, ok := tt.Find("打开今日推荐书签"); ok {
		t.Errorf("已移除的书签不应有打开按钮：%q", tt.Texts())
	}
}

// TestBookmarkTodayCardLLMSuccess 验证大模型推荐：请求地址、鉴权头与请求体正确，
// 卡片展示「AI 推荐」与模型给出的文案 / 新书签，且不显示离线提示。
func TestBookmarkTodayCardLLMSuccess(t *testing.T) {
	var mu sync.Mutex
	var gotPath, gotAuth string
	var gotBody struct {
		Model    string `json:"model"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	var id string
	content := func() string {
		mu.Lock()
		defer mu.Unlock()
		return `{"added":{"id":"` + id + `","title":"Go 官方文档","url":"https://go.dev/doc/","copy":"今天重读 Go 文档，查包正合适。"},` +
			`"new":{"title":"Refactoring Guru","url":"https://refactoring.guru/zh-cn","summary":"设计模式与重构的图解指南","category":"学习","copy":"想练设计模式时打开它准没错。"}}`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": content()}}},
		})
	}))
	defer srv.Close()

	secrets := &fakeSecrets{}
	secrets.seed(domain.LLMSecretRef, "sk-test")
	app, s := testApp(t, config{secrets: secrets, llmHTTP: srv.Client()})
	s.SetLLMSettings(domain.LLMSettings{Enabled: true, Endpoint: srv.URL + "/v1/", Model: "gpt-test"})
	mu.Lock()
	id = seedBookmark(t, s, domain.Bookmark{URL: "https://go.dev/doc/", Title: "Go 官方文档"})
	mu.Unlock()

	tt := enterToday(t, app, s)
	tt.Frame()

	rec, ok := s.DailyRecommend(workstate.TodayStr())
	if !ok {
		t.Fatal("应生成当天推荐缓存")
	}
	if rec.Source != domain.RecommendSourceLLM {
		t.Fatalf("应为大模型推荐，得到 %q（错误：%q）", rec.Source, app.bookmarkCtl.Recommend.Error)
	}
	if rec.AddedID != id || rec.CopyAdded != "今天重读 Go 文档，查包正合适。" {
		t.Errorf("已添加推荐应来自模型：%+v", rec)
	}
	if rec.NewURL != "https://refactoring.guru/zh-cn" || rec.NewTitle != "Refactoring Guru" ||
		rec.NewSummary != "设计模式与重构的图解指南" || rec.CopyNew != "想练设计模式时打开它准没错。" {
		t.Errorf("新书签推荐应来自模型：%+v", rec)
	}
	for _, want := range []string{"AI 推荐", "今日推荐 · 已添加", "今日推荐 · 新发现", "Refactoring Guru", "今天重读 Go 文档，查包正合适。"} {
		if !tt.HasText(want) {
			t.Errorf("卡片应显示 %q：%q", want, tt.Texts())
		}
	}
	if tt.HasText("离线推荐") {
		t.Errorf("大模型成功时不应显示离线标注：%q", tt.Texts())
	}
	if tt.HasText("未配置或未启用大模型") {
		t.Errorf("大模型成功时不应显示离线提示：%q", tt.Texts())
	}

	mu.Lock()
	defer mu.Unlock()
	if gotPath != "/v1/chat/completions" {
		t.Errorf("请求路径应为 /v1/chat/completions，得到 %q", gotPath)
	}
	if gotAuth != "Bearer sk-test" {
		t.Errorf("鉴权头应携带 API Key，得到 %q", gotAuth)
	}
	if gotBody.Model != "gpt-test" {
		t.Errorf("请求模型名应为 gpt-test，得到 %q", gotBody.Model)
	}
	if len(gotBody.Messages) != 2 || gotBody.Messages[0].Role != "system" || gotBody.Messages[1].Role != "user" {
		t.Errorf("应发送 system + user 两条消息：%+v", gotBody.Messages)
	}
	if !strings.Contains(gotBody.Messages[1].Content, "https://go.dev/doc/") {
		t.Errorf("用户消息应包含已有书签快照：%q", gotBody.Messages[1].Content)
	}
}

// TestBookmarkTodayCardLLMFallback 验证大模型失败时降级到离线规则：服务报 500、
// 响应不是 JSON、回复内容不是约定 JSON 三种情况都标注「离线推荐」。
func TestBookmarkTodayCardLLMFallback(t *testing.T) {
	cases := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{"服务 500", func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "upstream down", http.StatusInternalServerError)
		}},
		{"响应不是 JSON", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("not-json"))
		}},
		{"回复内容不是约定 JSON", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{"message": map[string]any{"content": "抱歉，我无法完成这个请求。"}}},
			})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(tc.handler)
			defer srv.Close()
			secrets := &fakeSecrets{}
			secrets.seed(domain.LLMSecretRef, "sk-test")
			app, s := testApp(t, config{secrets: secrets, llmHTTP: srv.Client()})
			s.SetLLMSettings(domain.LLMSettings{Enabled: true, Endpoint: srv.URL + "/v1", Model: "m"})
			seedBookmark(t, s, domain.Bookmark{URL: "https://go.dev/doc/", Title: "Go 官方文档"})
			tt := enterToday(t, app, s)
			tt.Frame()

			rec, ok := s.DailyRecommend(workstate.TodayStr())
			if !ok {
				t.Fatal("应生成当天推荐缓存")
			}
			if rec.Source != domain.RecommendSourceOffline {
				t.Errorf("大模型失败应降级为离线推荐，得到 %q", rec.Source)
			}
			if rec.AddedURL != "https://go.dev/doc/" || rec.NewURL == "" || rec.CopyAdded == "" || rec.CopyNew == "" {
				t.Errorf("离线降级仍应给出完整推荐：%+v", rec)
			}
			if !tt.HasText("离线推荐") || !tt.HasText("未配置或未启用大模型") {
				t.Errorf("降级后应显示离线标注与提示：%q", tt.Texts())
			}
			if tt.HasText("AI 推荐") {
				t.Errorf("降级后不应显示 AI 推荐：%q", tt.Texts())
			}
		})
	}
}

// TestBookmarkRecommenderConfigGating 验证「是否真的调用大模型」的配置门槛：
// 只有启用、地址与模型名齐全、密码存储可用且未锁定、且存了非空 Key 时才会发出请求；
// 其余情况直接用离线规则，服务端收到 0 次请求。
func TestBookmarkRecommenderConfigGating(t *testing.T) {
	type tc struct {
		name     string
		setup    func(t *testing.T, calls *atomic.Int32) (*App, *storage.Store)
		wantCall bool
	}
	mkSrv := func(calls *atomic.Int32) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{"message": map[string]any{"content": "无法生成推荐"}}},
			})
		}))
	}
	withSecrets := func(t *testing.T, calls *atomic.Int32, key string, enabled bool, llmCfg domain.LLMSettings) (*App, *storage.Store) {
		srv := mkSrv(calls)
		t.Cleanup(srv.Close)
		secrets := &fakeSecrets{}
		secrets.seed(domain.LLMSecretRef, key)
		app, s := testApp(t, config{secrets: secrets, llmHTTP: srv.Client()})
		llmCfg.Enabled = enabled
		if llmCfg.Endpoint == "auto" {
			llmCfg.Endpoint = srv.URL + "/v1"
		}
		s.SetLLMSettings(llmCfg)
		return app, s
	}
	cases := []tc{
		{"未启用", func(t *testing.T, calls *atomic.Int32) (*App, *storage.Store) {
			return withSecrets(t, calls, "sk", false, domain.LLMSettings{Endpoint: "auto", Model: "m"})
		}, false},
		{"缺地址", func(t *testing.T, calls *atomic.Int32) (*App, *storage.Store) {
			return withSecrets(t, calls, "sk", true, domain.LLMSettings{Model: "m"})
		}, false},
		{"缺模型名", func(t *testing.T, calls *atomic.Int32) (*App, *storage.Store) {
			return withSecrets(t, calls, "sk", true, domain.LLMSettings{Endpoint: "auto"})
		}, false},
		{"未保存 Key", func(t *testing.T, calls *atomic.Int32) (*App, *storage.Store) {
			srv := mkSrv(calls)
			t.Cleanup(srv.Close)
			app, s := testApp(t, config{secrets: &fakeSecrets{}, llmHTTP: srv.Client()})
			s.SetLLMSettings(domain.LLMSettings{Enabled: true, Endpoint: srv.URL + "/v1", Model: "m"})
			return app, s
		}, false},
		{"Key 只有空白", func(t *testing.T, calls *atomic.Int32) (*App, *storage.Store) {
			return withSecrets(t, calls, "   ", true, domain.LLMSettings{Endpoint: "auto", Model: "m"})
		}, false},
		{"密码存储不可用", func(t *testing.T, calls *atomic.Int32) (*App, *storage.Store) {
			srv := mkSrv(calls)
			t.Cleanup(srv.Close)
			app, s := testApp(t, config{secrets: &fakeSecrets{unsupported: true}, llmHTTP: srv.Client()})
			s.SetLLMSettings(domain.LLMSettings{Enabled: true, Endpoint: srv.URL + "/v1", Model: "m"})
			return app, s
		}, false},
		{"密码库锁定", func(t *testing.T, calls *atomic.Int32) (*App, *storage.Store) {
			srv := mkSrv(calls)
			t.Cleanup(srv.Close)
			dir := t.TempDir()
			createShellVault(t, dir, shellVaultMaster, map[string]string{domain.LLMSecretRef: "sk"})
			app, s := testAppDir(t, dir, config{llmHTTP: srv.Client()})
			s.SetLLMSettings(domain.LLMSettings{Enabled: true, Endpoint: srv.URL + "/v1", Model: "m"})
			return app, s
		}, false},
		{"配置齐全", func(t *testing.T, calls *atomic.Int32) (*App, *storage.Store) {
			return withSecrets(t, calls, "sk", true, domain.LLMSettings{Endpoint: "auto", Model: "m"})
		}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var calls atomic.Int32
			app, s := c.setup(t, &calls)
			seedBookmark(t, s, domain.Bookmark{URL: "https://go.dev/doc/", Title: "Go 官方文档"})
			if _, ok := app.todayBookmarkRecommend(); ok {
				t.Fatal("首次调用应触发后台生成")
			}
			rec, ok := s.DailyRecommend(workstate.TodayStr())
			if !ok {
				t.Fatal("同步执行应已写入缓存")
			}
			// 服务端对任何请求都回空 JSON，配置齐全时大模型解析失败会降级离线；
			// 因此用请求次数判断门槛，而不是最终 Source。
			if rec.Source != domain.RecommendSourceOffline {
				t.Errorf("回空 JSON 时应降级为离线推荐，得到 %q", rec.Source)
			}
			if (calls.Load() > 0) != c.wantCall {
				t.Errorf("是否调用大模型 = %v，期望 %v（calls=%d）", calls.Load() > 0, c.wantCall, calls.Load())
			}
		})
	}
}
