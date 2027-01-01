// 文件：internal/ui/shell/bookmark_layout_test.go
// 功能：书签展示方式（列显示 / 卡片视图）的验收测试：默认卡片、页头切换与持久化、
//       设置页下拉联动、隐藏占位、空态与搜索在两种视图下的表现、窄窗列数，
//       以及卡片视图的右键菜单（8 个动作与禁用规则）与左键单击在内置浏览器打开。
// 作者：Portal
// 日期：2026-12-31

package shell

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/bookmarkstate"
	"cc.banmao.portal/portal/internal/ui/design"
)

// cardMenuLabels 返回卡片右键菜单应有的全部条目（分隔线记作 "-"）：打开 / 复制 / 编辑、
// 常用 / 收藏、分享 / 海报、删除，共 4 组。
func cardMenuLabels() []string {
	return []string{"打开", "复制", "编辑", "-", "常用", "收藏", "-", "分享", "海报", "-", "删除"}
}

// TestBookmarkLayoutDefaultsToCards 验证默认展示方式是卡片视图：页头有展示方式切换控件，
// 多张书签在同一行并排（卡片网格）；卡片上不再摆动作按钮，8 个动作收进整张卡片的
// 右键菜单，左键单击卡片即选中并在内置浏览器打开。
func TestBookmarkLayoutDefaultsToCards(t *testing.T) {
	opener := &fakeOpener{}
	web := &fakeWebOpen{}
	app, s, tt := bookmarkApp(t, config{opener: opener})
	app.webOpen = web.record
	idA := seedBookmark(t, s, domain.Bookmark{
		URL: "https://a.example.com", Title: "Alpha", Category: "工具", Summary: "摘要 A",
	})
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

	// 卡片视图：两张卡片在同一行左右并排（第二张在右侧）。
	ra, ok := tt.Find("Alpha")
	rb, ok2 := tt.Find("Beta")
	if !ok || !ok2 {
		t.Fatalf("应显示两张书签卡片：%q", tt.Texts())
	}
	if rb.X <= ra.X || rb.Y != ra.Y {
		t.Errorf("卡片视图应多列并排：Alpha=%+v Beta=%+v", ra, rb)
	}
	// 卡片上不再有动作按钮行：8 个动作的无障碍名一个都不出现。
	for _, label := range []string{
		"打开书签：Alpha", "复制书签链接：Alpha", "编辑书签：Alpha",
		"设为常用：Alpha", "设为收藏：Alpha", "分享书签：Alpha",
		"生成海报：Alpha", "删除书签：Alpha",
	} {
		if _, ok := tt.Find(label); ok {
			t.Errorf("卡片视图不应再摆动作按钮 %q：%q", label, tt.Texts())
		}
	}

	// 右键卡片：8 个动作按组出现在菜单里（分隔线为 "-"），右键本身不打开书签。
	if err := tt.RightClick("Alpha"); err != nil {
		t.Fatalf("右键卡片：%v", err)
	}
	want := cardMenuLabels()
	if got := tt.Menu(); !slices.Equal(got, want) {
		t.Fatalf("卡片右键菜单为 %q，期望 %q", got, want)
	}
	if key, _, _ := web.last(); key != "" {
		t.Errorf("右键不应打开书签：%q", key)
	}
	if got, _ := s.BookmarkByID(idA); got.VisitCount != 0 || app.bookmarkCtl.List.Selected == idA {
		t.Errorf("右键不应选中或记访问：%+v selected=%q", got, app.bookmarkCtl.List.Selected)
	}
	tt.CloseMenu()

	// 左键单击卡片：选中并在内置浏览器打开，同时记一次访问。
	if err := tt.Click("Alpha"); err != nil {
		t.Fatalf("单击卡片：%v", err)
	}
	key, title, url := web.last()
	if key != bookmarkWebKey(idA) || title != "Alpha" || url != "https://a.example.com" {
		t.Fatalf("单击卡片应在内置浏览器打开：key=%q title=%q url=%q", key, title, url)
	}
	if app.bookmarkCtl.List.Selected != idA {
		t.Errorf("单击卡片应选中它，得到 %q", app.bookmarkCtl.List.Selected)
	}
	if len(opener.calls) != 0 {
		t.Errorf("默认不再交给系统浏览器：%v", opener.calls)
	}
	if got, _ := s.BookmarkByID(idA); got.VisitCount != 1 || got.VisitedAt.IsZero() {
		t.Errorf("单击卡片应记一次访问：%+v", got)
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
	// 锁定占位的卡片右键仍能打开菜单，但除「删除」外的动作都禁用。
	if err := tt.RightClick("隐藏书签（未解锁）"); err != nil {
		t.Fatalf("右键锁定占位卡片：%v", err)
	}
	if got := tt.Menu(); !slices.Equal(got, cardMenuLabels()) {
		t.Errorf("锁定占位的右键菜单为 %q，期望 %q", got, cardMenuLabels())
	}
	if err := tt.ChooseMenuItem("打开"); err == nil {
		t.Error("锁定占位时「打开」应禁用")
	}
	tt.CloseMenu()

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
	if _, ok := tt.Find("编辑书签：内部后台"); ok {
		t.Errorf("卡片视图解锁后也不应摆动作按钮：%q", tt.Texts())
	}
	// 解锁后右键菜单按真实标题下的书签动作可用：菜单里的「编辑」能打开编辑弹层。
	if err := tt.RightClick("内部后台"); err != nil {
		t.Fatalf("右键解锁后的卡片：%v", err)
	}
	if err := tt.ChooseMenuItem("编辑"); err != nil {
		t.Fatalf("选择编辑：%v", err)
	}
	if app.bookmarkCtl.Editor.ID != hidden.ID {
		t.Errorf("编辑弹层应带入这条隐藏书签，得到 %q", app.bookmarkCtl.Editor.ID)
	}
	app.closeBookmarkEditor()
	tt.Frame()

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

// TestBookmarkCardContextMenuActions 验证卡片右键菜单的动作与列显示的按钮同源：
// 编辑、复制、常用 / 收藏切换、分享、海报、打开（内置浏览器）与删除都可用，
// 且都落在被右键的那条书签上。
func TestBookmarkCardContextMenuActions(t *testing.T) {
	opener := &fakeOpener{}
	web := &fakeWebOpen{}
	app, s, tt := bookmarkApp(t, config{opener: opener})
	app.webOpen = web.record
	app.confirm = func(string, string) bool { return true }
	id := seedBookmark(t, s, domain.Bookmark{URL: "https://go.dev/", Title: "Go 官网"})
	tt.Frame()

	// choose 右键卡片并选中菜单项，随后渲染一帧看结果。
	choose := func(label string) {
		t.Helper()
		if err := tt.RightClick("Go 官网"); err != nil {
			t.Fatalf("右键卡片：%v", err)
		}
		if err := tt.ChooseMenuItem(label); err != nil {
			t.Fatalf("选择 %q：%v", label, err)
		}
		tt.Frame()
	}

	// 编辑：带入现书签草稿。
	choose("编辑")
	if app.bookmarkCtl.Editor.ID != id || !tt.HasText("编辑书签") {
		t.Fatalf("右键菜单的编辑应打开编辑弹层：%+v", app.bookmarkCtl.Editor)
	}
	app.closeBookmarkEditor()
	tt.Frame()

	// 复制：写入剪贴板并提示。
	choose("复制")
	if got := tt.Clipboard(); got != "https://go.dev/" {
		t.Errorf("剪贴板应为书签地址，得到 %q", got)
	}
	if !tt.HasText("链接已复制到剪贴板") {
		t.Errorf("复制后应提示：%q", tt.Texts())
	}

	// 常用：菜单项切换为「取消常用」，再点一次还原。
	choose("常用")
	if got, _ := s.BookmarkByID(id); !got.Frequent {
		t.Errorf("常用标记应写入：%+v", got)
	}
	if err := tt.RightClick("Go 官网"); err != nil {
		t.Fatalf("再次右键：%v", err)
	}
	if got := tt.Menu(); !slices.Contains(got, "取消常用") {
		t.Errorf("常用后菜单应出现「取消常用」：%q", got)
	}
	tt.CloseMenu()
	choose("取消常用")
	if got, _ := s.BookmarkByID(id); got.Frequent {
		t.Errorf("常用标记应被取消：%+v", got)
	}

	// 收藏：同样翻转。
	choose("收藏")
	if got, _ := s.BookmarkByID(id); !got.Favorite {
		t.Errorf("收藏标记应写入：%+v", got)
	}
	choose("取消收藏")
	if got, _ := s.BookmarkByID(id); got.Favorite {
		t.Errorf("收藏标记应被取消：%+v", got)
	}

	// 分享：打开限时分享弹层。
	choose("分享")
	if sh := app.shareCtl(); !sh.Open || sh.BookmarkID != id {
		t.Fatalf("分享弹层应打开：%+v", sh)
	}
	if err := tt.Click("关闭分享窗口"); err != nil {
		t.Fatalf("关闭分享弹层：%v", err)
	}
	tt.Frame()
	if app.shareCtl().Open {
		t.Error("关闭后分享弹层应清空")
	}

	// 海报：打开海报预览弹层（无头环境同步渲染）。
	choose("海报")
	if p := app.bookmarkCtl.Poster; !p.Open || p.BookmarkID != id {
		t.Fatalf("海报弹层应打开：%+v", p)
	}
	if err := tt.Click("关闭海报预览"); err != nil {
		t.Fatalf("关闭海报弹层：%v", err)
	}
	tt.Frame()
	if app.bookmarkCtl.Poster.Open {
		t.Error("关闭后海报弹层应关闭")
	}

	// 打开：内置浏览器窗口按书签 ID 复用，记一次访问，不碰系统浏览器。
	choose("打开")
	key, title, url := web.last()
	if key != bookmarkWebKey(id) || title != "Go 官网" || url != "https://go.dev/" {
		t.Fatalf("打开动作应在内置浏览器打开：key=%q title=%q url=%q", key, title, url)
	}
	if len(opener.calls) != 0 {
		t.Errorf("打开书签不应调用系统浏览器：%v", opener.calls)
	}
	if got, _ := s.BookmarkByID(id); got.VisitCount != 1 || got.VisitedAt.IsZero() {
		t.Errorf("打开动作应记访问次数与时间：%+v", got)
	}

	// 删除：二次确认后移除。
	choose("删除")
	if _, ok := s.BookmarkByID(id); ok {
		t.Error("右键菜单的删除应移除书签")
	}
	if !tt.HasText("已删除书签") {
		t.Errorf("删除后应提示：%q", tt.Texts())
	}
}

// TestBookmarkCardLockedPlaceholderMenu 验证隐藏书签未解锁占位时卡片的表现：
// 左键单击不打开（不请求内置浏览器）、给出与 openBookmark 一致的错误提示；
// 右键菜单除「删除」外全部禁用，删除仍可用。
func TestBookmarkCardLockedPlaceholderMenu(t *testing.T) {
	opener := &fakeOpener{}
	web := &fakeWebOpen{}
	secrets := &fakeSecrets{}
	auth := &fakeDeviceAuth{password: "pw", available: true}
	app, s, tt := bookmarkApp(t, config{opener: opener, secrets: secrets, systemAuth: auth})
	app.webOpen = web.record
	app.confirm = func(string, string) bool { return true }
	hidden, err := s.AddHiddenBookmark(domain.Bookmark{URL: "https://secret.example.com", Title: "内部后台"})
	if err != nil {
		t.Fatalf("添加隐藏书签：%v", err)
	}
	// 密码库里没有这条密文：解锁门禁后仍按占位渲染。
	s.SealHiddenBookmark(hidden.ID)
	app.persistBookmarks()
	app.bookmarkCtl.Gate.Status = bookmarkstate.GateOpen
	app.bookmarkCtl.Gate.UnlockedAt = time.Now()
	app.router.Replace("/b/hidden")
	tt.Frame()

	// 左键单击占位卡片：不打开，给出错误提示。
	if err := tt.Click("隐藏书签（未解锁）"); err != nil {
		t.Fatalf("单击占位卡片：%v", err)
	}
	if key, _, _ := web.last(); key != "" {
		t.Errorf("未解锁的隐藏书签不应打开：%q", key)
	}
	if len(opener.calls) != 0 {
		t.Errorf("不应调用系统浏览器：%v", opener.calls)
	}
	tt.Frame()
	if !tt.HasText("隐藏书签尚未解锁，无法打开") {
		t.Errorf("应提示隐藏书签未解锁：%q", tt.Texts())
	}

	// 右键菜单：条目与普通书签一致，但除「删除」外全部禁用。
	if err := tt.RightClick("隐藏书签（未解锁）"); err != nil {
		t.Fatalf("右键占位卡片：%v", err)
	}
	if got := tt.Menu(); !slices.Equal(got, cardMenuLabels()) {
		t.Fatalf("占位卡片的右键菜单为 %q，期望 %q", got, cardMenuLabels())
	}
	for _, label := range []string{"打开", "复制", "编辑", "常用", "收藏", "分享", "海报"} {
		if err := tt.ChooseMenuItem(label); err == nil || !strings.Contains(err.Error(), "disabled") {
			t.Errorf("占位时 %q 应禁用，得到 %v", label, err)
		}
	}
	tt.CloseMenu()

	// 「删除」不受禁用限制：二次确认后移除这条占位书签。
	if err := tt.RightClick("隐藏书签（未解锁）"); err != nil {
		t.Fatalf("再次右键占位卡片：%v", err)
	}
	if err := tt.ChooseMenuItem("删除"); err != nil {
		t.Fatalf("选择删除：%v", err)
	}
	if _, ok := s.BookmarkByID(hidden.ID); ok {
		t.Error("占位书签应被删除")
	}
}

// pixelRGB 返回渲染结果在 (x, y) 处的像素 RGB：用来断言卡片底面等绘制结果。
//
// 参数：
//   - tt：测试器；
//   - x / y：窗口 DIP 坐标（缩放为 1 时即像素坐标）。
//
// 返回：红 / 绿 / 蓝三个分量。
func pixelRGB(tt *ui.Tester, x, y float32) [3]uint8 {
	c := tt.Image().RGBAAt(int(x), int(y))
	return [3]uint8{c.R, c.G, c.B}
}

// rgbOf 把设计 token 颜色取成 RGB 三元组，便于与窗口像素比较。
func rgbOf(c ui.Color) [3]uint8 { return [3]uint8{c.R, c.G, c.B} }

// TestBookmarkCardHoverFeedback 验证卡片悬停反馈：未选中的卡片悬停时底面从
// GraphitePanel 抬亮到 GraphiteRaised，描边同时加强；移开指针复原；
// 选中的卡片悬停时不改色（选中态优先）。
func TestBookmarkCardHoverFeedback(t *testing.T) {
	_, s, tt := bookmarkApp(t, config{})
	seedBookmark(t, s, domain.Bookmark{URL: "https://a.example.com", Title: "Alpha"})
	tt.Frame()

	r, ok := tt.Find("Alpha")
	if !ok {
		t.Fatalf("应显示书签卡片：%q", tt.Texts())
	}
	// 取卡片左内边距（SpaceLG）里、标题行高度处的纯底色像素，避开文字与描边。
	px, py := r.X-design.SpaceLG/2, r.Y+r.H/2
	rest := rgbOf(design.GraphitePanel())
	hover := rgbOf(design.GraphiteRaised())
	if got := pixelRGB(tt, px, py); got != rest {
		t.Fatalf("未悬停时卡片底色应为 GraphitePanel=%v，得到 %v", rest, got)
	}
	tt.Move(px, py)
	tt.Frame()
	if got := pixelRGB(tt, px, py); got != hover {
		t.Errorf("悬停时卡片底色应抬亮到 GraphiteRaised=%v，得到 %v", hover, got)
	}
	// 移开指针（窗口左上角，卡片之外）：底面复原。
	tt.Move(1, 1)
	tt.Frame()
	if got := pixelRGB(tt, px, py); got != rest {
		t.Errorf("移开后卡片底色应复原为 GraphitePanel=%v，得到 %v", rest, got)
	}

	// 选中态优先：单击选中后把指针移开记下底色，再悬停回来底色不变。
	if err := tt.Click("Alpha"); err != nil {
		t.Fatalf("单击卡片：%v", err)
	}
	tt.Move(1, 1)
	tt.Frame()
	selected := pixelRGB(tt, px, py)
	if selected == rest || selected == hover {
		t.Fatalf("选中的卡片应显示强调色底面，得到 %v", selected)
	}
	tt.Move(px, py)
	tt.Frame()
	if got := pixelRGB(tt, px, py); got != selected {
		t.Errorf("选中态应优先于悬停：选中=%v，悬停后=%v", selected, got)
	}
}

// TestBookmarkCardKeyboard 验证卡片的键盘可达性：Tab 能聚焦卡片，回车与空格触发与
// 左键单击相同的打开动作；聚焦时 Shift+F10 与菜单键弹出与右键相同的动作菜单；
// 鼠标右键（只弹菜单、不打开）与左键单击（打开并聚焦）都不回退。
func TestBookmarkCardKeyboard(t *testing.T) {
	opener := &fakeOpener{}
	web := &fakeWebOpen{}
	app, s, tt := bookmarkApp(t, config{opener: opener})
	app.webOpen = web.record
	id := seedBookmark(t, s, domain.Bookmark{URL: "https://a.example.com", Title: "Alpha"})
	tt.Frame()

	// 卡片是可聚焦的「按钮」：Tab 能到达它。
	var reached bool
	for i := 0; i < 60 && !reached; i++ {
		tt.Key(0, ui.KeyTab)
		reached = tt.Focused("Alpha")
	}
	if !reached {
		t.Fatalf("卡片应能通过 Tab 聚焦：%q", tt.Texts())
	}

	// 回车：与左键单击一致——选中卡片并在内置浏览器打开。
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if key, title, url := web.last(); key != bookmarkWebKey(id) || title != "Alpha" || url != "https://a.example.com" {
		t.Fatalf("回车应在内置浏览器打开卡片：key=%q title=%q url=%q", key, title, url)
	}
	if app.bookmarkCtl.List.Selected != id {
		t.Errorf("回车应选中卡片，得到 %q", app.bookmarkCtl.List.Selected)
	}
	if got, _ := s.BookmarkByID(id); got.VisitCount != 1 {
		t.Errorf("回车应记一次访问：%+v", got)
	}
	if !tt.Focused("Alpha") {
		t.Error("回车后焦点应留在卡片上")
	}

	// 空格：同样触发打开（按下再抬起算一次点击）。
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if got, _ := s.BookmarkByID(id); got.VisitCount != 2 {
		t.Errorf("空格应再记一次访问：%+v", got)
	}
	if len(opener.calls) != 0 {
		t.Errorf("键盘打开也不应调用系统浏览器：%v", opener.calls)
	}

	// Shift+F10：弹出与右键相同的动作菜单，选中菜单项照常生效。
	tt.Key(ui.Shift, ui.KeyF10)
	if got := tt.Menu(); !slices.Equal(got, cardMenuLabels()) {
		t.Fatalf("Shift+F10 的菜单为 %q，期望 %q", got, cardMenuLabels())
	}
	if err := tt.ChooseMenuItem("复制"); err != nil {
		t.Fatalf("从键盘菜单选择复制：%v", err)
	}
	if got := tt.Clipboard(); got != "https://a.example.com" {
		t.Errorf("键盘菜单的复制应写入剪贴板，得到 %q", got)
	}

	// 菜单键（KeyContextMenu）：同样弹出动作菜单；不选就关掉。
	tt.Frame()
	tt.Key(0, ui.KeyContextMenu)
	if got := tt.Menu(); !slices.Equal(got, cardMenuLabels()) {
		t.Fatalf("菜单键的菜单为 %q，期望 %q", got, cardMenuLabels())
	}
	tt.CloseMenu()

	// 鼠标右键仍只弹菜单、不打开卡片。
	if err := tt.RightClick("Alpha"); err != nil {
		t.Fatalf("右键卡片：%v", err)
	}
	if got := tt.Menu(); !slices.Equal(got, cardMenuLabels()) {
		t.Fatalf("右键菜单为 %q，期望 %q", got, cardMenuLabels())
	}
	tt.CloseMenu()
	if got, _ := s.BookmarkByID(id); got.VisitCount != 2 {
		t.Errorf("右键不应打开书签：%+v", got)
	}

	// 鼠标左键单击仍打开卡片，并把焦点落在卡片上。
	tt.Frame()
	if err := tt.Click("Alpha"); err != nil {
		t.Fatalf("单击卡片：%v", err)
	}
	if got, _ := s.BookmarkByID(id); got.VisitCount != 3 {
		t.Errorf("单击应再记一次访问：%+v", got)
	}
	if !tt.Focused("Alpha") {
		t.Error("单击卡片应把焦点落在卡片上")
	}
}
