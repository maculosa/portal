// 文件：internal/ui/pages/settings/background_color.go
// 功能：「窗口背景」的颜色编辑器：纯色 / 渐变切换、可拖拽的渐变预览、
//       饱和度与明度面板、色相滑杆、十六进制输入与中文命名色板。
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

// backgroundColorFields 构建纯色 / 渐变的颜色编辑：纯色只有一个颜色字段；
// 渐变是可拖拽的预览、端点切换与当前端点的颜色字段。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照；
//   - gradient：是否为渐变。
func backgroundColorFields(c *ui.Context, h Host, st Status, gradient bool) {
	bg := st.Background
	if !gradient {
		fieldBlock(c, fieldOpts{Label: "背景色"}, func() {
			colorEditor(c, h, bg, "背景色", false)
		})
		return
	}
	gradientStopPreview(c, h, st)
	form := h.SettingsForm()
	if ui.Segmented(c, &form.Background.GradientStop, "起始色", "结束色").Label("编辑渐变的哪一端").Changed() {
		for i := range form.Background.Colors {
			form.Background.Colors[i].Open = false
		}
	}
	second := form.Background.GradientStop == 1
	label := "起始色"
	if second {
		label = "结束色"
	}
	// 按端点区分身份：切换后输入框不沿用另一端的光标与选区。
	ui.Column(c).Key(label).FillWidth().Children(func() {
		colorEditor(c, h, bg, label, second)
	})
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
	ui.Column(c).FillWidth().Gap(design.SpaceSM).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "预览（拖动圆点调整位置）").FontSize(design.FontBody).FontWeight(600).TextColor(t.Text)
			ui.Spacer(c)
			ui.Textf(c, "起始 %.0f%% · 结束 %.0f%%", start*100, end*100).
				FontSize(design.FontSmall).TextColor(t.TextMuted).SingleLine()
		})

		var w, hgt float32
		box := ui.Box(c).FillWidth().Height(appearancePreviewH).Radius(design.RadiusMD).Clip().
			Cursor(ui.CursorCrosshair)
		box.HandleInput(func(ev ui.InputEvent) bool {
			if w <= 0 || hgt <= 0 {
				return false
			}
			a, b := design.GradientLine(w, hgt, bg.Angle)
			switch ev.Kind {
			case ui.InputPointerDown:
				if idx := design.NearestGradientStop(a, b, ev.X, ev.Y, start, end); idx >= 0 {
					form.Background.GradientStop = idx
					form.Background.GradientDrag = idx + 1
					return true
				}
				form.Background.GradientDrag = form.Background.GradientStop + 1
				applyGradientStop(h, bg, form.Background.GradientStop, design.ProjectOnLine(ev.X, ev.Y, a, b))
				return true
			case ui.InputPointerUp:
				form.Background.GradientDrag = 0
				return true
			case ui.InputPointerMove:
				if form.Background.GradientDrag == 0 {
					return false
				}
				applyGradientStop(h, bg, form.Background.GradientDrag-1, design.ProjectOnLine(ev.X, ev.Y, a, b))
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
			a, b := design.GradientLineOn(r, bg.Angle)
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
				if form.Background.GradientStop == i {
					width = 3
				}
				// 白色内圈 + 深色外圈：浅色与深色渐变上都能看清圆点。
				p.Stroke(handle, ui.RGB(255, 255, 255), 8, width)
				ring := ui.Rect{X: handle.X - 1, Y: handle.Y - 1, W: handle.W + 2, H: handle.H + 2}
				p.Stroke(ring, ui.RGBA(0, 0, 0, 0.45), 9, 1)
			}
		})
		mutedHint(c, "拖动圆点调整位置；点圆点或下方按钮选择要编辑的一端。")
	})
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

