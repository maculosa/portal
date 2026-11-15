// 文件：status_test.go
// 功能：文档页保存状态文案的单元测试：验证各状态的优先级与展示文案。
// 作者：Portal
// 日期：2026-11-15

package doc

import (
	"testing"

	"cc.banmao.portal/portal/internal/ui/docstate"
)

// TestStatusText 验证保存状态文案的优先级。
func TestStatusText(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*docstate.State)
		want string
	}{
		{"读取中", func(s *docstate.State) { s.Loading = true }, "读取中…"},
		{"保存失败优先", func(s *docstate.State) { s.Dirty, s.Conflict, s.SaveErr = true, true, "保存失败：只读" }, "保存失败：只读"},
		{"冲突次之", func(s *docstate.State) { s.Dirty, s.Conflict = true, true }, "磁盘已被修改"},
		{"未保存再次", func(s *docstate.State) { s.Dirty = true }, "未保存"},
		{"默认已保存", func(s *docstate.State) {}, "已保存"},
	}
	for _, tc := range cases {
		var s docstate.State
		tc.mod(&s)
		if got := statusText(&s); got != tc.want {
			t.Errorf("%s：状态文案为 %q，期望 %q", tc.name, got, tc.want)
		}
	}
}
