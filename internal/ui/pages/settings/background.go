// 文件：internal/ui/pages/settings/background.go
// 功能：设置页「窗口背景」小节的控件：背景类型、内置预设色块、纯色 / 渐变、
//       本地图片、背景不透明度、图片暗化与内容区不透明度。
// 作者：Portal
// 日期：2026-11-16

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// backgroundSettingBody 构建「通用设置 · 窗口背景」的全部控件。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func backgroundSettingBody(c *ui.Context, h Host, st Status) {
	bg := st.Background
	modeLabel := settingsstate.BackgroundModeLabel(bg.Mode)
	widget.FormGrid(c, widget.FormField{
		Label: "背景类型", Span: 5, Input: true,
		Build: func() {
			if ui.Select(c, &modeLabel, settingsstate.BackgroundModeOptions()).
				Label("背景类型").FillWidth().Changed() {
				next := bg
				next.Mode = settingsstate.BackgroundModeOfLabel(modeLabel)
				if next.Mode == design.BackdropSolid || next.Mode == design.BackdropGradient {
					// 切换模式时把颜色草稿对齐到当前设置，避免残留上一次的非法输入。
					form := h.SettingsForm()
					form.BackgroundColorDraft = next.Color
					form.BackgroundColor2Draft = next.Color2
				}
				h.SettingsApplyBackground(next)
			}
		},
	})

	switch bg.Mode {
	case design.BackdropPreset:
		backgroundPresetRow(c, h, st)
	case design.BackdropSolid:
		backgroundColorFields(c, h, st, false)
	case design.BackdropGradient:
		backgroundColorFields(c, h, st, true)
		backgroundAngleField(c, h, st)
	case design.BackdropImage:
		backgroundImageFields(c, h, st)
	}

	backgroundOpacityField(c, h, st)
	backgroundContentOpacityField(c, h, st)
}

// backgroundPresetRow 构建内置预设色块：每块是一张渐变预览，选中的加一圈强调描边。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func backgroundPresetRow(c *ui.Context, h Host, st Status) {
	t := c.Theme()
	bg := st.Background
	ui.Row(c).Gap(design.SpaceSM).Children(func() {
		for _, p := range st.BackgroundPresets {
			preset := p
			selected := preset.ID == bg.Preset
			ui.Column(c).Gap(design.SpaceXS).AlignItems(ui.Center).Children(func() {
				card := ui.Box(c).Width(78).Height(46).Radius(design.RadiusMD).
					Focusable().Role(ui.RoleButton).Label("背景预设 " + preset.Label).
					Draw(func(pn *ui.Painter, r ui.Rect) {
						from, to := preset.Light[0], preset.Light[1]
						if t.Dark {
							from, to = preset.Dark[0], preset.Dark[1]
						}
						pn.FillGradient(r, ui.LinearGradient{
							From: from, To: to, Angle: 135, Oklab: true,
						}, design.RadiusMD)
						if selected {
							pn.Stroke(r, t.Accent, design.RadiusMD, 2)
						}
					})
				if card.Clicked() {
					next := bg
					next.Mode = design.BackdropPreset
					next.Preset = preset.ID
					h.SettingsApplyBackground(next)
				}
				ui.Text(c, preset.Label).FontSize(design.FontCaption).TextColor(t.TextMuted)
			})
		}
	})
}

// backgroundColorFields 构建纯色 / 渐变的颜色输入：十六进制文本 + 色块预览。
// 只有两个颜色都合法时才应用，避免输入中途把背景刷成默认色。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照；
//   - gradient：是否同时编辑渐变结束色。
func backgroundColorFields(c *ui.Context, h Host, st Status, gradient bool) {
	bg := st.Background
	form := h.SettingsForm()
	if form.BackgroundColorDraft == "" {
		form.BackgroundColorDraft = bg.Color
	}
	if gradient && form.BackgroundColor2Draft == "" {
		form.BackgroundColor2Draft = bg.Color2
	}

	fields := []widget.FormField{{
		Label: colorFieldLabel(gradient, false), Span: 5, Input: true,
		Build: func() {
			if colorInput(c, &form.BackgroundColorDraft, colorFieldLabel(gradient, false)).Changed() {
				applyBackgroundColors(h, bg, form.BackgroundColorDraft, form.BackgroundColor2Draft, gradient)
			}
		},
	}}
	if gradient {
		fields = append(fields, widget.FormField{
			Label: colorFieldLabel(true, true), Span: 5, Input: true,
			Build: func() {
				if colorInput(c, &form.BackgroundColor2Draft, colorFieldLabel(true, true)).Changed() {
					applyBackgroundColors(h, bg, form.BackgroundColorDraft, form.BackgroundColor2Draft, true)
				}
			},
		})
	}
	widget.FormGrid(c, fields...)
}

