// 文件：panel.go
// 功能：Graphite 内容页的结构面板：panel 实底、1px 描边、统一标题行与底部说明条。
//       任务 / Git / 文档等自管滚动的页面用它拼出多栏布局。
// 作者：Portal
// 日期：2026-11-23

package widget

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
)

// Panel 把元素变成一页里的结构面板：panel 实底 + 1px 描边 + 大圆角，
// 并裁切内容，让内部滚动条不会压到圆角上。
//
// 参数：
//   - e：面板内容（通常是一个 Column）；
//   - t：当前主题。
//
// 返回面板元素。
func Panel(e ui.Element, t *ui.Theme) ui.Element {
	return e.Radius(design.RadiusLG).Clip().
		Background(design.GraphitePanel()).Border(1, t.Border)
}

// PanelHead 构建面板顶部：标题、可选说明与右侧动作。
//
// 参数：
//   - c：当前帧上下文；
//   - title：面板标题；
//   - sub：标题下的一行说明，空字符串表示不显示；
//   - actions：右侧动作，可为 nil。
func PanelHead(c *ui.Context, title, sub string, actions func()) {
	t := c.Theme()
	ui.Row(c).FillWidth().Shrink(0).AlignItems(ui.Center).Gap(design.SpaceMD).
		Padding(design.SpaceMD, design.SpaceLG, design.SpaceSM, design.SpaceLG).Children(func() {
		ui.Column(c).Gap(1).MinWidth(0).Shrink(1).Children(func() {
			ui.Text(c, title).FontSize(design.FontBody).FontWeight(600).TextColor(t.Text).SingleLine()
			if sub != "" {
				ui.Text(c, sub).FontSize(design.FontCaption).TextColor(design.GraphiteText3()).
					SingleLine().Ellipsis("…")
			}
		})
		ui.Spacer(c)
		if actions != nil {
			ui.Row(c).Gap(design.SpaceXS).AlignItems(ui.Center).Shrink(0).Children(actions)
		}
	})
}

// PanelFoot 构建面板底部说明条：顶部一条分隔线、灰色小字。
//
// 参数：
//   - c：当前帧上下文；
//   - text：说明文字；
//   - extra：右侧附加内容，可为 nil。
func PanelFoot(c *ui.Context, text string, extra func()) {
	t := c.Theme()
	ui.Row(c).FillWidth().Shrink(0).AlignItems(ui.Center).Gap(design.SpaceSM).
		Padding(design.SpaceSM, design.SpaceLG).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		ui.Text(c, text).FontSize(design.FontCaption).TextColor(design.GraphiteText3()).
			SingleLine().Ellipsis("…")
		if extra == nil {
			return
		}
		ui.Spacer(c)
		ui.Row(c).Shrink(0).Gap(design.SpaceXS).AlignItems(ui.Center).Children(extra)
	})
}
