// 文件：buttons.go
// 功能：供通用组件使用的「图标 + 文字」按钮。
//       与 ui/shell 的按钮工厂不同，这里不依赖 App，拿不到快捷键与动作注册表。
// 作者：Portal
// 日期：2026-11-09

package widget

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
)

// iconTextButton 构建没有快捷键的「图标 + 文字」按钮，供空态、错误态等
// 拿不到 App 的通用组件使用。
//
// 参数：
//   - c：当前帧上下文；
//   - ic：左侧图标；
//   - text：可见文字，同时是无障碍名；
//   - tip：气泡说明，空时用 text；
//   - primary：是否主色按钮。
//
// 返回可直接链式 .Clicked 的按钮。
func iconTextButton(c *ui.Context, ic *ui.SVG, text, tip string, primary bool) *ui.Element {
	if tip == "" {
		tip = text
	}
	// 两种按钮都必须只创建一次：先 Button 再改用 PrimaryButton 会让空按钮留在父容器里，
	// 渲染成一条没有文字的空按钮（侧栏空态里那根灰色小长条）。
	var b *ui.Element
	if primary {
		b = ui.PrimaryButton(c, "")
	} else {
		b = ui.Button(c, "")
	}
	b.Label(text).Gap(design.SpaceXXS).Tooltip(tip)
	b.Children(func() {
		ui.Icon(c, ic).FontSize(design.IconInline).Shrink(0)
		ui.Text(c, text).SingleLine()
	})
	return b
}
