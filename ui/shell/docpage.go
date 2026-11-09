package shell

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
	"portal/internal/storage"
	"portal/internal/ui/widget"
)

// 预览的排版参数。
const (
	docMarkerWidth = 20 // 列表项标记的固定宽度，便于有序项对齐
	docQuoteBar    = 2  // 引用的左侧竖线宽度
)

// docPage 构建文档页：左侧文件列表，右侧工具行与编辑/预览。
// 与 Git 页、任务页一样自管滚动，外层不再套 Scroll。
func (a *App) docPage(c *ui.Context, p *storage.Project) {
	a.ensureDocsLoaded(p.ID)
	s := a.docStateOf(p.ID)
	if s.missing {
		docNotice(c, "该目录不存在", "目录可能已被移动或删除，可在概览页移除这个项目")
		return
	}
	a.docShortcuts(c, p.ID, s)
	ui.Split(c, &a.docPaneW,
		func() { a.docListPane(c, p, s) },
		func() { a.docDetailPane(c, p, s) },
	).Fill()
}

// docNotice 构建整页提示（目录不存在等）。
func docNotice(c *ui.Context, title, hint string) {
	t := c.Theme()
	ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
		ui.Text(c, title).FontSize(16).Bold()
		ui.Text(c, hint).FontSize(12).TextColor(t.TextMuted)
	})
}

// docListPane 构建左侧面板：过滤框、按目录分组的文件列表与底部说明。
func (a *App) docListPane(c *ui.Context, p *storage.Project, s *docsState) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Padding(4, 10).Children(func() {
		ui.TextInput(c, &s.filter).Placeholder("搜索文档…").Label("搜索文档")
		if s.listErr != "" {
			ui.Text(c, s.listErr).FontSize(12).TextColor(t.Warning)
			return
		}
		items := docItems(s.docs, s.filter)
		if len(items) == 0 {
			ui.Text(c, docEmptyHint(s)).FontSize(12).TextColor(t.TextMuted).Padding(10)
			return
		}
		s.listRow = docItemIndex(items, s.selected)
		s.list.Selected = &s.listRow
		s.list.Header = func(i int) bool { return items[i].title != "" }
		s.list.Key = func(i int) any {
			if items[i].title != "" {
				return "title:" + items[i].title
			}
			return items[i].doc.Rel
		}
		s.list.Label = func(i int) string {
			if items[i].title != "" {
				return items[i].title
			}
			return items[i].doc.Rel
		}

		var list *ui.Element
		widget.WithNeutralSelection(c, func() {
			list = ui.List(c, &s.list, len(items), func(i int) {
				if items[i].title != "" { // 分节标题行，随列表滚动并吸顶
					widget.GlassBar(ui.Text(c, items[i].title).FontSize(11).TextColor(t.TextMuted).
						Padding(4, 8).FillWidth(), t)
					return
				}
				a.docRow(c, items[i].doc)
			})
		})
		list.Grow(1).Label("文档列表")
		if list.Changed() && s.listRow >= 0 && items[s.listRow].title == "" {
			a.pickDoc(p.ID, items[s.listRow].doc.Rel)
		}
		// 应用选择器集中在设置页；此处只留文件统计。
		ui.Text(c, docListFooter(s)).FontSize(11).TextColor(t.TextMuted).SingleLine()
	})
}

// docRow 构建文件列表里的一行：文件名与「大小 · 修改时间」。
func (a *App) docRow(c *ui.Context, d platform.Doc) {
	t := c.Theme()
	ui.Column(c).Gap(2).Padding(6, 8).Children(func() {
		ui.Text(c, d.Name).SingleLine()
		ui.Text(c, docSizeText(d.Size)+" · "+relativeTime(d.ModTime)).
			FontSize(11).TextColor(t.TextMuted).SingleLine()
	})
}

// docDetailPane 构建右侧面板：工具行、冲突说明与内容区（编辑或预览）。
func (a *App) docDetailPane(c *ui.Context, p *storage.Project, s *docsState) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(10).Padding(4, 10).Children(func() {
		if s.selected == "" {
			// 一个文件都没有时不提示「点左侧」，改为说明如何出现文件。
			if len(s.docs) == 0 {
				ui.Text(c, "项目里有 Markdown 文件后，选中即可阅读").FontSize(12).TextColor(t.TextMuted)
			} else {
				ui.Text(c, "点左侧选择文件，开始阅读").FontSize(12).TextColor(t.TextMuted)
			}
			return
		}
		a.docToolbar(c, p, s)
		if s.conflict {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Padding(8).Radius(t.Radius).Border(1, t.Warning).Children(func() {
				ui.Text(c, "磁盘上的文件已被外部修改，暂未保存").
					FontSize(12).TextColor(t.Warning).Grow(1)
				if a.iconButton(c, buttonSpec{
					icon: saveIcon, text: "覆盖", meaning: "用当前编辑内容覆盖磁盘上的文件",
				}).Clicked() {
					a.overwriteDoc(p.ID)
				}
			})
		}
		switch {
		case s.loading:
			ui.Text(c, "读取中…").FontSize(12).TextColor(t.TextMuted)
		case s.openErr != "": // 工具行仍可用：可重新加载或在编辑器里打开
			ui.Text(c, s.openErr).TextColor(t.Danger)
		case s.mode == docModeEdit:
			a.docEditor(c, p, s)
		default:
			a.docPreview(c, s)
		}
	})
}

