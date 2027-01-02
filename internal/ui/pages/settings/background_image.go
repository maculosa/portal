// 文件：internal/ui/pages/settings/background_image.go
// 功能：「窗口背景」的图片模式：空态拖放区、已选图片预览与更换 / 清除、
//       缺失提示，以及填充方式与图片暗化两个字段。
// 作者：Portal
// 日期：2026-11-16

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// backgroundImageFields 构建图片模式的三种状态：
//   - 空态：只有拖放区（点击或拖入都进入选图）；
//   - 缺失：警告行（含「清除」）+ 拖放区，不显示填充与暗化字段；
//   - 已选：当前图预览 + 更换 / 清除，以及成对的填充方式与图片暗化。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func backgroundImageFields(c *ui.Context, h Host, st Status) {
	bg := st.Background
	if st.BackgroundMissing {
		backgroundImageMissing(c, h)
		backgroundImageDropZone(c, h)
		return
	}
	if !bg.HasImage {
		backgroundImageDropZone(c, h)
		return
	}
	backgroundImageChosen(c, h, st)

	fitLabel := settingsstate.BackgroundFitLabel(bg.ImageFit)
	dim := float64(bg.Dim * 100)
	fieldRow(c,
		func() ui.Element {
			return fieldBlock(c, fieldOpts{Label: "填充方式"}, func() {
				if ui.Select(c, &fitLabel, settingsstate.BackgroundFitOptions()).
					Label("填充方式").FillWidth().MinHeight(appearanceControlH).Changed() {
					next := bg
					next.ImageFit = settingsstate.BackgroundFitOfLabel(fitLabel)
					h.SettingsApplyBackground(next)
				}
			})
		},
		func() ui.Element {
			return fieldBlock(c, fieldOpts{Label: "图片暗化", Hint: "压暗图片，让正文更清楚。"}, func() {
				sliderWithValue(c, sliderSpec{
					Label: "图片暗化", Value: &dim, Lo: 0, Hi: 60,
					Format: "%.0f%%", Width: appearanceValueDim,
					Changed: func() {
						next := bg
						next.Dim = float32(dim / 100)
						h.SettingsApplyBackground(next)
					},
				})
			})
		},
	)
}

// backgroundImageMissing 构建图片文件缺失时的提示行：警告说明 + 行尾「清除」。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力。
func backgroundImageMissing(c *ui.Context, h Host) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
		ui.Text(c, "背景图片文件缺失，已暂时回退默认背景，请重新选择。").
			FontSize(design.FontSmall).TextColor(t.Warning).Grow(1).MinWidth(0)
		if cardAction(c, "清除", "清除背景图片", eraserIcon, false) {
			h.SettingsClearBackgroundImage()
		}
	})
}

// backgroundImageChosen 构建已选图片的行：左侧是当前图预览（可拖入替换），
// 右侧是状态说明与「更换图片… / 清除」两个行内动作。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func backgroundImageChosen(c *ui.Context, h Host, st Status) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceMD).Children(func() {
		backgroundImageThumb(c, h, st)
		ui.Column(c).Gap(design.SpaceXS).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, "已选择本地图片").FontSize(design.FontBody).FontWeight(500).TextColor(t.Text)
			ui.Row(c).Gap(design.SpaceXS).AlignItems(ui.Center).Children(func() {
				if cardAction(c, "更换图片…", "更换背景图片", folderOpenIcon, false) {
					h.SettingsPickBackgroundImage()
				}
				if cardAction(c, "清除", "清除背景图片", eraserIcon, false) {
					h.SettingsClearBackgroundImage()
				}
			})
		})
	})
}

// backgroundImageThumb 构建当前背景图片的预览缩略图：可拖入替换，点击重新选择；
// 拖拽悬停时边框换成强调色。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func backgroundImageThumb(c *ui.Context, h Host, st Status) {
	t := c.Theme()
	thumb := ui.Box(c).Key("background-image-thumb").Size(appearanceImageW, appearanceImageH).
		Shrink(0).Radius(design.RadiusMD).Clip().
		Focusable().Role(ui.RoleButton).Label("当前背景图片，可拖入替换")
	over := thumb.FileDragOver()
	thumb.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, design.TrackColor(t), design.RadiusMD)
		widget.PaintBackdropPreview(p, r, widget.Backdrop{
			Mode: design.BackdropImage, Image: st.BackgroundImage, Fit: ui.Cover, Dim: st.Background.Dim,
		}, t)
		border, width := t.Border, float32(1)
		if over {
			border, width = t.Accent, 2
		}
		p.Stroke(r, border, design.RadiusMD, width)
	})
	widget.FocusRing(thumb, design.RadiusMD)
	if thumb.Clicked() {
		h.SettingsPickBackgroundImage()
	}
	if files := thumb.DroppedFiles(); len(files) > 0 {
		h.SettingsDropBackgroundImage(files[0])
	}
}

// backgroundImageDropZone 构建图片拖放区：支持从文件管理器拖入，也可点击选择。
// 拖拽悬停时边框、底色与文案高亮，提示松开即可应用。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力。
func backgroundImageDropZone(c *ui.Context, h Host) {
	t := c.Theme()
	zone := ui.Column(c).FillWidth().MaxWidth(appearanceFieldMax).Height(appearanceDropH).
		Justify(ui.Center).AlignItems(ui.Center).Gap(design.SpaceXS).
		Radius(design.RadiusLG).Clip().
		Focusable().Role(ui.RoleButton).Label("拖入或选择背景图片")
	over := zone.FileDragOver()
	zone.Draw(func(p *ui.Painter, r ui.Rect) {
		fill, border, width := design.TrackColor(t), t.Border, float32(1)
		switch {
		case over:
			fill, border, width = t.Accent.Alpha(0.06), t.Accent, 2
		case zone.Hovered():
			border = t.Border.Mix(t.Text, 0.35)
		}
		p.Fill(r, fill, design.RadiusLG)
		p.StrokeDashed(r, border, design.RadiusLG, width)
	})
	zone.Children(func() {
		title, hint, titleColor, hintColor := "将图片拖到这里", "或点击从本地选择", t.Text, t.TextMuted
		if over {
			title, hint, titleColor, hintColor = "松开鼠标即可设为背景", "或点击从本地选择", t.Accent, t.Accent
		}
		ui.Text(c, title).FontSize(design.FontSmall).TextColor(titleColor)
		ui.Text(c, hint).FontSize(design.FontCaption).TextColor(hintColor)
	})
	widget.FocusRing(zone, design.RadiusLG)
	if zone.Clicked() {
		h.SettingsPickBackgroundImage()
	}
	if files := zone.DroppedFiles(); len(files) > 0 {
		h.SettingsDropBackgroundImage(files[0])
	}
}
