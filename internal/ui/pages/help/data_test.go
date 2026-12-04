// 文件：data_test.go
// 功能：验证帮助主题与搜索过滤的纯数据逻辑。
// 作者：Portal
// 日期：2026-11-25

package help

import "testing"

// TestSectionMatches 验证搜索词匹配标题、说明与正文，空词视为全部匹配。
func TestSectionMatches(t *testing.T) {
	sec := Section{Title: "备份与恢复", Desc: "坚果云 WebDAV · 保留 7 份", Detail: "上传加密备份"}
	cases := []struct {
		query string
		want  bool
	}{
		{"", true},
		{"备份", true},
		{"坚果云", true},
		{"webdav", true},
		{"SSH", false},
	}
	for _, tc := range cases {
		if got := sectionMatches(sec, tc.query); got != tc.want {
			t.Errorf("sectionMatches(%q) = %v，期望 %v", tc.query, got, tc.want)
		}
	}
}

// TestFilteredShortcuts 验证快捷键搜索按名称过滤。
func TestFilteredShortcuts(t *testing.T) {
	if got := filteredShortcuts(""); len(got) == 0 {
		t.Fatalf("空搜索应返回全部快捷键")
	}
	if got := filteredShortcuts("命令面板"); len(got) != 1 {
		t.Errorf("搜索命令面板应只剩一条，得到 %d", len(got))
	}
}

// TestFilteredTroubles 验证故障排查搜索按标题与说明过滤。
func TestFilteredTroubles(t *testing.T) {
	if got := filteredTroubles(""); len(got) == 0 {
		t.Fatalf("空搜索应返回全部条目")
	}
	if got := filteredTroubles("不存在的关键词"); len(got) != 0 {
		t.Errorf("无匹配时应为空，得到 %d", len(got))
	}
}
