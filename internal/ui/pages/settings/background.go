// 文件：internal/ui/pages/settings/background.go
// 功能：设置页「窗口背景」小节的控件：背景类型、内置预设色块、纯色 / 渐变、
//       本地图片、背景不透明度、图片暗化与内容区不透明度。
// 作者：Portal
// 日期：2026-11-16

package settings

import (
	"math"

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
	if st.BackgroundCrop != nil {
		backgroundCropEditor(c, h, st)
		return
	}
	modeLabel := settingsstate.BackgroundModeLabel(bg.Mode)
	widget.FormGrid(c, widget.FormField{
		Label: "背景类型", Span: 5, Input: true,
		Build: func() {
			if ui.Select(c, &modeLabel, settingsstate.BackgroundModeOptions()).
				Label("背景类型").FillWidth().Changed() {
				next := bg
				if modeLabel == settingsstate.BackgroundColorLabel {
					// 「颜色」是合并类型：保留用户已选的纯色 / 渐变样式。
					if bg.Mode != design.BackdropSolid && bg.Mode != design.BackdropGradient {
						next.Mode = design.BackdropSolid
					}
				} else {
					next.Mode = settingsstate.BackgroundModeOfLabel(modeLabel)
				}
				h.SettingsApplyBackground(next)
			}
		},
	})

	switch bg.Mode {
	case design.BackdropPreset:
		backgroundPresetRow(c, h, st)
	case design.BackdropSolid, design.BackdropGradient:
		backgroundColorMode(c, h, st)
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

// backgroundColorMode 构建合并后的「颜色」类型：先切换纯色 / 渐变，再编辑颜色。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func backgroundColorMode(c *ui.Context, h Host, st Status) {
	bg := st.Background
	selected := 0
	if bg.Mode == design.BackdropGradient {
		selected = 1
	}
	widget.FormGrid(c, widget.FormField{
		Label: "颜色样式", Span: 5, Input: true,
		Build: func() {
			if ui.Segmented(c, &selected, "纯色", "渐变").Label("颜色样式").Changed() {
				next := bg
				if selected == 1 {
					next.Mode = design.BackdropGradient
				} else {
					next.Mode = design.BackdropSolid
				}
				h.SettingsApplyBackground(next)
			}
		},
	})
	if bg.Mode == design.BackdropGradient {
		backgroundColorFields(c, h, st, true)
		backgroundAngleField(c, h, st)
		return
	}
	backgroundColorFields(c, h, st, false)
}

// backgroundColorFields 构建纯色 / 渐变的颜色编辑：可拖拽的渐变预览、
// 不带宽度的颜色面板与中文命名色板。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照；
//   - gradient：是否同时编辑渐变结束色。
func backgroundColorFields(c *ui.Context, h Host, st Status, gradient bool) {
	bg := st.Background
	if !gradient {
		colorEditor(c, h, bg, "背景色", false)
		return
	}
	gradientStopPreview(c, h, st)
	colorEditor(c, h, bg, "起始色", false)
	colorEditor(c, h, bg, "结束色", true)
}

// gradientStopPreview 构建可交互的渐变预览：拖动圆点调整起止位置，
// 点击空白处把当前选中的一端移到点击位置。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func gradientStopPreview(c *ui.Context, h Host, st Status) {
	t := c.Theme()
	form := h.SettingsForm()
	bg := st.Background
	start, end := settingsstate.GradientRange(bg)
	from, to := previewColor(bg.Color), previewColor(bg.Color2)
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "预览（拖动圆点调整位置）").FontSize(design.FontSmall).TextColor(t.TextMuted)
		ui.Spacer(c)
		ui.Textf(c, "起始 %.0f%% · 结束 %.0f%%", start*100, end*100).
			FontSize(design.FontCaption).TextColor(t.TextMuted)
	})

	var w, hgt float32
	box := ui.Box(c).FillWidth().Height(84).Radius(design.RadiusMD).Clip().Cursor(ui.CursorCrosshair)
	box.HandleInput(func(ev ui.InputEvent) bool {
		if w <= 0 || hgt <= 0 {
			return false
		}
		a, b := gradientLine(w, hgt, bg.Angle)
		switch ev.Kind {
		case ui.InputPointerDown:
			if idx := nearestStop(a, b, ev.X, ev.Y, start, end); idx >= 0 {
				form.GradientStop = idx
				form.GradientDrag = idx + 1
				return true
			}
			form.GradientDrag = form.GradientStop + 1
			applyGradientStop(h, bg, form.GradientStop, projectOnLine(ev.X, ev.Y, a, b))
			return true
		case ui.InputPointerUp:
			form.GradientDrag = 0
			return true
		case ui.InputPointerMove:
			if form.GradientDrag == 0 {
				return false
			}
			applyGradientStop(h, bg, form.GradientDrag-1, projectOnLine(ev.X, ev.Y, a, b))
			return true
		default:
			return false
		}
	})
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		w, hgt = r.W, r.H
		p.FillGradient(r, ui.LinearGradient{
			From: from, To: to, Angle: bg.Angle, Start: start, End: end, Oklab: true,
		}, design.RadiusMD)
		p.Stroke(r, t.Border, design.RadiusMD, 1)
		a, b := gradientLineOn(r, bg.Angle)
		for i, stop := range []float32{start, end} {
			x := a.X + (b.X-a.X)*stop
			y := a.Y + (b.Y-a.Y)*stop
			handle := ui.Rect{X: x - 8, Y: y - 8, W: 16, H: 16}
			fill := from
			if i == 1 {
				fill = to
			}
			p.Fill(handle, fill, 8)
			width := float32(2)
			if form.GradientStop == i {
				width = 3
			}
			p.Stroke(handle, ui.RGB(255, 255, 255), 8, width)
		}
	})
	ui.Text(c, "圆点对应起始色与结束色；点击圆点可在下方编辑该颜色。").
		FontSize(design.FontCaption).TextColor(t.TextMuted)
}

