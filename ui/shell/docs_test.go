package shell

import (
	"errors"
	"os"
	"path"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
)

// docEntry 是假 DocReader 里一个文件的当前状态。
type docEntry struct {
	content string
	stamp   platform.DocStamp
}

// fakeDocs 是脚本化的假 DocReader：文件放在内存里，指纹随每次写入推进，
// 便于测试连续保存、外部改动与冲突。
type fakeDocs struct {
	files   map[string]docEntry
	listErr error
	readErr map[string]error
	lists   int      // List 调用次数
	writes  []string // "rel|内容"，按发生顺序
	version int      // 指纹版本，每次写入自增
}

// newFakeDocs 构造带若干文件的假 DocReader。
func newFakeDocs(files map[string]string) *fakeDocs {
	f := &fakeDocs{files: map[string]docEntry{}, readErr: map[string]error{}}
	for rel, content := range files {
		f.put(rel, content)
	}
	return f
}

// put 写入内容并推进指纹，返回新指纹。
func (f *fakeDocs) put(rel, content string) platform.DocStamp {
	f.version++
	stamp := platform.DocStamp{Size: int64(len(content)), ModTime: time.Unix(int64(f.version), 0)}
	f.files[rel] = docEntry{content: content, stamp: stamp}
	return stamp
}

// change 模拟外部程序改动文件：内容与指纹都变。
func (f *fakeDocs) change(rel, content string) { f.put(rel, content) }

// List 实现 platform.DocReader。
func (f *fakeDocs) List(string) ([]platform.Doc, error) {
	f.lists++
	if f.listErr != nil {
		return nil, f.listErr
	}
	out := make([]platform.Doc, 0, len(f.files))
	for rel, e := range f.files {
		dir := path.Dir(rel)
		if dir == "." {
			dir = ""
		}
		out = append(out, platform.Doc{Rel: rel, Name: path.Base(rel), Dir: dir, Size: e.stamp.Size, ModTime: e.stamp.ModTime})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rel < out[j].Rel })
	return out, nil
}

// Read 实现 platform.DocReader。
func (f *fakeDocs) Read(_, rel string) (platform.DocFile, error) {
	if err := f.readErr[rel]; err != nil {
		return platform.DocFile{}, err
	}
	e, ok := f.files[rel]
	if !ok {
		return platform.DocFile{}, os.ErrNotExist
	}
	return platform.DocFile{Content: e.content, Stamp: e.stamp}, nil
}

// Write 实现 platform.DocReader：指纹对不上返回 platform.ErrDocChanged。
func (f *fakeDocs) Write(_, rel, text string, base platform.DocStamp) (platform.DocStamp, error) {
	e, ok := f.files[rel]
	if !ok {
		return platform.DocStamp{}, os.ErrNotExist
	}
	if e.stamp != base {
		return platform.DocStamp{}, platform.ErrDocChanged
	}
	return f.record(rel, text), nil
}

// WriteForce 实现 platform.DocReader。
func (f *fakeDocs) WriteForce(_, rel, text string) (platform.DocStamp, error) {
	if _, ok := f.files[rel]; !ok {
		return platform.DocStamp{}, os.ErrNotExist
	}
	return f.record(rel, text), nil
}

// record 记录一次写入并返回新指纹。
func (f *fakeDocs) record(rel, text string) platform.DocStamp {
	stamp := f.put(rel, text)
	f.writes = append(f.writes, rel+"|"+text)
	return stamp
}

// docsTestApp 构造带假 DocReader 的应用与一个项目目录。
func docsTestApp(t *testing.T, files map[string]string) (*App, string, *fakeDocs) {
	t.Helper()
	docs := newFakeDocs(files)
	app, s := testApp(t, config{docs: docs})
	app.AddProject(mkProject(t, "docs-proj"))
	return app, s.Projects()[0].ID, docs
}

