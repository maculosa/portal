// 文件：docrender.go
// 功能：文档预览的块级渲染。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
	"portal/ui/shell/doc"
)

// docPreview 构建预览：解析成块后按块懒渲染（长文档也只建可见的那些）。
func (a *App) docPreview(c *ui.Context, s *doc.State) {
	t := c.Theme()
	blocks := s.DocBlocks()
	if len(blocks) == 0 {
		ui.Text(c, "这个文件是空的").FontSize(12).TextColor(t.TextMuted)
		return
	}
	ui.List(c, &s.Preview, len(blocks), func(i int) {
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
