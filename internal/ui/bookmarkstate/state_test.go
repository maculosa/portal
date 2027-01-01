// 文件：state_test.go
// 功能：验证书签控制器的纯状态逻辑：视图 / 分类 / 搜索筛选、隐藏书签约可见性、
//       门禁闲置超时与重置、视图显示名。
// 作者：Portal
// 日期：2026-12-31

package bookmarkstate

import (
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"
)

// sampleBookmarks 返回覆盖各状态的示例书签。
func sampleBookmarks() []domain.Bookmark {
	return []domain.Bookmark{
		{ID: "a", Title: "Go 文档", URL: "https://go.dev/doc/", Summary: "官方文档", Category: "学习", Frequent: true},
		{ID: "b", Title: "GitHub", URL: "https://github.com/", Summary: "代码托管", Category: "工具", Favorite: true},
		{ID: "c", Title: "知乎", URL: "https://www.zhihu.com/", Summary: "问答社区", Category: "阅读"},
		{ID: "h", Title: "私密", URL: "https://secret.example/", Category: "工作", Hidden: true},
	}
}

// visibleIDs 按当前筛选条件过滤示例书签并返回 ID 列表。
//
// 参数：
//   - c：控制器；
//   - hiddenOpen：隐藏视图门禁是否已通过。
//
// 返回：应显示的书签 ID。
func visibleIDs(c *Controller, hiddenOpen bool) []string {
	var out []string
	for _, b := range sampleBookmarks() {
		if c.Matches(b, hiddenOpen) {
			out = append(out, b.ID)
		}
	}
	return out
}

// TestNewControllerDefault 验证新控制器默认视图为 all，且空视图会被规范化。
func TestNewControllerDefault(t *testing.T) {
	c := NewController()
	if c.List.View != domain.BookmarkViewAll {
		t.Fatalf("默认视图应为 all，得到 %q", c.List.View)
	}
	c.List.View = ""
	c.EnsureView()
	if c.List.View != domain.BookmarkViewAll {
		t.Fatalf("EnsureView 后应为 all，得到 %q", c.List.View)
	}
}

// TestMatchesViews 验证四个视图的筛选规则：全部不含隐藏，常用 / 收藏 / 隐藏各取所需。
func TestMatchesViews(t *testing.T) {
	cases := []struct {
		view string
		want []string
	}{
		{domain.BookmarkViewAll, []string{"a", "b", "c"}},
		{domain.BookmarkViewFrequent, []string{"a"}},
		{domain.BookmarkViewFavorite, []string{"b"}},
		{domain.BookmarkViewHidden, nil}, // 未解锁时隐藏书签一律不可见
		{"", []string{"a", "b", "c"}},    // 空视图按 all 处理
	}
	for _, tc := range cases {
		c := NewController()
		c.List.View = tc.view
		got := visibleIDs(c, false)
		if len(got) != len(tc.want) {
			t.Fatalf("视图 %q 应得 %v，得到 %v", tc.view, tc.want, got)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Fatalf("视图 %q 应得 %v，得到 %v", tc.view, tc.want, got)
			}
		}
	}
}

// TestMatchesHiddenGate 验证隐藏视图在门禁通过后才显示隐藏书签，且隐藏书签不进入其它视图。
func TestMatchesHiddenGate(t *testing.T) {
	c := NewController()
	c.List.View = domain.BookmarkViewHidden
	if got := visibleIDs(c, false); len(got) != 0 {
		t.Fatalf("门禁未通过时隐藏视图应为空，得到 %v", got)
	}
	if got := visibleIDs(c, true); len(got) != 1 || got[0] != "h" {
		t.Fatalf("门禁通过后应只显示隐藏书签，得到 %v", got)
	}
	c.List.View = domain.BookmarkViewAll
	if got := visibleIDs(c, true); len(got) != 3 {
		t.Fatalf("「全部」始终不混入隐藏书签，得到 %v", got)
	}
}

// TestMatchesCategoryAndQuery 验证分类筛选与搜索（标题 / 地址 / 摘要 / 分类 / 域名）。
func TestMatchesCategoryAndQuery(t *testing.T) {
	c := NewController()
	c.List.Category = "工具"
	if got := visibleIDs(c, false); len(got) != 1 || got[0] != "b" {
		t.Fatalf("分类=工具 应只显示 b，得到 %v", got)
	}

	c.List.Category = ""
	for _, q := range []string{"go.dev", "官方", "学习", "GO 文档"} {
		c.List.Query = q
		if got := visibleIDs(c, false); len(got) != 1 || got[0] != "a" {
			t.Fatalf("搜索 %q 应只命中 a，得到 %v", q, got)
		}
	}
	c.List.Query = "  不存在  "
	if got := visibleIDs(c, false); len(got) != 0 {
		t.Fatalf("无匹配搜索应为空，得到 %v", got)
	}
}

