package shell

import (
	"slices"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/storage"
)

func dragCard(t *testing.T, tt *ui.Tester, from string, x, y float32) {
	t.Helper()
	r, ok := tt.Find(from)
	if !ok {
		t.Fatalf("找不到卡片 %q：%q", from, tt.Texts())
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	tt.Press(cx, cy)
	tt.Move(cx, cy+8) // 越过 4 DIP 的起拖阈值，进入拖拽
	tt.Move(x, y)
	tt.Release(x, y)
	tt.Frame() // 落点在被拖到的元素下一次构建里经 Drop 读取
}

// centerOf 返回带名字元素的中心坐标（拖拽落点用）。
func centerOf(t *testing.T, tt *ui.Tester, label string) (float32, float32) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("找不到 %q：%q", label, tt.Texts())
	}
	return r.X + r.W/2, r.Y + r.H/2
}

// TestAccountLibDragReorder 验证拖拽换位：卡片拖到另一张卡片上占据它的位置并落盘。
func TestAccountLibDragReorder(t *testing.T) {
	dir := t.TempDir()
	app, s := testAppDir(t, dir, config{})
	first, second := storage.NewID(), storage.NewID()
	s.AddAccount(domain.Account{ID: first, Name: "前台"})
	s.AddAccount(domain.Account{ID: second, Name: "宝塔"})
	app.router.Push(accountRoute(first))
	tt := ui.NewTester(app.View, 1100, 720)

	x, y := centerOf(t, tt, "宝塔")
	dragCard(t, tt, "前台", x, y)

	want := []string{second, first}
	if got := accountOrderOf(s); !slices.Equal(got, want) {
		t.Errorf("拖拽后库内顺序应为 %v，得到 %v", want, got)
	}
	again, err := storage.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := accountOrderOf(again); !slices.Equal(got, want) {
		t.Errorf("顺序应已落盘：%v", got)
	}
}

// TestAccountLibDragCrossSection 验证跨段拖拽无效：置顶项与普通项互拖都不改变顺序。
func TestAccountLibDragCrossSection(t *testing.T) {
	app, s := testApp(t, config{})
	first, second := storage.NewID(), storage.NewID()
	s.AddAccount(domain.Account{ID: first, Name: "前台"})
	s.AddAccount(domain.Account{ID: second, Name: "宝塔"})
	if !s.PinAccount(second) { // 宝塔置顶并移到库首 → 显示 [宝塔, 前台]
		t.Fatal("置顶失败")
	}
	app.router.Push(accountRoute(first))
	tt := ui.NewTester(app.View, 1100, 720)

	x, y := centerOf(t, tt, "前台")
	dragCard(t, tt, "宝塔", x, y)
	if got := accountOrderOf(s); !slices.Equal(got, []string{second, first}) {
		t.Errorf("置顶项拖到普通项上不应改变顺序：%v", got)
	}
	x, y = centerOf(t, tt, "宝塔")
	dragCard(t, tt, "前台", x, y)
	if got := accountOrderOf(s); !slices.Equal(got, []string{second, first}) {
		t.Errorf("普通项拖到置顶项上不应改变顺序：%v", got)
	}
}

// TestAccountLibDragToSectionEnd 验证拖到列表空白：普通项移到普通段末尾，
// 置顶项移到置顶段末尾（不是整表末尾）。
func TestAccountLibDragToSectionEnd(t *testing.T) {
	app, s := testApp(t, config{})
	a, b, c := storage.NewID(), storage.NewID(), storage.NewID()
	s.AddAccount(domain.Account{ID: a, Name: "甲"})
	s.AddAccount(domain.Account{ID: b, Name: "乙"})
	s.AddAccount(domain.Account{ID: c, Name: "丙"})
	app.router.Push(accountRoute(a))
	tt := ui.NewTester(app.View, 1100, 720)

	list, ok := tt.Find("导航")
	if !ok {
		t.Fatalf("找不到账号列表：%q", tt.Texts())
	}
	ex, ey := list.X+list.W/2, list.Y+list.H-20 // 列表底部的空白处

	// 普通段：甲拖到空白 → [乙, 丙, 甲]
	dragCard(t, tt, "甲", ex, ey)
	if got := accountOrderOf(s); !slices.Equal(got, []string{b, c, a}) {
		t.Errorf("普通项应移到普通段末尾：%v", got)
	}

	// 置顶段：丙、乙置顶后显示 [乙, 丙, 甲]；把乙拖到空白 → 置顶段末尾 [丙, 乙, 甲]
	s.PinAccount(c)
	s.PinAccount(b)
	tt.Frame()
	dragCard(t, tt, "乙", ex, ey)
	if got := accountOrderOf(s); !slices.Equal(got, []string{c, b, a}) {
		t.Errorf("置顶项应移到置顶段末尾：%v", got)
	}
}

