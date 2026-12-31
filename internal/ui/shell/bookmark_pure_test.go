// 文件：internal/ui/shell/bookmark_pure_test.go
// 功能：书签相关纯函数与路由小助手的单测：视图路由与解析、错误文案映射、海报文件名、
//       分享状态文案与颜色、下拉选项映射、分类选项、计数与副标题、编辑器分类优先级。
// 作者：Portal
// 日期：2026-12-31

package shell

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/bookmarkstate"
	"cc.banmao.portal/portal/internal/ui/design"
)

// TestBookmarkViewRoute 验证视图路由的拼接：空值落 all，其余原样拼 /b/<view>。
func TestBookmarkViewRoute(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", "/b/all"},
		{domain.BookmarkViewAll, "/b/all"},
		{domain.BookmarkViewFrequent, "/b/frequent"},
		{domain.BookmarkViewFavorite, "/b/favorite"},
		{domain.BookmarkViewHidden, "/b/hidden"},
	}
	for _, c := range cases {
		if got := bookmarkViewRoute(c.in); got != c.want {
			t.Errorf("bookmarkViewRoute(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}
	if got := bookmarkRoute("abc123"); got != "/b/item/abc123" {
		t.Errorf("bookmarkRoute 拼错：%q", got)
	}
}

// TestBookmarkCurrentViewAndID 验证从当前路由反解视图与书签 ID：非法路由、嵌套路径
// 与详情路由的边界。
func TestBookmarkCurrentViewAndID(t *testing.T) {
	app, _ := testApp(t, config{})
	cases := []struct {
		path     string
		wantView string
		wantID   string
	}{
		{"/b/all", domain.BookmarkViewAll, ""},
		{"/b/frequent", domain.BookmarkViewFrequent, ""},
		{"/b/favorite", domain.BookmarkViewFavorite, ""},
		{"/b/hidden", domain.BookmarkViewHidden, ""},
		{"/b/item/abc", "", "abc"},
		{"/b/item/abc/extra", "", ""},
		{"/b/item/", "", ""},
		{"/b/", "", ""},
		{"/b/unknown", "", ""},
		{"/b/all/extra", "", ""},
		{"/b/item", "", ""},
		{"/projects", "", ""},
		{"", "", ""},
	}
	for _, c := range cases {
		app.router.Replace(c.path)
		if got := app.currentBookmarkView(); got != c.wantView {
			t.Errorf("currentBookmarkView(%q) = %q，期望 %q", c.path, got, c.wantView)
		}
		if got := app.currentBookmarkID(); got != c.wantID {
			t.Errorf("currentBookmarkID(%q) = %q，期望 %q", c.path, got, c.wantID)
		}
	}
}

// TestBookmarkURLErrText 验证书签校验 / 存储错误到中文提示的映射与兜底。
func TestBookmarkURLErrText(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{domain.ErrBookmarkURLEmpty, "请填写书签地址"},
		{domain.ErrBookmarkURLScheme, "只支持 http / https 链接"},
		{domain.ErrBookmarkDuplicate, "这个地址已经在书签里了"},
		{domain.ErrBookmarkNotFound, "书签不存在或已被删除"},
	}
	for _, c := range cases {
		if got := bookmarkURLErrText(c.err); got != c.want {
			t.Errorf("bookmarkURLErrText(%v) = %q，期望 %q", c.err, got, c.want)
		}
	}
	other := errors.New("boom")
	if got := bookmarkURLErrText(other); got != "操作失败：boom" {
		t.Errorf("未知错误应带前缀兜底，得到 %q", got)
	}
	// 包装后的错误仍应按 errors.Is 命中。
	wrapped := errors.Join(errors.New("ctx"), domain.ErrBookmarkDuplicate)
	if got := bookmarkURLErrText(wrapped); got != "这个地址已经在书签里了" {
		t.Errorf("包装错误应命中重复分支，得到 %q", got)
	}
}

// TestPosterFileSlug 验证海报文件名的清洗：剔除非法字符、去空白、按 40 字节截断、
// 空标题兜底为 bookmark。
func TestPosterFileSlug(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Go 官方文档", "Go 官方文档"},
		{"  a/b\\c:d*e?f\"g<h>i|j  ", "abcdefghij"},
		{"", "bookmark"},
		{"   ", "bookmark"},
		{"///", "bookmark"},
		{"line1\nline2\tend", "line1line2end"},
		{strings.Repeat("中", 20), strings.Repeat("中", 13) + "中"}, // 13*3=39 字节，第 14 个会到 42 > 40
		{strings.Repeat("a", 100), strings.Repeat("a", 40)},
	}
	for _, c := range cases {
		got := posterFileSlug(c.in)
		if got != c.want {
			t.Errorf("posterFileSlug(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}
	if strings.ContainsAny(posterFileSlug("a/b:c*d?e"), `/\:*?"<>|`) {
		t.Error("结果不应包含文件系统非法字符")
	}
}

// TestBookmarkShareStateText 验证分享记录四种状态的文案与优先级（撤销 > 过期 > 次数用完）。
func TestBookmarkShareStateText(t *testing.T) {
	now := fixedNow()
	cases := []struct {
		name string
		sh   domain.BookmarkShare
		want string
	}{
		{"有效", domain.BookmarkShare{}, "有效"},
		{"已提前失效", domain.BookmarkShare{Revoked: true}, "已提前失效"},
		{"已过期", domain.BookmarkShare{ExpiresAt: now.Add(-fixedMinute)}, "已过期"},
		{"次数已用完", domain.BookmarkShare{MaxVisits: 1, Visits: 1}, "次数已用完"},
		{"撤销优先于过期", domain.BookmarkShare{Revoked: true, ExpiresAt: now.Add(-fixedMinute)}, "已提前失效"},
		{"过期优先于次数", domain.BookmarkShare{ExpiresAt: now.Add(-fixedMinute), MaxVisits: 1, Visits: 1}, "已过期"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := bookmarkShareStateText(c.sh, now); got != c.want {
				t.Errorf("得到 %q，期望 %q", got, c.want)
			}
		})
	}
}

// TestBookmarkShareStateColor 验证分享状态文案的语义色：有效用成功色、次数用完用警告色、
// 其余用弱化文字色。
func TestBookmarkShareStateColor(t *testing.T) {
	theme := testTheme(t)
	if got := bookmarkShareStateColor(&theme, "有效"); got != theme.Success {
		t.Errorf("「有效」应为成功色：%v", got)
	}
	if got := bookmarkShareStateColor(&theme, "次数已用完"); got != theme.Warning {
		t.Errorf("「次数已用完」应为警告色：%v", got)
	}
	for _, state := range []string{"已提前失效", "已过期", "unknown", ""} {
		if got := bookmarkShareStateColor(&theme, state); got != design.GraphiteText3() {
			t.Errorf("%q 应为弱化文字色：%v", state, got)
		}
	}
}

// TestBookmarkTTLOptions 验证分享有效期与访问次数的选项映射：标签与数值往返一致，
// 未知值按约定兜底。
func TestBookmarkTTLOptions(t *testing.T) {
	labels := bookmarkTTLLabels()
	if len(labels) != 5 {
		t.Fatalf("应有 5 个有效期选项：%v", labels)
	}
	wantTTL := map[string]int{
		"15 分钟": 15, "1 小时": 60, "24 小时": 1440, "7 天": 10080, "永久有效": 0,
	}
	for _, label := range labels {
		minutes, ok := wantTTL[label]
		if !ok {
			t.Errorf("出现未预期的有效期选项 %q", label)
			continue
		}
		if got := bookmarkTTLMinutesOf(label); got != minutes {
			t.Errorf("bookmarkTTLMinutesOf(%q) = %d，期望 %d", label, got, minutes)
		}
	}
	for _, c := range []struct {
		minutes int
		want    string
	}{
		{15, "15 分钟"}, {60, "1 小时"}, {1440, "24 小时"}, {10080, "7 天"},
		{0, "永久有效"}, {-5, "永久有效"}, {999, "1 小时"},
	} {
		if got := bookmarkTTLOptionLabel(c.minutes); got != c.want {
			t.Errorf("bookmarkTTLOptionLabel(%d) = %q，期望 %q", c.minutes, got, c.want)
		}
	}
	if got := bookmarkTTLMinutesOf("不存在的选项"); got != domain.DefaultShareTTLMinutes {
		t.Errorf("未知有效期标签应回落到默认 %d，得到 %d", domain.DefaultShareTTLMinutes, got)
	}

	visitLabels := bookmarkVisitLabels()
	if len(visitLabels) != 5 {
		t.Fatalf("应有 5 个次数选项：%v", visitLabels)
	}
	wantVisits := map[string]int{"不限次数": 0, "1 次": 1, "3 次": 3, "5 次": 5, "10 次": 10}
	for _, label := range visitLabels {
		visits, ok := wantVisits[label]
		if !ok {
			t.Errorf("出现未预期的次数选项 %q", label)
			continue
		}
		if got := bookmarkVisitCountOf(label); got != visits {
			t.Errorf("bookmarkVisitCountOf(%q) = %d，期望 %d", label, got, visits)
		}
	}
	for _, c := range []struct {
		visits int
		want   string
	}{
		{0, "不限次数"}, {1, "1 次"}, {3, "3 次"}, {5, "5 次"}, {10, "10 次"}, {7, "不限次数"}, {-1, "不限次数"},
	} {
		if got := bookmarkVisitOptionLabel(c.visits); got != c.want {
			t.Errorf("bookmarkVisitOptionLabel(%d) = %q，期望 %q", c.visits, got, c.want)
		}
	}
	if got := bookmarkVisitCountOf("不存在的选项"); got != 0 {
		t.Errorf("未知次数标签应回落为 0，得到 %d", got)
	}
}

// TestBookmarkTitleOr 验证标题兜底：空书签为空串、空标题退回域名、域名也解不出时兜底。
func TestBookmarkTitleOr(t *testing.T) {
	if got := bookmarkTitleOr(nil, "兜底"); got != "兜底" {
		t.Errorf("空书签应用兜底，得到 %q", got)
	}
	b := &domain.Bookmark{URL: "https://go.dev/doc/"}
	if got := bookmarkTitleOr(b, "兜底"); got != "go.dev" {
		t.Errorf("无标题应退回域名，得到 %q", got)
	}
	b = &domain.Bookmark{URL: "https://go.dev/doc/", Title: " Go 文档 "}
	if got := bookmarkTitleOr(b, "兜底"); got != "Go 文档" {
		t.Errorf("有标题应取标题，得到 %q", got)
	}
	// 无标题、无 URL 时 DisplayTitle 返回「未命名书签」，非空故不落到兜底。
	if got := bookmarkTitleOr(&domain.Bookmark{}, "兜底"); got != "未命名书签" {
		t.Errorf("空书签应取 DisplayTitle，得到 %q", got)
	}
}

// TestBookmarkRecommendLabel 验证推荐来源标注：大模型为 AI 推荐，其余为离线推荐。
func TestBookmarkRecommendLabel(t *testing.T) {
	if got := bookmarkRecommendLabel(domain.RecommendSourceLLM); got != "AI 推荐" {
		t.Errorf("大模型来源应标 AI 推荐，得到 %q", got)
	}
	for _, src := range []string{domain.RecommendSourceOffline, "", "other"} {
		if got := bookmarkRecommendLabel(src); got != "离线推荐" {
			t.Errorf("来源 %q 应标离线推荐，得到 %q", src, got)
		}
	}
}

// TestBookmarkEditorCategory 验证编辑弹层最终分类的优先级：新建分类输入优先于下拉选择，
// 两侧都做归一化（去空白、截断）。
func TestBookmarkEditorCategory(t *testing.T) {
	app, _ := testApp(t, config{})
	ed := &app.bookmarkCtl.Editor
	ed.Category = "阅读"
	ed.NewCategory = ""
	if got := app.bookmarkEditorCategory(); got != "阅读" {
		t.Errorf("无新分类时应取下选择，得到 %q", got)
	}
	ed.NewCategory = "  工具  "
	if got := app.bookmarkEditorCategory(); got != "工具" {
		t.Errorf("新分类应优先并去空白，得到 %q", got)
	}
	ed.NewCategory = "   "
	if got := app.bookmarkEditorCategory(); got != "阅读" {
		t.Errorf("空白新分类应回落到下拉选择，得到 %q", got)
	}
	long := strings.Repeat("类", domain.MaxCategoryName+5)
	ed.NewCategory = long
	if got := app.bookmarkEditorCategory(); len([]rune(got)) != domain.MaxCategoryName {
		t.Errorf("新分类应截断到 %d 字，得到 %d 字", domain.MaxCategoryName, len([]rune(got)))
	}
}

// TestBookmarkCategoryOptions 验证分类下拉：首项为「未分类」空值，随后按存储顺序列出现有分类。
func TestBookmarkCategoryOptions(t *testing.T) {
	app, s := testApp(t, config{})
	names, values := app.bookmarkCategoryOptions()
	if len(names) != 1 || names[0] != "未分类" || len(values) != 1 || values[0] != "" {
		t.Fatalf("空库时只应有「未分类」占位：%v / %v", names, values)
	}
	s.AddBookmarkCategory("学习")
	s.AddBookmarkCategory("工具")
	names, values = app.bookmarkCategoryOptions()
	if len(names) != 3 || len(values) != 3 {
		t.Fatalf("应有 3 个选项：%v / %v", names, values)
	}
	if names[0] != "未分类" || values[0] != "" {
		t.Errorf("首项应保持未分类占位：%q / %q", names[0], values[0])
	}
	if names[1] != "学习" || values[1] != "学习" || names[2] != "工具" || values[2] != "工具" {
		t.Errorf("后续选项应与分类一致：%v / %v", names, values)
	}
}

// TestBookmarkCounts 验证计数：隐藏书签只计入隐藏、不计入全部 / 常用 / 收藏。
func TestBookmarkCounts(t *testing.T) {
	app, s := testApp(t, config{})
	seedBookmark(t, s, domain.Bookmark{URL: "https://a.example.com", Title: "A", Frequent: true})
	seedBookmark(t, s, domain.Bookmark{URL: "https://b.example.com", Title: "B", Favorite: true})
	seedBookmark(t, s, domain.Bookmark{URL: "https://c.example.com", Title: "C", Frequent: true, Favorite: true})
	if _, err := s.AddHiddenBookmark(domain.Bookmark{URL: "https://h.example.com", Title: "H"}); err != nil {
		t.Fatalf("添加隐藏书签：%v", err)
	}
	all, frequent, favorite, hidden := app.bookmarkCounts()
	if all != 3 || frequent != 2 || favorite != 2 || hidden != 1 {
		t.Errorf("计数应为 3 / 2 / 2 / 1，得到 %d / %d / %d / %d", all, frequent, favorite, hidden)
	}
}

// TestBookmarkSubtitle 验证列表副标题：条数 + 分类 + 搜索按固定顺序拼接。
func TestBookmarkSubtitle(t *testing.T) {
	app, s := testApp(t, config{})
	seedBookmark(t, s, domain.Bookmark{URL: "https://a.example.com", Title: "Alpha", Category: "工具", Frequent: true})
	seedBookmark(t, s, domain.Bookmark{URL: "https://b.example.com", Title: "Beta", Category: "阅读"})
	ctl := app.bookmarkCtl
	ctl.List.View = domain.BookmarkViewAll
	ctl.List.Category = ""
	ctl.List.Query = ""

	if got := app.bookmarkSubtitle(domain.BookmarkViewAll, false); got != "共 2 条" {
		t.Errorf("纯计数应为「共 2 条」，得到 %q", got)
	}
	ctl.List.Category = "工具"
	if got := app.bookmarkSubtitle(domain.BookmarkViewAll, false); got != "共 1 条 · 分类：工具" {
		t.Errorf("带分类应为「共 1 条 · 分类：工具」，得到 %q", got)
	}
	ctl.List.Category = ""
	ctl.List.Query = "  alpha  "
	if got := app.bookmarkSubtitle(domain.BookmarkViewAll, false); got != "共 1 条 · 搜索：alpha" {
		t.Errorf("带搜索应为「共 1 条 · 搜索：alpha」，得到 %q", got)
	}
	ctl.List.Category = "工具"
	ctl.List.Query = "a"
	if got := app.bookmarkSubtitle(domain.BookmarkViewAll, false); got != "共 1 条 · 分类：工具 · 搜索：a" {
		t.Errorf("分类与搜索应同时显示且按顺序，得到 %q", got)
	}
	// 常用视图只数常用书签（副标题按当前视图计数）。
	ctl.List.Category, ctl.List.Query = "", ""
	ctl.List.View = domain.BookmarkViewFrequent
	if got := app.bookmarkSubtitle(domain.BookmarkViewFrequent, false); got != "共 1 条" {
		t.Errorf("常用视图计数应为 1，得到 %q", got)
	}
}

// TestBookmarkBookmarksForView 验证视图过滤：全部、常用、收藏、隐藏（锁定占位 / 解锁明文）、
// 分类与搜索的组合。
func TestBookmarkBookmarksForView(t *testing.T) {
	app, s := testApp(t, config{})
	seedBookmark(t, s, domain.Bookmark{URL: "https://a.example.com", Title: "Alpha", Category: "工具", Frequent: true})
	seedBookmark(t, s, domain.Bookmark{URL: "https://b.example.com", Title: "Beta", Category: "阅读", Favorite: true})
	seedBookmark(t, s, domain.Bookmark{URL: "https://c.example.com", Title: "Gamma", Category: "阅读"})
	hidden, err := s.AddHiddenBookmark(domain.Bookmark{URL: "https://h.example.com", Title: "Secret"})
	if err != nil {
		t.Fatalf("添加隐藏书签：%v", err)
	}
	s.SealHiddenBookmark(hidden.ID)

	ctl := app.bookmarkCtl
	ids := func(list []domain.Bookmark) []string {
		out := make([]string, 0, len(list))
		for _, b := range list {
			out = append(out, b.ID)
		}
		return out
	}
	ctl.List.Category, ctl.List.Query = "", ""

	ctl.List.View = domain.BookmarkViewAll
	if got := len(app.bookmarkBookmarksForView(false)); got != 3 {
		t.Errorf("全部视图应显示 3 条普通书签，得到 %d", got)
	}
	ctl.List.View = domain.BookmarkViewFrequent
	if got := ids(app.bookmarkBookmarksForView(false)); len(got) != 1 {
		t.Errorf("常用视图应只有 1 条：%v", got)
	}
	ctl.List.View = domain.BookmarkViewFavorite
	if got := ids(app.bookmarkBookmarksForView(false)); len(got) != 1 {
		t.Errorf("收藏视图应只有 1 条：%v", got)
	}
	// 隐藏视图未解锁（门禁未通过）：任何筛选都不含隐藏书签，绝不泄露占位或明文。
	ctl.List.View = domain.BookmarkViewHidden
	if got := app.bookmarkBookmarksForView(false); len(got) != 0 {
		t.Errorf("隐藏视图未解锁不应列出任何隐藏书签：%+v", got)
	}
	// 解锁后：隐藏视图显示明文。
	s.OpenHiddenBookmark(hidden.ID, domain.BookmarkSecret{URL: "https://h.example.com", Title: "Secret", Summary: "内部"})
	opened := app.bookmarkBookmarksForView(true)
	if len(opened) != 1 || opened[0].ID != hidden.ID || opened[0].Title != "Secret" {
		t.Errorf("隐藏视图解锁后应显示明文：%+v", opened)
	}
	// 解锁状态下「全部」视图仍不混入隐藏书签。
	ctl.List.View = domain.BookmarkViewAll
	if got := ids(app.bookmarkBookmarksForView(true)); len(got) != 3 || hasString(got, hidden.ID) {
		t.Errorf("全部视图不应混入隐藏书签：%v", got)
	}

	// 分类 + 搜索组合（全部视图）。
	ctl.List.View = domain.BookmarkViewAll
	ctl.List.Category = "阅读"
	if got := ids(app.bookmarkBookmarksForView(false)); len(got) != 2 {
		t.Errorf("阅读分类应有 2 条：%v", got)
	}
	ctl.List.Query = "beta"
	if got := ids(app.bookmarkBookmarksForView(false)); len(got) != 1 {
		t.Errorf("阅读 + 搜索 beta 应只剩 1 条：%v", got)
	}
	ctl.List.Query = "不存在的词"
	if got := app.bookmarkBookmarksForView(false); len(got) != 0 {
		t.Errorf("无匹配时应为空：%v", got)
	}
	ctl.List.Category, ctl.List.Query = "", ""
}

// testTheme 从一帧渲染上下文里取当前主题。
func testTheme(t *testing.T) ui.Theme {
	t.Helper()
	var theme ui.Theme
	tt := ui.NewTester(func(c *ui.Context) { theme = *c.Theme() }, 100, 60)
	tt.Frame()
	return theme
}

// fixedNowMinute 让分享状态测试里的时间偏移集中在一处。
func fixedNow() time.Time { return time.Now() }

// 让测试里的 time 包导入被使用（通过 fixedMinute 常量）。
const fixedMinute = time.Minute

// 保证 bookmarkstate 包被引用（视图常量在此包的测试辅助里用）。
var _ = bookmarkstate.GateIdle
