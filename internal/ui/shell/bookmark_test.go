// 文件：internal/ui/shell/bookmark_test.go
// 功能：书签模块的验收测试：模块入口与空态、侧栏视图与分类管理、书签增删改查、
//       常用 / 收藏标记、打开与复制、隐藏书签门禁与密文凭据、限时分享、海报导出。
// 作者：Portal
// 日期：2026-12-31

package shell

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/platform/systemauth"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/bookmarkstate"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
)

// fakeDeviceAuth 是内存版电脑密码校验器：只有预设密码通过。
type fakeDeviceAuth struct {
	password string // 正确密码
	// available 为假时报告不支持校验（模拟 Windows / Linux 降级）。
	available bool
	// unavailable 为真时模拟系统能力暂不可用。
	unavailable bool
	calls       int
}

// Available 报告当前平台是否支持校验电脑密码。
func (f *fakeDeviceAuth) Available() bool { return f.available }

// Verify 校验输入密码：正确返回 nil，否则按错误类别返回。
func (f *fakeDeviceAuth) Verify(password string) error {
	f.calls++
	if f.unavailable {
		return systemauth.ErrUnavailable
	}
	if password != f.password {
		return systemauth.ErrWrongPassword
	}
	return nil
}

// bookmarkApp 构造一个已切到书签模块的应用与主窗口测试器。
func bookmarkApp(t *testing.T, cfg config) (*App, *storage.Store, *ui.Tester) {
	t.Helper()
	app, s := testApp(t, cfg)
	app.switchModule(moduleBookmarks)
	tt := ui.NewTester(app.View, 1100, 720)
	return app, s, tt
}

// seedBookmark 直接往存储里加一条普通书签，返回它的 ID。
func seedBookmark(t *testing.T, s *storage.Store, b domain.Bookmark) string {
	t.Helper()
	created, err := s.AddBookmark(b)
	if err != nil {
		t.Fatalf("添加书签失败：%v", err)
	}
	return created.ID
}

// fakeWebOpen 记录应用内网页窗口的打开请求（复用键 / 标题 / 地址）：无原生窗口的
// 单测用它断言「在内置浏览器打开」，替代真实的 mygo 窗口。
type fakeWebOpen struct {
	keys   []string // 复用键，如 bookmark:<书签ID>
	titles []string // 窗口标题
	urls   []string // 打开的地址
}

// record 记录一次打开请求，可直接赋给 App.webOpen。
func (f *fakeWebOpen) record(key, title, rawURL string) {
	f.keys = append(f.keys, key)
	f.titles = append(f.titles, title)
	f.urls = append(f.urls, rawURL)
}

// last 返回最近一次打开请求的复用键、标题与地址；还没有请求时三者都是空串。
func (f *fakeWebOpen) last() (key, title, url string) {
	if len(f.keys) == 0 {
		return "", "", ""
	}
	n := len(f.keys) - 1
	return f.keys[n], f.titles[n], f.urls[n]
}

// useBookmarkListLayout 把书签列表切到列显示（动作按钮行仍在），供验证动作按钮行为的
// 用例共用；卡片视图的右键菜单与单击打开由 bookmark_layout_test.go 覆盖。
// 直接写存储而不走 setBookmarkLayout，是为了不留下「展示方式已切换」的提示干扰断言。
func useBookmarkListLayout(t *testing.T, app *App, tt *ui.Tester) {
	t.Helper()
	next := app.store.Settings().Bookmarks
	next.Layout = settingsstate.BookmarkLayoutSetting(domain.BookmarkLayoutList)
	app.store.SetBookmarkSettings(next)
	app.invalidate()
	tt.Frame()
}

// TestBookmarkModuleEntry 验证模块入口：图标栏有「切换到书签」，落 /b/all，
// 侧栏出现搜索框、四个固定视图与新建分类入口，内容区为空态；切走再切回记住路径。
func TestBookmarkModuleEntry(t *testing.T) {
	app, _ := testApp(t, config{})
	tt := railView(t, app)

	if _, ok := tt.Find("切换到书签"); !ok {
		t.Fatalf("图标栏应有书签入口：%q", tt.Texts())
	}
	if err := tt.Click("切换到书签"); err != nil {
		t.Fatalf("切换到书签：%v", err)
	}
	if got, want := app.router.Path(), pathBookmarks; got != want {
		t.Fatalf("应落在 %q，得到 %q", want, got)
	}
	if got := app.currentModule(); got != moduleBookmarks {
		t.Errorf("当前模块应为 %q，得到 %q", moduleBookmarks, got)
	}
	for _, want := range []string{
		"搜索书签", "全部", "常用", "收藏", "隐藏", "分类",
		"还没有分类", "＋ 新建分类", "还没有书签", "共 0 条",
	} {
		if !tt.HasText(want) {
			t.Errorf("应显示 %q：%q", want, tt.Texts())
		}
	}

	// 切到项目模块再切回：记住书签模块上次停留的路由。
	app.switchModule(moduleProjects)
	tt.Frame()
	if err := tt.Click("切换到书签"); err != nil {
		t.Fatalf("再次切换到书签：%v", err)
	}
	if got, want := app.router.Path(), pathBookmarks; got != want {
		t.Errorf("切回应回到 %q，得到 %q", want, got)
	}
}

