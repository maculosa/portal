// 文件：internal/ui/design/gradient.go
// 功能：渐变预览的纯几何计算：渐变方向线、点在线上的投影与端点命中测试。
//       不依赖绘制上下文，供设置页的渐变编辑器与单元测试共用。
// 作者：Portal
// 日期：2026-11-16

package design

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// LinePoint 是二维坐标点。
type LinePoint struct {
	X, Y float32
}

// GradientLine 返回矩形内沿渐变方向穿过中心的两个端点。
//
// 参数：
//   - w、h：矩形宽高；
//   - angle：渐变角度。
//
// 返回：起点与终点。
func GradientLine(w, h, angle float32) (LinePoint, LinePoint) {
	return GradientLineOn(ui.Rect{W: w, H: h}, angle)
}

// GradientLineOn 返回矩形内沿渐变方向穿过中心的两个端点。
//
// 参数：
//   - r：目标矩形；
//   - angle：渐变角度。
//
// 返回：起点与终点。
func GradientLineOn(r ui.Rect, angle float32) (LinePoint, LinePoint) {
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
	return LinePoint{X: cx - dx*t, Y: cy - dy*t}, LinePoint{X: cx + dx*t, Y: cy + dy*t}
}

// ProjectOnLine 把点投影到线段上，返回 0~1 的位置。
//
// 参数：
//   - x、y：要投影的点；
//   - a、b：线段两端。
//
// 返回：投影位置，越界时钳到 0 或 1。
func ProjectOnLine(x, y float32, a, b LinePoint) float32 {
	dx, dy := b.X-a.X, b.Y-a.Y
	denom := dx*dx + dy*dy
	if denom == 0 {
		return 0
	}
	return ClampUnit(((x-a.X)*dx + (y-a.Y)*dy) / denom)
}

// NearestGradientStop 返回距离指针最近且在 16 DIP 内的渐变端点下标，否则返回 -1。
//
// 参数：
//   - a、b：渐变线段两端；
//   - x、y：指针位置；
//   - start、end：两个端点在线段上的位置（0~1）。
//
// 返回：0 或 1；没有命中时为 -1。
func NearestGradientStop(a, b LinePoint, x, y, start, end float32) int {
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

// ClampUnit 把数值限制在 0~1。
//
// 参数：
//   - v：任意数值。
//
// 返回：0~1 之间的值。
func ClampUnit(v float32) float32 { return min(max(v, 0), 1) }
