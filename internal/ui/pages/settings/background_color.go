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
		Label: "颜色样式", Span: 6, Input: true,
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

// colorEditor 构建单个颜色的编辑面板：饱和度与明度方块、色相滑杆、
// 十六进制输入与中文命名色板；不提供透明度，透明度统一由整体不透明度控制。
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
			form.Background.ColorDrag = stop
		case ui.InputPointerUp:
			form.Background.ColorDrag = 0
			return true
		case ui.InputPointerMove:
			if form.Background.ColorDrag != stop {
				return false
			}
		default:
			return false
		}
		if w <= 0 || hgt <= 0 {
			return false
		}
		ns := design.ClampUnit(ev.X / w)
		nv := 1 - design.ClampUnit(ev.Y/hgt)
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

	draft := &form.Background.ColorHexDraft
	if second {
		draft = &form.Background.Color2HexDraft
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
