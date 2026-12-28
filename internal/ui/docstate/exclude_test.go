// 文件：internal/ui/docstate/exclude_test.go
// 功能：文档页控制器按项目 DocExcludeDirs 过滤扫描与正文索引、RefreshExclusions 与过期索引防护测试。
// 作者：Portal
// 日期：2026-12-28

package docstate

import (
	"path"
	"sort"
	"testing"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/docs"
)

// excludeHost 是测试用的内存宿主，AsyncRun 同步执行（或按需收集回调测试过期结果）。
type excludeHost struct {
	project     domain.Project
	reader      docs.DocReader
	invalidated int
	notices     []string
	deferQueue  bool
	pending     []struct {
		work  func() error
		apply func(error)
	}
}

func (h *excludeHost) AsyncRun(work func() error, apply func(error)) {
	if h.deferQueue {
		h.pending = append(h.pending, struct {
			work  func() error
			apply func(error)
		}{work: work, apply: apply})
		return
	}
	err := work()
	apply(err)
}

func (h *excludeHost) runPending() {
	jobs := h.pending
	h.pending = nil
	for _, job := range jobs {
		err := job.work()
		job.apply(err)
	}
}

func (h *excludeHost) Invalidate() { h.invalidated++ }

func (h *excludeHost) Projects() []domain.Project { return []domain.Project{h.project} }

func (h *excludeHost) ProjectPath(id string) (string, bool) {
	if id != h.project.ID {
		return "", false
	}
	return h.project.Path, true
}

func (h *excludeHost) DocReader() docs.DocReader { return h.reader }
func (h *excludeHost) NotifySuccess(string)      {}
func (h *excludeHost) NotifyWarn(string)         {}
func (h *excludeHost) NotifyError(m string)      { h.notices = append(h.notices, m) }
func (h *excludeHost) AskConfirm(_, _, _ string, onOK func()) {
	onOK()
}

// memDocsBase 是只实现 DocReader.List 的内存扫描器。
type memDocsBase struct {
	files map[string]string // root 忽略，key 为相对路径
}

func (m *memDocsBase) List(string) ([]docs.Doc, error) {
	var out []docs.Doc
	for rel := range m.files {
		dir := path.Dir(rel)
		if dir == "." {
			dir = ""
		}
		out = append(out, docs.Doc{Rel: rel, Name: path.Base(rel), Dir: dir, Size: int64(len(m.files[rel]))})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rel < out[j].Rel })
	return out, nil
}

func (m *memDocsBase) Read(_, rel string) (docs.DocFile, error) {
	text, ok := m.files[rel]
	if !ok {
		return docs.DocFile{}, errFakeMissing{}
	}
	return docs.DocFile{Content: text}, nil
}

type errFakeMissing struct{}

func (errFakeMissing) Error() string { return "文件不存在" }

func (m *memDocsBase) Write(_, _, text string, _ docs.DocStamp) (docs.DocStamp, error) {
	return docs.DocStamp{}, nil
}

func (m *memDocsBase) WriteForce(_, _, text string) (docs.DocStamp, error) {
	return docs.DocStamp{}, nil
}

// memDocsEx 额外实现 ListExcluding，并记录扩展方法被调用的次数。
type memDocsEx struct {
	*memDocsBase
	exCalls int
}

func (m *memDocsEx) ListExcluding(_ string, excludes []string) ([]docs.Doc, error) {
	m.exCalls++
	all, err := m.List("")
	if err != nil {
		return nil, err
	}
	return docs.FilterExcluded(all, excludes), nil
}

func sampleFiles() map[string]string {
	return map[string]string{
		"keep/a.md":       "公开的部署说明",
		"skip/b.md":       "秘密密码手册",
		"docs/draft/c.md": "秘密草稿正文",
	}
}

