// 文件：internal/ui/shell/bookmark_layout_test.go
// 功能：书签展示方式（列显示 / 卡片视图）的验收测试：默认卡片、页头切换与持久化、
//       设置页下拉联动、隐藏占位、空态与搜索在两种视图下的表现、窄窗列数。
// 作者：Portal
// 日期：2026-12-31

package shell

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/bookmarkstate"
)

// TestBookmarkLayoutDefaultsToCards 验证默认展示方式是卡片视图：页头有展示方式切换控件，
// 多张书签在同一行并排（卡片网格），且每张卡片仍保留全部动作按钮。
func TestBookmarkLayoutDefaultsToCards(t *testing.T) {
	app, s, tt := bookmarkApp(t, config{})
	seedBookmark(t, s, domain.Bookmark{URL: "https://a.example.com", Title: "Alpha", Category: "工具", Summary: "摘要 A"})
	seedBookmark(t, s, domain.Bookmark{URL: "https://b.example.com", Title: "Beta"})
	tt.Frame()

	if got := app.bookmarkLayout(); got != domain.BookmarkLayoutCards {
		t.Fatalf("默认展示方式应为卡片视图，得到 %q", got)
	}
	if got := app.store.Settings().Bookmarks.Layout; got != "" {
		t.Errorf("默认卡片视图不应落盘 layout，得到 %q", got)
	}
	for _, want := range []string{"书签展示方式", "列显示", "卡片视图"} {
		if !tt.HasText(want) {
			t.Errorf("页头应显示切换控件 %q：%q", want, tt.Texts())
		}
	}

	// 卡片视图：两张卡片在同一行左右并排（第二张在右侧），且每张都带全部动作按钮。
	ra, ok := tt.Find("Alpha")
	rb, ok2 := tt.Find("Beta")
	if !ok || !ok2 {
		t.Fatalf("应显示两张书签卡片：%q", tt.Texts())
	}
	if rb.X <= ra.X || rb.Y != ra.Y {
		t.Errorf("卡片视图应多列并排：Alpha=%+v Beta=%+v", ra, rb)
	}
	for _, label := range []string{
		"打开书签：Alpha", "复制书签链接：Alpha", "编辑书签：Alpha",
		"设为常用：Alpha", "设为收藏：Alpha", "分享书签：Alpha",
		"生成海报：Alpha", "删除书签：Alpha",
	} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("卡片视图应保留动作 %q：%q", label, tt.Texts())
		}
	}
}

// TestBookmarkLayoutToggleAndPersist 验证页头切换：点「列显示」变成紧凑单列行并落盘，
// 重新加载后仍是列显示；点「卡片视图」恢复默认并清空存储值。
func TestBookmarkLayoutToggleAndPersist(t *testing.T) {
	dir := t.TempDir()
	app, s := testAppDir(t, dir, config{})
	app.switchModule(moduleBookmarks)
	tt := ui.NewTester(app.View, 1100, 720)
	seedBookmark(t, s, domain.Bookmark{URL: "https://a.example.com", Title: "Alpha"})
	seedBookmark(t, s, domain.Bookmark{URL: "https://b.example.com", Title: "Beta"})
	tt.Frame()

	if err := tt.Click("列显示"); err != nil {
		t.Fatalf("切换到列显示：%v", err)
	}
	if got := app.bookmarkLayout(); got != domain.BookmarkLayoutList {
		t.Fatalf("切换后应为列显示，得到 %q", got)
	}
	if got := app.store.Settings().Bookmarks.Layout; got != domain.BookmarkLayoutList {
		t.Errorf("列显示应写入书签设置，得到 %q", got)
	}
	if !tt.HasText("书签展示方式已切换：列显示") {
		t.Errorf("切换后应给出提示：%q", tt.Texts())
	}

	// 列显示：第二张书签在第一张下方（单列），且仍是图标 + 文字按钮。
	tt.Frame()
	ra, _ := tt.Find("Alpha")
	rb, _ := tt.Find("Beta")
	if rb.Y <= ra.Y {
		t.Errorf("列显示应单列纵向排列：Alpha=%+v Beta=%+v", ra, rb)
	}
	if !tt.HasText("打开") || !tt.HasText("编辑") {
		t.Errorf("列显示的动作按钮应带文字：%q", tt.Texts())
	}

	reloaded, err := storage.Load(dir)
	if err != nil {
		t.Fatalf("重新加载：%v", err)
	}
	if got := reloaded.Settings().Bookmarks.Layout; got != domain.BookmarkLayoutList {
		t.Errorf("列显示应落盘，重新加载得到 %q", got)
	}

	// 切回卡片视图：存储清空（默认不写盘）。
	if err := tt.Click("卡片视图"); err != nil {
		t.Fatalf("切换回卡片视图：%v", err)
	}
	if got := app.store.Settings().Bookmarks.Layout; got != "" {
		t.Errorf("卡片视图应清空 layout，得到 %q", got)
	}
	tt.Frame()
	ra, _ = tt.Find("Alpha")
	rb, _ = tt.Find("Beta")
	if rb.X <= ra.X || rb.Y != ra.Y {
		t.Errorf("切回后应恢复多列并排：Alpha=%+v Beta=%+v", ra, rb)
	}
}