// applyGradientStop 把渐变某一端移动到 0~1 的位置，并保证起始在结束之前。
//
// 参数：
//   - h：宿主能力；
//   - bg：当前背景；
//   - idx：0 起始，1 结束；
//   - pos：沿渐变方向的位置。
func applyGradientStop(h Host, bg domain.Background, idx int, pos float32) {
	start, end := settingsstate.GradientRange(bg)
	next := bg
	if idx == 0 {
		next.GradientStart = min(max(pos, 0), end-0.05)
	} else {
		next.GradientEnd = min(max(pos, start+0.05), 1)
	}
	h.SettingsApplyBackground(next)
}

// colorEditor 构建单个颜色的编辑面板：饱和度/明度方块、色相滑杆、
// 十六进制输入与中文命名色板；不提供透明度，透明度统一由背景不透明度控制。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - bg：当前背景设置；
//   - label：字段名与无障碍名；
//   - second：是否编辑渐变结束色。
func colorEditor(c *ui.Context, h Host, bg domain.Background, label string, second bool) {
	t := c.Theme()
	form := h.SettingsForm()
	value := bg.Color
	stop := 1
	if second {
		value = bg.Color2
		stop = 2
	}
	color := previewColor(value)
	hue, sat, val := design.RGBToHSV(color)

	ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(20, 20).Shrink(0).Radius(design.RadiusSM).
			Background(color).Border(1, t.Border)
		ui.Text(c, label).FontSize(design.FontSmall).TextColor(t.TextMuted)
		ui.Text(c, design.FormatHex(color)).FontSize(design.FontCaption).TextColor(t.TextMuted)
	})

	var w, hgt float32
	square := ui.Box(c).FillWidth().Height(120).Radius(design.RadiusMD).Clip().
		Cursor(ui.CursorCrosshair).Label(label + " 饱和度和明度")
	square.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			form.ColorDrag = stop
		case ui.InputPointerUp:
			form.ColorDrag = 0
			return true
		case ui.InputPointerMove:
			if form.ColorDrag != stop {
				return false
			}
		default:
			return false
		}
		if w <= 0 || hgt <= 0 {
			return false
		}
		ns := clampUnit(ev.X / w)
		nv := 1 - clampUnit(ev.Y/hgt)
		applyColor(h, bg, second, design.HSVColor(hue, ns, nv))
		return true
	})
	square.Draw(func(p *ui.Painter, r ui.Rect) {
		w, hgt = r.W, r.H
		p.FillGradient(r, ui.LinearGradient{
			From: ui.RGB(255, 255, 255), To: design.HSVColor(hue, 1, 1), Angle: 90,
		}, design.RadiusMD)
		p.FillGradient(r, ui.LinearGradient{
			From: ui.Transparent, To: ui.RGB(0, 0, 0), Angle: 180,
		}, design.RadiusMD)
		cx, cy := r.X+r.W*sat, r.Y+r.H*(1-val)
		p.Stroke(ui.Rect{X: cx - 7, Y: cy - 7, W: 14, H: 14}, ui.RGB(255, 255, 255), 7, 2)
		p.Stroke(ui.Rect{X: cx - 9, Y: cy - 9, W: 18, H: 18}, ui.RGBA(0, 0, 0, 0.35), 9, 1)
	})

	hueValue := float64(hue)
	if ui.Slider(c, &hueValue, 0, 360).Label(label + " 色相").Changed() {
		applyColor(h, bg, second, design.HSVColor(float32(hueValue), sat, val))
	}

	draft := &form.ColorHexDraft
	if second {
		draft = &form.Color2HexDraft
	}
	input := ui.TextInput(c, draft).Label(label + " 十六进制").Placeholder("#RRGGBB")
	if input.Changed() {
		if parsed, ok := design.ParseHexColor(*draft); ok {
			applyColor(h, bg, second, parsed)
		}
	}
	if !input.Focused() && *draft != design.FormatHex(color) {
		*draft = design.FormatHex(color)
	}

	ui.Text(c, "常用颜色").FontSize(design.FontCaption).TextColor(t.TextMuted)
	ui.Row(c).Wrap().GapX(design.SpaceSM).GapY(design.SpaceXS).Children(func() {
		for _, named := range design.NamedColors() {
			item := named
			chip := ui.Box(c).Radius(design.RadiusSM).Padding(design.SpaceXS).
				Focusable().Role(ui.RoleButton).Label("颜色 " + item.Name)
			chip.Draw(func(p *ui.Painter, r ui.Rect) {
				if chip.Hovered() {
					p.Fill(r, design.CardSurface(t), design.RadiusSM)
				}
			})
			chip.Children(func() {
				ui.Row(c).Gap(design.SpaceXS).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(14, 14).Shrink(0).Radius(7).Background(item.Color).
						Border(1, t.Border)
					ui.Text(c, item.Name).FontSize(design.FontCaption).TextColor(t.TextMuted)
				})
			})
			if chip.Clicked() {
				applyColor(h, bg, second, item.Color)
			}
		}
	})
}