// colorEditor 构建某个颜色端点的选色入口：纯色用起始色，渐变按当前选中的一端。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - bg：当前背景；
//   - label：端点名（背景色 / 起始色 / 结束色）；
//   - second：是否编辑结束色。
func colorEditor(c *ui.Context, h Host, bg domain.Background, label string, second bool) {
	value, index := bg.Color, 0
	if second {
		value, index = bg.Color2, 1
	}
	colorPopover(c, label, previewColor(value), &h.SettingsForm().Background.Colors[index], func(color ui.Color) {
		applyColor(h, bg, second, color)
	})
}

// colorPopover 构建颜色入口与配套的选色浮层：入口是一条 32 高的按钮
// （色块 + HEX + 尾部「更改…」），点击展开宽 320 的选色器。
// 字段名由外层字段块提供，这里不再重复显示。
//
// 参数：
//   - c：绘制上下文；
//   - label：颜色名（用于无障碍名与草稿键）；
//   - color：当前颜色；
//   - draft：该入口的选色草稿（打开态、输入文本与格式）；
//   - apply：选到新颜色时的回调。
func colorPopover(c *ui.Context, label string, color ui.Color, draft *settingsstate.ColorDraft, apply func(ui.Color)) {
	t := c.Theme()
	var anchor ui.Element
	ui.Column(c).Key(label).FillWidth().Children(func() {
		anchor = ui.ButtonBase(c).Label(label+" 自定义颜色").
			Tooltip("选择自定义颜色，支持 HEX、RGB、HSL").
			FillWidth().MinHeight(appearanceControlH).Padding(0, design.SpaceMD).
			Radius(design.RadiusLG).AlignItems(ui.Center)
		anchor.Draw(func(p *ui.Painter, r ui.Rect) {
			bg, border := t.Surface, t.Border
			switch {
			case anchor.Pressed():
				bg = t.SurfacePressed
			case anchor.Hovered():
				bg, border = t.SurfaceHover, t.Border.Mix(t.Text, 0.25)
			}
			if draft.Open {
				border = t.Accent.Alpha(0.6)
			}
			p.Fill(r, bg, design.RadiusLG)
			p.Stroke(r, border, design.RadiusLG, 1)
		})
		anchor.Children(func() {
			ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).FillWidth().Children(func() {
				ui.Box(c).Size(20, 20).Shrink(0).Radius(design.RadiusSM).Background(color).Border(1, t.Border)
				ui.Text(c, design.FormatHex(color)).SingleLine().FontSize(design.FontSmall).
					FontWeight(500).TextColor(t.Text)
				ui.Spacer(c)
				ui.Text(c, "更改…").SingleLine().FontSize(design.FontCaption).TextColor(t.TextMuted)
			})
		})
		widget.FocusRing(anchor, design.RadiusLG)
	})
	if anchor.Clicked() {
		draft.Open = !draft.Open
		draft.Drag, draft.Invalid = false, false
		draft.Text = formatColor(color, draft.Format)
	}
	width, height := c.Size()
	bounds := anchor.Bounds()
	room := max(bounds.Y, height-bounds.Y-bounds.H) - design.SpaceSM - design.SpaceXS
	ui.PopoverBase(c, anchor, &draft.Open, func(panel ui.Element) {
		panel.Label(label+" 选色器").Width(min(320, width-design.SpaceLG)).AttachEdgeMargin(design.SpaceSM).
			Margin(design.SpaceXS, 0, 0, 0).Padding(design.SpaceMD).Radius(design.RadiusXL).
			Background(t.Background).Border(1, t.Border).Shadow(0, 6, 20, 0, ui.RGBA(0, 0, 0, 0.18))
		ui.Column(c).FillWidth().Gap(design.SpaceSM).Children(func() {
			ui.Row(c).Height(28).Shrink(0).AlignItems(ui.Center).Children(func() {
				ui.Spacer(c)
				if cardAction(c, "完成", label+" 关闭选色器", nil, true) {
					draft.Open, draft.Drag = false, false
				}
			})
			ui.Scroll(c).Label(label + " 颜色面板").FillWidth().
				MaxHeight(max(0, room-2*design.SpaceMD-2-28-design.SpaceSM)).Children(func() {
				ui.Column(c).FillWidth().Gap(design.SpaceSM).Children(func() {
					colorPicker(c, label, color, draft, apply)
				})
			})
		})
	})
	if !draft.Open {
		draft.Drag = false
	}
}

