// 文件：account_group_test.go
// 功能：账号分组规范化、聚合顺序与分组名列表的单元测试。
// 作者：Portal
// 日期：2026-12-07

package domain

import (
	"slices"
	"testing"
	"time"
)

// TestAccountSections 验证置顶单独成区、命名分组排序、未分组置底及组内顺序。
func TestAccountSections(t *testing.T) {
	now := time.Now()
	accounts := []Account{
		{ID: "p", Name: "置顶", Group: "客户", PinnedAt: now},
		{ID: "u1", Name: "未分组一", Group: "  "},
		{ID: "b1", Name: "辽宁一", Group: "辽宁"},
		{ID: "a1", Name: "山东一", Group: "山东"},
		{ID: "u2", Name: "未分组二"},
		{ID: "b2", Name: "辽宁二", Group: " 辽宁 "},
		{ID: "a2", Name: "山东二", Group: "山东"},
	}

	pinned, groups := AccountSections(accounts)
	if got := accountGroupTestIDs(pinned); !slices.Equal(got, []string{"p"}) {
		t.Fatalf("置顶区应为 [p]，得到 %v", got)
	}
	if len(groups) != 3 {
		t.Fatalf("应有山东、辽宁、未分组三段，得到 %+v", groups)
	}
	if groups[0].Name != "山东" || !slices.Equal(accountGroupTestIDs(groups[0].Accounts), []string{"a1", "a2"}) {
		t.Errorf("第一组应为山东及组内顺序：%+v", groups[0])
	}
	if groups[1].Name != "辽宁" || !slices.Equal(accountGroupTestIDs(groups[1].Accounts), []string{"b1", "b2"}) {
		t.Errorf("第二组应为辽宁并合并首尾空白：%+v", groups[1])
	}
	if groups[2].Name != "" || !slices.Equal(accountGroupTestIDs(groups[2].Accounts), []string{"u1", "u2"}) {
		t.Errorf("未分组应置底并保持顺序：%+v", groups[2])
	}

	names := AccountGroupNames(accounts)
	if !slices.Equal(names, []string{"客户", "山东", "辽宁"}) {
		t.Errorf("分组名应去重、排序并包含置顶账号的原分组：%v", names)
	}
}

// TestAccountSectionsWithoutUngrouped 验证全部账号都有分组时不补空的未分组段。
func TestAccountSectionsWithoutUngrouped(t *testing.T) {
	_, groups := AccountSections([]Account{
		{ID: "b", Group: "B"},
		{ID: "a", Group: "A"},
	})
	if len(groups) != 2 || groups[0].Name != "A" || groups[1].Name != "B" {
		t.Fatalf("应只有 A、B 两个命名分组：%+v", groups)
	}
	if got := NormalizeAccountGroup("  客户 "); got != "客户" {
		t.Errorf("规范化应去掉首尾空白，得到 %q", got)
	}
	if got := NormalizeAccountGroup(" 未分组 "); got != "" {
		t.Errorf("内置标题应归一为未分组，得到 %q", got)
	}
}

// accountGroupTestIDs 提取测试账号 ID。
func accountGroupTestIDs(accounts []Account) []string {
	ids := make([]string, 0, len(accounts))
	for _, acc := range accounts {
		ids = append(ids, acc.ID)
	}
	return ids
}