// TestDocsScanAndOpen 验证首次进入扫描一次，打开文件后进入预览态。
func TestDocsScanAndOpen(t *testing.T) {
	app, pid, docs := docsTestApp(t, map[string]string{
		"README.md":      "# 根文档",
		"docs/design.md": "# 设计\n\n正文",
	})
	app.ensureDocsLoaded(pid)
	state := app.docStateOf(pid)
	if len(state.docs) != 2 || state.docs[0].Rel != "README.md" || state.docs[1].Dir != "docs" {
		t.Fatalf("扫描结果异常：%+v", state.docs)
	}
	app.ensureDocsLoaded(pid) // 再进一次不应重复扫描
	if docs.lists != 1 {
		t.Errorf("应只扫描一次，实际 %d 次", docs.lists)
	}

	app.openDoc(pid, "docs/design.md")
	if state.loading || state.openErr != "" {
		t.Fatalf("读取应完成：loading=%v err=%q", state.loading, state.openErr)
	}
	if state.draft != "# 设计\n\n正文" || state.draft != state.seen || state.dirty {
		t.Errorf("打开后草稿应等于内容且不脏：%q dirty=%v", state.draft, state.dirty)
	}
	if state.mode != docModePreview {
		t.Errorf("打开文档应先看预览，得到 mode=%d", state.mode)
	}
	if state.selected != "docs/design.md" {
		t.Errorf("选中的文件异常：%q", state.selected)
	}
}

// TestDocsOpenErrors 验证读取失败（不存在 / 过大）的提示，文件不存在时会刷新列表。
func TestDocsOpenErrors(t *testing.T) {
	app, pid, docs := docsTestApp(t, map[string]string{"a.md": "x"})
	state := app.docStateOf(pid)
	app.ensureDocsLoaded(pid)
	before := docs.lists

	docs.readErr["a.md"] = platform.ErrDocTooLarge
	app.openDoc(pid, "a.md")
	if !strings.Contains(state.openErr, "1 MiB") {
		t.Errorf("过大文件的提示异常：%q", state.openErr)
	}
	if docs.lists != before {
		t.Errorf("过大不应触发重新扫描列表")
	}

	docs.readErr["a.md"] = nil
	app.openDoc(pid, "gone.md") // 不存在
	if !strings.Contains(state.openErr, "文件不存在") {
		t.Errorf("不存在的提示异常：%q", state.openErr)
	}
	if docs.lists != before+1 {
		t.Errorf("文件不存在应刷新列表，List 调用 %d 次", docs.lists)
	}
}

// TestDocsDebouncedSave 验证草稿静置后自动落盘，且连续保存不会误判冲突。
func TestDocsDebouncedSave(t *testing.T) {
	app, pid, docs := docsTestApp(t, map[string]string{"a.md": "旧"})
	state := app.docStateOf(pid)
	app.openDoc(pid, "a.md")

	state.draft = "第一次改"
	state.seen = "旧"
	state.at = time.Now().Add(-time.Second) // 模拟已静置超过防抖时间
	app.flushDocDraft(pid)
	if len(docs.writes) != 1 || docs.writes[0] != "a.md|第一次改" {
		t.Fatalf("写入记录异常：%v", docs.writes)
	}
	if state.dirty || state.conflict || state.saveErr != "" {
		t.Errorf("保存后状态异常：%+v", state)
	}

	// 接着改第二次：基线指纹已被刷新，不应该被判成冲突
	state.draft = "第二次改"
	state.seen = "第一次改"
	state.at = time.Now().Add(-time.Second)
	app.flushDocDraft(pid)
	if len(docs.writes) != 2 || docs.writes[1] != "a.md|第二次改" {
		t.Fatalf("连续保存失败：%v", docs.writes)
	}
	if state.conflict {
		t.Error("连续保存不应被判成冲突")
	}
	if got := docs.files["a.md"].content; got != "第二次改" {
		t.Errorf("磁盘内容为 %q", got)
	}
}