// applyColor 把颜色写入纯色 / 渐变的起始色或结束色。
//
// 参数：
//   - h：宿主能力；
//   - bg：当前背景；
//   - second：是否写入结束色；
//   - color：新颜色。
func applyColor(h Host, bg domain.Background, second bool, color ui.Color) {
	next := bg
	if second {
		next.Color2 = design.FormatHex(color)
	} else {
		next.Color = design.FormatHex(color)
	}
	h.SettingsApplyBackground(next)
}

// linePoint 是渐变预览中使用的二维坐标点。
type linePoint struct {
	X, Y float32
}

// gradientLine 返回预览矩形内沿渐变方向穿过中心的两个端点（坐标为矩形内相对值）。
//
// 参数：
//   - w、hgt：矩形宽高；
//   - angle：渐变角度。
//
// 返回：起点与终点。
func gradientLine(w, hgt, angle float32) (linePoint, linePoint) {
	return gradientLineOn(ui.Rect{W: w, H: hgt}, angle)
}

// gradientLineOn 返回矩形内沿渐变方向穿过中心的两个端点。
//
// 参数：
//   - r：目标矩形；
//   - angle：渐变角度。
//
// 返回：起点与终点。
func gradientLineOn(r ui.Rect, angle float32) (linePoint, linePoint) {
	rad := float64(angle) * math.Pi / 180
	dx, dy := float32(math.Sin(rad)), float32(-math.Cos(rad))
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	tx, ty := float32(math.Inf(1)), float32(math.Inf(1))
	if dx != 0 {
		tx = (r.W / 2) / float32(math.Abs(float64(dx)))
	}
	if dy != 0 {
		ty = (r.H / 2) / float32(math.Abs(float64(dy)))
	}
	t := min(tx, ty)
	return linePoint{X: cx - dx*t, Y: cy - dy*t}, linePoint{X: cx + dx*t, Y: cy + dy*t}
}

// projectOnLine 把点投影到线段上，返回 0~1 的位置。
func projectOnLine(x, y float32, a, b linePoint) float32 {
	dx, dy := b.X-a.X, b.Y-a.Y
	denom := dx*dx + dy*dy
	if denom == 0 {
		return 0
	}
	return clampUnit(((x-a.X)*dx + (y-a.Y)*dy) / denom)
}

