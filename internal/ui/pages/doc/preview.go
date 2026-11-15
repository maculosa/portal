// 文件：preview.go
// 功能：文档预览的块级渲染：把解析后的 Markdown 块画成标题、列表、引用、代码与表格。
//       只读取传入的状态，不持有会话状态、不做读写。
// 作者：Portal
// 日期：2026-11-15

package doc

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/text"
	"cc.banmao.portal/portal/internal/ui/docstate"
)

// preview 构建预览：解析成块后按块懒渲染（长文档也只建可见的那些）。
func preview(c *ui.Context, s *docstate.State) {
	t := c.Theme()
	blocks := s.DocBlocks()
	if len(blocks) == 0 {
		ui.Text(c, "这个文件是空的").FontSize(12).TextColor(t.TextMuted)
		return
	}
	ui.List(c, &s.Preview, len(blocks), func(i int) {
		block(c, blocks[i])
	}).Grow(1).Label("文档预览")
}

// block 渲染预览里的一个块：标题分级字号、列表带标记、引用带竖线、代码块带底色。
func block(c *ui.Context, b text.Block) {
	t := c.Theme()
	switch b.Kind {
	case text.BlockHeading:
		richText(c, b.Inlines).FontSize(headingSize(b.Level)).Bold().Padding(6, 0, 2, 0)
	case text.BlockListItem:
		ui.Row(c).Gap(6).AlignItems(ui.Start).Padding(1, 8).Children(func() {
			ui.Text(c, b.Marker).FontSize(12).TextColor(t.TextMuted).Width(markerWidth)
			richText(c, b.Inlines).Grow(1)
		})
	case text.BlockQuote:
		ui.Row(c).Gap(10).AlignItems(ui.Stretch).Padding(2, 8).Children(func() {
			ui.Box(c).Width(quoteBar).Background(t.Border)
			richText(c, b.Inlines).TextColor(t.TextMuted).Grow(1)
		})
	case text.BlockCode:
		ui.Text(c, b.Text).Font("monospace").FontSize(12).
			Padding(8).Radius(6).Background(t.Surface).FillWidth()
	case text.BlockRule:
		ui.Box(c).Height(1).Background(t.Border).FillWidth().Padding(4, 8)
	case text.BlockTable:
		table(c, b)
	default: // BlockParagraph
		richText(c, b.Inlines).Padding(2, 8)
	}
}

// table 渲染一张表格：表头行 + 表头分隔线 + 各数据行（行间淡线），列宽等分。
func table(c *ui.Context, b text.Block) {
	t := c.Theme()
	cols := len(b.Header)
	if cols == 0 {
		return
	}
	ui.Column(c).FillWidth().Gap(0).Padding(2, 8).Children(func() {
		tableRow(c, t, b.Header, cols, true)
		ui.Box(c).Height(1).Background(t.Border).FillWidth()
		for i, row := range b.Rows {
			if i > 0 {
				ui.Box(c).Height(1).Background(t.Border).FillWidth()
			}
			tableRow(c, t, row, cols, false)
		}
	})
}

// tableRow 渲染表格的一行：各列等分宽度，单元格内渲染行内片段；列不足时留空。
func tableRow(c *ui.Context, t *ui.Theme, cells []text.TableCell, cols int, header bool) {
	ui.Row(c).FillWidth().AlignItems(ui.Start).Children(func() {
		for i := 0; i < cols; i++ {
			var in []text.Inline
			if i < len(cells) {
				in = cells[i]
			}
			ui.Column(c).WidthPercent(float32(100)/float32(cols)).Padding(3, 6).Children(func() {
				cell(c, t, in, header)
			})
		}
	})
}

// cell 渲染表格里的一个单元格：行内片段；表头强制加粗。
// 单元格内的链接按样式文本呈现（预览里的点击打开只服务于段落与列表项）。
func cell(c *ui.Context, t *ui.Theme, in []text.Inline, bold bool) {
	sp := spans(t, in)
	if bold {
		for i := range sp {
			sp[i].Weight = 700
		}
	}
	ui.RichText(c, sp...)
}

// richText 构建一个块的行内内容：链接用 ui.Link（点击由系统浏览器打开），
// 其余片段用带样式的 Span，整段一起换行。
func richText(c *ui.Context, in []text.Inline) *ui.Element {
	t := c.Theme()
	if !hasLink(in) {
		return ui.RichText(c, spans(t, in)...)
	}
	return ui.RichText(c).Children(func() {
		for _, s := range in {
			if s.Kind == text.InlineLink {
				ui.Link(c, s.Text, s.URL)
				continue
			}
			ui.RichText(c, spans(t, []text.Inline{s})...)
		}
	})
}

// spans 把行内片段转成带样式的 Span：行内代码等宽加底色，粗体加粗，斜体倾斜。
func spans(t *ui.Theme, in []text.Inline) []ui.Span {
	out := make([]ui.Span, 0, len(in))
	for _, s := range in {
		switch s.Kind {
		case text.InlineCode:
			out = append(out, ui.Span{Text: s.Text, Font: "monospace", Background: t.Surface})
		case text.InlineEmphasis:
			out = append(out, ui.Span{Text: s.Text, Italic: true})
		case text.InlineStrong:
			out = append(out, ui.Span{Text: s.Text, Weight: 700})
		case text.InlineLink:
			out = append(out, ui.Span{Text: s.Text, Color: t.Accent, Underline: true})
		default:
			out = append(out, ui.Span{Text: s.Text})
		}
	}
	return out
}

// hasLink 报告行内片段里是否有链接（有则要用 ui.Link 才能点击打开）。
func hasLink(in []text.Inline) bool {
	for _, s := range in {
		if s.Kind == text.InlineLink {
			return true
		}
	}
	return false
}

// headingSize 返回标题层级对应的字号。
func headingSize(level int) float32 {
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
