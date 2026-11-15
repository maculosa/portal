// 文件：search_test.go
// 功能：文档正文搜索的单元测试：匹配规则、单项目降噪与全局上限。
// 作者：Portal
// 日期：2026-11-15

package docstate

import (
	"strings"
	"testing"
)

// TestSearchEntries 覆盖正文搜索的匹配与降噪规则。
func TestSearchEntries(t *testing.T) {
	entries := []SearchEntry{
		{ProjectID: "p1", ProjectName: "甲", Rel: "a.md", Text: "部署前记得备份数据库"},
		{ProjectID: "p1", ProjectName: "甲", Rel: "b.md", Text: "备份脚本说明"},
		{ProjectID: "p1", ProjectName: "甲", Rel: "c.md", Text: "再次备份"},
		{ProjectID: "p1", ProjectName: "甲", Rel: "d.md", Text: "备份清单"},
		{ProjectID: "p2", ProjectName: "乙", Rel: "e.md", Text: "Deploy Guide"},
	}

	hits := SearchEntries("备份", entries, 3, 20)
	if len(hits) != 3 {
		t.Fatalf("单项目应截断到 3 条，得到 %d", len(hits))
	}
	if hits[0].Rel != "a.md" || !strings.Contains(hits[0].Snippet, "备份") {
		t.Errorf("应按索引顺序命中并带片段：%+v", hits[0])
	}
	if hits[0].ProjectName != "甲" {
		t.Errorf("应带项目名：%+v", hits[0])
	}

	if got := SearchEntries("备份", entries, 3, 2); len(got) != 2 {
		t.Errorf("全局上限应为 2，得到 %d", len(got))
	}

	// 大小写不敏感
	if got := SearchEntries("DEPLOY", entries, 3, 20); len(got) != 1 || got[0].Rel != "e.md" {
		t.Errorf("大小写不敏感匹配失败：%+v", got)
	}

	if got := SearchEntries("", entries, 3, 20); got != nil {
		t.Errorf("空查询应返回 nil，得到 %+v", got)
	}
	if got := SearchEntries("不存在", entries, 3, 20); len(got) != 0 {
		t.Errorf("未命中应返回空，得到 %+v", got)
	}
}
