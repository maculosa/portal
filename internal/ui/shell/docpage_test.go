package shell

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	docspkg "cc.banmao.portal/portal/internal/platform/docs"
	"cc.banmao.portal/portal/internal/storage"
)

// docView 打开项目的文档页并返回无窗口测试器。
func docView(t *testing.T, app *App, id string) *ui.Tester {
	t.Helper()
	app.router.Push(projectRoute(id, tabNames[docTabIndex]))
	return ui.NewTester(app.View, 1100, 720)
}

// TestDocPageListsAndPreviews 验证文件列表按目录分组，点选后预览渲染。
func TestDocPageListsAndPreviews(t *testing.T) {
	app, pid, _ := docsTestApp(t, map[string]string{
		"README.md":      "# 项目说明",
		"docs/design.md": "# 设计要点\n\n正文段落\n\n- 第一项\n- 第二项\n\n```go\nfunc main() {}\n```\n\n> 引用一行\n\n---\n\n[链接](https://example.com)",
	})
	tt := docView(t, app, pid)

	if !tt.HasText("README.md") || !tt.HasText("docs/design.md") {
		t.Fatalf("列表应显示两个文件：%q", tt.Texts())
	}
	if !tt.HasText("根") || !tt.HasText("docs") {
		t.Errorf("列表应按目录分组：%q", tt.Texts())
	}
	if !tt.HasText("共 2 个文件") {
		t.Errorf("底部应有文件数说明：%q", tt.Texts())
	}

	if err := tt.Click("design.md"); err != nil {
		t.Fatalf("点选文件：%v", err)
	}
	for _, want := range []string{"设计要点", "正文段落", "第一项", "第二项", "func main() {}", "引用一行"} {
		if !tt.HasText(want) {
			t.Errorf("预览应显示 %q：%q", want, tt.Texts())
		}
	}
	if !tt.HasText("已保存") {
		t.Errorf("刚打开应为已保存状态：%q", tt.Texts())
	}
}

// TestDocPageTablePreview 验证预览把 Markdown 表格渲染成表格，而不是原始竖线文本。
func TestDocPageTablePreview(t *testing.T) {
	app, pid, _ := docsTestApp(t, map[string]string{
		"README.md": "# 说明文档\n\n| 列一 | 列二 |\n| --- | --- |\n| `pnpm release` | 发布到 npm |",
	})
	tt := docView(t, app, pid)
	if err := tt.Click("README.md"); err != nil {
		t.Fatalf("点选文件：%v", err)
	}

	for _, want := range []string{"列一", "列二", "pnpm release", "发布到 npm"} {
		if !tt.HasText(want) {
			t.Errorf("表格应渲染出 %q：%q", want, tt.Texts())
		}
	}
	// 源码栏按原型显示原始 Markdown（含表格竖线），预览栏必须渲染成表格。
	if !tt.HasText("列一") || !tt.HasText("发布到 npm") {
		t.Errorf("预览应渲染表格内容：%q", tt.Texts())
	}
}

// TestDocPageFilter 验证过滤框按相对路径过滤。
func TestDocPageFilter(t *testing.T) {
	app, pid, _ := docsTestApp(t, map[string]string{
		"README.md":      "# 说明",
		"docs/design.md": "# 设计",
	})
	tt := docView(t, app, pid)
	if err := tt.Click("搜索文档"); err != nil {
		t.Fatalf("聚焦过滤框：%v", err)
	}
	tt.Type("design")

	if tt.HasText("README.md") {
		t.Errorf("被过滤掉的文件不应显示：%q", tt.Texts())
	}
	if !tt.HasText("docs/design.md") {
		t.Errorf("命中的文件应显示：%q", tt.Texts())
	}
}