// TestAccountMoveOrderWithinGroups 验证拖拽只允许同组换位；跨组与跨置顶区无效，
// 拖到空白处只移动到本组末尾。
func TestAccountMoveOrderWithinGroups(t *testing.T) {
	accounts := []domain.Account{
		{ID: "a1", Group: "A"},
		{ID: "b1", Group: "B"},
		{ID: "a2", Group: "A"},
		{ID: "u1"},
		{ID: "u2"},
	}
	if got := accountMoveOrder(accounts, "a1", "a2"); !slices.Equal(got,
		[]string{"a2", "a1", "b1", "u1", "u2"}) {
		t.Errorf("同组应可换位：%v", got)
	}
	if got := accountMoveOrder(accounts, "a1", "b1"); got != nil {
		t.Errorf("跨分组拖拽应无效：%v", got)
	}
	if got := accountMoveOrder(accounts, "u1", "a1"); got != nil {
		t.Errorf("未分组与命名分组之间拖拽应无效：%v", got)
	}
	if got := accountMoveToSectionEnd(accounts, "a1"); !slices.Equal(got,
		[]string{"a2", "a1", "b1", "u1", "u2"}) {
		t.Errorf("拖到空白只应移到 A 组末尾：%v", got)
	}
	if got := accountMoveToSectionEnd(accounts, "u1"); !slices.Equal(got,
		[]string{"a1", "a2", "b1", "u2", "u1"}) {
		t.Errorf("未分组应移到未分组末尾：%v", got)
	}
}

// TestAccountLibDragDisabledWhileSearching 验证搜索过滤时禁用拖拽（顺序不变）。
func TestAccountLibDragDisabledWhileSearching(t *testing.T) {
	app, s := testApp(t, config{})
	first, second := storage.NewID(), storage.NewID()
	s.AddAccount(domain.Account{ID: first, Name: "前台", URL: "example.com"})
	s.AddAccount(domain.Account{ID: second, Name: "宝塔", URL: "example.com"})
	app.router.Push(accountRoute(first))
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.Click("搜索账号"); err != nil {
		t.Fatalf("聚焦搜索框：%v", err)
	}
	tt.Type("example")
	if got := app.matchedAccounts(); len(got) != 2 {
		t.Fatalf("搜索应命中两个账号：%+v", got)
	}
	x, y := centerOf(t, tt, "宝塔")
	dragCard(t, tt, "前台", x, y)
	if got := accountOrderOf(s); !slices.Equal(got, []string{first, second}) {
		t.Errorf("搜索态拖拽应被禁用：%v", got)
	}
}

// accountOrderOf 取出账号库的 ID 顺序（顺序类用例共用）。
func accountOrderOf(s *storage.Store) []string {
	return accountIDs(s.Accounts())
}

// TestPinnedCardBackground 验证置顶底色的三种组合（项目与账号列表共用）。
func TestPinnedCardBackground(t *testing.T) {
	th := ui.LightTheme()
	if got := pinnedCardBackground(th, true, false); got != th.Accent.Alpha(0.08) {
		t.Errorf("置顶未选中应铺强调色淡底：%+v", got)
	}
	if got := pinnedCardBackground(th, true, true); got != ui.Transparent {
		t.Errorf("置顶但选中不应叠加底色：%+v", got)
	}
	if got := pinnedCardBackground(th, false, false); got != ui.Transparent {
		t.Errorf("未置顶不应铺底色：%+v", got)
	}
}

// TestAccountMoveOrder 验证拖拽落点的顺序计算：同段换位、跨段无效、段末移动。
func TestAccountMoveOrder(t *testing.T) {
	now := time.Now()
	accounts := []domain.Account{
		{ID: "p1", Name: "P1", PinnedAt: now},
		{ID: "p2", Name: "P2", PinnedAt: now.Add(-time.Minute)},
		{ID: "n1", Name: "N1"},
		{ID: "n2", Name: "N2"},
		{ID: "n3", Name: "N3"},
	}
	if got := accountIDs(accountsInListOrder(accounts)); !slices.Equal(got, []string{"p1", "p2", "n1", "n2", "n3"}) {
		t.Fatalf("显示顺序应为置顶（库内顺序）+ 普通：%v", got)
	}
	if got := accountMoveOrder(accounts, "p1", "p2"); !slices.Equal(got, []string{"p2", "p1", "n1", "n2", "n3"}) {
		t.Errorf("置顶段内换位：%v", got)
	}
	if got := accountMoveOrder(accounts, "n3", "n1"); !slices.Equal(got, []string{"p1", "p2", "n3", "n1", "n2"}) {
		t.Errorf("普通段内换位：%v", got)
	}
	if got := accountMoveOrder(accounts, "p1", "n1"); got != nil {
		t.Errorf("跨段拖拽应无效：%v", got)
	}
	if got := accountMoveOrder(accounts, "n1", "n1"); got != nil {
		t.Errorf("落到自己身上应无效：%v", got)
	}
	if got := accountMoveToSectionEnd(accounts, "n1"); !slices.Equal(got, []string{"p1", "p2", "n2", "n3", "n1"}) {
		t.Errorf("普通项应移到普通段末尾：%v", got)
	}
	if got := accountMoveToSectionEnd(accounts, "p1"); !slices.Equal(got, []string{"p2", "p1", "n1", "n2", "n3"}) {
		t.Errorf("置顶项应移到置顶段末尾：%v", got)
	}
	if got := accountMoveToSectionEnd(accounts, "p2"); got != nil {
		t.Errorf("已在段末应无效：%v", got)
	}
	allPinned := []domain.Account{{ID: "a", PinnedAt: now}, {ID: "b", PinnedAt: now}}
	if got := accountMoveToSectionEnd(allPinned, "a"); !slices.Equal(got, []string{"b", "a"}) {
		t.Errorf("全部置顶时末尾即列表末尾：%v", got)
	}
}
