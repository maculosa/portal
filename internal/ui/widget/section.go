// 文件：section.go
// 功能：分区标题行与控件旁说明文字，供各页面共用，避免每个页面各写一套字号与颜色。
// 作者：Portal
// 日期：2026-11-09

package widget

import "github.com/egoist/mygo/ui"

// SectionHead 构建分区标题行：14px 半粗标题与紧随的灰色用途说明（hintColor 着色）；
// 说明为空时留出弹性空白，供右侧动作（如「＋ 添加面板」）靠右。
//
// 参数：
//   - c：当前帧上下文；
//   - title：分区标题；
//   - hint：用途说明，空字符串表示只显示标题；
//   - hintColor：说明文字颜色，通常取主题的次要文字色。
//
// 返回分区标题行元素。
func SectionHead(c *ui.Context, title, hint string, hintColor ui.Color) *ui.Element {
	return ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(14).FontWeight(600).Shrink(0)
		if hint == "" {
			ui.Spacer(c)
			return
		}
		ui.Text(c, hint).FontSize(12).TextColor(hintColor).SingleLine().Grow(1)
	})
}

// FieldHint 在控件旁追加一行 12px 灰色说明，紧随它描述的控件。
//
// 参数：
//   - c：当前帧上下文；
//   - text：说明文字。
func FieldHint(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(12).TextColor(c.Theme().TextMuted).SingleLine().Shrink(0)
}