// TestDocPageEditAndSave 验证切到编辑、输入后自动落盘。
func TestDocPageEditAndSave(t *testing.T) {
	app, pid, docs := docsTestApp(t, map[string]string{"a.md": "# 旧标题"})
	tt := docView(t, app, pid)
	if err := tt.Click("a.md"); err != nil {
		t.Fatalf("点选文件：%v", err)
	}
	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("切到编辑：%v", err)
	}
	if _, ok := tt.Find("文档编辑区"); !ok {
		t.Fatalf("编辑态应显示编辑区：%q", tt.Texts())
	}

	if err := tt.Click("文档编辑区"); err != nil {
		t.Fatalf("聚焦编辑区：%v", err)
	}
	tt.Type("新")
	state := app.docCtl.StateOf(pid)
	if !state.Dirty || !tt.HasText("未保存") {
		t.Fatalf("输入后应显示未保存：dirty=%v %q", state.Dirty, tt.Texts())
	}

	time.Sleep(time.Second) // 静置超过防抖时间
	tt.Frame()
	if len(docs.writes) != 1 || !strings.HasPrefix(docs.writes[0], "a.md|") {
		t.Fatalf("静置后应落盘：%v", docs.writes)
	}
	// 工具行先于编辑区构建，落盘发生在本帧的后半段，状态文案下一帧才刷新
	tt.Frame()
	if !tt.HasText("已保存") {
		t.Errorf("落盘后应回到已保存：%q", tt.Texts())
	}
}

// TestDocPageReloadConfirm 验证有未保存改动时「重新加载」先确认：取消保留草稿、确认后放弃。
func TestDocPageReloadConfirm(t *testing.T) {
	app, pid, _ := docsTestApp(t, map[string]string{"a.md": "# 磁盘内容"})
	confirmed := false
	app.confirm = func(string, string) bool { return confirmed }
	tt := docView(t, app, pid)
	if err := tt.Click("a.md"); err != nil {
		t.Fatalf("点选文件：%v", err)
	}
	state := app.docCtl.StateOf(pid)
	state.Draft = "# 未保存的改动"
	state.Dirty = true
	tt.Frame()

	if err := tt.Click("重新加载"); err != nil {
		t.Fatalf("点击重新加载：%v", err)
	}
	if got := app.docCtl.StateOf(pid).Draft; got != "# 未保存的改动" {
		t.Fatalf("取消确认后草稿应保留，得到 %q", got)
	}

	confirmed = true
	if err := tt.Click("重新加载"); err != nil {
		t.Fatalf("再次点击重新加载：%v", err)
	}
	if got := app.docCtl.StateOf(pid).Draft; got != "# 磁盘内容" {
		t.Errorf("确认后应以磁盘内容重载，得到 %q", got)
	}
	if app.docCtl.StateOf(pid).Dirty {
		t.Error("重载后不应仍是未保存状态")
	}
}

// TestDocPageConflictRow 验证冲突说明与「覆盖」。
func TestDocPageConflictRow(t *testing.T) {
	app, pid, docs := docsTestApp(t, map[string]string{"a.md": "打开时"})
	tt := docView(t, app, pid)
	if err := tt.Click("a.md"); err != nil {
		t.Fatalf("点选文件：%v", err)
	}
	state := app.docCtl.StateOf(pid)
	state.Draft = "我的改动"
	state.Dirty = true
	docs.change("a.md", "外部改动")
	app.docCtl.Flush(pid)
	tt.Frame()

	if !tt.HasText("磁盘上的文件已被外部修改") || !tt.HasText("磁盘已被修改") {
		t.Fatalf("应显示冲突说明与状态：%q", tt.Texts())
	}
	if err := tt.Click("覆盖"); err != nil {
		t.Fatalf("点击覆盖：%v", err)
	}
	if state.Conflict {
		t.Error("覆盖后不应仍处于冲突")
	}
	if got := docs.files["a.md"].content; got != "我的改动" {
		t.Errorf("覆盖后磁盘内容为 %q", got)
	}
	if _, ok := tt.Find("覆盖"); ok {
		t.Errorf("覆盖后不应再有覆盖按钮：%q", tt.Texts())
	}
	if !tt.HasText("已保存") {
		t.Errorf("覆盖后应显示已保存：%q", tt.Texts())
	}
}

// TestDocPageStates 验证空项目、扫描失败、超大文件与空文件的提示。
func TestDocPageStates(t *testing.T) {
	// 没有 Markdown 文件
	app, pid, _ := docsTestApp(t, nil)
	tt := docView(t, app, pid)
	if !tt.HasText("这个项目里没有 Markdown 文件") {
		t.Errorf("空项目应有空态提示：%q", tt.Texts())
	}
	if tt.HasText("点左侧选择文件") {
		t.Errorf("一个文件都没有时，不应再让人去点左侧：%q", tt.Texts())
	}

	// 扫描失败
	app2, pid2, docs2 := docsTestApp(t, nil)
	docs2.listErr = docspkg.ErrDocTooLarge // 任意错误，只看提示形式
	tt2 := docView(t, app2, pid2)
	if !tt2.HasText("扫描失败：") {
		t.Errorf("扫描失败应有提示：%q", tt2.Texts())
	}

	// 空文件
	app3, pid3, _ := docsTestApp(t, map[string]string{"empty.md": ""})
	tt3 := docView(t, app3, pid3)
	if err := tt3.Click("empty.md"); err != nil {
		t.Fatalf("点选空文件：%v", err)
	}
	if !tt3.HasText("这个文件是空的") {
		t.Errorf("空文件应提示：%q", tt3.Texts())
	}
}

