// 文件：internal/ui/pages/settings/background_image.go
// 功能：「窗口背景」的图片模式：拖放区、选择 / 清除、填充方式与图片暗化。
// 作者：Portal
// 日期：2026-11-16

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// backgroundImageFields 构建图片模式：选择 / 清除、填充方式与暗化滑杆。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func backgroundImageFields(c *ui.Context, h Host, st Status) {
	t := c.Theme()
	bg := st.Background
	switch {
	case st.BackgroundMissing:
		ui.Text(c, "背景图片文件缺失，已暂时回退默认背景，请重新选择。").FontSize(design.FontSmall).
			TextColor(t.Warning)
	case !bg.HasImage:
		ui.Text(c, "尚未选择背景图片。").FontSize(design.FontSmall).TextColor(t.TextMuted)
	default:
		ui.Text(c, "已选择本地图片。").FontSize(design.FontSmall).TextColor(t.TextMuted)
	}

	backgroundImageDropZone(c, h)

	ui.Row(c).Gap(design.SpaceSM).Children(func() {
		if h.SettingsButton(c, Button{
			Icon: folderOpenIcon, Text: "选择图片…", Label: "选择背景图片",
			Meaning: "从本地选择一张图片作为窗口背景",
		}).Clicked() {
			h.SettingsPickBackgroundImage()
		}
		if bg.HasImage {
			if h.SettingsButton(c, Button{
				Icon: eraserIcon, Text: "清除", Label: "清除背景图片",
				Meaning: "删除已保存的背景图片并回退默认背景",
			}).Clicked() {
				h.SettingsClearBackgroundImage()
			}
		}
	})

	fitLabel := settingsstate.BackgroundFitLabel(bg.ImageFit)
	dim := float64(bg.Dim * 100)
	widget.FormGrid(c,
		widget.FormField{
			Label: "填充方式", Span: 6, Input: true,
			Build: func() {
				if ui.Select(c, &fitLabel, settingsstate.BackgroundFitOptions()).
					Label("填充方式").FillWidth().Changed() {
					next := bg
					next.ImageFit = settingsstate.BackgroundFitOfLabel(fitLabel)
					h.SettingsApplyBackground(next)
				}
			},
		},
		widget.FormField{
			Label: "图片暗化", Span: 6, Input: true,
			Build: func() {
				ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
					sl := ui.Slider(c, &dim, 0, 60).Label("图片暗化")
					if sl.Changed() {
						next := bg
						next.Dim = float32(dim / 100)
						h.SettingsApplyBackground(next)
					}
					ui.Textf(c, "%.0f%%", dim).FontSize(design.FontCaption).
						TextColor(t.TextMuted).Width(40)
				})
			},
		})
}

// backgroundImageDropZone 构建图片拖放区：支持从文件管理器拖入，也可点击选择。
// 拖拽悬停时边框与文案高亮，提示松开即可应用。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力。
func backgroundImageDropZone(c *ui.Context, h Host) {
	t := c.Theme()
	zone := ui.Column(c).FillWidth().Height(88).Justify(ui.Center).AlignItems(ui.Center).
		Gap(design.SpaceXS).Radius(design.RadiusMD).Clip().
		Focusable().Role(ui.RoleButton).Label("拖入或选择背景图片")
	over := zone.FileDragOver()
	zone.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, design.CardSurface(t), 0)
		border, width := t.Border, float32(1)
		if over {
			border, width = t.Accent, 2
		}
		p.StrokeDashed(r, border, design.RadiusMD, width)
	})
	zone.Children(func() {
		title, hint, color := "将图片拖到这里", "或点击从本地选择", t.TextMuted
		if over {
			title, color = "松开鼠标即可设为背景", t.Accent
		}
		ui.Text(c, title).FontSize(design.FontSmall).TextColor(color)
		ui.Text(c, hint).FontSize(design.FontCaption).TextColor(t.TextMuted)
	})
	if zone.Clicked() {
		h.SettingsPickBackgroundImage()
	}
	if files := zone.DroppedFiles(); len(files) > 0 {
		h.SettingsDropBackgroundImage(files[0])
	}
}