// TestBookmarkLayoutPersistedInSettings 验证列显示状态会随数据文件持久化：用同一目录
// 重新构造应用后，书签页仍是列显示。
func TestBookmarkLayoutPersistedInSettings(t *testing.T) {
	dir := t.TempDir()
	app, s := testAppDir(t, dir, config{})
	app.switchModule(moduleBookmarks)
	seedBookmark(t, s, domain.Bookmark{URL: "https://a.example.com", Title: "Alpha"})
	app.setBookmarkLayout(domain.BookmarkLayoutList)
	if got := app.store.Settings().Bookmarks.Layout; got != domain.BookmarkLayoutList {
		t.Fatalf("应写入布局设置：%q", got)
	}
	// 重复设置同一值：不再落盘提示。
	app.pending = ""
	app.setBookmarkLayout(domain.BookmarkLayoutList)
	if app.pending != "" {
		t.Errorf("值未变化时不应再提示，得到 %q", app.pending)
	}

	app2, _ := testAppDir(t, dir, config{})
	app2.switchModule(moduleBookmarks)
	tt2 := ui.NewTester(app2.View, 1100, 720)
	if got := app2.bookmarkLayout(); got != domain.BookmarkLayoutList {
		t.Fatalf("重新加载后应保持列显示，得到 %q", got)
	}
	r, ok := tt2.Find("Alpha")
	if !ok {
		t.Fatalf("重新加载后应显示书签：%q", tt2.Texts())
	}
	_ = r
}

// TestBookmarkLayoutFromSettings 验证设置页「书签与分享」里的展示方式下拉：默认显示卡片视图，
// 选列显示后写入设置并提示，书签页随之切换；选回卡片视图清空存储值。
func TestBookmarkLayoutFromSettings(t *testing.T) {
	app, s, tt := settingsWithSecrets(t, &fakeSecrets{})
	openSettingsSection(t, tt, "书签与分享")
	seedBookmark(t, s, domain.Bookmark{URL: "https://a.example.com", Title: "Alpha"})
	app.switchModule(moduleBookmarks)

	if !tt.HasText("书签展示方式") || !tt.HasText("卡片视图") {
		t.Fatalf("设置页应显示书签展示方式与当前值：%q", tt.Texts())
	}
	if got := app.settingsBookmark().LayoutLabel; got != "卡片视图" {
		t.Errorf("默认状态应为卡片视图，得到 %q", got)
	}

	if err := tt.Click("卡片视图"); err != nil {
		t.Fatalf("展开展示方式下拉：%v", err)
	}
	if err := tt.Click("列显示"); err != nil {
		t.Fatalf("选择列显示：%v", err)
	}
	if got := s.Settings().Bookmarks.Layout; got != domain.BookmarkLayoutList {
		t.Errorf("选择列显示应写入设置，得到 %q", got)
	}
	if !tt.HasText("书签展示方式已切换：列显示") {
		t.Errorf("应提示展示方式已切换：%q", tt.Texts())
	}
	if got := app.settingsBookmark().LayoutLabel; got != "列显示" {
		t.Errorf("状态快照应更新为列显示，得到 %q", got)
	}
	if app.bookmarkLayout() != domain.BookmarkLayoutList {
		t.Errorf("书签页应同步为列显示，得到 %q", app.bookmarkLayout())
	}

	// 直接重复设置同一显示名不重复提示。
	app.settingsPending = ""
	app.SettingsSetBookmarkLayout("列显示")
	if app.settingsPending != "" {
		t.Errorf("值未变化时不应提示，得到 %q", app.settingsPending)
	}

	// 选回卡片视图：存储清空。
	if err := tt.Click("列显示"); err != nil {
		t.Fatalf("再次展开展示方式下拉：%v", err)
	}
	if err := tt.Click("卡片视图"); err != nil {
		t.Fatalf("选择卡片视图：%v", err)
	}
	if got := s.Settings().Bookmarks.Layout; got != "" {
		t.Errorf("卡片视图应清空 layout，得到 %q", got)
	}
	if got := app.settingsBookmark().LayoutLabel; got != "卡片视图" {
		t.Errorf("状态快照应回到卡片视图，得到 %q", got)
	}
}