// colorInput 构建一行「色块预览 + 十六进制输入框」。
//
// 参数：
//   - c：绘制上下文；
//   - value：输入草稿的指针；
//   - label：字段名与无障碍名。
//
// 返回：可链式判断改动的文本输入元素。
func colorInput(c *ui.Context, value *string, label string) *ui.Element {
	var input *ui.Element
	ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Width(22).Height(22).Shrink(0).Radius(design.RadiusMD).
			Background(previewColor(*value)).Draw(func(pn *ui.Painter, r ui.Rect) {
			pn.Stroke(r, c.Theme().Border, design.RadiusMD, 1)
		})
		input = ui.TextInput(c, value).Placeholder("#RRGGBB").Label(label).FillWidth()
	})
	return input
}

// previewColor 把颜色文本转成预览色；非法时用透明色，避免 panic。
func previewColor(value string) ui.Color {
	if color, ok := design.ParseHexColor(value); ok {
		return color
	}
	return ui.Transparent
}

// colorFieldLabel 返回颜色字段的标签。
func colorFieldLabel(gradient, second bool) string {
	if !gradient {
		return "背景色"
	}
	if second {
		return "结束色"
	}
	return "起始色"
}

// applyBackgroundColors 在颜色合法时应用新的纯色 / 渐变设置。
//
// 参数：
//   - h：宿主能力；
//   - bg：当前设置；
//   - from、to：输入草稿；
//   - gradient：是否需要校验结束色。
func applyBackgroundColors(h Host, bg domain.Background, from, to string, gradient bool) {
	if _, ok := design.ParseHexColor(from); !ok {
		return
	}
	next := bg
	next.Color = from
	if gradient {
		if _, ok := design.ParseHexColor(to); !ok {
			return
		}
		next.Color2 = to
	}
	h.SettingsApplyBackground(next)
}

// backgroundAngleField 构建渐变角度滑杆（15° 步进）。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func backgroundAngleField(c *ui.Context, h Host, st Status) {
	bg := st.Background
	angle := float64(bg.Angle)
	widget.FormGrid(c, widget.FormField{
		Label: "渐变角度", Span: 6, Input: true,
		Build: func() {
			ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
				sl := ui.StepSlider(c, &angle, 15, 360, 15).Label("渐变角度")
				if sl.Changed() {
					next := bg
					next.Angle = float32(angle)
					h.SettingsApplyBackground(next)
				}
				ui.Textf(c, "%.0f°", angle).FontSize(design.FontCaption).
					TextColor(c.Theme().TextMuted).Width(40)
			})
		},
	})
}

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

	ui.Row(c).Gap(design.SpaceSM).Children(func() {
		if h.SettingsButton(c, Button{
			Icon: folderOpenIcon, Text: "选择图片…", Label: "选择背景图片",
			Meaning: "从本地选择一张图片作为窗口背景",
		}).Clicked() {
			h.SettingsPickBackgroundImage()
		}
		if bg.HasImage {
			if h.SettingsButton(c, Button{
				Icon: closeIcon, Text: "清除", Label: "清除背景图片",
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
			Label: "填充方式", Span: 5, Input: true,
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
			Label: "图片暗化", Span: 5, Input: true,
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

// backgroundOpacityField 构建背景不透明度滑杆（20%~100%）。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func backgroundOpacityField(c *ui.Context, h Host, st Status) {
	bg := st.Background
	opacity := float64(bg.Opacity * 100)
	widget.FormGrid(c, widget.FormField{
		Label: "背景不透明度", Span: 6, Input: true,
		Build: func() {
			ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
				sl := ui.Slider(c, &opacity, 20, 100).Label("背景不透明度")
				if sl.Changed() {
					next := bg
					next.Opacity = float32(opacity / 100)
					h.SettingsApplyBackground(next)
				}
				ui.Textf(c, "%.0f%%", opacity).FontSize(design.FontCaption).
					TextColor(c.Theme().TextMuted).Width(40)
			})
		},
	})
}

// backgroundContentOpacityField 构建内容区不透明度滑杆（60%~100%）。
// 未设置时显示当前主题的默认值；调低会让背景透到正文下面。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func backgroundContentOpacityField(c *ui.Context, h Host, st Status) {
	t := c.Theme()
	bg := st.Background
	value := bg.ContentOpacity
	if value == 0 {
		value = defaultContentOpacity(t.Dark)
	}
	percent := float64(value * 100)
	widget.FormGrid(c, widget.FormField{
		Label: "内容区不透明度", Span: 6, Input: true,
		Build: func() {
			ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
				sl := ui.Slider(c, &percent, 60, 100).Label("内容区不透明度")
				if sl.Changed() {
					next := bg
					next.ContentOpacity = float32(percent / 100)
					h.SettingsApplyBackground(next)
				}
				ui.Textf(c, "%.0f%%", percent).FontSize(design.FontCaption).
					TextColor(t.TextMuted).Width(40)
			})
			ui.Text(c, "调低后背景会透到正文下面，可能影响文字可读性。").FontSize(design.FontCaption).
				TextColor(t.TextMuted)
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