// docToolbar 构建工具行：相对路径、保存状态、编辑/预览切换与两个动作。
func (a *App) docToolbar(c *ui.Context, p *storage.Project, s *docsState) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, s.selected).Font("monospace").SingleLine().Grow(1)
		ui.Text(c, docStatusText(s)).FontSize(12).TextColor(docStatusColor(t, s)).SingleLine().Shrink(0)
		ui.Segmented(c, &s.mode, "编辑", "预览")
		if a.iconOnlyButton(c, refreshIcon, actDocReload, "重新加载", "重新读取磁盘上的文档").Clicked() {
			a.askReloadDocs(p.ID)
		}
		if a.iconOnlyButton(c, externalIcon, "", "在编辑器中打开", "用系统默认编辑器打开这份文档").Clicked() {
			a.openDocInEditor(p, s)
		}
	})
}

// docEditor 构建编辑区：等宽多行输入撑满内容区，停止输入或失焦后自动保存。
func (a *App) docEditor(c *ui.Context, p *storage.Project, s *docsState) {
	area := ui.TextArea(c, &s.draft).Font("monospace").Fill().Label("文档编辑区")
	a.trackDocDraft(c, p.ID, area)
}

// docPreview 构建预览：解析成块后按块懒渲染（长文档也只建可见的那些）。
func (a *App) docPreview(c *ui.Context, s *docsState) {
	t := c.Theme()
	blocks := s.docBlocks()
	if len(blocks) == 0 {
		ui.Text(c, "这个文件是空的").FontSize(12).TextColor(t.TextMuted)
		return
	}
	ui.List(c, &s.preview, len(blocks), func(i int) {
		docBlock(c, blocks[i])
	}).Grow(1).Label("文档预览")
}

// docBlock 渲染预览里的一个块：标题分级字号、列表带标记、引用带竖线、代码块带底色。
func docBlock(c *ui.Context, b platform.Block) {
	t := c.Theme()
	switch b.Kind {
	case platform.BlockHeading:
		docRichText(c, b.Inlines).FontSize(docHeadingSize(b.Level)).Bold().Padding(6, 0, 2, 0)
	case platform.BlockListItem:
		ui.Row(c).Gap(6).AlignItems(ui.Start).Padding(1, 8).Children(func() {
			ui.Text(c, b.Marker).FontSize(12).TextColor(t.TextMuted).Width(docMarkerWidth)
			docRichText(c, b.Inlines).Grow(1)
		})
	case platform.BlockQuote:
		ui.Row(c).Gap(10).AlignItems(ui.Stretch).Padding(2, 8).Children(func() {
			ui.Box(c).Width(docQuoteBar).Background(t.Border)
			docRichText(c, b.Inlines).TextColor(t.TextMuted).Grow(1)
		})
	case platform.BlockCode:
		ui.Text(c, b.Text).Font("monospace").FontSize(12).
			Padding(8).Radius(6).Background(t.Surface).FillWidth()
	case platform.BlockRule:
		ui.Box(c).Height(1).Background(t.Border).FillWidth().Padding(4, 8)
	case platform.BlockTable:
		docTable(c, b)
	default: // BlockParagraph
		docRichText(c, b.Inlines).Padding(2, 8)
	}
}

// docTable 渲染一张表格：表头行 + 表头分隔线 + 各数据行（行间淡线），列宽等分。
func docTable(c *ui.Context, b platform.Block) {
	t := c.Theme()
	cols := len(b.Header)
	if cols == 0 {
		return
	}
	ui.Column(c).FillWidth().Gap(0).Padding(2, 8).Children(func() {
		docTableRow(c, t, b.Header, cols, true)
		ui.Box(c).Height(1).Background(t.Border).FillWidth()
		for i, row := range b.Rows {
			if i > 0 {
				ui.Box(c).Height(1).Background(t.Border).FillWidth()
			}
			docTableRow(c, t, row, cols, false)
		}
	})
}

// docTableRow 渲染表格的一行：各列等分宽度，单元格内渲染行内片段；列不足时留空。
func docTableRow(c *ui.Context, t *ui.Theme, cells []platform.TableCell, cols int, header bool) {
	ui.Row(c).FillWidth().AlignItems(ui.Start).Children(func() {
		for i := 0; i < cols; i++ {
			var in []platform.Inline
			if i < len(cells) {
				in = cells[i]
			}
			ui.Column(c).WidthPercent(float32(100)/float32(cols)).Padding(3, 6).Children(func() {
				docCell(c, t, in, header)
			})
		}
	})
}

