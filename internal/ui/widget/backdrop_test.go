// 文件：internal/ui/widget/backdrop_test.go
// 功能：验证各背景模式都能正常绘制，图片缺失时回退极光且不 panic。
// 作者：Portal
// 日期：2026-11-16

package widget

import (
	"image"
	"image/color"
	"testing"

	"cc.banmao.portal/portal/internal/ui/design"
	"github.com/egoist/mygo/ui"
)

// testBitmap 构造一张 8×8 的纯色位图，供图片模式使用。
func testBitmap() *ui.Bitmap {
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			img.Set(x, y, color.RGBA{R: uint8(x * 30), G: 90, B: 160, A: 255})
		}
	}
	return ui.NewBitmap(img)
}

// TestBackdropModesRender 验证五种背景模式在明暗两种主题下都能渲染。
func TestBackdropModesRender(t *testing.T) {
	preset, _ := design.BackdropPresetByID("ocean")
	cases := map[string]Backdrop{
		"aurora": DefaultBackdrop(),
		"preset": {Mode: design.BackdropPreset, Preset: preset, Opacity: 1},
		"solid":  {Mode: design.BackdropSolid, From: ui.Hex("#336699"), Opacity: 0.6},
		"gradient": {
			Mode: design.BackdropGradient, From: ui.Hex("#112233"), To: ui.Hex("#445566"), Angle: 90, Opacity: 1,
		},
		"image": {Mode: design.BackdropImage, Image: testBitmap(), Fit: ui.Cover, Opacity: 0.8, Dim: 0.3},
	}
	for name, b := range cases {
		for _, dark := range []bool{false, true} {
			tt := ui.NewTester(func(c *ui.Context) { GlassBackdropWith(c, b) }, 320, 200)
			tt.SetDark(dark)
			tt.Frame()
			if tt.Image() == nil {
				t.Fatalf("%s（dark=%v）渲染结果为空", name, dark)
			}
		}
	}
}

// TestBackdropImageMissingFallsBack 验证图片模式缺少位图时按极光绘制，不 panic。
func TestBackdropImageMissingFallsBack(t *testing.T) {
	b := Backdrop{Mode: design.BackdropImage, Opacity: 1, Missing: true}
	tt := ui.NewTester(func(c *ui.Context) { GlassBackdropWith(c, b) }, 200, 120)
	tt.Frame()
	if tt.Image() == nil {
		t.Fatal("图片缺失回退后渲染结果为空")
	}
}

// TestContentPaneWithOpacityDefaults 验证 alpha<=0 时沿用主题默认底色。
func TestContentPaneWithOpacityDefaults(t *testing.T) {
	th := ui.LightTheme()
	want := design.ContentSurface(th)
	for _, alpha := range []float32{0, -1} {
		got := design.ContentSurfaceAlpha(th, alpha)
		if got != want {
			t.Fatalf("alpha=%v 应沿用默认底色，得到 %v", alpha, got)
		}
	}
}