// TestGateExpired 验证门禁只在已验证且有解锁时间时按闲置时长判超时。
func TestGateExpired(t *testing.T) {
	c := NewController()
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	if c.GateExpired(now) {
		t.Fatal("未验证时不应判超时")
	}
	c.Gate.Status = GateOpen
	if c.GateExpired(now) {
		t.Fatal("解锁时间为零时不应判超时")
	}
	c.Gate.UnlockedAt = now.Add(-4 * time.Minute)
	if c.GateExpired(now) {
		t.Fatal("未满 5 分钟不应超时")
	}
	c.Gate.UnlockedAt = now.Add(-6 * time.Minute)
	if !c.GateExpired(now) {
		t.Fatal("超过 5 分钟应判超时")
	}
	c.Gate.Status = GateChecking
	if c.GateExpired(now) {
		t.Fatal("校验中不应判超时")
	}
}

// TestLockGateAndReset 验证重新上锁清空门禁状态，Reset 清空全部会话状态。
func TestLockGateAndReset(t *testing.T) {
	c := NewController()
	c.Gate = GateState{Status: GateOpen, Password: "p", Err: "e", UnlockedAt: time.Now(), PendingGo: true}
	c.LockGate()
	if c.Gate != (GateState{}) {
		t.Fatalf("LockGate 应清空门禁状态，得到 %+v", c.Gate)
	}

	c.List.View = domain.BookmarkViewHidden
	c.List.Category = "学习"
	c.List.Query = "q"
	c.List.Selected = "a"
	c.Editor.Open = true
	c.Gate.Status = GateOpen
	c.Reset()
	if c.List.View != domain.BookmarkViewAll || c.List.Category != "" || c.List.Query != "" ||
		c.List.Selected != "" || c.Editor.Open || c.Gate.Status != GateIdle {
		t.Fatalf("Reset 应清空会话状态：%+v", c)
	}
	if c.Editor.Open || c.Share.Open || c.Poster.Open || c.Recommend.Generating {
		t.Fatalf("Reset 应清空弹层与推荐状态：%+v", c)
	}
}

// TestViewLabel 验证视图显示名与兜底。
func TestViewLabel(t *testing.T) {
	cases := map[string]string{
		domain.BookmarkViewFrequent: "常用",
		domain.BookmarkViewFavorite: "收藏",
		domain.BookmarkViewHidden:   "隐藏",
		domain.BookmarkViewAll:      "全部",
		"":                          "全部",
		"unknown":                   "全部",
	}
	for in, want := range cases {
		if got := ViewLabel(in); got != want {
			t.Errorf("ViewLabel(%q) 应为 %q，得到 %q", in, want, got)
		}
	}
}

// TestEditorEnrichDebounce 验证网址自动识别的防抖与序号生命周期：
// 修改地址进入防抖、静置满时长才到点；开始识别占用序号并清提示；改地址作废旧请求；
// 取消与关闭后旧结果不再匹配。
func TestEditorEnrichDebounce(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	var ed EditorState
	if ed.EnrichDue(now, time.Second) {
		t.Fatal("初始不应到点")
	}
	ed.Open = true
	ed.MarkURLChanged(now)
	if !ed.EnrichAuto || ed.EnrichEdit != now {
		t.Fatalf("修改地址应进入防抖：%+v", ed)
	}
	if ed.EnrichDue(now.Add(500*time.Millisecond), time.Second) {
		t.Fatal("未满防抖时长不应到点")
	}
	if !ed.EnrichDue(now.Add(time.Second), time.Second) {
		t.Fatal("静置满防抖时长应到点")
	}
	ed.EnrichNote, ed.EnrichWarn, ed.Enriching = "旧提示", true, true
	ed.BeginEnrich(7)
	if ed.EnrichAuto || !ed.Enriching || ed.EnrichSeq != 7 || ed.EnrichNote != "" || ed.EnrichWarn {
		t.Fatalf("开始识别应重置提示并记录序号：%+v", ed)
	}
	if !ed.ActiveEnrich(7) || ed.ActiveEnrich(6) || ed.ActiveEnrich(0) {
		t.Fatal("只有当前序号应视为有效")
	}
	// 改地址：作废旧请求（序号归零），迟到的旧结果不匹配。
	ed.MarkURLChanged(now.Add(2 * time.Second))
	if ed.ActiveEnrich(7) || ed.EnrichSeq != 0 || ed.Enriching {
		t.Fatalf("改地址应作废旧识别：%+v", ed)
	}
	ed.BeginEnrich(8)
	if ed.ActiveEnrich(7) || !ed.ActiveEnrich(8) {
		t.Fatalf("只应接受最新序号：%+v", ed)
	}
	// 取消与关闭。
	ed.CancelEnrich()
	if ed.ActiveEnrich(8) || ed.Enriching || ed.EnrichAuto || ed.EnrichSeq != 0 {
		t.Fatalf("取消应作废识别并停止防抖：%+v", ed)
	}
	ed.BeginEnrich(9)
	ed.Open = false
	if ed.ActiveEnrich(9) {
		t.Fatal("弹层关闭后不应接受结果")
	}
	// Reset 清空全部会话状态（含识别状态）。
	c := NewController()
	c.Editor = EditorState{Open: true, EnrichNote: "n", EnrichWarn: true, EnrichAuto: true, Enriching: true, EnrichSeq: 3}
	c.Reset()
	if c.Editor != (EditorState{}) {
		t.Fatalf("Reset 应清空编辑草稿与识别状态：%+v", c.Editor)
	}
}
