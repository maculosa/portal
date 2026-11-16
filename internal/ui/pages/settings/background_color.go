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

// backgroundColorFields 构建纯色 / 渐变的颜色编辑：纯色只有一个颜色面板；
// 渐变是可拖拽的预览加一个颜色面板，面板编辑当前选中的一端。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照；
//   - gradient：是否为渐变。
func backgroundColorFields(c *ui.Context, h Host, st Status, gradient bool) {
	bg := st.Background
	if !gradient {
		colorEditor(c, h, bg, "背景色", false)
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
	ui.Column(c).Key(label).FillWidth().Gap(design.SpaceSM).Children(func() {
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
	ui.Text(c, "两个圆点分别是起始色与结束色；点击圆点或下方的切换按钮选择要编辑的一端。").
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

func colorEditor(c *ui.Context, h Host, bg domain.Background, label string, second bool) {
	value, index := bg.Color, 0
	if second {
		value, index = bg.Color2, 1
	}
	colorPopover(c, label, previewColor(value), &h.SettingsForm().Background.Colors[index], func(color ui.Color) {
		applyColor(h, bg, second, color)
	})
}

func colorPopover(c *ui.Context, label string, color ui.Color, draft *settingsstate.ColorDraft, apply func(ui.Color)) {
	t := c.Theme()
	ui.Column(c).Key(label).FillWidth().Gap(design.SpaceSM).Children(func() {
		var anchor ui.Element
		ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(design.FontSmall).TextColor(t.TextMuted).Shrink(0)
			anchor = ui.ButtonBase(c).Label(label+" 自定义颜色").Tooltip("选择自定义颜色，支持 HEX、RGB、HSL").
				Padding(design.SpaceSM, design.SpaceMD).Radius(design.RadiusMD).
				Background(t.Surface).Border(1, t.Border).Grow(1).MinWidth(0).Children(func() {
				ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(20, 20).Shrink(0).Radius(design.RadiusSM).Background(color).Border(1, t.Border)
					ui.Text(c, design.FormatHex(color)).SingleLine().FontSize(design.FontSmall)
					ui.Spacer(c)
					ui.Text(c, "自定义…").SingleLine().FontSize(design.FontCaption).TextColor(t.TextMuted)
				})
			})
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
				ui.Row(c).Height(32).Shrink(0).AlignItems(ui.Center).Children(func() {
					ui.Text(c, label).Bold()
					ui.Spacer(c)
					if ui.Button(c, "完成").Label(label + " 关闭选色器").Clicked() {
						draft.Open, draft.Drag = false, false
					}
				})
				ui.Scroll(c).Label(label + " 颜色面板").FillWidth().
					MaxHeight(max(0, room-2*design.SpaceMD-2-32-design.SpaceSM)).Children(func() {
					ui.Column(c).FillWidth().Gap(design.SpaceSM).Children(func() {
						colorPicker(c, label, color, draft, apply)
					})
				})
			})
		})
		if !draft.Open {
			draft.Drag = false
		}
	})
}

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
	if ui.Slider(c, &hueValue, 0, 360).Label(label + " 色相").Changed() {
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
	ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(24, 24).Radius(design.RadiusSM).Background(color).Border(1, t.Border).Label(label + " 颜色预览")
		ui.Text(c, design.FormatHex(color)).FontSize(design.FontCaption)
	})
	ui.Text(c, "常用颜色").FontSize(design.FontCaption).TextColor(t.TextMuted)
	ui.Row(c).Wrap().GapX(design.SpaceXS).GapY(design.SpaceXS).Children(func() {
		for _, item := range design.NamedColors() {
			chip := ui.Box(c).Size(36, 28).Radius(design.RadiusSM).Background(item.Color).Border(1, t.Border).
				Focusable().Role(ui.RoleButton).Label("颜色 " + item.Name).Tooltip(item.Name + " " + design.FormatHex(item.Color))
			if chip.Clicked() {
				draft.Text, draft.Invalid = formatColor(item.Color, draft.Format), false
				apply(item.Color)
			}
		}
	})
}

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
