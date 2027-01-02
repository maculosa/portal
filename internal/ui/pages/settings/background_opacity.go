// 文件：internal/ui/pages/settings/background_opacity.go
// 功能：「窗口背景」的两个透明度滑杆：整体不透明度与内容区不透明度。
// 作者：Portal
// 日期：2026-11-16

package settings

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
)

// backgroundOpacityField 构建整体不透明度字段块（0%~100%，0% 为完全透明）。
// 该值同时作用于背景层与窗口整体：玻璃模式没有自绘背景，只剩窗口一层。
// 字段块带一行实时 caption，显示主窗口当前的实际不透明度。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
//
// 返回：字段块元素，可交给 fieldRow 成对排列。
func backgroundOpacityField(c *ui.Context, h Host, st Status) ui.Element {
	bg := st.Background
	value := settingsstate.BackgroundOpacity(bg)
	percent := float64(value * 100)
	window := settingsstate.WindowOpacity(value) * 100
	hint := fmt.Sprintf("0%% 时背景完全透明、只保留主题底色；主窗口不透明度最低 %.0f%%，保证正文可读。",
		settingsstate.MinWindowOpacity*100)
	if bg.Mode == design.BackdropGlass {
		hint = fmt.Sprintf("玻璃模式没有自绘背景，这里只调主窗口整体不透明度（最低 %.0f%%，保证正文可读）。",
			settingsstate.MinWindowOpacity*100)
	}
	return fieldBlock(c, fieldOpts{
		Label:   "整体不透明度",
		Caption: fmt.Sprintf("主窗口当前 %.0f%%", window),
		Hint:    hint,
	}, func() {
		sliderWithValue(c, sliderSpec{
			Label: "整体不透明度", Value: &percent, Lo: 0, Hi: 100,
			Format: "%.0f%%", Width: appearanceValuePct,
			Changed: func() {
				next := bg
				next.Opacity = settingsstate.Float32Ptr(float32(percent / 100))
				h.SettingsApplyBackground(next)
			},
		})
	})
}

// backgroundContentOpacityField 构建内容区不透明度字段块（0%~100%，0% 为完全透明）。
// 未设置时显示当前主题的默认值；调低会让背景透到正文下面。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
//
// 返回：字段块元素，可交给 fieldRow 成对排列。
func backgroundContentOpacityField(c *ui.Context, h Host, st Status) ui.Element {
	t := c.Theme()
	bg := st.Background
	value := settingsstate.BackgroundContentOpacity(bg, defaultContentOpacity(t.Dark))
	percent := float64(value * 100)
	return fieldBlock(c, fieldOpts{
		Label: "内容区不透明度",
		Hint:  "调低会让背景透到正文下面，影响可读性；只作用于主窗口，设置窗口不受影响。",
	}, func() {
		sliderWithValue(c, sliderSpec{
			Label: "内容区不透明度", Value: &percent, Lo: 0, Hi: 100,
			Format: "%.0f%%", Width: appearanceValuePct,
			Changed: func() {
				next := bg
				next.ContentOpacity = settingsstate.Float32Ptr(float32(percent / 100))
				h.SettingsApplyBackground(next)
			},
		})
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