// colorPicker 构建选色器内容：饱和度 / 明度方块、色相滑杆、HEX/RGB/HSL 切换、
// 颜色值输入、错误提示与常用颜色色板。改派生自 colorPopover 的调用。
//
// 参数：
//   - c：绘制上下文；
//   - label：颜色名（用于无障碍名）；
//   - color：当前颜色；
//   - draft：选色草稿；
//   - apply：选到新颜色时的回调。
func colorPicker(c *ui.Context, label string, color ui.Color, draft *settingsstate.ColorDraft, apply func(ui.Color)) {
	t := c.Theme()
	hue, sat, val := colorHSV(draft.HSV, draft.HSVHex, color)
	pick := func(h2, s2, v2 float32) {
		next := design.HSVColor(h2, s2, v2)
		draft.HSV, draft.HSVHex = [3]float32{h2, s2, v2}, design.FormatHex(next)
		draft.Text, draft.Invalid = formatColor(next, draft.Format), false
		apply(next)
	}
	var w, hgt float32
	square := ui.Box(c).FillWidth().Height(120).Radius(design.RadiusMD).Clip().
		Cursor(ui.CursorCrosshair).Label(label + " 饱和度和明度")
	square.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			draft.Drag = true
		case ui.InputPointerUp:
			draft.Drag = false
			return true
		case ui.InputPointerMove:
			if !draft.Drag {
				return false
			}
		default:
			return false
		}
		if w <= 0 || hgt <= 0 {
			return false
		}
		pick(hue, design.ClampUnit(ev.X/w), 1-design.ClampUnit(ev.Y/hgt))
		return true
	})
	square.Draw(func(p *ui.Painter, r ui.Rect) {
		w, hgt = r.W, r.H
		p.FillGradient(r, ui.LinearGradient{From: ui.RGB(255, 255, 255), To: design.HSVColor(hue, 1, 1), Angle: 90}, design.RadiusMD)
		p.FillGradient(r, ui.LinearGradient{From: ui.Transparent, To: ui.RGB(0, 0, 0), Angle: 180}, design.RadiusMD)
		cx, cy := r.X+r.W*sat, r.Y+r.H*(1-val)
		p.Stroke(ui.Rect{X: cx - 7, Y: cy - 7, W: 14, H: 14}, ui.RGB(255, 255, 255), 7, 2)
		p.Stroke(ui.Rect{X: cx - 9, Y: cy - 9, W: 18, H: 18}, ui.RGBA(0, 0, 0, 0.35), 9, 1)
	})
	hueValue := float64(hue)
	if ui.Slider(c, &hueValue, 0, 360).Label(label + " 色相").FillWidth().Changed() {
		pick(float32(hueValue), sat, val)
	}
	if ui.Segmented(c, &draft.Format, "HEX", "RGB", "HSL").Label(label + " 颜色格式").Changed() {
		draft.Text, draft.Invalid = formatColor(color, draft.Format), false
	}
	input := ui.TextInput(c, &draft.Text).Label(label + " 颜色值").Placeholder("#RRGGBB / rgb(...) / hsl(...)").FillWidth()
	if input.Changed() {
		parsed, ok := design.ParseColor(draft.Text)
		draft.Invalid = !ok
		if ok {
			apply(parsed)
			color = parsed
		}
	}
	if draft.Invalid {
		ui.Text(c, "颜色格式无效，请输入 HEX、RGB 或 HSL；透明度请使用单独滑杆。").
			FontSize(design.FontCaption).TextColor(t.Danger).Wrap().FillWidth()
	}
	ui.Text(c, "常用颜色").FontSize(design.FontSmall).TextColor(t.TextMuted)
	colors := design.NamedColors()
	for start := 0; start < len(colors); start += 6 {
		end := min(start+6, len(colors))
		ui.Row(c).Gap(design.SpaceXS).Children(func() {
			for _, item := range colors[start:end] {
				colorChip(c, t, label, color, item, draft, apply)
			}
		})
	}
}

