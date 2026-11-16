// 文件：internal/ui/pages/settings/background_crop.go
// 功能：「窗口背景」的图片剪裁编辑器：预览中拖动取景框，四角可缩放。
// 作者：Portal
// 日期：2026-11-16

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
)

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
	imgW, imgH := session.Image.Size()
	// 归一化取景框的宽 / 高：让剪出来的图与主窗口同比例，铺满时不再被二次裁切。
	var lockRatio float32
	if session.Aspect > 0 && imgW > 0 && imgH > 0 {
		lockRatio = session.Aspect * float32(imgH) / float32(imgW)
	}
	ratio := lockRatio
	if form.Crop.Free {
		ratio = 0
	}
	if form.Crop.ID != session.ID {
		form.Crop.ID = session.ID
		form.Crop.Free = false
		ratio = lockRatio
		form.Crop.Rect = design.CenteredCropRect(ratio)
		form.Crop.Drag = design.CropNone
	}

	ui.Text(c, "剪裁背景图片").FontSize(design.FontSmall).TextColor(t.Text)
	hint := "拖动框内移动取景范围，拖动四角缩放。"
	if lockRatio > 0 {
		hint = "拖动框内移动取景范围，拖动四角缩放。取景框默认与主窗口同比例，框内即应用后看到的画面。"
	}
	ui.Text(c, hint).FontSize(design.FontCaption).TextColor(t.TextMuted)
	if lockRatio > 0 {
		choice := 0
		if form.Crop.Free {
			choice = 1
		}
		if ui.Segmented(c, &choice, "主窗口比例", "自由比例").Label("取景比例").Changed() {
			form.Crop.Free = choice == 1
			ratio = lockRatio
			if form.Crop.Free {
				ratio = 0
			}
			form.Crop.Rect = design.CenteredCropRect(ratio)
		}
		if form.Crop.Free {
			ui.Text(c, "自由比例下，图片铺满窗口时超出窗口比例的部分仍会被裁掉。").
				FontSize(design.FontCaption).TextColor(t.TextMuted)
		}
	}

	var w, hgt float32
	view := ui.Box(c).FillWidth().Height(300).Radius(design.RadiusMD).Clip().
		Cursor(ui.CursorCrosshair).Label("背景图片剪裁预览")
	view.HandleInput(func(ev ui.InputEvent) bool {
		if w <= 0 || hgt <= 0 {
			return false
		}
		display := design.CropDisplayRect(ui.Rect{W: w, H: hgt}, imgW, imgH)
		if display.W <= 0 || display.H <= 0 {
			return false
		}
		rect := form.Crop.Rect
		px := func(v float32) float32 { return display.X + v*display.W }
		py := func(v float32) float32 { return display.Y + v*display.H }
		switch ev.Kind {
		case ui.InputPointerDown:
			mode := design.CropHitTest(rect, px, py, ev.X, ev.Y)
			if mode == design.CropNone {
				return false
			}
			form.Crop.Drag = mode
			form.Crop.StartX, form.Crop.StartY = ev.X, ev.Y
			form.Crop.StartRect = rect
			return true
		case ui.InputPointerUp:
			form.Crop.Drag = design.CropNone
			return true
		case ui.InputPointerMove:
			if form.Crop.Drag == design.CropNone {
				return false
			}
			dx := (ev.X - form.Crop.StartX) / display.W
			dy := (ev.Y - form.Crop.StartY) / display.H
			form.Crop.Rect = design.LockCropAspect(
				design.DragCropRect(form.Crop.StartRect, form.Crop.Drag, dx, dy), form.Crop.Drag, ratio)
			return true
		default:
			return false
		}
	})
	view.Draw(func(p *ui.Painter, r ui.Rect) {
		w, hgt = r.W, r.H
		p.Fill(r, design.TrackColor(t), design.RadiusMD)
		p.Image(&session.Image, r, ui.Contain)
		display := design.CropDisplayRect(r, imgW, imgH)
		rect := form.Crop.Rect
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
			rect := form.Crop.Rect
			h.SettingsApplyBackgroundCrop(rect[0], rect[1], rect[2], rect[3])
		}
	})
}