// TestBookmarkSidebarViewsAndCounts 验证侧栏计数与视图筛选：常用 / 收藏 / 隐藏分别只
// 展示对应标记的书签，隐藏视图进入门禁。
func TestBookmarkSidebarViewsAndCounts(t *testing.T) {
	app, s, tt := bookmarkApp(t, config{})
	idA := seedBookmark(t, s, domain.Bookmark{URL: "https://a.example.com", Title: "Alpha", Category: "工具", Frequent: true})
	idB := seedBookmark(t, s, domain.Bookmark{URL: "https://b.example.com", Title: "Beta", Category: "阅读", Favorite: true})
	if _, err := s.AddHiddenBookmark(domain.Bookmark{URL: "https://secret.example.com", Title: "Secret"}); err != nil {
		t.Fatalf("添加隐藏书签：%v", err)
	}
	_ = idA
	tt.Frame()

	if !tt.HasText("Alpha") || !tt.HasText("Beta") {
		t.Fatalf("全部视图应显示普通书签：%q", tt.Texts())
	}
	if tt.HasText("Secret") || tt.HasText("secret.example.com") {
		t.Errorf("全部视图不应显示隐藏书签：%q", tt.Texts())
	}
	if !tt.HasText("共 2 条") {
		t.Errorf("副标题应显示计数：%q", tt.Texts())
	}

	if err := tt.Click("常用"); err != nil {
		t.Fatalf("点击常用视图：%v", err)
	}
	if app.router.Path() != "/b/frequent" || app.bookmarkCtl.List.View != domain.BookmarkViewFrequent {
		t.Fatalf("应切到常用视图：path=%q view=%q", app.router.Path(), app.bookmarkCtl.List.View)
	}
	if !tt.HasText("Alpha") || tt.HasText("Beta") {
		t.Errorf("常用视图应只剩 Alpha：%q", tt.Texts())
	}
	if !tt.HasText("共 1 条") {
		t.Errorf("常用视图计数应为 1：%q", tt.Texts())
	}

	if err := tt.Click("收藏"); err != nil {
		t.Fatalf("点击收藏视图：%v", err)
	}
	if app.router.Path() != "/b/favorite" || !tt.HasText("Beta") || tt.HasText("Alpha") {
		t.Errorf("收藏视图应只剩 Beta：path=%q texts=%q", app.router.Path(), tt.Texts())
	}

	// 隐藏视图未解锁：显示门禁而不是列表。
	if err := tt.Click("隐藏"); err != nil {
		t.Fatalf("点击隐藏视图：%v", err)
	}
	if app.router.Path() != "/b/hidden" {
		t.Fatalf("应切到隐藏视图，得到 %q", app.router.Path())
	}
	if !tt.HasText("隐藏书签需要电脑密码") || !tt.HasText("解锁隐藏书签") {
		t.Errorf("隐藏视图未解锁应显示门禁：%q", tt.Texts())
	}
	if tt.HasText("Secret") {
		t.Errorf("门禁下不应显示隐藏书签：%q", tt.Texts())
	}
	_ = idB
}

