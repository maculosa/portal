// 文件：internal/ui/design/crop_test.go
// 功能：验证剪裁几何：等比显示区、取景框命中测试与拖拽结果的钳制。
// 作者：Portal
// 日期：2026-11-16

package design

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestCropDisplayRect 验证图片按宽高比居中完整显示，尺寸非法时原样返回。
func TestCropDisplayRect(t *testing.T) {
	r := ui.Rect{X: 0, Y: 0, W: 200, H: 100}
	got := CropDisplayRect(r, 100, 100)
	if got != (ui.Rect{X: 50, Y: 0, W: 100, H: 100}) {
		t.Fatalf("正方形图片应居中留边：%+v", got)
	}
	got = CropDisplayRect(r, 400, 100)
	if got != (ui.Rect{X: 0, Y: 25, W: 200, H: 50}) {
		t.Fatalf("宽幅图片应上下留边：%+v", got)
	}
	got = CropDisplayRect(r, 0, 100)
	if got != r {
		t.Fatalf("非法尺寸应原样返回：%+v", got)
	}
}

// TestCropHitTest 验证四角、框内与框外的命中结果。
func TestCropHitTest(t *testing.T) {
	px := func(v float32) float32 { return 10 + v*100 }
	py := px
	rect := [4]float32{0.2, 0.2, 0.6, 0.6}
	cases := []struct {
		x, y float32
		want int
	}{
		{30, 30, CropTopLeft},
		{90, 30, CropTopRight},
		{30, 90, CropBottomLeft},
		{90, 90, CropBottomRight},
		{60, 60, CropMove},
		{5, 5, CropNone},
		{95, 60, CropNone},
	}
	for _, tc := range cases {
		if got := CropHitTest(rect, px, py, tc.x, tc.y); got != tc.want {
			t.Fatalf("CropHitTest(%v,%v) = %d，期望 %d", tc.x, tc.y, got, tc.want)
		}
	}
}

// TestDragCropRectMove 验证框内移动保持尺寸并钳在 0~1。
func TestDragCropRectMove(t *testing.T) {
	start := [4]float32{0.1, 0.1, 0.2, 0.2}
	got := DragCropRect(start, CropMove, 0.5, 0.5)
	if got != [4]float32{0.6, 0.6, 0.2, 0.2} {
		t.Fatalf("移动结果 = %v", got)
	}
	got = DragCropRect(start, CropMove, 1, 1)
	if got != [4]float32{0.8, 0.8, 0.2, 0.2} {
		t.Fatalf("移动应钳住边界：%v", got)
	}
}

// TestDragCropRectResize 验证四角缩放与最小尺寸。
func TestDragCropRectResize(t *testing.T) {
	start := [4]float32{0.2, 0.2, 0.4, 0.4}
	if got := DragCropRect(start, CropTopLeft, 0.1, 0.1); !nearRect(got, [4]float32{0.3, 0.3, 0.3, 0.3}) {
		t.Fatalf("左上缩放结果 = %v", got)
	}

	// 结束角向内拖过头：宽度应停在最小尺寸 0.05。
	if got := DragCropRect(start, CropBottomRight, -0.45, -0.45); !nearRect(got, [4]float32{0.2, 0.2, 0.05, 0.05}) {
		t.Fatalf("右下缩到最小 = %v", got)
	}

	// 起始角向内拖过头：从结束边回退到最小尺寸。
	if got := DragCropRect(start, CropTopLeft, 0.39, 0.39); !nearRect(got, [4]float32{0.55, 0.55, 0.05, 0.05}) {
		t.Fatalf("左上缩到最小 = %v", got)
	}
}

// nearRect 比较两个取景框，允许 float32 的舍入误差。
func nearRect(a, b [4]float32) bool {
	for i := range a {
		if a[i]-b[i] > 1e-5 || b[i]-a[i] > 1e-5 {
			return false
		}
	}
	return true
}
