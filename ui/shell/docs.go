package shell

import (
	"errors"
	"os"
	"time"

	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
	"portal/internal/storage"
)

// 文档页的运行参数。
const (
	docSaveDebounce     = 500 * time.Millisecond // 草稿停止输入后落盘的等待时间（与备注一致）
	defaultDocPaneWidth = 280                    // 文件列表默认宽度，可拖拽调整
)

// 文档页的编辑模式。
const (
	docModeEdit    = 0 // 编辑
	docModePreview = 1 // 预览
)

// docsState 是一个项目在文档页的状态。
type docsState struct {
	docs      []platform.Doc   // 扫描到的 Markdown 文件
	loaded    bool             // 是否已扫描过
	missing   bool             // 项目目录不存在（整页提示）
	listErr   string           // 扫描失败说明
	filter    string           // 文件过滤词（按相对路径子串，大小写不敏感）
	selected  string           // 当前文件的相对路径
	file      platform.DocFile // 打开的文件内容与基线指纹
	draft     string           // 编辑草稿
	seen      string           // 上一帧的草稿，用于判断输入是否停止
	loading   bool             // 正在读取当前文件
	openErr   string           // 打开失败说明（不存在 / 过大）
	dirty     bool             // 有未保存改动
	saving    bool             // 有一次保存正在进行
	conflict  bool             // 磁盘已被外部修改
	saveErr   string           // 最近一次保存失败说明
	mode      int              // docModeEdit / docModePreview
	seq       int              // 读取代号，用于丢弃过期结果
	at        time.Time        // 草稿最近一次变化的时间（防抖基准）
	list      ui.ListState     // 文件列表
	listRow   int              // 列表选中行（每帧由 selected 推出）
	preview   ui.ListState     // 预览列表（按块懒渲染）
	parsedFor string           // 缓存对应的草稿内容
	blocks    []platform.Block // 草稿解析出的块（按内容缓存，避免每帧重解析）
}

// truncated 报告文件列表是否达到扫描上限被截断。
func (s *docsState) truncated() bool { return len(s.docs) >= platform.DocScanLimit }

// docBlocks 返回草稿解析出的块：按草稿内容缓存，避免每帧重解析。
func (s *docsState) docBlocks() []platform.Block {
	if s.parsedFor != s.draft {
		s.blocks = platform.ParseMarkdown(s.draft)
		s.parsedFor = s.draft
	}
	return s.blocks
}

// docStateOf 返回项目的文档页状态，必要时创建。
func (a *App) docStateOf(id string) *docsState {
	if s := a.docStates[id]; s != nil {
		return s
	}
	s := &docsState{mode: docModePreview} // 打开文档页先看渲染效果
	a.docStates[id] = s
	return s
}

// ensureDocsLoaded 首次进入文档页时扫描一次文件列表。
func (a *App) ensureDocsLoaded(id string) {
	if a.docStateOf(id).loaded {
		return
	}
	a.scanDocs(id)
}

// scanDocs 在后台扫描项目里的 Markdown 文件，结果回主线程写状态。
func (a *App) scanDocs(id string) {
	p, ok := a.store.ByID(id)
	if !ok {
		return
	}
	s := a.docStateOf(id)
	s.loaded = true
	root := p.Path
	var docs []platform.Doc
	var err error
	a.asyncRun(func() error {
		docs, err = a.docs.List(root)
		return nil
	}, func(error) {
		if err != nil {
			s.missing = errors.Is(err, os.ErrNotExist)
			s.listErr = "扫描失败：" + err.Error()
			return
		}
		s.missing = false
		s.listErr = ""
		s.docs = docs
	})
}

// askReloadDocs 重新读取当前文档：有未保存改动时先确认（放弃草稿不可逆）；
// 冲突态（外部已改动）下重载本就是解决手段，直接执行。
func (a *App) askReloadDocs(id string) {
	s := a.docStateOf(id)
	if !s.dirty || s.conflict {
		a.reloadDocs(id)
		return
	}
	a.askConfirm("重新加载", "会放弃未保存的改动并重新读取文件。", "放弃并重载", func() {
		a.reloadDocs(id)
	})
}

