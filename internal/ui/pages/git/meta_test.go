// 文件：meta_test.go
// 功能：Git 页纯文案归纳的单元测试：分支上游状态。
// 作者：Portal
// 日期：2026-11-15

package git

import (
	"testing"

	"cc.banmao.portal/portal/internal/platform/gitx"
)

// TestBranchSummary 验证分支上游状态的中文归纳。
func TestBranchSummary(t *testing.T) {
	cases := []struct {
		branch gitx.Branch
		want   string
	}{
		{gitx.Branch{Upstream: "origin/main", Ahead: 1, Behind: 2}, "↑1 ↓2"},
		{gitx.Branch{Upstream: "origin/main", Ahead: 3}, "↑3"},
		{gitx.Branch{Upstream: "origin/main", Behind: 4}, "↓4"},
		{gitx.Branch{UpstreamGone: true}, "上游已失效"},
		{gitx.Branch{}, ""},
	}
	for _, tc := range cases {
		if got := branchSummary(tc.branch); got != tc.want {
			t.Errorf("branchSummary(%+v) = %q，期望 %q", tc.branch, got, tc.want)
		}
	}
}