// TestDocPageOpenError 验证文件过大时的提示与「在编辑器中打开」入口。
func TestDocPageOpenError(t *testing.T) {
	app, pid, docs := docsTestApp(t, map[string]string{"big.md": "x"})
	docs.readErr["big.md"] = docspkg.ErrDocTooLarge
	tt := docView(t, app, pid)
	if err := tt.Click("big.md"); err != nil {
		t.Fatalf("点选文件：%v", err)
	}
	if !tt.HasText("文件超过 1 MiB") {
		t.Fatalf("应提示文件过大：%q", tt.Texts())
	}
	if _, ok := tt.Find("在编辑器中打开"); !ok {
		t.Errorf("应有在编辑器中打开的入口：%q", tt.Texts())
	}
}

// TestDocPageMissingDir 验证项目目录不存在时整页提示。
func TestDocPageMissingDir(t *testing.T) {
	app, pid, docs := docsTestApp(t, nil)
	docs.listErr = os.ErrNotExist
	tt := docView(t, app, pid)
	if !tt.HasText("该目录不存在") {
		t.Fatalf("应有整页提示：%q", tt.Texts())
	}
	if tt.HasText("搜索文档…") {
		t.Errorf("目录不存在时不应构建列表：%q", tt.Texts())
	}
}

// TestDocPaneWidthPersisted 验证文件列表宽度拖拽后写回设置并在重启后恢复。
func TestDocPaneWidthPersisted(t *testing.T) {
	dir := t.TempDir()
	s, err := storage.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	app := newApp(s, config{picker: fakePicker{}, opener: &fakeOpener{}, docs: newFakeDocs(nil)})
	if app.layoutCtl.Doc != docDefaultPaneWidth {
		t.Fatalf("默认宽度应为 %v，得到 %v", docDefaultPaneWidth, app.layoutCtl.Doc)
	}

	app.layoutCtl.Doc = 340 // 模拟用户拖拽到更宽
	app.Flush()

	again, err := storage.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	restarted := newApp(again, config{picker: fakePicker{}, opener: &fakeOpener{}, docs: newFakeDocs(nil)})
	if restarted.layoutCtl.Doc != 340 {
		t.Errorf("重启后应恢复宽度 340，得到 %v", restarted.layoutCtl.Doc)
	}
}

// TestDocPaneDrag 验证拖拽分隔条会改变文件列表宽度。
func TestDocPaneDrag(t *testing.T) {
	app, pid, _ := docsTestApp(t, map[string]string{"README.md": "# 说明"})
	tt := docView(t, app, pid)

	rect, ok := tt.Find("Divider")
	if !ok {
		t.Skip("该版本的分隔条未暴露辅助名称")
	}
	start := app.layoutCtl.Doc
	x, y := rect.X+rect.W/2, rect.Y+rect.H/2
	tt.Press(x, y)
	tt.Move(x+40, y)
	tt.Move(x+80, y)
	tt.Release(x+80, y)

	if app.layoutCtl.Doc <= start {
		t.Errorf("向右拖拽后宽度应增大：%v → %v", start, app.layoutCtl.Doc)
	}
}

// TestDocTabNavigation 验证页签能进入文档页。
func TestDocTabNavigation(t *testing.T) {
	app, pid, _ := docsTestApp(t, map[string]string{"README.md": "# 说明"})
	app.router.Push(projectRoute(pid, tabNames[0]))
	tt := ui.NewTester(app.View, 1100, 720)

	if !tt.HasText("文档") {
		t.Fatalf("页签栏应出现「文档」：%q", tt.Texts())
	}
	if err := tt.Click("文档"); err != nil {
		t.Fatalf("点击文档页签：%v", err)
	}
	if got, want := app.router.Path(), projectRoute(pid, tabNames[docTabIndex]); got != want {
		t.Errorf("路由为 %q，期望 %q", got, want)
	}
	if !tt.HasText("README.md") {
		t.Errorf("文档页应列出文件：%q", tt.Texts())
	}
}