// reloadDocs 重新扫描文件列表并重读当前文件（工具行的「重新加载」）。
// 未保存的草稿会先被放弃：这里读的就是磁盘上的版本。
func (a *App) reloadDocs(id string) {
	s := a.docStateOf(id)
	if s.dirty && !s.conflict {
		a.notifySuccess("已放弃未保存的改动并重新读取")
	}
	rel := s.selected
	a.scanDocs(id)
	if rel != "" {
		a.openDoc(id, rel)
	}
}

// openDoc 打开一个文件：先把状态清成「读取中」，读完填入内容与基线指纹。
func (a *App) openDoc(projectID, rel string) {
	p, ok := a.store.ByID(projectID)
	if !ok {
		return
	}
	s := a.docStateOf(projectID)
	s.seq++
	seq := s.seq
	s.selected = rel
	s.file = platform.DocFile{}
	s.draft, s.seen = "", ""
	s.loading, s.dirty, s.saving, s.conflict = true, false, false, false
	s.openErr, s.saveErr = "", ""
	root := p.Path
	var file platform.DocFile
	var err error
	a.asyncRun(func() error {
		file, err = a.docs.Read(root, rel)
		return nil
	}, func(error) {
		if s.seq != seq {
			return // 已经切到别的文件了
		}
		s.loading = false
		if err != nil {
			s.openErr = docOpenError(err)
			if errors.Is(err, os.ErrNotExist) {
				a.scanDocs(projectID) // 文件没了，刷新列表
			}
			return
		}
		s.file = file
		s.draft, s.seen = file.Content, file.Content
	})
}

// pickDoc 选中一个文件：先处理掉当前未保存的草稿，再读取新文件。
func (a *App) pickDoc(projectID, rel string) {
	s := a.docStateOf(projectID)
	if s.selected == rel {
		return
	}
	a.flushDocDraft(projectID)
	if s.dirty && s.conflict {
		// 有冲突时不写盘也不留着草稿，避免误以为改动还在
		a.notifySuccess("已放弃未保存的改动：" + s.selected + "（磁盘版本较新）")
	}
	a.openDoc(projectID, rel)
}

// trackDocDraft 维护编辑草稿：输入停止 docSaveDebounce 或编辑器失焦后落盘。
func (a *App) trackDocDraft(c *ui.Context, projectID string, area *ui.Element) {
	s := a.docStateOf(projectID)
	if s.draft != s.seen {
		s.seen = s.draft
		s.at = time.Now()
		s.dirty = true
	}
	if !s.dirty || s.conflict || s.openErr != "" {
		return
	}
	blurred := !area.Focused()
	switch {
	case blurred:
		a.flushDocDraft(projectID)
	case time.Since(s.at) >= docSaveDebounce:
		a.flushDocDraft(projectID)
	default:
		c.After(docSaveDebounce) // 到点后再要一帧，触发上面的保存
	}
}

// flushDocDraft 把未保存的草稿写回磁盘：指纹对不上就转为冲突状态，不覆盖外部改动。
// 判断依据是草稿与已读入内容是否一致，dirty 只用于显示。
func (a *App) flushDocDraft(projectID string) {
	s := a.docStateOf(projectID)
	if s.saving || s.conflict || s.selected == "" || s.openErr != "" || s.draft == s.file.Content {
		return
	}
	p, ok := a.store.ByID(projectID)
	if !ok {
		return
	}
	root, rel, text, base := p.Path, s.selected, s.draft, s.file.Stamp
	s.saving = true
	var stamp platform.DocStamp
	var werr error
	a.asyncRun(func() error {
		stamp, werr = a.docs.Write(root, rel, text, base)
		return nil
	}, func(error) {
		s.saving = false
		if s.selected != rel {
			// 保存期间已经切走：磁盘上的结果仍然有效，只是不再影响当前文件的状态
			if werr != nil {
				a.notifyError("「" + rel + "」的保存未完成：" + docWriteError(werr))
			}
			return
		}
		switch {
		case werr == nil:
			s.file.Content, s.file.Stamp = text, stamp
			s.dirty, s.saveErr = false, ""
			a.invalidateDocSearch() // 正文变了，下次搜索重建索引
		case errors.Is(werr, platform.ErrDocChanged):
			s.conflict = true
			a.notifyWarn("磁盘上的文件已被外部修改，暂未保存")
		default:
			s.saveErr = docWriteError(werr)
			a.notifyError("保存失败：" + s.saveErr)
		}
	})
}

