// 文件：internal/ui/design/gradient_test.go
// 功能：验证渐变几何：方向线穿过中心且落在矩形边上、投影位置与端点命中。
// 作者：Portal
// 日期：2026-11-16

package design

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestGradientLineOnEndpoints 验证端点关于矩形中心对称，并落在矩形内。
func TestGradientLineOnEndpoints(t *testing.T) {
	r := ui.Rect{X: 10, Y: 20, W: 200, H: 100}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	for _, angle := range []float32{0, 15, 45, 90, 135, 180, 270, 360} {
		a, b := GradientLineOn(r, angle)
		if math.Abs(float64(a.X+b.X-2*cx)) > 0.01 || math.Abs(float64(a.Y+b.Y-2*cy)) > 0.01 {
			t.Fatalf("angle=%v 端点未关于中心对称：a=%+v b=%+v", angle, a, b)
		}
		for _, p := range []LinePoint{a, b} {
			if p.X < r.X-0.01 || p.X > r.X+r.W+0.01 || p.Y < r.Y-0.01 || p.Y > r.Y+r.H+0.01 {
				t.Fatalf("angle=%v 端点超出矩形：%+v", angle, p)
			}
		}
	}
}

// TestGradientLineVerticalHorizontal 验证 0° 为竖直线、90° 为水平线。
func TestGradientLineVerticalHorizontal(t *testing.T) {
	r := ui.Rect{W: 200, H: 100}
	a, b := GradientLineOn(r, 0)
	if math.Abs(float64(a.X-100)) > 0.01 || math.Abs(float64(b.X-100)) > 0.01 {
		t.Fatalf("0° 应沿竖直方向：a=%+v b=%+v", a, b)
	}
	a, b = GradientLineOn(r, 90)
	if math.Abs(float64(a.Y-50)) > 0.01 || math.Abs(float64(b.Y-50)) > 0.01 {
		t.Fatalf("90° 应沿水平方向：a=%+v b=%+v", a, b)
	}
}

// TestProjectOnLine 验证投影位置被钳到 0~1，退化线段返回 0。
func TestProjectOnLine(t *testing.T) {
	a, b := LinePoint{0, 0}, LinePoint{10, 0}
	cases := []struct {
		x, y float32
		want float32
	}{
		{5, 0, 0.5},
		{5, 5, 0.5},
		{15, 0, 1},
		{-5, 0, 0},
	}
	for _, tc := range cases {
		if got := ProjectOnLine(tc.x, tc.y, a, b); math.Abs(float64(got-tc.want)) > 0.001 {
			t.Fatalf("ProjectOnLine(%v,%v) = %v，期望 %v", tc.x, tc.y, got, tc.want)
		}
	}
	if got := ProjectOnLine(3, 4, LinePoint{1, 1}, LinePoint{1, 1}); got != 0 {
		t.Fatalf("退化线段应返回 0，得到 %v", got)
	}
}

// TestNearestGradientStop 验证 16 DIP 内命中端点，超出范围返回 -1。
func TestNearestGradientStop(t *testing.T) {
	a, b := LinePoint{0, 0}, LinePoint{100, 0}
	if got := NearestGradientStop(a, b, 22, 0, 0.2, 0.8); got != 0 {
		t.Fatalf("靠近起始端点应命中 0，得到 %d", got)
	}
	if got := NearestGradientStop(a, b, 78, 3, 0.2, 0.8); got != 1 {
		t.Fatalf("靠近结束端点应命中 1，得到 %d", got)
	}
	if got := NearestGradientStop(a, b, 50, 50, 0.2, 0.8); got != -1 {
		t.Fatalf("远离端点应返回 -1，得到 %d", got)
	}
}

// TestClampUnit 验证越界值被钳到 0~1。
func TestClampUnit(t *testing.T) {
	for _, tc := range []struct{ in, want float32 }{{-1, 0}, {0.4, 0.4}, {2, 1}} {
		if got := ClampUnit(tc.in); got != tc.want {
			t.Fatalf("ClampUnit(%v) = %v，期望 %v", tc.in, got, tc.want)
		}
	}
}