// TestBookmarkCategoryManage 验证分类管理：侧栏新建分类、空名 / 重名提示、
// 点击分类筛选、右键移除分类后书签回到未分类。
func TestBookmarkCategoryManage(t *testing.T) {
	app, s, tt := bookmarkApp(t, config{})
	id := seedBookmark(t, s, domain.Bookmark{URL: "https://go.example.com", Title: "Go 文档", Category: "学习"})
	app.confirm = func(string, string) bool { return true }
	tt.Frame()

	if !tt.HasText("学习") {
		t.Fatalf("侧栏应显示存储里的分类：%q", tt.Texts())
	}

	// 新建一个分类：打开输入框 → 输入 → 点添加。
	if err := tt.Click("＋ 新建分类"); err != nil {
		t.Fatalf("打开新建分类：%v", err)
	}
	if !app.bookmarkCtl.Special.NewCategory {
		t.Fatal("应进入新建分类输入态")
	}
	typeInto(t, tt, "新分类名称", "工具")
	tt.Frame()
	if err := tt.Click("添加分类"); err != nil {
		t.Fatalf("提交新分类：%v", err)
	}
	if !hasString(s.BookmarkCategories(), "工具") {
		t.Fatalf("新分类应写入存储：%v", s.BookmarkCategories())
	}
	if app.bookmarkCtl.Special.NewCategory || app.bookmarkCtl.Special.CategoryDraft != "" {
		t.Errorf("提交后应清空并收起输入态：%+v", app.bookmarkCtl.Special)
	}

	// 重名：提示且不追加。
	app.bookmarkCtl.Special.NewCategory = true
	app.bookmarkCtl.Special.CategoryDraft = "工具"
	tt.Frame()
	app.addBookmarkCategoryFromDraft()
	if app.pending != "分类已存在，换个名字试试" {
		t.Errorf("重名应提示，得到 %q", app.pending)
	}
	if countString(s.BookmarkCategories(), "工具") != 1 {
		t.Errorf("重名不应追加：%v", s.BookmarkCategories())
	}

	// 空名：静默返回。
	app.bookmarkCtl.Special.CategoryDraft = "   "
	app.addBookmarkCategoryFromDraft()
	if !hasString(s.BookmarkCategories(), "工具") {
		t.Errorf("空名不应改动分类：%v", s.BookmarkCategories())
	}
	app.bookmarkCtl.Special.NewCategory = false
	app.bookmarkCtl.Special.CategoryDraft = ""
	tt.Frame()

	// 点击分类筛选：列表只剩该分类下的书签，路由回到 /b/all。
	if err := tt.Click("学习"); err != nil {
		t.Fatalf("点击分类：%v", err)
	}
	if app.bookmarkCtl.List.Category != "学习" || app.router.Path() != pathBookmarks {
		t.Fatalf("应按分类筛选并停在全视图：cat=%q path=%q", app.bookmarkCtl.List.Category, app.router.Path())
	}
	if !tt.HasText("Go 文档") || !tt.HasText("分类：学习") {
		t.Errorf("应显示该分类下的书签与筛选说明：%q", tt.Texts())
	}

	// 右键移除分类：书签回到未分类、分类消失。
	if err := tt.RightClick("学习"); err != nil {
		t.Fatalf("右键分类：%v", err)
	}
	if err := tt.ChooseMenuItem("移除分类"); err != nil {
		t.Fatalf("选择移除分类：%v", err)
	}
	if hasString(s.BookmarkCategories(), "学习") {
		t.Errorf("分类应被移除：%v", s.BookmarkCategories())
	}
	if got, ok := s.BookmarkByID(id); !ok || got.Category != "" {
		t.Errorf("书签应回到未分类：%+v ok=%v", got, ok)
	}
	if app.bookmarkCtl.List.Category != "" {
		t.Errorf("当前筛选应被清空，得到 %q", app.bookmarkCtl.List.Category)
	}
}