// TestBookmarkCardViewHiddenPlaceholder 验证卡片视图下隐藏书签未解锁时的占位文案与禁用态，
// 解锁后显示真实内容；切到列显示后表现一致。
func TestBookmarkCardViewHiddenPlaceholder(t *testing.T) {
	secrets := &fakeSecrets{}
	auth := &fakeDeviceAuth{password: "pw", available: true}
	app, s, tt := bookmarkApp(t, config{secrets: secrets, systemAuth: auth})
	hidden, err := s.AddHiddenBookmark(domain.Bookmark{URL: "https://secret.example.com", Title: "内部后台"})
	if err != nil {
		t.Fatalf("添加隐藏书签：%v", err)
	}
	raw, err := storage.EncodeBookmarkSecret(hidden.Sensitive())
	if err != nil {
		t.Fatalf("编码密文：%v", err)
	}
	ref := storage.HiddenBookmarkRef(hidden.ID)
	s.SealHiddenBookmark(hidden.ID)
	app.persistBookmarks()
	// 此时密码库还没有这条密文：解锁门禁后读不回明文，列表按占用占位渲染。
	app.bookmarkCtl.Gate.Status = bookmarkstate.GateOpen
	app.bookmarkCtl.Gate.UnlockedAt = time.Now()
	app.router.Replace("/b/hidden")
	tt.Frame()

	if !tt.HasText("隐藏书签（未解锁）") || !tt.HasText("解锁隐藏视图后可查看地址与内容") {
		t.Errorf("卡片视图应显示锁定占位：%q", tt.Texts())
	}
	if _, ok := tt.Find("打开书签：隐藏书签（未解锁）"); !ok {
		t.Errorf("锁定占位应保留动作按钮的无障碍名：%q", tt.Texts())
	}

	// 写入密文并读回明文：卡片显示真实标题与域名。
	if err := secrets.Set(ref, raw); err != nil {
		t.Fatalf("写入密文：%v", err)
	}
	app.openHiddenBookmarks()
	tt.Frame()
	if !tt.HasText("内部后台") || !tt.HasText("secret.example.com") {
		t.Errorf("解锁后卡片应显示真实内容：%q", tt.Texts())
	}
	if tt.HasText("隐藏书签（未解锁）") {
		t.Errorf("解锁后不应再显示占位：%q", tt.Texts())
	}
	if _, ok := tt.Find("编辑书签：内部后台"); !ok {
		t.Errorf("解锁后动作按钮应按真实标题命名：%q", tt.Texts())
	}

	// 切到列显示：已解锁内容一致显示。
	app.setBookmarkLayout(domain.BookmarkLayoutList)
	tt.Frame()
	if !tt.HasText("内部后台") {
		t.Errorf("列显示解锁后应显示真实内容：%q", tt.Texts())
	}
	// 密文缺失并封存后，列显示同样回落到占位。
	if err := secrets.Delete(ref); err != nil {
		t.Fatalf("删除密文：%v", err)
	}
	app.store.SealAllHiddenBookmarks()
	app.bookmarkCtl.Gate.UnlockedAt = time.Now()
	tt.Frame()
	if !tt.HasText("隐藏书签（未解锁）") || !tt.HasText("解锁隐藏视图后可查看地址与内容") {
		t.Errorf("列显示占位应显示占位文案：%q", tt.Texts())
	}
}

