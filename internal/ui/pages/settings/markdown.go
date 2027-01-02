// 文件：internal/ui/pages/settings/markdown.go
// 功能：「外观 · Markdown 预览」卡：风格预设与代码高亮下拉、正文字号与行高滑杆、
//       链接颜色与真实渲染的效果预览。改动由宿主立即应用并落盘。
// 作者：Portal
// 日期：2026-12-30

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// markdownPresetOptions 是 Markdown 预设下拉的全部选项（包初始化时取一次）。
var markdownPresetOptions = settingsstate.MarkdownPresetOptions()

// markdownCodeOptions 是代码高亮下拉的全部选项（包初始化时取一次）。
var markdownCodeOptions = settingsstate.MarkdownCodeThemeOptions()

// markdownSettingBody 构建「Markdown 预览」卡的全部控件：风格预设与代码高亮成对，
// 正文字号与行高成对，链接颜色独占一行，最后是实际渲染的效果预览。
// 显示值每帧由设置推导（含预设默认值），改动立即应用并落盘。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func markdownSettingBody(c *ui.Context, h Host, st Status) {
	style := st.Markdown
	fieldRow(c,
		func() ui.Element { return markdownPresetField(c, h, style) },
		func() ui.Element { return markdownCodeField(c, h, style) },
	)
	fontSize := float64(design.MarkdownFontSize(style))
	lineHeight := float64(design.MarkdownLineHeight(style))
	fieldRow(c,
		func() ui.Element {
			return fieldBlock(c, fieldOpts{Label: "正文字号"}, func() {
				sliderWithValue(c, sliderSpec{
					Label: "Markdown 正文字号", Value: &fontSize,
					Lo: float64(design.MarkdownFontSizeMin), Hi: float64(design.MarkdownFontSizeMax),
					Step: 1, Format: "%.0f px", Width: appearanceValuePx,
					Changed: func() { h.SettingsSetMarkdownFontSize(float32(fontSize)) },
				})
			})
		},
		func() ui.Element {
			return fieldBlock(c, fieldOpts{Label: "正文行高"}, func() {
				sliderWithValue(c, sliderSpec{
					Label: "Markdown 正文行高", Value: &lineHeight,
					Lo: float64(design.MarkdownLineHeightMin), Hi: float64(design.MarkdownLineHeightMax),
					Step: 0.05, Format: "%.2f 倍", Width: appearanceValueLine,
					Changed: func() { h.SettingsSetMarkdownLineHeight(float32(lineHeight)) },
				})
			})
		},
	)
	fieldBlock(c, fieldOpts{
		Label: "链接颜色",
		Action: func() {
			if style.LinkColor == "" {
				return
			}
			if cardAction(c, "恢复默认", "恢复默认链接颜色", undoIcon, false) {
				h.SettingsSetMarkdownLinkColor("")
				h.SettingsForm().MarkdownLink = settingsstate.ColorDraft{}
			}
		},
	}, func() {
		colorPopover(c, "链接颜色", design.NoteMarkdownLink(c.Theme(), style), &h.SettingsForm().MarkdownLink,
			func(color ui.Color) { h.SettingsSetMarkdownLinkColor(design.FormatHex(color)) })
	})
	markdownPreviewBlock(c, style)
}

// markdownPresetField 构建「风格预设」字段块：下拉显示当前预设，选择即应用。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - style：当前 Markdown 显示设置。
//
// 返回：字段块元素。
func markdownPresetField(c *ui.Context, h Host, style domain.MarkdownStyle) ui.Element {
	return fieldBlock(c, fieldOpts{Label: "风格预设"}, func() {
		value := settingsstate.MarkdownPresetLabel(style.Preset)
		if ui.Select(c, &value, markdownPresetOptions).Label("风格预设").FillWidth().
			MinHeight(appearanceControlH).Changed() {
			h.SettingsSetMarkdownPreset(value)
		}
	})
}

// markdownCodeField 构建「代码高亮」字段块：下拉显示当前配色，选择即应用。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - style：当前 Markdown 显示设置。
//
// 返回：字段块元素。
func markdownCodeField(c *ui.Context, h Host, style domain.MarkdownStyle) ui.Element {
	return fieldBlock(c, fieldOpts{Label: "代码高亮"}, func() {
		value := settingsstate.MarkdownCodeThemeLabel(style.CodeTheme)
		if ui.Select(c, &value, markdownCodeOptions).Label("代码高亮").FillWidth().
			MinHeight(appearanceControlH).Changed() {
			h.SettingsSetMarkdownCodeTheme(value)
		}
	})
}

// markdownPreviewBlock 构建效果预览块：标题行 + 内凹面板，面板里用真实的
// markdown.View 渲染固定示例，跟随预设、链接色、字号、行高与代码高亮即时变化。
//
// 参数：
//   - c：绘制上下文；
//   - style：当前 Markdown 显示设置。
func markdownPreviewBlock(c *ui.Context, style domain.MarkdownStyle) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(design.SpaceSM).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "效果预览").FontSize(design.FontBody).FontWeight(600).TextColor(t.Text)
			ui.Spacer(c)
			ui.Text(c, "示例内容").FontSize(design.FontSmall).TextColor(t.TextMuted)
		})
		panel := ui.Column(c).FillWidth().Padding(design.SpaceLG).
			Background(design.ContentSurface(t)).Border(1, t.Border).Radius(design.RadiusLG)
		panel.Children(func() {
			widget.MarkdownSamplePreview(c, style)
		})
	})
}