// TestBookmarkCRUD 验证新建 / 校验失败 / 编辑 / 删除 / 复制 / 打开与标记切换。
func TestBookmarkCRUD(t *testing.T) {
	opener := &fakeOpener{}
	app, s, tt := bookmarkApp(t, config{opener: opener})
	app.confirm = func(string, string) bool { return true }
	web := &fakeWebOpen{}
	app.webOpen = web.record
	// 动作按钮只在列显示里出现；卡片视图的右键菜单另有专门用例。
	useBookmarkListLayout(t, app, tt)

	// 新建：空 URL 报错并保持弹层。
	if err := tt.Click("新建书签"); err != nil {
		t.Fatalf("打开新建弹层：%v", err)
	}
	if !app.bookmarkCtl.Editor.Open {
		t.Fatal("应打开编辑弹层")
	}
	if !tt.HasText("新建书签") || !tt.HasText("书签地址") || !tt.HasText("保存书签") {
		t.Fatalf("弹层应含表单控件：%q", tt.Texts())
	}
	if err := tt.Click("保存书签"); err != nil {
		t.Fatalf("空提交：%v", err)
	}
	if !app.bookmarkCtl.Editor.Open || app.bookmarkCtl.Editor.Err != "请填写书签地址" {
		t.Fatalf("空地址应报错并保持弹层：%+v", app.bookmarkCtl.Editor)
	}
	if !tt.HasText("请填写书签地址") {
		t.Errorf("应显示校验错误：%q", tt.Texts())
	}

	// 非法协议：报错。
	app.bookmarkCtl.Editor.URL = "ftp://example.com"
	tt.Frame()
	if err := tt.Click("保存书签"); err != nil {
		t.Fatalf("非法协议提交：%v", err)
	}
	if app.bookmarkCtl.Editor.Err != "只支持 http / https 链接" {
		t.Errorf("非法协议应提示，得到 %q", app.bookmarkCtl.Editor.Err)
	}

	// 填完整字段提交：书签入库、弹层关闭、提示成功。
	app.bookmarkCtl.Editor = bookmarkstate.EditorState{
		Open: true, URL: "https://go.dev/doc/", Title: "Go 官方文档",
		Summary: "Go 语言的官方文档与教程", Category: "学习", Frequent: true,
	}
	tt.Frame()
	if err := tt.Click("保存书签"); err != nil {
		t.Fatalf("提交新建：%v", err)
	}
	if app.bookmarkCtl.Editor.Open {
		t.Error("成功后应关闭弹层")
	}
	list := s.BookmarkList()
	if len(list) != 1 {
		t.Fatalf("应有 1 条书签，得到 %d", len(list))
	}
	created := list[0]
	if created.Title != "Go 官方文档" || created.URL != "https://go.dev/doc/" || created.Category != "学习" || !created.Frequent {
		t.Errorf("书签字段不符：%+v", created)
	}
	tt.Frame()
	if !tt.HasText("Go 官方文档") || !tt.HasText("go.dev") {
		t.Errorf("列表应显示新书签：%q", tt.Texts())
	}
	if tt.HasText("访问 0 次") {
		t.Errorf("未访问时不应显示访问次数：%q", tt.Texts())
	}

	// 重复地址：拒绝并保持弹层。
	app.openBookmarkCreate(false)
	app.bookmarkCtl.Editor.URL = "https://go.dev/doc/"
	tt.Frame()
	if err := tt.Click("保存书签"); err != nil {
		t.Fatalf("重复地址提交：%v", err)
	}
	if !app.bookmarkCtl.Editor.Open || app.bookmarkCtl.Editor.Err != "这个地址已经在书签里了" {
		t.Fatalf("重复地址应拒绝：%+v", app.bookmarkCtl.Editor)
	}
	app.closeBookmarkEditor()
	tt.Frame()

	// 编辑：改标题与摘要。
	if err := tt.Click("编辑书签：Go 官方文档"); err != nil {
		t.Fatalf("打开编辑弹层：%v", err)
	}
	if app.bookmarkCtl.Editor.ID != created.ID || !tt.HasText("编辑书签") {
		t.Fatalf("应带入现书签草稿：%+v", app.bookmarkCtl.Editor)
	}
	app.bookmarkCtl.Editor.Title = "Go 文档（新）"
	app.bookmarkCtl.Editor.Summary = "查包与示例"
	tt.Frame()
	if err := tt.Click("保存书签"); err != nil {
		t.Fatalf("提交编辑：%v", err)
	}
	if app.bookmarkCtl.Editor.Open {
		t.Error("编辑成功后应关闭弹层")
	}
	if got, _ := s.BookmarkByID(created.ID); got.Title != "Go 文档（新）" || got.Summary != "查包与示例" {
		t.Errorf("编辑未生效：%+v", got)
	}
	tt.Frame()

	// 取消编辑不落库。
	if err := tt.Click("编辑书签：Go 文档（新）"); err != nil {
		t.Fatalf("再次打开编辑：%v", err)
	}
	app.bookmarkCtl.Editor.Title = "不该保存"
	tt.Frame()
	if err := tt.Click("取消编辑书签"); err != nil {
		t.Fatalf("取消编辑：%v", err)
	}
	if app.bookmarkCtl.Editor.Open {
		t.Error("取消后应关闭弹层")
	}
	if got, _ := s.BookmarkByID(created.ID); got.Title != "Go 文档（新）" {
		t.Errorf("取消不应改动书签：%+v", got)
	}
	tt.Frame()

	// 标记切换：取消常用 → 设为收藏 → 取消收藏。
	if err := tt.Click("取消常用：Go 文档（新）"); err != nil {
		t.Fatalf("取消常用：%v", err)
	}
	if got, _ := s.BookmarkByID(created.ID); got.Frequent {
		t.Errorf("常用标记应被取消：%+v", got)
	}
	tt.Frame()
	if err := tt.Click("设为常用：Go 文档（新）"); err != nil {
		t.Fatalf("重新设为常用：%v", err)
	}
	if got, _ := s.BookmarkByID(created.ID); !got.Frequent {
		t.Errorf("常用标记应恢复：%+v", got)
	}
	tt.Frame()
	if err := tt.Click("设为收藏：Go 文档（新）"); err != nil {
		t.Fatalf("设为收藏：%v", err)
	}
	if got, _ := s.BookmarkByID(created.ID); !got.Favorite {
		t.Errorf("收藏标记未写入：%+v", got)
	}
	tt.Frame()
	if err := tt.Click("取消收藏：Go 文档（新）"); err != nil {
		t.Fatalf("取消收藏：%v", err)
	}
	if got, _ := s.BookmarkByID(created.ID); got.Favorite {
		t.Errorf("收藏标记应被取消：%+v", got)
	}
	tt.Frame()

	// 复制链接到剪贴板。
	if err := tt.Click("复制书签链接：Go 文档（新）"); err != nil {
		t.Fatalf("复制链接：%v", err)
	}
	if got := tt.Clipboard(); got != "https://go.dev/doc/" {
		t.Errorf("剪贴板应为书签地址，得到 %q", got)
	}

	// 打开：走应用内网页窗口（窗口按书签 ID 复用），并记录访问次数与时间。
	if err := tt.Click("打开书签：Go 文档（新）"); err != nil {
		t.Fatalf("打开书签：%v", err)
	}
	key, title, url := web.last()
	if key != "bookmark:"+created.ID || title != "Go 文档（新）" || url != "https://go.dev/doc/" {
		t.Fatalf("应在内置浏览器打开书签：key=%q title=%q url=%q", key, title, url)
	}
	if opener != nil && len(opener.calls) > 0 {
		t.Errorf("书签应默认走内置浏览器，不应调用系统浏览器：%v", opener.calls)
	}
	if got, _ := s.BookmarkByID(created.ID); got.VisitCount != 1 || got.VisitedAt.IsZero() {
		t.Errorf("应记录访问次数与时间：%+v", got)
	}
	tt.Frame()
	if !tt.HasText("访问 1 次") {
		t.Errorf("列表应显示访问次数：%q", tt.Texts())
	}

	// 删除：二次确认后移除并提示。
	if err := tt.Click("删除书签：Go 文档（新）"); err != nil {
		t.Fatalf("删除书签：%v", err)
	}
	if _, ok := s.BookmarkByID(created.ID); ok {
		t.Error("书签应被删除")
	}
	tt.Frame()
	if !tt.HasText("还没有书签") {
		t.Errorf("删空后应显示空态：%q", tt.Texts())
	}

	// 取消确认：不删除。
	id2 := seedBookmark(t, s, domain.Bookmark{URL: "https://keep.example.com", Title: "保留"})
	app.confirm = func(string, string) bool { return false }
	app.persistBookmarks()
	tt.Frame()
	if err := tt.Click("删除书签：保留"); err != nil {
		t.Fatalf("删除（取消确认）：%v", err)
	}
	if _, ok := s.BookmarkByID(id2); !ok {
		t.Error("取消确认不应删除书签")
	}
}

