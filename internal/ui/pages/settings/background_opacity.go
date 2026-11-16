// 文件：internal/ui/pages/settings/background_opacity.go
// 功能：「窗口背景」的两个透明度滑杆：整体不透明度与内容区不透明度。
// 作者：Portal
// 日期：2026-11-16

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// backgroundOpacityField 构建整体不透明度滑杆（0%~100%，0% 为完全透明）。
// 该值同时作用于背景层与窗口整体：玻璃模式没有自绘背景，只剩窗口一层。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func backgroundOpacityField(c *ui.Context, h Host, st Status) {
	bg := st.Background
	opacity := float64(settingsstate.BackgroundOpacity(bg) * 100)
	hint := "背景层与窗口共用这个值：0% 时背景完全透明、只保留主题底色；窗口最低 75%，保证正文可读。"
	if bg.Mode == design.BackdropGlass {
		hint = "玻璃模式没有自绘背景，这里调整的是窗口整体不透明度；窗口最低 75%，保证正文可读。"
	}
	widget.FormGrid(c, widget.FormField{
		Label: "整体不透明度", Span: 6, Input: true,
		Build: func() {
			ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
				sl := ui.Slider(c, &opacity, 0, 100).Label("整体不透明度")
				if sl.Changed() {
					next := bg
					next.Opacity = settingsstate.Float32Ptr(float32(opacity / 100))
					h.SettingsApplyBackground(next)
				}
				ui.Textf(c, "%.0f%%", opacity).FontSize(design.FontCaption).
					TextColor(c.Theme().TextMuted).Width(40)
			})
			ui.Text(c, hint).FontSize(design.FontCaption).TextColor(c.Theme().TextMuted)
		},
	})
}

// backgroundContentOpacityField 构建内容区不透明度滑杆（0%~100%，0% 为完全透明）。
// 未设置时显示当前主题的默认值；调低会让背景透到正文下面。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func backgroundContentOpacityField(c *ui.Context, h Host, st Status) {
	t := c.Theme()
	bg := st.Background
	value := settingsstate.BackgroundContentOpacity(bg, defaultContentOpacity(t.Dark))
	percent := float64(value * 100)
	widget.FormGrid(c, widget.FormField{
		Label: "内容区不透明度", Span: 6, Input: true,
		Build: func() {
			ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
				sl := ui.Slider(c, &percent, 0, 100).Label("内容区不透明度")
				if sl.Changed() {
					next := bg
					next.ContentOpacity = settingsstate.Float32Ptr(float32(percent / 100))
					h.SettingsApplyBackground(next)
				}
				ui.Textf(c, "%.0f%%", percent).FontSize(design.FontCaption).
					TextColor(t.TextMuted).Width(40)
			})
			ui.Text(c, "内容区是一层磨砂玻璃；调低会让背景透到正文下面，可能影响可读性。").
				FontSize(design.FontCaption).TextColor(t.TextMuted)
		},
	})
}

// defaultContentOpacity 返回主题默认的内容面板不透明度。
//
// 参数：
//   - dark：是否深色主题。
//
// 返回：深色 0.96，浅色 0.94。
func defaultContentOpacity(dark bool) float32 {
	if dark {
		return 0.96
	}
	return 0.94
}