// overwriteDoc 用当前草稿覆盖磁盘版本（冲突提示里的「覆盖」）。
func (a *App) overwriteDoc(projectID string) {
	s := a.docStateOf(projectID)
	if s.selected == "" || !s.conflict || s.openErr != "" {
		return
	}
	p, ok := a.store.ByID(projectID)
	if !ok {
		return
	}
	root, rel, text := p.Path, s.selected, s.draft
	s.saving = true
	var stamp platform.DocStamp
	var werr error
	a.asyncRun(func() error {
		stamp, werr = a.docs.WriteForce(root, rel, text)
		return nil
	}, func(error) {
		s.saving = false
		if s.selected != rel {
			if werr != nil {
				a.notifyError("「" + rel + "」的覆盖未完成：" + docWriteError(werr))
			}
			return
		}
		if werr != nil {
			s.saveErr = docWriteError(werr)
			a.notifyError("覆盖失败：" + s.saveErr)
			return
		}
		s.file.Stamp = stamp
		s.conflict, s.dirty, s.saveErr = false, false, ""
		a.invalidateDocSearch() // 正文变了，下次搜索重建索引
	})
}

// flushDocsNow 退出前把未保存的草稿同步落盘。
// 同步执行是必要的：退出时窗口已在收尾，异步回调可能不再被执行；
// 磁盘已被外部修改的文件不动，避免覆盖别人的改动。
func (a *App) flushDocsNow() {
	for id, s := range a.docStates {
		if s.conflict || s.selected == "" || s.openErr != "" || s.draft == s.file.Content {
			continue
		}
		p, ok := a.store.ByID(id)
		if !ok {
			continue
		}
		if _, err := a.docs.Write(p.Path, s.selected, s.draft, s.file.Stamp); err == nil {
			s.file.Content, s.dirty = s.draft, false
		}
	}
}

// docPaneWidth 返回设置里保存的文档列表宽度，未设置时用默认值。
func docPaneWidth(s *storage.Store) float32 {
	if w := s.Settings().DocPaneWidth; w > 0 {
		return w
	}
	return defaultDocPaneWidth
}

// docOpenError 把读取失败翻译成给用户看的说明。
func docOpenError(err error) string {
	switch {
	case errors.Is(err, platform.ErrDocTooLarge):
		return "文件超过 1 MiB，建议用编辑器打开"
	case errors.Is(err, os.ErrNotExist):
		return "文件不存在，可能已被移动或删除"
	default:
		return "读取失败：" + err.Error()
	}
}

// docWriteError 把写入失败翻译成给用户看的说明。
func docWriteError(err error) string {
	switch {
	case errors.Is(err, platform.ErrDocTooLarge):
		return "内容超过 1 MiB，未写入"
	case errors.Is(err, os.ErrNotExist):
		return "文件不存在，可能已被移动或删除"
	default:
		return err.Error()
	}
}

// docStatusText 返回工具行的保存状态文案。
func docStatusText(s *docsState) string {
	switch {
	case s.loading:
		return "读取中…"
	case s.saveErr != "":
		return s.saveErr
	case s.conflict:
		return "磁盘已被修改"
	case s.dirty:
		return "未保存"
	default:
		return "已保存"
	}
}
