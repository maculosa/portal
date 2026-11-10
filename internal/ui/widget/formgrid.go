// 文件：formgrid.go
// 功能：12 列表单栅格与「label 在上、控件在下」的表单项，替代页面里散落的
//       360 / 480 固定宽度，使表单在 960 与 1600 窗口下都能按比例适配。
// 作者：Portal
// 日期：2026-11-05

package widget

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
)

// formGridColumns 是表单栅格的列数。
const formGridColumns = 12

// formGridNarrowWidth 是栅格进入窄窗模式的窗口宽度阈值（DIP）。
// 小于它时并排的字段已经挤到读不清，自动改成整行摆放，页面不用各自判断。
const formGridNarrowWidth float32 = 820

// gridPlacement 描述一个表单项在栅格里的位置：行号与列号都从 1 开始。
type gridPlacement struct {
	Row  int // 行号（1 起）
	Col  int // 起始列（1 起）
	Span int // 跨列数（1..12）
}

// FormField 是一张 12 列表单里的一个字段。
type FormField struct {
	Label string // 字段名，显示在控件上方
	Span  int    // 占用的列数：整行 12、半行 6、成对短字段 5、四分之一 3
	Input bool   // 可编辑字段：交给 ui.Field 渲染，保留「点 label 聚焦控件」
	Build func() // 构建控件的回调
}

// placeGridFields 按顺序把字段放进 12 列栅格：当前行放不下就换到下一行，
// 行尾剩余的空列直接留白，不强行拉伸前一个字段。
//
// 参数：
//   - spans：每个字段要占的列数，越界值会被收敛到 1..12。
//
// 返回：与输入等长的位置列表。
func placeGridFields(spans []int) []gridPlacement {
	out := make([]gridPlacement, 0, len(spans))
	row, col := 1, 1
	for _, span := range spans {
		if span < 1 {
			span = 1
		}
		if span > formGridColumns {
			span = formGridColumns
		}
		if col+span-1 > formGridColumns {
			row++
			col = 1
		}
		out = append(out, gridPlacement{Row: row, Col: col, Span: span})
		col += span
		if col > formGridColumns {
			row++
			col = 1
		}
	}
	return out
}

// effectiveSpans 计算每个字段实际占用的列数。
// 宽窗（narrow=false）原样使用字段声明的 Span；窄窗下成对的半行字段（5/6 列）
// 各占 6 列保持两列并排，其余短字段一律回到整行，避免窄窗里三四个字段挤成一条。
//
// 参数：
//   - fields：按顺序排列的字段。
//   - narrow：是否处于窄窗模式。
//
// 返回：与 fields 等长的列数列表。
func effectiveSpans(fields []FormField, narrow bool) []int {
	spans := make([]int, len(fields))
	if !narrow {
		for i, f := range fields {
			spans[i] = f.Span
		}
		return spans
	}
	for i := 0; i < len(fields); i++ {
		span := fields[i].Span
		paired := span >= 5 && span < formGridColumns &&
			i+1 < len(fields) && fields[i+1].Span == span
		if paired {
			spans[i], spans[i+1] = 6, 6
			i++
			continue
		}
		spans[i] = formGridColumns
	}
	return spans
}

// FormGrid 构建一张 12 列表单：字段按 Span 自动换行，列间距 16、行间距 20。
// 窗口窄于 formGridNarrowWidth 时自动回落为两列或整行，页面代码无需判断。
//
// 参数：
//   - c：当前帧上下文。
//   - fields：按顺序排列的字段。
//
// 返回：栅格容器元素。
func FormGrid(c *ui.Context, fields ...FormField) *ui.Element {
	tracks := make([]ui.Track, formGridColumns)
	for i := range tracks {
		tracks[i] = ui.Fr(1)
	}
	width, _ := c.Size()
	placed := placeGridFields(effectiveSpans(fields, float32(width) < formGridNarrowWidth))

	grid := ui.Grid(c).FillWidth().ColumnTracks(tracks...).GapX(design.SpaceLG).GapY(design.SpaceXL)
	grid.Children(func() {
		for i, f := range fields {
			p := placed[i]
			cell := labeledField(c, f)
			cell.ColumnStart(p.Col).ColumnSpan(p.Span)
		}
	})
	return grid
}

// labeledField 构建单个表单项：label 在上、控件在下。
// 可编辑字段交给 ui.Field，label 点击会聚焦控件、错误与说明也能挂在控件下方；
// 只读展示（如概览页的项目信息卡）用 12 号次要色 label，不与值抢视觉重量。
//
// 参数：
//   - c：当前帧上下文。
//   - f：字段定义；Label 为空时不渲染 label，Build 为空时只渲染 label。
//
// 返回：表单项容器。
func labeledField(c *ui.Context, f FormField) *ui.Element {
	if f.Input {
		return ui.Field(c, f.Label, f.Build)
	}
	t := c.Theme()
	return ui.Column(c).Gap(design.SpaceXS).Children(func() {
		if f.Label != "" {
			ui.Text(c, f.Label).FontSize(design.FontSmall).TextColor(t.TextMuted)
		}
		if f.Build != nil {
			f.Build()
		}
	})
}