// nearestStop 返回距离指针最近且在 16 DIP 内的渐变端点下标，否则返回 -1。
func nearestStop(a, b linePoint, x, y, start, end float32) int {
	best, bestDist := -1, float32(16)
	for i, stop := range []float32{start, end} {
		px, py := a.X+(b.X-a.X)*stop, a.Y+(b.Y-a.Y)*stop
		dist := float32(math.Hypot(float64(x-px), float64(y-py)))
		if dist <= bestDist {
			best, bestDist = i, dist
		}
	}
	return best
}

// clampUnit 把数值限制在 0~1。
func clampUnit(v float32) float32 { return min(max(v, 0), 1) }

// previewColor 把颜色文本转成预览色；非法时用透明色，避免 panic。
func previewColor(value string) ui.Color {
	if color, ok := design.ParseHexColor(value); ok {
		return color
	}
	return ui.Transparent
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

// backgroundCropEditor 构建图片剪裁界面：预览中拖动取景框，四角可缩放。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func backgroundCropEditor(c *ui.Context, h Host, st Status) {
	t := c.Theme()
	form := h.SettingsForm()
	session := st.BackgroundCrop
	if form.CropSession != session.ID {
		form.CropSession = session.ID
		form.CropRect = [4]float32{0.05, 0.05, 0.9, 0.9}
		form.CropDrag = 0
	}
	imgW, imgH := session.Image.Size()

	ui.Text(c, "剪裁背景图片").FontSize(design.FontSmall).TextColor(t.Text)
	ui.Text(c, "拖动框内移动取景范围，拖动四角缩放。").
		FontSize(design.FontCaption).TextColor(t.TextMuted)

	var w, hgt float32
	view := ui.Box(c).FillWidth().Height(300).Radius(design.RadiusMD).Clip().
		Cursor(ui.CursorCrosshair).Label("背景图片剪裁预览")
	view.HandleInput(func(ev ui.InputEvent) bool {
		if w <= 0 || hgt <= 0 {
			return false
		}
		display := cropDisplayRect(ui.Rect{W: w, H: hgt}, imgW, imgH)
		if display.W <= 0 || display.H <= 0 {
			return false
		}
		rect := form.CropRect
		px := func(v float32) float32 { return display.X + v*display.W }
		py := func(v float32) float32 { return display.Y + v*display.H }
		switch ev.Kind {
		case ui.InputPointerDown:
			mode := cropHitTest(rect, px, py, ev.X, ev.Y)
			if mode == 0 {
				return false
			}
			form.CropDrag = mode
			form.CropStartX, form.CropStartY = ev.X, ev.Y
			form.CropStartRect = rect
			return true
		case ui.InputPointerUp:
			form.CropDrag = 0
			return true
		case ui.InputPointerMove:
			if form.CropDrag == 0 {
				return false
			}
			dx := (ev.X - form.CropStartX) / display.W
			dy := (ev.Y - form.CropStartY) / display.H
			form.CropRect = dragCropRect(form.CropStartRect, form.CropDrag, dx, dy)
			return true
		default:
			return false
		}
	})
	view.Draw(func(p *ui.Painter, r ui.Rect) {
		w, hgt = r.W, r.H
		p.Fill(r, t.Surface, design.RadiusMD)
		p.Image(&session.Image, r, ui.Contain)
		display := cropDisplayRect(r, imgW, imgH)
		rect := form.CropRect
		x0, y0 := display.X+rect[0]*display.W, display.Y+rect[1]*display.H
		x1, y1 := x0+rect[2]*display.W, y0+rect[3]*display.H
		mask := ui.RGBA(0, 0, 0, 0.45)
		p.Fill(ui.Rect{X: display.X, Y: display.Y, W: display.W, H: y0 - display.Y}, mask, 0)
		p.Fill(ui.Rect{X: display.X, Y: y1, W: display.W, H: display.Y + display.H - y1}, mask, 0)
		p.Fill(ui.Rect{X: display.X, Y: y0, W: x0 - display.X, H: y1 - y0}, mask, 0)
		p.Fill(ui.Rect{X: x1, Y: y0, W: display.X + display.W - x1, H: y1 - y0}, mask, 0)
		p.Stroke(ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}, t.Accent, 0, 2)
		for _, corner := range [][2]float32{{x0, y0}, {x1, y0}, {x0, y1}, {x1, y1}} {
			handle := ui.Rect{X: corner[0] - 5, Y: corner[1] - 5, W: 10, H: 10}
			p.Fill(handle, ui.RGB(255, 255, 255), 2)
			p.Stroke(handle, t.Accent, 2, 1)
		}
	})

	ui.Row(c).Gap(design.SpaceSM).Children(func() {
		if h.SettingsButton(c, Button{
			Icon: closeIcon, Text: "取消", Label: "取消剪裁",
			Meaning: "放弃本次图片剪裁",
		}).Clicked() {
			h.SettingsCancelBackgroundCrop()
		}
		if h.SettingsButton(c, Button{
			Icon: saveIcon, Text: "应用剪裁", Label: "应用剪裁", Primary: true,
			Meaning: "按取景框剪裁并设为背景",
		}).Clicked() {
			rect := form.CropRect
			h.SettingsApplyBackgroundCrop(rect[0], rect[1], rect[2], rect[3])
		}
	})
}

