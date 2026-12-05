// 文件：internal/ui/pages/settings/appearance.go
// 功能：「外观」的外观控件：主题下拉与恢复默认外观。
// 作者：Portal
// 日期：2026-11-16

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// themeOptions 是主题下拉的全部选项（包初始化时取一次）。
var themeOptions = settingsstate.ThemeOptions()

// themeSettingBody 构建「外观 · 主题」的下拉：
// 显示值每帧由已存设置推导，选择后立即应用并落盘。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func themeSettingBody(c *ui.Context, h Host, st Status) {
	value := st.ThemeLabel
	widget.FormGrid(c, widget.FormField{Label: "主题", Span: 4, Input: true, Build: func() {
		if ui.Select(c, &value, themeOptions).Label("主题").FillWidth().Changed() {
			h.SettingsSetTheme(value)
		}
	}})
	color := c.Theme().Accent
	if parsed, ok := design.ParseHexColor(st.AccentColor); ok {
		color = parsed
	}
	ui.Row(c).Gap(design.SpaceSM).Children(func() {
		colorPopover(c, "主色调", color, &h.SettingsForm().Accent, func(color ui.Color) {
			h.SettingsSetAccentColor(design.FormatHex(color))
		})
		if st.AccentColor != "" {
			if ui.Button(c, "恢复").Clicked() {
				h.SettingsSetAccentColor("")
				h.SettingsForm().Accent = settingsstate.ColorDraft{}
			}
		}
	})
}

// resetAppearanceAction 构建「外观」底部的恢复入口：
// 主题回到跟随系统，窗口背景回到内置极光。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力。
func resetAppearanceAction(c *ui.Context, h Host) {
	ui.Row(c).Children(func() {
		if h.SettingsButton(c, Button{
			Icon: undoIcon, Text: "恢复默认外观", Label: "恢复默认外观",
			Meaning: "主题恢复为跟随系统，主色调与窗口背景恢复默认",
		}).Clicked() {
			h.SettingsResetAppearance()
		}
		ui.Spacer(c)
	})
}
