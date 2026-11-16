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
	backgroundHistoryRow(c, h, st)
}

// backgroundHistoryRow 构建「最近使用」：横向排列可点击的历史背景缩略图。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func backgroundHistoryRow(c *ui.Context, h Host, st Status) {
	if len(st.BackgroundHistory) == 0 {
		return
	}
	t := c.Theme()
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "最近使用").FontSize(design.FontSmall).TextColor(t.TextMuted)
		ui.Spacer(c)
		if h.SettingsButton(c, Button{
			Icon: undoIcon, Text: "清空", Label: "清空背景历史",
			Meaning: "清空最近使用的背景记录",
		}).Clicked() {
			h.SettingsClearBackgroundHistory()
		}
	})
	ui.Row(c).Wrap().GapX(design.SpaceSM).GapY(design.SpaceSM).Children(func() {
		for i, item := range st.BackgroundHistory {
			backgroundHistoryChip(c, h, st, i, item)
		}
	})
}

// backgroundHistoryChip 构建单条历史背景：缩略图 + 名称，点击即回选。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照；
//   - index：历史下标；
//   - item：历史项。
func backgroundHistoryChip(c *ui.Context, h Host, st Status, index int, item BackgroundHistoryItem) {
	t := c.Theme()
	selected := settingsstate.BackgroundHistoryKey(st.Background) ==
		settingsstate.BackgroundHistoryKey(item.Background)
	label := item.Label
	labelColor := t.TextMuted
	if item.Missing {
		label = item.Label + "（缺失）"
		labelColor = t.Warning
	}
	ui.Column(c).Gap(design.SpaceXS).AlignItems(ui.Center).Children(func() {
		card := ui.Box(c).Width(78).Height(46).Radius(design.RadiusMD).Clip().
			Focusable().Role(ui.RoleButton).Label("历史背景 " + item.Label).
			Draw(func(p *ui.Painter, r ui.Rect) {
				if !drawHistoryPreview(p, r, item, t) {
					p.Fill(r, design.CardSurface(t), 0)
				}
				if selected {
					p.Stroke(r, t.Accent, design.RadiusMD, 2)
				}
			})
		if card.Clicked() {
			h.SettingsApplyBackgroundHistory(index)
		}
		ui.Text(c, label).FontSize(design.FontCaption).TextColor(labelColor)
	})
}

// drawHistoryPreview 绘制历史缩略图；图片缺失时返回 false，由调用方铺底色。
//
// 参数：
//   - p：绘制器；
//   - r：缩略图区域；
//   - item：历史项；
//   - t：当前主题。
//
// 返回：是否成功绘制了背景内容。
func drawHistoryPreview(p *ui.Painter, r ui.Rect, item BackgroundHistoryItem, t *ui.Theme) bool {
	bg := item.Background
	switch bg.Mode {
	case design.BackdropPreset:
		from, to := item.Preset.LightFrom, item.Preset.LightTo
		if t.Dark {
			from, to = item.Preset.DarkFrom, item.Preset.DarkTo
		}
		p.FillGradient(r, ui.LinearGradient{From: from, To: to, Angle: 135, Oklab: true}, 0)
	case design.BackdropSolid:
		color, ok := design.ParseHexColor(bg.Color)
		if !ok {
			return false
		}
		p.Fill(r, color, 0)
	case design.BackdropGradient:
		from, okFrom := design.ParseHexColor(bg.Color)
		to, okTo := design.ParseHexColor(bg.Color2)
		if !okFrom || !okTo {
			return false
		}
		p.FillGradient(r, ui.LinearGradient{From: from, To: to, Angle: bg.Angle, Oklab: true}, 0)
	case design.BackdropImage:
		if item.Image == nil {
			return false
		}
		p.Image(item.Image, r, ui.Cover)
	default:
		return false
	}
	return true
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

// backgroundColorFields 构建纯色 / 渐变的颜色选择器。
// 取色器自带透明度，但背景透明度统一由「背景不透明度」控制，取色器里的透明度不生效。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照；
//   - gradient：是否同时编辑渐变结束色。
func backgroundColorFields(c *ui.Context, h Host, st Status, gradient bool) {
	bg := st.Background
	from := previewColor(bg.Color)
	if !gradient {
		colorField(c, h, bg, "背景色", false)
		return
	}
	gradientPreview(c, from, previewColor(bg.Color2), bg.Angle)
	colorField(c, h, bg, "起始色", false)
	colorField(c, h, bg, "结束色", true)
}

// colorField 构建单个颜色选择器；改动后立即应用并落盘。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - bg：当前背景设置；
//   - label：字段名与无障碍名；
//   - second：是否编辑渐变结束色。
func colorField(c *ui.Context, h Host, bg domain.Background, label string, second bool) {
	value := bg.Color
	if second {
		value = bg.Color2
	}
	color := previewColor(value)
	ui.Text(c, label).FontSize(design.FontSmall).TextColor(c.Theme().TextMuted)
	picker := ui.ColorPicker(c, &color).Label(label)
	if picker.Changed() {
		next := bg
		if second {
			next.Color2 = design.FormatHex(color)
		} else {
			next.Color = design.FormatHex(color)
		}
		h.SettingsApplyBackground(next)
	}
	ui.Text(c, "取色器中的透明度不生效，请用下方「背景不透明度」调节。").
		FontSize(design.FontCaption).TextColor(c.Theme().TextMuted)
}

// gradientPreview 按当前两端色与角度绘制渐变预览条。
//
// 参数：
//   - c：绘制上下文；
//   - from、to：渐变两端色；
//   - angle：渐变角度。
func gradientPreview(c *ui.Context, from, to ui.Color, angle float32) {
	ui.Text(c, "预览").FontSize(design.FontSmall).TextColor(c.Theme().TextMuted)
	ui.Box(c).FillWidth().Height(64).Radius(design.RadiusMD).Clip().
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(r, ui.LinearGradient{From: from, To: to, Angle: angle, Oklab: true}, design.RadiusMD)
			p.Stroke(r, c.Theme().Border, design.RadiusMD, 1)
		})
}

// previewColor 把颜色文本转成预览色；非法时用透明色，避免 panic。
func previewColor(value string) ui.Color {
	if color, ok := design.ParseHexColor(value); ok {
		return color
	}
	return ui.Transparent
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

// backgroundOpacityField 构建背景不透明度滑杆（0%~100%，0% 为完全透明）。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func backgroundOpacityField(c *ui.Context, h Host, st Status) {
	bg := st.Background
	opacity := float64(settingsstate.BackgroundOpacity(bg) * 100)
	widget.FormGrid(c, widget.FormField{
		Label: "背景不透明度", Span: 6, Input: true,
		Build: func() {
			ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
				sl := ui.Slider(c, &opacity, 0, 100).Label("背景不透明度")
				if sl.Changed() {
					next := bg
					next.Opacity = settingsstate.Float32Ptr(float32(opacity / 100))
					h.SettingsApplyBackground(next)
				}
				ui.Textf(c, "%.0f%%", opacity).FontSize(design.FontCaption).
					TextColor(c.Theme().TextMuted).Width(40)
			})
			ui.Text(c, "0% 时背景完全透明，只保留主题底色。").FontSize(design.FontCaption).
				TextColor(c.Theme().TextMuted)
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
			ui.Text(c, "0% 时内容区完全透明，背景会完整透出；调低也可能影响文字可读性。").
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
