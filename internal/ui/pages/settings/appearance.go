// 文件：internal/ui/pages/settings/appearance.go
// 功能：「外观」的页头动作品与自定义判定：主题 / 主色调字段块、
//       「恢复默认外观」入口与「当前是否偏离默认」的判断。
// 作者：Portal
// 日期：2026-11-16

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
)

// themeOptions 是主题下拉的全部选项（包初始化时取一次）。
var themeOptions = settingsstate.ThemeOptions()

// themeSettingBody 构建「主题」卡的内容：主题下拉与主色调选色入口成对排列。
// 显示值每帧由已存设置推导，选择后立即应用并落盘；主色调有覆盖时，
// 字段名行右侧出现「恢复默认」（即时生效，不再二次确认）。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func themeSettingBody(c *ui.Context, h Host, st Status) {
	value := st.ThemeLabel
	accent := c.Theme().Accent
	if parsed, ok := design.ParseHexColor(st.AccentColor); ok {
		accent = parsed
	}
	fieldRow(c,
		func() ui.Element {
			return fieldBlock(c, fieldOpts{Label: "主题"}, func() {
				if ui.Select(c, &value, themeOptions).Label("主题").FillWidth().
					MinHeight(appearanceControlH).Changed() {
					h.SettingsSetTheme(value)
				}
			})
		},
		func() ui.Element {
			return fieldBlock(c, fieldOpts{
				Label: "主色调",
				Action: func() {
					if st.AccentColor == "" {
						return
					}
					if cardAction(c, "恢复默认", "恢复默认主色调", undoIcon, false) {
						h.SettingsSetAccentColor("")
						h.SettingsForm().Accent = settingsstate.ColorDraft{}
					}
				},
			}, func() {
				colorPopover(c, "主色调", accent, &h.SettingsForm().Accent, func(color ui.Color) {
					h.SettingsSetAccentColor(design.FormatHex(color))
				})
			})
		},
	)
}

// appearanceCustom 报告外观是否有任何自定义项：主题不是「跟随系统」、主色调有覆盖、
// 窗口背景偏离默认或 Markdown 预览有覆盖。只有全部为默认时才隐藏「恢复默认外观」。
//
// 参数：
//   - st：本帧状态快照。
//
// 返回：存在自定义项时为真。
func appearanceCustom(st Status) bool {
	return st.ThemeLabel != settingsstate.ThemeSystemLabel || st.AccentColor != "" ||
		bgCustom(st) || st.MarkdownCustom
}

// bgCustom 报告窗口背景是否偏离默认：模式、预设、颜色、角度、渐变端点、图片、
// 填充方式、暗化与两个不透明度都要与归一化后的默认背景一致才算未自定义。
// 背景历史不参与判断。
//
// 参数：
//   - st：本帧状态快照。
//
// 返回：背景存在自定义项时为真。
func bgCustom(st Status) bool {
	bg := st.Background
	def := settingsstate.NormalizeBackground(domain.Background{})
	return bg.Mode != def.Mode ||
		bg.Preset != def.Preset ||
		bg.Color != def.Color ||
		bg.Color2 != def.Color2 ||
		bg.Angle != def.Angle ||
		bg.GradientStart != def.GradientStart ||
		bg.GradientEnd != def.GradientEnd ||
		bg.HasImage != def.HasImage ||
		bg.Image != def.Image ||
		bg.ImageFit != def.ImageFit ||
		bg.Dim != def.Dim ||
		bg.Opacity != nil ||
		bg.ContentOpacity != nil
}

// resetAppearanceAction 构建分类标题行右侧的「恢复默认外观」：
// 只有存在自定义项时才渲染；点击先二次确认，确认后主题回到跟随系统、
// 窗口背景回到默认极光、Markdown 预览恢复默认风格（历史记录保留）。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func resetAppearanceAction(c *ui.Context, h Host, st Status) {
	if !appearanceCustom(st) {
		return
	}
	if cardAction(c, "恢复默认外观", "恢复默认外观", undoIcon, false) {
		h.SettingsConfirmResetAppearance()
	}
}
