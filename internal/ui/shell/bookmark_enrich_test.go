// 文件：internal/ui/shell/bookmark_enrich_test.go
// 功能：验证书签新建 / 编辑弹层的网址自动识别：防抖触发、只填空字段的回填策略、
//       大模型分类与失败 / 未配置时的本地规则降级提示、手动「重新识别」、非法地址、
//       过期回调丢弃、隐藏书签与提示文案纯函数。
// 作者：Portal
// 日期：2026-12-31

package shell

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/service/bookmark"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/bookmarkstate"
)

// enrichServer 是同时充当「网页」与「大模型接口」的本地服务（/v1/chat/completions 走模型，
// 其余路径返回网页），记录各自被调用的次数，并可在测试中途切换响应。
type enrichServer struct {
	mu        sync.Mutex
	pageHTML  string
	pageCode  int
	llmReply  string
	llmCode   int
	metaCalls int
	llmCalls  int
	srv       *httptest.Server
}

// newEnrichServer 启动本地服务：默认返回空网页与「学习」分类的模型回复。
func newEnrichServer(t *testing.T) *enrichServer {
	t.Helper()
	f := &enrichServer{
		pageHTML: `<html><head><title>Go 官方文档</title><meta name="description" content="Go 语言的官方文档与教程"></head></html>`,
		pageCode: http.StatusOK,
		llmReply: `{"category":"学习"}`,
		llmCode:  http.StatusOK,
	}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.URL.Path == "/v1/chat/completions" {
			f.llmCalls++
			if f.llmCode != http.StatusOK {
				w.WriteHeader(f.llmCode)
				_, _ = w.Write([]byte(`{"error":{"message":"boom"}}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{"message": map[string]any{"content": f.llmReply}}},
			})
			return
		}
		f.metaCalls++
		if f.pageCode != http.StatusOK {
			w.WriteHeader(f.pageCode)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(f.pageHTML))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// setPage 切换网页响应。
func (f *enrichServer) setPage(code int, pageHTML string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pageCode, f.pageHTML = code, pageHTML
}

// setLLM 切换大模型响应。
func (f *enrichServer) setLLM(code int, reply string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.llmCode, f.llmReply = code, reply
}

// counts 返回网页抓取与大模型调用的累计次数。
func (f *enrichServer) counts() (meta, llm int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.metaCalls, f.llmCalls
}

// enrichApp 构造已启用大模型、注入本地服务客户端的书签测试应用，并预置三个分类。
//
// 参数：
//   - srv：同时提供网页与大模型的本地服务；
//   - key：写入密码库的 API Key；空串表示未保存 Key（大模型门槛不通过）。
func enrichApp(t *testing.T, srv *enrichServer, key string) (*App, *storage.Store, *ui.Tester) {
	t.Helper()
	secrets := &fakeSecrets{}
	if key != "" {
		secrets.seed(domain.LLMSecretRef, key)
	}
	app, s, tt := bookmarkApp(t, config{
		secrets:  secrets,
		llmHTTP:  srv.srv.Client(),
		metaHTTP: srv.srv.Client(),
	})
	s.SetLLMSettings(domain.LLMSettings{Enabled: true, Endpoint: srv.srv.URL + "/v1", Model: "gpt-test"})
	for _, c := range []string{"工作", "学习", "工具"} {
		s.AddBookmarkCategory(c)
	}
	return app, s, tt
}

// TestBookmarkEnrichAutoAfterDebounce 验证停止输入满防抖时长后自动识别：期间不发请求、
// 不显示识别中；到点后抓取网页标题摘要、大模型给出分类，提示正常（非警示），保存入库。
func TestBookmarkEnrichAutoAfterDebounce(t *testing.T) {
	srv := newEnrichServer(t)
	app, s, tt := enrichApp(t, srv, "sk-test")
	if err := tt.Click("新建书签"); err != nil {
		t.Fatalf("打开新建弹层：%v", err)
	}
	typeInto(t, tt, "书签地址", srv.srv.URL+"/doc")
	if meta, llm := srv.counts(); meta != 0 || llm != 0 {
		t.Fatalf("防抖期内不应发请求：meta=%d llm=%d", meta, llm)
	}
	if tt.HasText("正在识别书签信息…") || app.bookmarkCtl.Editor.Enriching {
		t.Fatal("未到点前不应进入识别中")
	}

	tt.Advance(bookmarkEnrichDebounce + 100*time.Millisecond)
	tt.Frame()
	ed := app.bookmarkCtl.Editor
	if meta, llm := srv.counts(); meta != 1 || llm != 1 {
		t.Fatalf("到点后应抓取网页并调用大模型一次：meta=%d llm=%d", meta, llm)
	}
	if ed.Title != "Go 官方文档" || ed.Summary != "Go 语言的官方文档与教程" {
		t.Errorf("应回填网页标题与摘要：%+v", ed)
	}
	if ed.Category != "学习" || ed.NewCategory != "" {
		t.Errorf("应选中现有分类「学习」：%+v", ed)
	}
	if ed.EnrichNote != "AI 分类建议：学习" || ed.EnrichWarn || ed.Enriching {
		t.Errorf("识别完成应给出正常提示：%+v", ed)
	}
	if !tt.HasText("AI 分类建议：学习") {
		t.Errorf("弹层应显示识别提示：%q", tt.Texts())
	}

	if err := tt.Click("保存书签"); err != nil {
		t.Fatalf("保存书签：%v", err)
	}
	if app.bookmarkCtl.Editor.Open {
		t.Fatal("保存后弹层应关闭")
	}
	list := s.BookmarkList()
	if len(list) != 1 || list[0].Title != "Go 官方文档" || list[0].Summary != "Go 语言的官方文档与教程" || list[0].Category != "学习" {
		t.Errorf("保存的书签应含识别结果：%+v", list)
	}
}

// TestBookmarkEnrichKeepsFilledFields 验证「只填空字段」：已填的标题、摘要与分类不被覆盖，
// 提示里注明已保留用户填写的分类。
func TestBookmarkEnrichKeepsFilledFields(t *testing.T) {
	srv := newEnrichServer(t)
	app, _, tt := enrichApp(t, srv, "sk-test")
	app.openBookmarkCreate(false)
	app.bookmarkCtl.Editor.Title = "手填标题"
	app.bookmarkCtl.Editor.Summary = "手填摘要"
	app.bookmarkCtl.Editor.Category = "工作"
	tt.Frame()
	typeInto(t, tt, "书签地址", srv.srv.URL+"/doc")
	tt.Advance(bookmarkEnrichDebounce + 100*time.Millisecond)
	tt.Frame()

	ed := app.bookmarkCtl.Editor
	if ed.Title != "手填标题" || ed.Summary != "手填摘要" {
		t.Errorf("已填的标题与摘要不应被覆盖：%+v", ed)
	}
	if ed.Category != "工作" || ed.NewCategory != "" {
		t.Errorf("已选分类不应被覆盖：%+v", ed)
	}
	if want := "AI 分类建议：学习（已保留你填写的分类）"; ed.EnrichNote != want || ed.EnrichWarn {
		t.Errorf("提示应说明保留了已填分类：%q", ed.EnrichNote)
	}
}

// TestBookmarkEnrichNewCategory 验证大模型给出新分类名时写进「新分类名」输入框，
// 提交时按新分类入库并自动登记分类。
func TestBookmarkEnrichNewCategory(t *testing.T) {
	srv := newEnrichServer(t)
	srv.setLLM(http.StatusOK, `{"category":"编程"}`)
	app, s, tt := enrichApp(t, srv, "sk-test")
	if err := tt.Click("新建书签"); err != nil {
		t.Fatalf("打开新建弹层：%v", err)
	}
	typeInto(t, tt, "书签地址", srv.srv.URL+"/doc")
	tt.Advance(bookmarkEnrichDebounce + 100*time.Millisecond)
	tt.Frame()

	ed := app.bookmarkCtl.Editor
	if ed.Category != "" || ed.NewCategory != "编程" {
		t.Errorf("新分类应写入新分类名输入框：%+v", ed)
	}
	if ed.EnrichNote != "AI 分类建议：编程" {
		t.Errorf("提示应给出 AI 分类：%q", ed.EnrichNote)
	}
	if err := tt.Click("保存书签"); err != nil {
		t.Fatalf("保存书签：%v", err)
	}
	list := s.BookmarkList()
	if len(list) != 1 || list[0].Category != "编程" {
		t.Fatalf("书签应归入新分类：%+v", list)
	}
	if !strings.Contains(strings.Join(s.BookmarkCategories(), ","), "编程") {
		t.Errorf("提交后应自动登记新分类：%v", s.BookmarkCategories())
	}
}

// TestBookmarkEnrichFallbackNoLLM 验证未配置 / 未保存 Key 时大模型门槛不通过：
// 不发出模型请求，按本地规则匹配现有分类，并提示未生成 AI 分类（警示色）。
func TestBookmarkEnrichFallbackNoLLM(t *testing.T) {
	srv := newEnrichServer(t)
	srv.setPage(http.StatusOK, `<html><head><title>个人主页</title></head></html>`)
	app, _, tt := enrichApp(t, srv, "")
	app.openBookmarkCreate(false)
	tt.Frame()
	typeInto(t, tt, "书签地址", srv.srv.URL+"/learn")
	tt.Advance(bookmarkEnrichDebounce + 100*time.Millisecond)
	tt.Frame()

	if meta, llm := srv.counts(); meta != 1 || llm != 0 {
		t.Fatalf("未保存 Key 时不应调用大模型：meta=%d llm=%d", meta, llm)
	}
	ed := app.bookmarkCtl.Editor
	if ed.Category != "学习" {
		t.Errorf("应按本地规则命中学习：%+v", ed)
	}
	want := "未生成 AI 分类：未配置或未启用大模型；本地规则建议分类：学习"
	if ed.EnrichNote != want || !ed.EnrichWarn {
		t.Errorf("应提示未生成 AI 分类并用警示色：%q warn=%v", ed.EnrichNote, ed.EnrichWarn)
	}
	if !tt.HasText(want) {
		t.Errorf("弹层应显示降级提示：%q", tt.Texts())
	}
}

// TestBookmarkEnrichFallbackLLMFailure 验证大模型调用失败时降级到本地规则并给出原因。
func TestBookmarkEnrichFallbackLLMFailure(t *testing.T) {
	srv := newEnrichServer(t)
	srv.setLLM(http.StatusInternalServerError, "")
	app, _, tt := enrichApp(t, srv, "sk-test")
	app.openBookmarkCreate(false)
	tt.Frame()
	typeInto(t, tt, "书签地址", srv.srv.URL+"/learn")
	tt.Advance(bookmarkEnrichDebounce + 100*time.Millisecond)
	tt.Frame()

	ed := app.bookmarkCtl.Editor
	if ed.Category != "学习" || !ed.EnrichWarn {
		t.Errorf("大模型失败应降级本地规则并警示：%+v", ed)
	}
	want := "未生成 AI 分类：大模型调用失败；本地规则建议分类：学习"
	if ed.EnrichNote != want {
		t.Errorf("提示应说明大模型失败：%q", ed.EnrichNote)
	}
}

// TestBookmarkEnrichFetchFailureAndManualRetry 验证抓取失败时提示原因且仍做分类；
// 点「重新识别」手动重试成功后补齐标题与分类提示。
func TestBookmarkEnrichFetchFailureAndManualRetry(t *testing.T) {
	srv := newEnrichServer(t)
	srv.setPage(http.StatusNotFound, "")
	app, _, tt := enrichApp(t, srv, "sk-test")
	app.openBookmarkCreate(false)
	tt.Frame()
	typeInto(t, tt, "书签地址", srv.srv.URL+"/doc")
	tt.Advance(bookmarkEnrichDebounce + 100*time.Millisecond)
	tt.Frame()

	ed := app.bookmarkCtl.Editor
	if ed.Title != "" {
		t.Errorf("抓取失败不应填入标题：%+v", ed)
	}
	if !ed.EnrichWarn || !strings.Contains(ed.EnrichNote, "未能识别网页信息：网页返回 404") {
		t.Errorf("应提示抓取失败原因：%q warn=%v", ed.EnrichNote, ed.EnrichWarn)
	}
	if !strings.Contains(ed.EnrichNote, "AI 分类建议：学习") {
		t.Errorf("抓取失败仍应给出分类建议：%q", ed.EnrichNote)
	}

	// 服务恢复后手动重试。
	srv.setPage(http.StatusOK, `<html><head><title>恢复的页面</title><meta name="description" content="恢复后的摘要"></head></html>`)
	if err := tt.Click("重新识别书签信息"); err != nil {
		t.Fatalf("点重新识别：%v", err)
	}
	tt.Frame()
	ed = app.bookmarkCtl.Editor
	if ed.Title != "恢复的页面" || ed.Summary != "恢复后的摘要" {
		t.Errorf("手动重试成功后应回填标题与摘要：%+v", ed)
	}
	// 首次识别已自动填过分类；重试只补齐空字段，分类保留并注明。
	wantNote := "AI 分类建议：学习（已保留你填写的分类）"
	if ed.EnrichNote != wantNote || ed.EnrichWarn {
		t.Errorf("重试成功应清掉抓取失败提示：%+v", ed)
	}
	if meta, llm := srv.counts(); meta != 2 || llm != 2 {
		t.Errorf("自动一次 + 手动一次：meta=%d llm=%d", meta, llm)
	}
}

// TestBookmarkEnrichManualInvalidURL 验证地址无效时点「重新识别」不发任何请求并给出原因，
// 之后的防抖等待也不再自动触发。
func TestBookmarkEnrichManualInvalidURL(t *testing.T) {
	srv := newEnrichServer(t)
	app, _, tt := enrichApp(t, srv, "sk-test")
	app.openBookmarkCreate(false)
	tt.Frame()
	typeInto(t, tt, "书签地址", "ftp://example.com")
	if err := tt.Click("重新识别书签信息"); err != nil {
		t.Fatalf("点重新识别：%v", err)
	}
	tt.Advance(time.Second)
	tt.Frame()

	if meta, llm := srv.counts(); meta != 0 || llm != 0 {
		t.Fatalf("地址无效不应发请求：meta=%d llm=%d", meta, llm)
	}
	ed := app.bookmarkCtl.Editor
	if ed.EnrichNote != "请先填写合法地址（http 或 https）" || !ed.EnrichWarn {
		t.Errorf("应提示地址无效：%+v", ed)
	}
	if ed.EnrichAuto {
		t.Error("地址无效后不应再保留待触发的自动识别")
	}
}

// TestBookmarkEnrichEditingURLResetsNote 验证识别完成后再次修改地址：旧提示清空，
// 重新防抖后再识别一次。
func TestBookmarkEnrichEditingURLResetsNote(t *testing.T) {
	srv := newEnrichServer(t)
	app, _, tt := enrichApp(t, srv, "sk-test")
	app.openBookmarkCreate(false)
	tt.Frame()
	typeInto(t, tt, "书签地址", srv.srv.URL+"/doc")
	tt.Advance(bookmarkEnrichDebounce + 100*time.Millisecond)
	tt.Frame()
	if app.bookmarkCtl.Editor.EnrichNote == "" {
		t.Fatal("首次识别应有提示")
	}
	replaceInto(t, tt, "书签地址", srv.srv.URL+"/doc2")
	tt.Frame()
	if note := app.bookmarkCtl.Editor.EnrichNote; note != "" {
		t.Errorf("修改地址后旧提示应清空，得到 %q", note)
	}
	tt.Advance(bookmarkEnrichDebounce + 100*time.Millisecond)
	tt.Frame()
	if meta, _ := srv.counts(); meta != 2 {
		t.Errorf("改地址后应重新识别一次，meta=%d", meta)
	}
	if note := app.bookmarkCtl.Editor.EnrichNote; !strings.HasPrefix(note, "AI 分类建议：学习") {
		t.Errorf("应重新给出提示：%q", note)
	}
}

// roundTripFunc 把函数适配成 http.RoundTripper（测试注入）。
type roundTripFunc func(*http.Request) (*http.Response, error)

// RoundTrip 调用 f。
func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestBookmarkEnrichStaleResultDiscarded 验证后台结果回来前弹层已关闭（序号失效）时丢弃结果，
// 不会把内容写回已清空的草稿。
func TestBookmarkEnrichStaleResultDiscarded(t *testing.T) {
	srv := newEnrichServer(t)
	secrets := &fakeSecrets{}
	secrets.seed(domain.LLMSecretRef, "sk-test")
	closed := false
	var app *App
	app, s := testApp(t, config{
		secrets: secrets,
		// 抓取网页时同步关闭弹层，模拟结果返回前弹层已关闭。
		metaHTTP: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path != "/v1/chat/completions" && !closed {
				closed = true
				app.closeBookmarkEditor()
			}
			return http.DefaultTransport.RoundTrip(r)
		})},
	})
	s.SetLLMSettings(domain.LLMSettings{Enabled: true, Endpoint: srv.srv.URL + "/v1", Model: "gpt-test"})
	app.openBookmarkCreate(false)
	app.bookmarkCtl.Editor.URL = srv.srv.URL + "/doc"
	app.startBookmarkEnrich(true)

	if !closed {
		t.Fatal("测试应触发关闭弹层")
	}
	if meta, _ := srv.counts(); meta != 1 {
		t.Errorf("应抓取过一次网页，meta=%d", meta)
	}
	if ed := app.bookmarkCtl.Editor; ed.Open || ed.Title != "" || ed.EnrichNote != "" {
		t.Errorf("过期结果不应写回草稿：%+v", ed)
	}
}

// TestBookmarkEnrichHiddenDraft 验证新建隐藏书签时同样支持自动识别，且隐藏开关保持不变。
func TestBookmarkEnrichHiddenDraft(t *testing.T) {
	srv := newEnrichServer(t)
	app, _, tt := enrichApp(t, srv, "sk-test")
	app.openBookmarkCreate(true)
	tt.Frame()
	typeInto(t, tt, "书签地址", srv.srv.URL+"/doc")
	tt.Advance(bookmarkEnrichDebounce + 100*time.Millisecond)
	tt.Frame()

	ed := app.bookmarkCtl.Editor
	if !ed.Hidden || ed.Title != "Go 官方文档" || ed.Category != "学习" {
		t.Errorf("隐藏书签草稿应同样回填且保持隐藏标记：%+v", ed)
	}
}

// TestBookmarkEnrichNotesPure 验证提示文案与分类匹配的纯函数分支：无任何结果、仅抓取失败、
// 现有分类忽略大小写匹配。
func TestBookmarkEnrichNotesPure(t *testing.T) {
	var ed bookmarkstate.EditorState
	note, warn := bookmarkEnrichNotes(nil, &ed, bookmark.EnrichResult{FetchOK: true})
	if note != "未生成分类建议" || warn {
		t.Errorf("无结果时应提示未生成分类建议：%q warn=%v", note, warn)
	}
	note, warn = bookmarkEnrichNotes(nil, &ed, bookmark.EnrichResult{FetchNote: "请求超时"})
	if note != "未能识别网页信息：请求超时" || !warn {
		t.Errorf("仅抓取失败时应只提示抓取原因：%q warn=%v", note, warn)
	}
	if got, ok := matchBookmarkCategory([]string{"工作", "Learning"}, "learning"); !ok || got != "Learning" {
		t.Errorf("应忽略大小写复用现有分类写法：%q ok=%v", got, ok)
	}
	if _, ok := matchBookmarkCategory([]string{"工作"}, "  "); ok {
		t.Error("空建议不应匹配现有分类")
	}
	if _, ok := matchBookmarkCategory([]string{"工作"}, "学习"); ok {
		t.Error("不存在的分类不应匹配")
	}
}

// TestBookmarkEnrichVaultLocked 验证大模型门槛的锁库分支：密码库锁定时不发模型请求，
// 抓取网页仍正常进行，分类降级为本地规则并提示未生成 AI 分类。
func TestBookmarkEnrichVaultLocked(t *testing.T) {
	srv := newEnrichServer(t)
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, nil)
	app, s := testAppDir(t, dir, config{llmHTTP: srv.srv.Client(), metaHTTP: srv.srv.Client()})
	s.SetLLMSettings(domain.LLMSettings{Enabled: true, Endpoint: srv.srv.URL + "/v1", Model: "gpt-test"})
	s.AddBookmarkCategory("学习")
	if !app.vaultLocked() {
		t.Fatal("应以锁定态启动密码库")
	}
	tt := ui.NewTester(app.View, 1100, 720)
	app.openBookmarkCreate(false)
	tt.Frame()
	typeInto(t, tt, "书签地址", srv.srv.URL+"/doc")
	tt.Advance(bookmarkEnrichDebounce + 100*time.Millisecond)
	tt.Frame()

	if meta, llm := srv.counts(); meta != 1 || llm != 0 {
		t.Fatalf("锁库时不应调用大模型：meta=%d llm=%d", meta, llm)
	}
	ed := app.bookmarkCtl.Editor
	if ed.Title != "Go 官方文档" {
		t.Errorf("锁库不影响网页抓取回填：%+v", ed)
	}
	if !strings.Contains(ed.EnrichNote, "未生成 AI 分类：未配置或未启用大模型") || !ed.EnrichWarn {
		t.Errorf("锁库时应提示未生成 AI 分类：%q", ed.EnrichNote)
	}
}