// TestBookmarkLayoutEmptyAndSearch 验证两种视图下空态与搜索筛选一致。
func TestBookmarkLayoutEmptyAndSearch(t *testing.T) {
	app, s, tt := bookmarkApp(t, config{})
	tt.Frame()
	if !tt.HasText("还没有书签") {
		t.Errorf("空态应显示引导：%q", tt.Texts())
	}

	seedBookmark(t, s, domain.Bookmark{URL: "https://go.example.com", Title: "Go 文档"})
	seedBookmark(t, s, domain.Bookmark{URL: "https://figma.example.com", Title: "Figma"})
	// 切到列显示：搜索与空态仍正常。
	if err := tt.Click("列显示"); err != nil {
		t.Fatalf("切换到列显示：%v", err)
	}
	tt.Frame()
	if err := tt.Click("搜索书签"); err != nil {
		t.Fatalf("聚焦搜索：%v", err)
	}
	tt.Type("figma")
	tt.Frame()
	if !tt.HasText("Figma") || tt.HasText("Go 文档") || !tt.HasText("搜索：figma") {
		t.Errorf("列显示搜索筛选异常：%q", tt.Texts())
	}
	// 搜索无命中：空态可一键清空筛选，恢复全部书签。
	if err := tt.Click("搜索书签"); err != nil {
		t.Fatalf("再次聚焦搜索：%v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("zzz")
	tt.Frame()
	if !tt.HasText("没有匹配的书签") {
		t.Fatalf("列显示无命中应显示空态：%q", tt.Texts())
	}
	if err := tt.Click("清空筛选"); err != nil {
		t.Fatalf("清空筛选：%v", err)
	}
	tt.Frame()
	if !tt.HasText("Go 文档") || !tt.HasText("Figma") {
		t.Errorf("清空筛选后应恢复全部书签：%q", tt.Texts())
	}

	// 切回卡片视图：同样的筛选结果。
	app.setBookmarkLayout(domain.BookmarkLayoutCards)
	tt.Frame()
	if err := tt.Click("搜索书签"); err != nil {
		t.Fatalf("聚焦搜索：%v", err)
	}
	tt.Type("figma")
	tt.Frame()
	if !tt.HasText("Figma") || tt.HasText("Go 文档") || !tt.HasText("搜索：figma") {
		t.Errorf("卡片视图搜索筛选异常：%q", tt.Texts())
	}
}

// TestBookmarkCardColumns 验证卡片网格列数的计算规则：窗口变宽列数增加，
// 极窄窗回落到 1 列，侧栏加宽会占掉列位。
func TestBookmarkCardColumns(t *testing.T) {
	const rail, side = float32(80), float32(248)
	narrow := bookmarkCardColumnsFor(760, rail, side)
	if narrow < 1 {
		t.Fatalf("窄窗列数应至少为 1，得到 %d", narrow)
	}
	mid := bookmarkCardColumnsFor(1100, rail, side)
	if mid < 2 {
		t.Errorf("1100 宽应至少 2 列，得到 %d", mid)
	}
	wide := bookmarkCardColumnsFor(1400, rail, side)
	if wide <= mid {
		t.Errorf("1400 宽列数应多于 1100 宽：%d vs %d", wide, mid)
	}
	if got := bookmarkCardColumnsFor(300, rail, side); got != 1 {
		t.Errorf("极窄窗应回落 1 列，得到 %d", got)
	}
	if got := bookmarkCardColumnsFor(1100, rail, 360); got > mid {
		t.Errorf("侧栏加宽后列数不应增加：%d vs %d", got, mid)
	}
}

// TestBookmarkCardViewNarrowRenders 验证窄窗下卡片视图仍能渲染全部书签且不出现负列数，
// 放大窗口后书签仍全部在场。
func TestBookmarkCardViewNarrowRenders(t *testing.T) {
	app, s := testApp(t, config{})
	app.switchModule(moduleBookmarks)
	for _, b := range []domain.Bookmark{
		{URL: "https://a.example.com", Title: "Alpha"},
		{URL: "https://b.example.com", Title: "Beta"},
		{URL: "https://c.example.com", Title: "Gamma"},
	} {
		seedBookmark(t, s, b)
	}
	tt := ui.NewTester(app.View, 760, 720)
	tt.Frame()
	if !tt.HasText("Alpha") || !tt.HasText("Gamma") {
		t.Fatalf("窄窗应显示全部书签：%q", tt.Texts())
	}
	tt.SetSize(1400, 720)
	tt.Frame()
	if !tt.HasText("Alpha") || !tt.HasText("Gamma") {
		t.Fatalf("放大后应显示全部书签：%q", tt.Texts())
	}
	ra, _ := tt.Find("Alpha")
	rb, _ := tt.Find("Beta")
	if rb.X <= ra.X || rb.Y != ra.Y {
		t.Errorf("宽窗卡片应多列并排：Alpha=%+v Beta=%+v", ra, rb)
	}
}
