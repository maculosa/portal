// 文件：internal/ui/pages/settings/markdown.go
// 功能：「外观 · Markdown 预览」小节：风格预设下拉、链接色、正文字号与行高、
//       代码高亮下拉，以及恢复默认风格入口。改动由宿主立即应用并落盘。
// 作者：Portal
// 日期：2026-12-30

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// markdownPresetOptions 是 Markdown 预设下拉的全部选项（包初始化时取一次）。
var markdownPresetOptions = settingsstate.MarkdownPresetOptions()

// markdownCodeOptions 是代码高亮下拉的全部选项（包初始化时取一次）。
var markdownCodeOptions = settingsstate.MarkdownCodeThemeOptions()

// markdownSettingBody 构建「外观 · Markdown 预览」的全部控件：风格预设与代码高亮
// 用下拉，链接色复用选色器，字号与行高用滑杆，显示实际生效值。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func markdownSettingBody(c *ui.Context, h Host, st Status) {
	t := c.Theme()
	style := st.Markdown

	widget.FormGrid(c, widget.FormField{
		Label: "风格预设", Span: 4, Input: true,
		Build: func() {
			value := settingsstate.MarkdownPresetLabel(style.Preset)
			if ui.Select(c, &value, markdownPresetOptions).Label("风格预设").FillWidth().Changed() {
				h.SettingsSetMarkdownPreset(value)
			}
		},
	})

	link := design.NoteMarkdownLink(t, style)
	ui.Row(c).Gap(design.SpaceSM).Children(func() {
		colorPopover(c, "链接颜色", link, &h.SettingsForm().MarkdownLink, func(color ui.Color) {
			h.SettingsSetMarkdownLinkColor(design.FormatHex(color))
		})
		if style.LinkColor != "" {
			if ui.Button(c, "恢复").Label("恢复链接颜色").Clicked() {
				h.SettingsSetMarkdownLinkColor("")
				h.SettingsForm().MarkdownLink = settingsstate.ColorDraft{}
			}
		}
	})

	fontSize := float64(design.MarkdownFontSize(style))
	widget.FormGrid(c, widget.FormField{
		Label: "正文字号", Span: 6, Input: true,
		Build: func() {
			ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
				sl := ui.Slider(c, &fontSize, float64(design.MarkdownFontSizeMin), float64(design.MarkdownFontSizeMax)).
					Step(1).Label("Markdown 正文字号")
				if sl.Changed() {
					h.SettingsSetMarkdownFontSize(float32(fontSize))
				}
				ui.Textf(c, "%.0f", fontSize).FontSize(design.FontCaption).
					TextColor(t.TextMuted).Width(28)
			})
		},
	})

	lineHeight := float64(design.MarkdownLineHeight(style))
	widget.FormGrid(c, widget.FormField{
		Label: "正文行高", Span: 6, Input: true,
		Build: func() {
			ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
				sl := ui.Slider(c, &lineHeight, float64(design.MarkdownLineHeightMin), float64(design.MarkdownLineHeightMax)).
					Step(0.05).Label("Markdown 正文行高")
				if sl.Changed() {
					h.SettingsSetMarkdownLineHeight(float32(lineHeight))
				}
				ui.Textf(c, "%.2f", lineHeight).FontSize(design.FontCaption).
					TextColor(t.TextMuted).Width(34)
			})
		},
	})

	widget.FormGrid(c, widget.FormField{
		Label: "代码高亮", Span: 4, Input: true,
		Build: func() {
			value := settingsstate.MarkdownCodeThemeLabel(style.CodeTheme)
			if ui.Select(c, &value, markdownCodeOptions).Label("代码高亮").FillWidth().Changed() {
				h.SettingsSetMarkdownCodeTheme(value)
			}
		},
	})

	if st.MarkdownCustom {
		ui.Row(c).Children(func() {
			if h.SettingsButton(c, Button{
				Icon: undoIcon, Text: "恢复默认风格", Label: "恢复默认 Markdown 风格",
				Meaning: "Markdown 预览恢复 Graphite 默认风格，并清空链接色、字号、行高与代码高亮覆盖",
			}).Clicked() {
				h.SettingsResetMarkdown()
			}
			ui.Spacer(c)
		})
	}
}
