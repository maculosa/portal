// 文件：internal/ui/settingsstate/bookmark_test.go
// 功能：书签展示方式取值映射的纯函数测试：选项顺序、显示名互逆、存储值归一。
// 作者：Portal
// 日期：2026-12-31

package settingsstate

import (
	"testing"

	"cc.banmao.portal/portal/internal/domain"
)

// TestBookmarkLayoutOptions 验证下拉选项顺序：默认卡片视图在前，列显示在后。
func TestBookmarkLayoutOptions(t *testing.T) {
	got := BookmarkLayoutOptions()
	want := []string{BookmarkLayoutCardsLabel, BookmarkLayoutListLabel}
	if len(got) != len(want) {
		t.Fatalf("选项数量 = %d，期望 %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("第 %d 项 = %q，期望 %q", i, got[i], want[i])
		}
	}
}

// TestBookmarkLayoutRoundTrip 验证显示名与取值互逆，未知值回落卡片视图。
func TestBookmarkLayoutRoundTrip(t *testing.T) {
	for _, choice := range []string{domain.BookmarkLayoutCards, domain.BookmarkLayoutList} {
		label := BookmarkLayoutLabel(choice)
		if got := BookmarkLayoutChoiceOfLabel(label); got != choice {
			t.Errorf("BookmarkLayoutChoiceOfLabel(%q) = %q，期望 %q", label, got, choice)
		}
	}
	if got := BookmarkLayoutLabel(""); got != BookmarkLayoutCardsLabel {
		t.Errorf("空存储值应显示卡片视图，得到 %q", got)
	}
	if got := BookmarkLayoutLabel("nonsense"); got != BookmarkLayoutCardsLabel {
		t.Errorf("未知存储值应显示卡片视图，得到 %q", got)
	}
	if got := BookmarkLayoutChoiceOfLabel("nonsense"); got != domain.BookmarkLayoutCards {
		t.Errorf("未知显示名应回落卡片视图，得到 %q", got)
	}
}

// TestBookmarkLayoutSetting 验证默认卡片视图落空串，列显示原样落盘。
func TestBookmarkLayoutSetting(t *testing.T) {
	if got := BookmarkLayoutSetting(domain.BookmarkLayoutList); got != domain.BookmarkLayoutList {
		t.Errorf("列显示应落盘 list，得到 %q", got)
	}
	for _, choice := range []string{domain.BookmarkLayoutCards, "", "nonsense"} {
		if got := BookmarkLayoutSetting(choice); got != "" {
			t.Errorf("%q 应落空串，得到 %q", choice, got)
		}
	}
}