// cropDisplayRect 计算图片在预览区域内等比完整显示时的矩形。
func cropDisplayRect(r ui.Rect, imgW, imgH int) ui.Rect {
	if imgW <= 0 || imgH <= 0 {
		return r
	}
	aspect := float32(imgW) / float32(imgH)
	dw, dh := r.W, r.H
	if dw/dh > aspect {
		dw = dh * aspect
	} else {
		dh = dw / aspect
	}
	return ui.Rect{X: r.X + (r.W-dw)/2, Y: r.Y + (r.H-dh)/2, W: dw, H: dh}
}

// cropHitTest 判断指针落在取景框的哪个位置。
//
// 返回：0 未命中，1 框内移动，2~5 依次为左上、右上、左下、右下。
func cropHitTest(rect [4]float32, px, py func(float32) float32, x, y float32) int {
	x0, y0 := px(rect[0]), py(rect[1])
	x1, y1 := px(rect[0]+rect[2]), py(rect[1]+rect[3])
	near := float32(16)
	corners := []struct {
		x, y float32
		mode int
	}{
		{x0, y0, 2}, {x1, y0, 3}, {x0, y1, 4}, {x1, y1, 5},
	}
	for _, corner := range corners {
		if absf(x-corner.x) <= near && absf(y-corner.y) <= near {
			return corner.mode
		}
	}
	if x >= x0 && x <= x1 && y >= y0 && y <= y1 {
		return 1
	}
	return 0
}

// dragCropRect 根据拖拽模式与归一化位移计算新的取景框。
func dragCropRect(start [4]float32, mode int, dx, dy float32) [4]float32 {
	const minSize = 0.05
	x0, y0 := start[0], start[1]
	x1, y1 := start[0]+start[2], start[1]+start[3]
	switch mode {
	case 1:
		x0 = min(max(start[0]+dx, 0), 1-start[2])
		y0 = min(max(start[1]+dy, 0), 1-start[3])
		return [4]float32{x0, y0, start[2], start[3]}
	case 2:
		x0, y0 = x0+dx, y0+dy
	case 3:
		x1, y0 = x1+dx, y0+dy
	case 4:
		x0, y1 = x0+dx, y1+dy
	case 5:
		x1, y1 = x1+dx, y1+dy
	}
	x0, x1 = min(max(x0, 0), 1), min(max(x1, 0), 1)
	y0, y1 = min(max(y0, 0), 1), min(max(y1, 0), 1)
	if x1-x0 < minSize {
		if mode == 2 || mode == 4 {
			x0 = max(x1-minSize, 0)
		} else {
			x1 = min(x0+minSize, 1)
		}
	}
	if y1-y0 < minSize {
		if mode == 2 || mode == 3 {
			y0 = max(y1-minSize, 0)
		} else {
			y1 = min(y0+minSize, 1)
		}
	}
	return [4]float32{x0, y0, x1 - x0, y1 - y0}
}

// absf 返回 float32 的绝对值。
func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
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
	if st.BackgroundCrop != nil {
		backgroundCropEditor(c, h, st)
		return
	}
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
	// 玻璃模式没有自绘背景，这个滑杆调了也不会有任何变化，直接不显示，
	// 免得用户把它当成「界面变淡」的开关。
	if bg.Mode == design.BackdropGlass {
		return
	}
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
