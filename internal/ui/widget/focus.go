// 文件：focus.go
// 功能：统一键盘焦点环。只在键盘触发时显示（鼠标点击不显示），
//       环宽固定 2 DIP、颜色取主题 Focus（浅色 0.50 / 深色 0.62 的强调色）。
// 作者：Portal
// 日期：2026-11-05

package widget

import "github.com/egoist/mygo/ui"

// FocusRing 关闭框架默认焦点环，改由本函数统一绘制：只有「键盘聚焦」时画环，
// 鼠标点进来的焦点不画，避免整屏都是蓝框。
//
// 参数：
//   - e：需要焦点环的元素。
//   - radius：元素自身的圆角，焦点环会跟着圆角走。
//
// 返回：同一个元素，便于链式调用。
func FocusRing(e *ui.Element, radius float32) *ui.Element {
	e.FocusRing(false)
	e.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if !e.FocusVisible() {
			return
		}
		p.FocusRing(r, focusCorners(radius))
	})
	return e
}

// focusCorners 把单值圆角展开成 Painter.FocusRing 需要的四角圆角。
//
// 参数：
//   - radius：元素圆角。
//
// 返回：四角同值的圆角数组。
func focusCorners(radius float32) [4]float32 {
	return [4]float32{radius, radius, radius, radius}
}
