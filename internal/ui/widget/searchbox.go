// 文件：searchbox.go
// 功能：内容页与面板内共用的搜索框：inset 底、发丝描边、放大镜与占位文字。
// 作者：Portal
// 日期：2026-11-25

package widget

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/icon"
)

// SearchBox 构建一个面板内搜索框：高 32、圆角 6，左侧放大镜，右侧可选快捷键提示。
//
// 参数：
//   - c：当前帧上下文；
//   - value：绑定到输入框的字符串指针；
//   - placeholder：占位文字，同时作为无障碍标签；
//   - keyHint：右侧快捷键提示，空字符串表示不显示。
//
// 返回：可继续设置 Grow / Width 的搜索框元素。
func SearchBox(c *ui.Context, value *string, placeholder, keyHint string) ui.Element {
	return ui.Row(c).FillWidth().Height(32).Radius(design.RadiusMD).Clip().
		Background(design.GraphiteInset()).Border(1, design.GraphiteLine()).
		AlignItems(ui.Center).Gap(design.SpaceSM).Padding(0, design.SpaceSM)
}

// SearchBoxField 在 SearchBox 内放置输入框与快捷键提示；调用前须先创建 SearchBox 并进入其 Children。
//
// 参数：
//   - c：当前帧上下文；
//   - value：绑定到输入框的字符串指针；
//   - placeholder：占位文字，同时作为无障碍标签；
//   - keyHint：右侧快捷键提示，空字符串表示不显示。
func SearchBoxField(c *ui.Context, value *string, placeholder, keyHint string) {
	ui.Icon(c, icon.Must("search")).FontSize(design.FontSmall).
		TextColor(design.GraphiteText3()).Shrink(0)
	ui.TextInputBase(c, value).Placeholder(placeholder).Label(placeholder).Grow(1).
		FontSize(design.FontSmall).Border(0, ui.Transparent).Background(ui.Transparent)
	if keyHint != "" {
		ui.Text(c, keyHint).FontSize(design.FontMicro).TextColor(design.GraphiteDisabled()).Shrink(0)
	}
}