func TestScanWithDocExclusionsBothPaths(t *testing.T) {
	for _, mode := range []string{"ex", "list"} {
		t.Run(mode, func(t *testing.T) {
			base := &memDocsBase{files: sampleFiles()}
			var reader docs.DocReader = base
			var ex *memDocsEx
			if mode == "ex" {
				ex = &memDocsEx{memDocsBase: base}
				reader = ex
			}
			h := &excludeHost{
				project: domain.Project{
					ID: "p1", Path: "/proj", DocExcludeDirs: []string{"skip", "docs/draft"},
				},
				reader: reader,
			}
			ctl := NewController(h)
			// 预先选中一个会被排除的文件：扫描替换 Docs 时不应 panic。
			st := ctl.StateOf("p1")
			st.Selected = "skip/b.md"
			ctl.EnsureLoaded("p1")
			if len(st.Docs) != 1 || st.Docs[0].Rel != "keep/a.md" {
				t.Fatalf("扫描结果应只含 keep/a.md，实际 %+v", st.Docs)
			}
			if mode == "ex" && ex.exCalls != 1 {
				t.Errorf("支持 ListExcluding 时应优先调用扩展方法，实际调用 %d 次", ex.exCalls)
			}
			if st.Selected != "skip/b.md" {
				t.Errorf("控制器不应强行丢弃当前打开状态，实际 Selected=%q", st.Selected)
			}

			// 搜索索引也应过滤被排除文件。
			ctl.EnsureSearchIndex()
			if !ctl.SearchState().Built || len(ctl.SearchState().Entries) != 1 {
				t.Fatalf("索引只应含 1 份公开文档：%+v", ctl.SearchState())
			}
			if hits := ctl.Search("秘密", 10, 10); len(hits) != 0 {
				t.Errorf("被排除目录里的正文不应被搜索命中：%+v", hits)
			}
			if hits := ctl.Search("部署", 10, 10); len(hits) != 1 {
				t.Errorf("未排除文档应可被搜索命中：%+v", hits)
			}
		})
	}
}

func TestRefreshExclusionsAndStaleSearch(t *testing.T) {
	base := &memDocsBase{files: sampleFiles()}
	h := &excludeHost{project: domain.Project{ID: "p1", Path: "/proj"}, reader: base}
	ctl := NewController(h)
	ctl.EnsureLoaded("p1")
	if len(ctl.StateOf("p1").Docs) != 3 {
		t.Fatalf("未设置排除时应有 3 份文档，实际 %d", len(ctl.StateOf("p1").Docs))
	}
	ctl.EnsureSearchIndex()
	if !ctl.SearchState().Built || len(ctl.SearchState().Entries) != 3 {
		t.Fatal("未排除时索引应包含全部 3 份文档")
	}

	// 更新项目的排除规则后 RefreshExclusions 应重扫并失效索引。
	h.project.DocExcludeDirs = []string{"skip"}
	ctl.RefreshExclusions("p1")
	if ctl.SearchState().Built {
		t.Fatal("RefreshExclusions 后搜索索引应失效")
	}
	if got := ctl.StateOf("p1").Docs; len(got) != 2 {
		t.Fatalf("RefreshExclusions 应立即重扫文件列表，实际 %d 份", len(got))
	}
	ctl.EnsureSearchIndex()
	if !ctl.SearchState().Built || len(ctl.SearchState().Entries) != 2 {
		t.Fatalf("重建索引后应只含 2 份未排除文档：%+v", ctl.SearchState().Entries)
	}

	// 过期索引回调不能覆盖已失效的索引。
	h.deferQueue = true
	ctl.InvalidateSearch()
	ctl.EnsureSearchIndex() // 入队一次旧构建
	if !ctl.SearchState().Building {
		t.Fatal("延迟队列下应处于 Building 状态")
	}
	ctl.InvalidateSearch() // 使旧构建失效
	h.runPending()
	if ctl.SearchState().Built {
		t.Fatal("过期构建结果不应把 Built 写回 true")
	}
	h.deferQueue = false
	ctl.EnsureSearchIndex() // 重新触发同步构建
	if !ctl.SearchState().Built || len(ctl.SearchState().Entries) != 2 {
		t.Fatalf("重新构建应正常完成：%+v", ctl.SearchState())
	}

	// 项目不存在时 Scan 直接返回；Reset/Forget 正常清理状态。
	ctl.Scan("unknown")
	if ctl.Len() == 0 {
		t.Fatal("已有状态不应因未知项目 Scan 丢失")
	}
	ctl.Forget("p1")
	if ctl.Len() != 0 {
		t.Fatalf("Forget 后应移除项目状态：%d", ctl.Len())
	}
}