// docCell 渲染表格里的一个单元格：行内片段；表头强制加粗。
// 单元格内的链接按样式文本呈现（预览里的点击打开只服务于段落与列表项）。
func docCell(c *ui.Context, t *ui.Theme, in []platform.Inline, bold bool) {
	spans := docSpans(t, in)
	if bold {
		for i := range spans {
			spans[i].Weight = 700
		}
	}
	ui.RichText(c, spans...)
}

// docRichText 构建一个块的行内内容：链接用 ui.Link（点击由系统浏览器打开），
// 其余片段用带样式的 Span，整段一起换行。
func docRichText(c *ui.Context, in []platform.Inline) *ui.Element {
	t := c.Theme()
	if !docHasLink(in) {
		return ui.RichText(c, docSpans(t, in)...)
	}
	return ui.RichText(c).Children(func() {
		for _, s := range in {
			if s.Kind == platform.InlineLink {
				ui.Link(c, s.Text, s.URL)
				continue
			}
			ui.RichText(c, docSpans(t, []platform.Inline{s})...)
		}
	})
}

// docSpans 把行内片段转成带样式的 Span：行内代码等宽加底色，粗体加粗，斜体倾斜。
func docSpans(t *ui.Theme, in []platform.Inline) []ui.Span {
	spans := make([]ui.Span, 0, len(in))
	for _, s := range in {
		switch s.Kind {
		case platform.InlineCode:
			spans = append(spans, ui.Span{Text: s.Text, Font: "monospace", Background: t.Surface})
		case platform.InlineEmphasis:
			spans = append(spans, ui.Span{Text: s.Text, Italic: true})
		case platform.InlineStrong:
			spans = append(spans, ui.Span{Text: s.Text, Weight: 700})
		case platform.InlineLink:
			spans = append(spans, ui.Span{Text: s.Text, Color: t.Accent, Underline: true})
		default:
			spans = append(spans, ui.Span{Text: s.Text})
		}
	}
	return spans
}

// docHasLink 报告行内片段里是否有链接（有则要用 ui.Link 才能点击打开）。
func docHasLink(in []platform.Inline) bool {
	for _, s := range in {
		if s.Kind == platform.InlineLink {
			return true
		}
	}
	return false
}

// docHeadingSize 返回标题层级对应的字号。
func docHeadingSize(level int) float32 {
	switch level {
	case 1:
		return 22
	case 2:
		return 18
	case 3:
		return 16
	default:
		return 14
	}
}

// docItem 是文件列表里的一行：分节标题（title 非空）或一个文件。
type docItem struct {
	title string
	doc   platform.Doc
}

// docItems 把文件按目录分组为列表行；根目录一组标题为「根」。
// filter 非空时按相对路径子串过滤（大小写不敏感）。
func docItems(docs []platform.Doc, filter string) []docItem {
	needle := strings.ToLower(filter)
	var out []docItem
	lastDir := ""
	started := false
	for _, d := range docs {
		if needle != "" && !strings.Contains(strings.ToLower(d.Rel), needle) {
			continue
		}
		if !started || d.Dir != lastDir {
			title := d.Dir
			if title == "" {
				title = "根"
			}
			out = append(out, docItem{title: title})
			lastDir, started = d.Dir, true
		}
		out = append(out, docItem{doc: d})
	}
	return out
}

// docItemIndex 返回选中文件在列表中的行号；不在列表里（或被过滤掉）时返回 -1。
func docItemIndex(items []docItem, rel string) int {
	if rel == "" {
		return -1
	}
	for i, item := range items {
		if item.title == "" && item.doc.Rel == rel {
			return i
		}
	}
	return -1
}

// docEmptyHint 返回列表的空态文案。
func docEmptyHint(s *docsState) string {
	if s.filter != "" {
		return "没有匹配的文档"
	}
	return "这个项目里没有 Markdown 文件（.md / .markdown）"
}

// docListFooter 返回列表底部的说明：文件总数与被截断提示。
func docListFooter(s *docsState) string {
	text := fmt.Sprintf("共 %d 个文件", len(s.docs))
	if s.truncated() {
		text += fmt.Sprintf("（已达上限 %d，仅显示前 %d 个）", platform.DocScanLimit, platform.DocScanLimit)
	}
	return text
}

// docStatusColor 返回保存状态文案的颜色。
func docStatusColor(t *ui.Theme, s *docsState) ui.Color {
	switch {
	case s.saveErr != "":
		return t.Danger
	case s.conflict:
		return t.Warning
	case s.dirty:
		return t.Warning
	default:
		return t.TextMuted
	}
}

// docSizeText 把字节数格式化为紧凑的容量文案。
func docSizeText(size int64) string {
	switch {
	case size < 1024:
		return fmt.Sprintf("%d B", size)
	case size < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(size)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(size)/(1024*1024))
	}
}

// openDocInEditor 在配置的编辑器里打开当前文档。
func (a *App) openDocInEditor(p *storage.Project, s *docsState) {
	if s.selected == "" {
		return
	}
	a.openIn(platform.KindEditor, filepath.Join(p.Path, filepath.FromSlash(s.selected)))
}