// TestDocsTrackDraftSchedulesSave 验证输入后由防抖（或失焦）触发保存。
// 文档页在步骤 5 落地，这里用一帧最小视图驱动 trackDocDraft。
func TestDocsTrackDraftSchedulesSave(t *testing.T) {
	app, pid, docs := docsTestApp(t, map[string]string{"a.md": "旧"})
	state := app.docStateOf(pid)
	app.openDoc(pid, "a.md")

	tt := ui.NewTester(func(c *ui.Context) {
		area := ui.TextArea(c, &state.draft).Label("文档编辑区")
		app.trackDocDraft(c, pid, area)
	}, 600, 400)
	if err := tt.Click("文档编辑区"); err != nil {
		t.Fatalf("聚焦编辑区：%v", err)
	}
	tt.Type("新内容")
	if !state.dirty {
		t.Fatalf("输入后应标记未保存：%+v", state)
	}
	if len(docs.writes) != 0 {
		t.Fatalf("防抖期间不应写盘：%v", docs.writes)
	}

	state.at = time.Now().Add(-time.Second) // 模拟已静置超过防抖时间
	tt.Frame()
	if len(docs.writes) != 1 || !strings.Contains(docs.writes[0], "新内容") {
		t.Fatalf("静置后应落盘：%v", docs.writes)
	}
	if state.dirty {
		t.Error("保存后不应仍是未保存状态")
	}
}

// TestDocsSaveConflictAndOverwrite 验证冲突不覆盖磁盘，覆盖后清冲突。
func TestDocsSaveConflictAndOverwrite(t *testing.T) {
	app, pid, docs := docsTestApp(t, map[string]string{"a.md": "我打开时的内容"})
	state := app.docStateOf(pid)
	app.openDoc(pid, "a.md")

	state.draft = "我的改动"
	state.dirty = true
	docs.change("a.md", "外部程序写的内容")
	app.flushDocDraft(pid)
	if !state.conflict || state.dirty == false {
		t.Fatalf("应进入冲突且保留未保存标记：%+v", state)
	}
	if len(docs.writes) != 0 {
		t.Fatalf("冲突时不应写盘：%v", docs.writes)
	}
	if got := docs.files["a.md"].content; got != "外部程序写的内容" {
		t.Fatalf("磁盘内容被改动了：%q", got)
	}

	app.overwriteDoc(pid)
	if state.conflict || state.dirty || state.saveErr != "" {
		t.Fatalf("覆盖后应清冲突：%+v", state)
	}
	if got := docs.files["a.md"].content; got != "我的改动" {
		t.Errorf("覆盖后磁盘内容为 %q", got)
	}
	// 覆盖后基线已刷新，可以继续保存
	state.draft = "继续改"
	state.dirty = true
	app.flushDocDraft(pid)
	if state.conflict || len(docs.writes) != 2 {
		t.Errorf("覆盖后应能继续保存：writes=%v conflict=%v", docs.writes, state.conflict)
	}
}

// TestDocsPickDocFlushesDraft 验证切换文件前先落盘；冲突时放弃草稿并提示。
func TestDocsPickDocFlushesDraft(t *testing.T) {
	app, pid, docs := docsTestApp(t, map[string]string{"a.md": "A", "b.md": "B"})
	state := app.docStateOf(pid)
	app.ensureDocsLoaded(pid)
	app.openDoc(pid, "a.md")

	state.draft = "A 改过"
	state.dirty = true
	app.pickDoc(pid, "b.md")
	if len(docs.writes) != 1 || docs.writes[0] != "a.md|A 改过" {
		t.Fatalf("切换前应落盘：%v", docs.writes)
	}
	if state.selected != "b.md" || state.draft != "B" || state.dirty {
		t.Fatalf("切换后状态异常：%+v", state)
	}

	// 冲突时切换：不写盘、丢弃草稿并提示
	state.draft = "B 改过"
	state.dirty = true
	docs.change("b.md", "外部改动")
	app.flushDocDraft(pid)
	if !state.conflict {
		t.Fatal("应进入冲突")
	}
	app.pending = ""
	app.pickDoc(pid, "a.md")
	if len(docs.writes) != 1 {
		t.Errorf("冲突时不应写盘：%v", docs.writes)
	}
	if app.pending == "" {
		t.Error("放弃未保存改动应有提示")
	}
	if state.conflict || state.dirty {
		t.Errorf("切换后应清掉冲突与未保存标记：%+v", state)
	}
	if got := docs.files["b.md"].content; got != "外部改动" {
		t.Errorf("磁盘内容不应被覆盖：%q", got)
	}
}

