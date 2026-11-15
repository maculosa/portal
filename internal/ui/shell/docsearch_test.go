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
)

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