// TestBookmarkOpenRejectsNonWebURL 验证打开书签时的地址校验：只放行 http/https，
// 空地址与非法协议（可能来自导入 / 备份恢复的数据）既不请求内置浏览器也不记访问次数。
func TestBookmarkOpenRejectsNonWebURL(t *testing.T) {
	web := &fakeWebOpen{}
	app, s, tt := bookmarkApp(t, config{})
	app.webOpen = web.record
	id := seedBookmark(t, s, domain.Bookmark{URL: "https://mixed.example.com", Title: "混合协议"})
	if !s.UpdateBookmark(id, func(b *domain.Bookmark) { b.URL = "ftp://mixed.example.com" }) {
		t.Fatal("改写书签地址失败")
	}
	app.openBookmark(id)
	tt.Frame()
	if key, _, _ := web.last(); key != "" {
		t.Errorf("非法协议不应请求内置浏览器：%q", key)
	}
	if !tt.HasText("只能打开 http/https 链接") {
		t.Errorf("应提示只能打开 http/https：%q", tt.Texts())
	}
	if got, _ := s.BookmarkByID(id); got.VisitCount != 0 {
		t.Errorf("打不开的地址不应记访问次数：%+v", got)
	}

	// 空地址（异常数据）：静默忽略，不打开也不提示。
	app.pending = ""
	if !s.UpdateBookmark(id, func(b *domain.Bookmark) { b.URL = "" }) {
		t.Fatal("清空书签地址失败")
	}
	app.openBookmark(id)
	if key, _, _ := web.last(); key != "" || app.pending != "" {
		t.Errorf("空地址不应打开也不应提示：key=%q pending=%q", key, app.pending)
	}
	// 不存在的 ID：静默忽略。
	app.openBookmark("no-such-bookmark")
	if key, _, _ := web.last(); key != "" {
		t.Errorf("不存在的书签不应打开：%q", key)
	}
}