// TestDocsReloadDiscardsDraft 验证重新加载丢弃草稿读磁盘版本。
func TestDocsReloadDiscardsDraft(t *testing.T) {
	app, pid, docs := docsTestApp(t, map[string]string{"a.md": "磁盘版本"})
	state := app.docStateOf(pid)
	app.ensureDocsLoaded(pid)
	app.openDoc(pid, "a.md")

	state.draft = "没保存的改动"
	state.dirty = true
	app.pending = ""
	app.reloadDocs(pid)
	if state.draft != "磁盘版本" || state.dirty {
		t.Fatalf("重新加载后应回到磁盘版本：%+v", state)
	}
	if app.pending == "" {
		t.Error("丢弃未保存改动应有提示")
	}
	if len(docs.writes) != 0 {
		t.Errorf("重新加载不应写盘：%v", docs.writes)
	}
}

// TestDocsFlushNowOnExit 验证退出前同步落盘，冲突的文件不动。
func TestDocsFlushNowOnExit(t *testing.T) {
	app, pid, docs := docsTestApp(t, map[string]string{"a.md": "A", "b.md": "B"})
	state := app.docStateOf(pid)
	app.ensureDocsLoaded(pid)

	app.openDoc(pid, "a.md")
	state.draft = "A 改过"
	state.dirty = true
	app.flushDocsNow()
	if got := docs.files["a.md"].content; got != "A 改过" {
		t.Errorf("退出前应落盘，磁盘为 %q", got)
	}

	app.openDoc(pid, "b.md")
	state.draft = "B 改过"
	state.dirty = true
	docs.change("b.md", "外部改动")
	app.flushDocDraft(pid) // 进入冲突
	app.flushDocsNow()
	if got := docs.files["b.md"].content; got != "外部改动" {
		t.Errorf("冲突的文件不应被覆盖：%q", got)
	}
}

// TestDocsScanErrorState 验证扫描失败的提示。
func TestDocsScanErrorState(t *testing.T) {
	app, pid, docs := docsTestApp(t, nil)
	docs.listErr = errors.New("权限不足")
	app.ensureDocsLoaded(pid)
	state := app.docStateOf(pid)
	if !strings.Contains(state.listErr, "权限不足") {
		t.Errorf("应有扫描失败说明：%q", state.listErr)
	}
	if !state.loaded {
		t.Error("扫描过就应标记，避免每帧重试")
	}
}

// TestDocStatusText 验证保存状态文案的优先级。
func TestDocStatusText(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*docsState)
		want string
	}{
		{"读取中", func(s *docsState) { s.loading = true }, "读取中…"},
		{"保存失败优先", func(s *docsState) { s.dirty, s.conflict, s.saveErr = true, true, "保存失败：只读" }, "保存失败：只读"},
		{"冲突次之", func(s *docsState) { s.dirty, s.conflict = true, true }, "磁盘已被修改"},
		{"未保存再次", func(s *docsState) { s.dirty = true }, "未保存"},
		{"默认已保存", func(s *docsState) {}, "已保存"},
	}
	for _, tc := range cases {
		var s docsState
		tc.mod(&s)
		if got := docStatusText(&s); got != tc.want {
			t.Errorf("%s：状态文案为 %q，期望 %q", tc.name, got, tc.want)
		}
	}
}

// TestDocsScanErrorState 验证扫描失败的提示。