// colorChip 构建常用颜色色板里的一个色块：当前色带 2px 强调色描边。
//
// 参数：
//   - c：绘制上下文；
//   - t：当前主题；
//   - label：颜色名（用于无障碍名）；
//   - color：当前颜色；
//   - item：命名色；
//   - draft：选色草稿（选中后写回输入框文本）；
//   - apply：选到新颜色时的回调。
func colorChip(c *ui.Context, t *ui.Theme, label string, color ui.Color, item design.NamedColor,
	draft *settingsstate.ColorDraft, apply func(ui.Color)) {
	selected := design.FormatHex(item.Color) == design.FormatHex(color)
	chip := ui.Box(c).Size(36, 28).Shrink(0).Radius(design.RadiusSM).Background(item.Color).
		Border(1, t.Border).Focusable().Role(ui.RoleButton).
		Label("颜色 " + item.Name).Tooltip(item.Name + " " + design.FormatHex(item.Color))
	if selected {
		chip.Border(2, t.Accent)
	}
	widget.FocusRing(chip, design.RadiusSM)
	if chip.Clicked() {
		draft.Text, draft.Invalid = formatColor(item.Color, draft.Format), false
		apply(item.Color)
	}
}

// formatColor 按选色器的格式选项格式化颜色文本。
func formatColor(color ui.Color, format int) string {
	switch format {
	case 1:
		return design.FormatRGB(color)
	case 2:
		return design.FormatHSL(color)
	default:
		return design.FormatHex(color)
	}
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
	next.Preset = ""
	if second {
		next.Color2 = design.FormatHex(color)
	} else {
		next.Color = design.FormatHex(color)
	}
	h.SettingsApplyBackground(next)
}

// colorHSV 返回取色器应显示的色相、饱和度、明度。
// 草稿仍对应当前颜色时直接沿用；否则从 RGB 反推，但在无彩色（饱和度为 0）
// 或纯黑（明度为 0）时保留草稿里无法反推的分量，避免方块跳色。
//
// 参数：
//   - draft：上一次取色的 HSV；
//   - draftHex：draft 对应的十六进制，空表示没有草稿；
//   - color：当前颜色。
//
// 返回：色相（0~360）、饱和度与明度（0~1）。
func colorHSV(draft [3]float32, draftHex string, color ui.Color) (float32, float32, float32) {
	if draftHex != "" && draftHex == design.FormatHex(color) {
		return draft[0], draft[1], draft[2]
	}
	hue, sat, val := design.RGBToHSV(color)
	if draftHex == "" {
		return hue, sat, val
	}
	if sat == 0 {
		hue = draft[0]
	}
	if val == 0 {
		hue, sat = draft[0], draft[1]
	}
	return hue, sat, val
}

// previewColor 把颜色文本转成预览色；非法时用透明色，避免 panic。
func previewColor(value string) ui.Color {
	if color, ok := design.ParseHexColor(value); ok {
		return color
	}
	return ui.Transparent
}

// backgroundAngleField 构建渐变角度字段块（15° 步进，带定宽读数）。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func backgroundAngleField(c *ui.Context, h Host, st Status) {
	bg := st.Background
	angle := float64(bg.Angle)
	fieldBlock(c, fieldOpts{Label: "渐变角度"}, func() {
		sliderWithValue(c, sliderSpec{
			Label: "渐变角度", Value: &angle, Lo: 15, Hi: 360, Step: 15,
			Format: "%.0f°", Width: appearanceValueDeg,
			Changed: func() {
				next := bg
				next.Angle = float32(angle)
				h.SettingsApplyBackground(next)
			},
		})
	})
}