// TestBookmarkSearchFilter 验证搜索与清空筛选：搜索词按标题 / 地址 / 分类匹配，
// 没有命中时显示「没有匹配的书签」并可一键清空。
func TestBookmarkSearchFilter(t *testing.T) {
	app, s, tt := bookmarkApp(t, config{})
	seedBookmark(t, s, domain.Bookmark{URL: "https://go.dev/doc/", Title: "Go 文档", Category: "学习"})
	seedBookmark(t, s, domain.Bookmark{URL: "https://figma.com/", Title: "Figma", Category: "工具"})
	tt.Frame()

	if err := tt.Click("搜索书签"); err != nil {
		t.Fatalf("聚焦搜索框：%v", err)
	}
	tt.Type("figma")
	tt.Frame()
	if !tt.HasText("Figma") || tt.HasText("Go 文档") {
		t.Errorf("搜索应命中 Figma：%q", tt.Texts())
	}
	if !tt.HasText("搜索：figma") {
		t.Errorf("副标题应显示搜索词：%q", tt.Texts())
	}

	// 搜索无命中：空态提示并能清空。
	if err := tt.Click("搜索书签"); err != nil {
		t.Fatalf("再次聚焦搜索框：%v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("zzz")
	tt.Frame()
	if !tt.HasText("没有匹配的书签") {
		t.Fatalf("无命中应显示空态：%q", tt.Texts())
	}
	if err := tt.Click("清空筛选"); err != nil {
		t.Fatalf("清空筛选：%v", err)
	}
	tt.Frame()
	if app.bookmarkCtl.List.Query != "" {
		t.Errorf("应清空搜索词，得到 %q", app.bookmarkCtl.List.Query)
	}
	if !tt.HasText("Go 文档") || !tt.HasText("Figma") {
		t.Errorf("清空后应恢复全部书签：%q", tt.Texts())
	}
}

// TestBookmarkTogglePersists 验证常用 / 收藏与分类筛选的标记改动真的落盘：
// 重新 Load 同一目录后标记仍在。
func TestBookmarkTogglePersists(t *testing.T) {
	dir := t.TempDir()
	app, s := testAppDir(t, dir, config{})
	app.switchModule(moduleBookmarks)
	tt := ui.NewTester(app.View, 1100, 720)
	id := seedBookmark(t, s, domain.Bookmark{URL: "https://x.example.com", Title: "X"})
	app.persistBookmarks()
	tt.Frame()
	useBookmarkListLayout(t, app, tt)

	if err := tt.Click("设为常用：X"); err != nil {
		t.Fatalf("设为常用：%v", err)
	}
	if err := tt.Click("设为收藏：X"); err != nil {
		t.Fatalf("设为收藏：%v", err)
	}

	reloaded, err := storage.Load(dir)
	if err != nil {
		t.Fatalf("重新加载：%v", err)
	}
	got, ok := reloaded.BookmarkByID(id)
	if !ok || !got.Frequent || !got.Favorite {
		t.Fatalf("标记应落盘：%+v ok=%v", got, ok)
	}
}

// TestBookmarkOpenLinkedPostsCopy 验证分享与海报弹层打开时带入默认值，
// 关闭后清空状态。
func TestBookmarkDialogsOpenClose(t *testing.T) {
	app, s, tt := bookmarkApp(t, config{})
	seedBookmark(t, s, domain.Bookmark{URL: "https://share.example.com", Title: "分享目标"})
	tt.Frame()
	useBookmarkListLayout(t, app, tt)

	if err := tt.Click("分享书签：分享目标"); err != nil {
		t.Fatalf("打开分享弹层：%v", err)
	}
	sh := app.shareCtl()
	if !sh.Open || sh.BookmarkID == "" {
		t.Fatalf("分享弹层应打开：%+v", sh)
	}
	if sh.TTLMinutes != domain.DefaultShareTTLMinutes || sh.MaxVisits != domain.DefaultShareMaxVisits {
		t.Errorf("应带默认有效期与次数：%+v", sh)
	}
	if !tt.HasText("限时分享") || !tt.HasText("生成分享链接") {
		t.Errorf("分享弹层文案缺失：%q", tt.Texts())
	}
	if err := tt.Click("关闭分享窗口"); err != nil {
		t.Fatalf("关闭分享弹层：%v", err)
	}
	if app.shareCtl().Open {
		t.Error("关闭后弹层状态应清空")
	}

	if err := tt.Click("生成海报：分享目标"); err != nil {
		t.Fatalf("打开海报弹层：%v", err)
	}
	p := app.bookmarkCtl.Poster
	if !p.Open || p.BookmarkID == "" {
		t.Fatalf("海报弹层应打开：%+v", p)
	}
	if p.Rendering || len(p.Data) == 0 || p.Bitmap == nil || p.Err != "" {
		t.Fatalf("无头环境应同步完成海报渲染：rendering=%v len=%d err=%q", p.Rendering, len(p.Data), p.Err)
	}
	if !tt.HasText("海报分享卡片") || !tt.HasText("导出 PNG") {
		t.Errorf("海报弹层文案缺失：%q", tt.Texts())
	}
	if err := tt.Click("关闭海报预览"); err != nil {
		t.Fatalf("关闭海报弹层：%v", err)
	}
	if app.bookmarkCtl.Poster.Open {
		t.Error("关闭后海报弹层应关闭")
	}
}

// TestBookmarkPosterExport 验证海报导出：写出 PNG 文件、通知带「打开所在文件夹」动作。
func TestBookmarkPosterExport(t *testing.T) {
	out := filepath.Join(t.TempDir(), "poster.png")
	app, s, tt := bookmarkApp(t, config{fileSaver: &fakeFileSaver{path: out}})
	seedBookmark(t, s, domain.Bookmark{URL: "https://go.dev/", Title: "Go 官网", Summary: "官方站点"})
	tt.Frame()
	useBookmarkListLayout(t, app, tt)

	if err := tt.Click("生成海报：Go 官网"); err != nil {
		t.Fatalf("打开海报：%v", err)
	}
	if len(app.bookmarkCtl.Poster.Data) == 0 {
		t.Fatal("海报应已渲染")
	}
	if err := tt.Click("导出海报 PNG"); err != nil {
		t.Fatalf("导出海报：%v", err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("海报文件应写出：%v", err)
	}
	if !strings.HasPrefix(string(data), "\x89PNG") {
		t.Errorf("导出文件应为 PNG，前 8 字节：%x", data[:8])
	}
	if err := tt.Click("关闭海报预览"); err != nil {
		t.Fatalf("关闭海报弹层：%v", err)
	}
	if !tt.HasText("海报已导出：poster.png") {
		t.Errorf("导出成功应提示：%q", tt.Texts())
	}
	if err := tt.Click("打开所在文件夹"); err != nil {
		t.Fatalf("点击提示里的动作按钮：%v", err)
	}
	opener, _ := app.opener.(*fakeOpener)
	if opener == nil || len(opener.calls) == 0 || !strings.HasPrefix(opener.calls[len(opener.calls)-1], string(dock.KindFinder)+":") {
		t.Errorf("打开所在文件夹应调用文件管理器：%+v", opener)
	}
}

// TestBookmarkPosterExportCancel 验证取消另存为不写文件、不提示。
func TestBookmarkPosterExportCancel(t *testing.T) {
	app, s, tt := bookmarkApp(t, config{fileSaver: &fakeFileSaver{path: ""}})
	seedBookmark(t, s, domain.Bookmark{URL: "https://go.dev/", Title: "Go 官网"})
	tt.Frame()
	useBookmarkListLayout(t, app, tt)
	if err := tt.Click("生成海报：Go 官网"); err != nil {
		t.Fatalf("打开海报：%v", err)
	}
	if err := tt.Click("导出海报 PNG"); err != nil {
		t.Fatalf("导出海报：%v", err)
	}
	if tt.HasText("海报已导出") || app.pending != "" {
		t.Errorf("取消导出不应提示：pending=%q texts=%q", app.pending, tt.Texts())
	}
}

// TestBookmarkPosterExportError 验证另存为失败时给出错误提示。
func TestBookmarkPosterExportError(t *testing.T) {
	app, s, tt := bookmarkApp(t, config{fileSaver: &fakeFileSaver{err: errors.New("panel broken")}})
	seedBookmark(t, s, domain.Bookmark{URL: "https://go.dev/", Title: "Go 官网"})
	tt.Frame()
	useBookmarkListLayout(t, app, tt)
	if err := tt.Click("生成海报：Go 官网"); err != nil {
		t.Fatalf("打开海报：%v", err)
	}
	if err := tt.Click("导出海报 PNG"); err != nil {
		t.Fatalf("导出海报：%v", err)
	}
	if !tt.HasText("导出海报失败：panel broken") {
		t.Errorf("失败应提示错误：%q", tt.Texts())
	}
}

// TestBookmarkShareFlow 验证限时分享：生成链接 → 访问成功 → 提前失效 → 再访问被拒，
// 关闭弹层与弹层内的状态文案。
func TestBookmarkShareFlow(t *testing.T) {
	app, s, tt := bookmarkApp(t, config{})
	id := seedBookmark(t, s, domain.Bookmark{URL: "https://share.example.com", Title: "分享目标", Summary: "一句话"})
	tt.Frame()
	useBookmarkListLayout(t, app, tt)
	defer app.stopShareServer()

	if err := tt.Click("分享书签：分享目标"); err != nil {
		t.Fatalf("打开分享弹层：%v", err)
	}
	if err := tt.Click("生成分享链接"); err != nil {
		t.Fatalf("生成分享链接：%v", err)
	}
	sh := app.shareCtl()
	if sh.Token == "" || sh.Link == "" || sh.Err != "" {
		t.Fatalf("应生成分享链接：%+v", sh)
	}
	link := sh.Link
	if !app.shareSrv.Running() {
		t.Fatal("分享服务应已启动")
	}
	if got := len(s.SharesOfBookmark(id)); got != 1 {
		t.Fatalf("应有 1 条分享记录，得到 %d", got)
	}
	tt.Frame()
	if !tt.HasText("刚刚生成的链接：") || !tt.HasText(link) {
		t.Errorf("弹层应显示生成的链接：%q", tt.Texts())
	}

	// 复制生成的本机链接。
	if err := tt.Click("复制本机链接"); err != nil {
		t.Fatalf("复制分享链接：%v", err)
	}
	if got := tt.Clipboard(); got != sh.Link {
		t.Errorf("剪贴板应为分享链接，得到 %q", got)
	}

	// 访问链接：200 且页面含书签标题，访问次数 +1。
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(sh.Link)
	if err != nil {
		t.Fatalf("访问分享链接：%v", err)
	}
	body := readAllString(t, resp)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("访问分享应 200，得到 %d：%s", resp.StatusCode, body)
	}
	if !strings.Contains(body, "分享目标") || !strings.Contains(body, "https://share.example.com") {
		t.Errorf("分享页应包含书签信息：%s", body)
	}
	if got := s.SharesOfBookmark(id)[0].Visits; got != 1 {
		t.Errorf("访问次数应为 1，得到 %d", got)
	}

	// 弹层里出现已有分享与「提前失效」按钮。
	tt.Frame()
	if !tt.HasText("已有分享") {
		t.Errorf("弹层应列出已有分享：%q", tt.Texts())
	}
	if err := tt.Click("使分享提前失效"); err != nil {
		t.Fatalf("提前失效：%v", err)
	}
	if !s.SharesOfBookmark(id)[0].Revoked {
		t.Error("分享记录应标记已撤销")
	}
	tt.Frame()
	if !tt.HasText("已提前失效") {
		t.Errorf("列表应显示已提前失效状态：%q", tt.Texts())
	}

	// 再次访问：拒绝。
	resp2, err := client.Get(link)
	if err != nil {
		t.Fatalf("再次访问：%v", err)
	}
	readAllString(t, resp2)
	resp2.Body.Close()
	if resp2.StatusCode == http.StatusOK {
		t.Errorf("提前失效后不应再返回 200")
	}

	if err := tt.Click("关闭分享窗口"); err != nil {
		t.Fatalf("关闭分享弹层：%v", err)
	}
	if app.shareCtl().Open {
		t.Error("关闭后弹层状态应清空")
	}
}

// TestBookmarkShareHiddenLocked 验证隐藏书签未解锁时不能生成分享链接。
func TestBookmarkShareHiddenLocked(t *testing.T) {
	app, s, _ := bookmarkApp(t, config{})
	if _, err := s.AddHiddenBookmark(domain.Bookmark{URL: "https://secret.example.com", Title: "秘密"}); err != nil {
		t.Fatalf("添加隐藏书签：%v", err)
	}
	app.persistBookmarks()
	b := s.BookmarkList()[0]
	app.openShareModal(b.ID)
	app.createBookmarkShare()
	if app.shareCtl().Err != "隐藏书签尚未解锁，无法分享" {
		t.Errorf("应提示未解锁，得到 %q", app.shareCtl().Err)
	}
	if app.shareSrv != nil && app.shareSrv.Running() {
		t.Error("未解锁时不应启动分享服务")
	}
}

// TestBookmarkShareLinkForHttp 验证分享服务未启动时 shareURLs 返回空。
func TestBookmarkShareURLsNotRunning(t *testing.T) {
	app, _ := testApp(t, config{})
	if got := app.shareURLs("tok"); len(got) != 0 {
		t.Errorf("服务未启动时应无链接，得到 %v", got)
	}
	if got := app.shareLink("tok"); got != "" {
		t.Errorf("服务未启动时主链接应为空，得到 %q", got)
	}
}

// readAllString 读取响应体全文（测试辅助）。
func readAllString(t *testing.T, resp *http.Response) string {
	t.Helper()
	const max = 1 << 20
	buf := make([]byte, 0, 1024)
	for {
		chunk := make([]byte, 4096)
		n, err := resp.Body.Read(chunk)
		buf = append(buf, chunk[:n]...)
		if err != nil || len(buf) >= max {
			break
		}
	}
	return string(buf)
}

// hasString 报告切片中是否包含目标串。
func hasString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// countString 统计目标串在切片里出现的次数。
func countString(list []string, want string) int {
	n := 0
	for _, s := range list {
		if s == want {
			n++
		}
	}
	return n
}
