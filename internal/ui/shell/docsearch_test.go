// 文件：docsearch_test.go
// 功能：文档正文搜索的单元测试：匹配规则、单项目降噪、全局上限，
//       以及命令面板按正文命中后跳到文档页并打开文件。
// 作者：Portal
// 日期：2026-11-07

package shell

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/shell/doc"
)

// TestSearchDocEntries 覆盖正文搜索的匹配与降噪规则。
func TestSearchDocEntries(t *testing.T) {
	entries := []doc.SearchEntry{
		{ProjectID: "p1", ProjectName: "甲", Rel: "a.md", Text: "部署前记得备份数据库"},
		{ProjectID: "p1", ProjectName: "甲", Rel: "b.md", Text: "备份脚本说明"},
		{ProjectID: "p1", ProjectName: "甲", Rel: "c.md", Text: "再次备份"},
		{ProjectID: "p1", ProjectName: "甲", Rel: "d.md", Text: "备份清单"},
		{ProjectID: "p2", ProjectName: "乙", Rel: "e.md", Text: "Deploy Guide"},
	}

	hits := doc.SearchEntries("备份", entries, 3, 20)
	if len(hits) != 3 {
		t.Fatalf("单项目应截断到 3 条，得到 %d", len(hits))
	}
	if hits[0].Rel != "a.md" || !strings.Contains(hits[0].Snippet, "备份") {
		t.Errorf("应按索引顺序命中并带片段：%+v", hits[0])
	}
	if hits[0].ProjectName != "甲" {
		t.Errorf("应带项目名：%+v", hits[0])
	}

	if got := doc.SearchEntries("备份", entries, 3, 2); len(got) != 2 {
		t.Errorf("全局上限应为 2，得到 %d", len(got))
	}

	// 大小写不敏感
	if got := doc.SearchEntries("DEPLOY", entries, 3, 20); len(got) != 1 || got[0].Rel != "e.md" {
		t.Errorf("大小写不敏感匹配失败：%+v", got)
	}

	if got := doc.SearchEntries("", entries, 3, 20); got != nil {
		t.Errorf("空查询应返回 nil，得到 %+v", got)
	}
	if got := doc.SearchEntries("不存在", entries, 3, 20); len(got) != 0 {
		t.Errorf("未命中应返回空，得到 %+v", got)
	}
}

// TestCommandPaletteSearchesDocContent 验证按文档正文搜索：命中后回车跳到
// 该项目的文档页并打开对应文件。
func TestCommandPaletteSearchesDocContent(t *testing.T) {
	docs := newFakeDocs(map[string]string{
		"docs/guide.md": "上线流程：先在蓝猫环境验证，再发布",
	})
	app, s := testApp(t, config{docs: docs})
	app.AddProject(mkProject(t, "alpha-app"))
	pid := s.Projects()[0].ID
	tt := ui.NewTester(app.View, 900, 640)

	tt.Key(ui.Cmd, ui.KeyK)
	tt.Type("蓝猫")
	flat := app.paletteCtl.FlatHits()
	if len(flat) == 0 || !strings.HasPrefix(flat[0].Candidate.ID, "doc:") {
		t.Fatalf("应命中文档候选：%+v", flat)
	}
	if title := flat[0].Candidate.Title; title != "alpha-app · docs/guide.md" {
		t.Errorf("文档标题 = %q，期望「项目名 · 相对路径」", title)
	}

	tt.Key(0, ui.KeyEnter)
	if got, want := app.router.Path(), projectRoute(pid, tabNames[3]); got != want {
		t.Errorf("回车后路由 = %q，期望文档页 %q", got, want)
	}
	if got := app.docCtl.StateOf(pid).Selected; got != "docs/guide.md" {
		t.Errorf("应打开命中的文件，得到 %q", got)
	}
}

// TestDocSearchInvalidatedAfterSave 验证文档保存后索引被丢弃，下次搜索重建。
func TestDocSearchInvalidatedAfterSave(t *testing.T) {
	docs := newFakeDocs(map[string]string{"a.md": "旧内容"})
	app, s := testApp(t, config{docs: docs})
	app.AddProject(mkProject(t, "alpha-app"))
	pid := s.Projects()[0].ID

	app.docCtl.EnsureSearchIndex()
	if !app.docCtl.SearchState().Built || len(app.docCtl.SearchState().Entries) != 1 {
		t.Fatalf("索引应已构建：%+v", *app.docCtl.SearchState())
	}

	// 走真实打开流程，拿到文件指纹后才有合法的保存基线。
	app.docCtl.Open(pid, "a.md")
	app.docCtl.StateOf(pid).Draft = "新内容"
	app.docCtl.Flush(pid)

	if app.docCtl.SearchState().Built || app.docCtl.SearchState().Entries != nil {
		t.Errorf("保存成功后索引应被丢弃：%+v", *app.docCtl.SearchState())
	}
}
