// 文件：internal/ui/design/crop.go
// 功能：图片剪裁预览的纯几何计算：等比显示区、取景框命中测试与拖拽结果。
//       不依赖绘制上下文，供设置页的剪裁编辑器与单元测试共用。
// 作者：Portal
// 日期：2026-11-16

package design

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// 剪裁取景框的拖拽模式。
const (
	CropNone          = 0 // 未命中
	CropMove          = 1 // 框内移动
	CropTopLeft       = 2 // 左上角缩放
	CropTopRight      = 3 // 右上角缩放
	CropBottomLeft    = 4 // 左下角缩放
	CropBottomRight   = 5 // 右下角缩放
	cropCornerHitDist = 16
	cropMinSize       = 0.05
)

// CropDisplayRect 计算图片在预览区域内等比完整显示时的矩形。
//
// 参数：
//   - r：预览区域；
//   - imgW、imgH：图片像素尺寸。
//
// 返回：图片的显示矩形；尺寸非法时原样返回预览区域。
func CropDisplayRect(r ui.Rect, imgW, imgH int) ui.Rect {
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

// CropHitTest 判断指针落在取景框的哪个位置。
//
// 参数：
//   - rect：取景框（归一化 x、y、w、h）；
//   - px、py：把归一化坐标换算成预览内像素坐标的函数；
//   - x、y：指针位置。
//
// 返回：CropNone、CropMove 或四角之一的缩放模式。
func CropHitTest(rect [4]float32, px, py func(float32) float32, x, y float32) int {
	x0, y0 := px(rect[0]), py(rect[1])
	x1, y1 := px(rect[0]+rect[2]), py(rect[1]+rect[3])
	corners := []struct {
		x, y float32
		mode int
	}{
		{x0, y0, CropTopLeft}, {x1, y0, CropTopRight},
		{x0, y1, CropBottomLeft}, {x1, y1, CropBottomRight},
	}
	for _, corner := range corners {
		if absFloat32(x-corner.x) <= cropCornerHitDist && absFloat32(y-corner.y) <= cropCornerHitDist {
			return corner.mode
		}
	}
	if x >= x0 && x <= x1 && y >= y0 && y <= y1 {
		return CropMove
	}
	return CropNone
}

// DragCropRect 根据拖拽模式与归一化位移计算新的取景框。
//
// 参数：
//   - start：拖拽开始时的取景框；
//   - mode：CropHitTest 返回的拖拽模式；
//   - dx、dy：归一化位移。
//
// 返回：新的取景框，尺寸不小于 0.05。
func DragCropRect(start [4]float32, mode int, dx, dy float32) [4]float32 {
	x0, y0 := start[0], start[1]
	x1, y1 := start[0]+start[2], start[1]+start[3]
	switch mode {
	case CropMove:
		x0 = min(max(start[0]+dx, 0), 1-start[2])
		y0 = min(max(start[1]+dy, 0), 1-start[3])
		return [4]float32{x0, y0, start[2], start[3]}
	case CropTopLeft:
		x0, y0 = x0+dx, y0+dy
	case CropTopRight:
		x1, y0 = x1+dx, y0+dy
	case CropBottomLeft:
		x0, y1 = x0+dx, y1+dy
	case CropBottomRight:
		x1, y1 = x1+dx, y1+dy
	}
	x0, x1 = min(max(x0, 0), 1), min(max(x1, 0), 1)
	y0, y1 = min(max(y0, 0), 1), min(max(y1, 0), 1)
	if x1-x0 < cropMinSize {
		if mode == CropTopLeft || mode == CropBottomLeft {
			x0 = max(x1-cropMinSize, 0)
		} else {
			x1 = min(x0+cropMinSize, 1)
		}
	}
	if y1-y0 < cropMinSize {
		if mode == CropTopLeft || mode == CropTopRight {
			y0 = max(y1-cropMinSize, 0)
		} else {
			y1 = min(y0+cropMinSize, 1)
		}
	}
	return [4]float32{x0, y0, x1 - x0, y1 - y0}
}

// CenteredCropRect 返回居中、占满 90% 的取景框；ratio > 0 时按该宽高比收缩。
//
// 参数：
//   - ratio：归一化取景框的宽 / 高；0 表示不锁定比例。
//
// 返回：归一化 x、y、w、h。
func CenteredCropRect(ratio float32) [4]float32 {
	const span = 0.9
	w, h := float32(span), float32(span)
	if ratio > 0 {
		h = w / ratio
		if h > span {
			h = span
			w = h * ratio
		}
	}
	return [4]float32{(1 - w) / 2, (1 - h) / 2, w, h}
}

// LockCropAspect 把四角缩放后的取景框修正为固定宽高比：对角保持不动，
// 按拖拽后的宽高推算新尺寸，再收进图片范围内。移动模式原样返回。
//
// 参数：
//   - rect：DragCropRect 的结果；
//   - mode：拖拽模式；
//   - ratio：归一化取景框的宽 / 高；不大于 0 时原样返回。
//
// 返回：修正后的取景框。
func LockCropAspect(rect [4]float32, mode int, ratio float32) [4]float32 {
	if ratio <= 0 || mode == CropNone || mode == CropMove {
		return rect
	}
	x0, y0 := rect[0], rect[1]
	x1, y1 := rect[0]+rect[2], rect[1]+rect[3]
	left := mode == CropTopLeft || mode == CropBottomLeft
	top := mode == CropTopLeft || mode == CropTopRight
	// 对角是锚点；可用空间是锚点到图片边缘的距离。
	maxW, maxH := 1-x0, 1-y0
	if left {
		maxW = x1
	}
	if top {
		maxH = y1
	}
	// 宽与「高折算成宽」取平均：只沿一个方向拖也能缩放。
	w := max((rect[2]+rect[3]*ratio)/2, cropMinSize, cropMinSize*ratio)
	h := w / ratio
	if w > maxW {
		w, h = maxW, maxW/ratio
	}
	if h > maxH {
		w, h = maxH*ratio, maxH
	}
	if left {
		x0 = x1 - w
	}
	if top {
		y0 = y1 - h
	}
	return [4]float32{x0, y0, w, h}
}

// absFloat32 返回 float32 的绝对值。
func absFloat32(v float32) float32 {
	return float32(math.Abs(float64(v)))
}
