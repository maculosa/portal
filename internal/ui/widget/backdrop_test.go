// 文件：internal/ui/widget/backdrop_test.go
// 功能：验证各背景模式都能正常绘制，图片缺失时回退极光且不 panic。
// 作者：Portal
// 日期：2026-11-16

package widget

import (
	"image"
	"image/color"
	"math"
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

// TestBackdropModesRender 验证所有新旧背景模式在明暗两种主题下都能渲染。
func TestBackdropModesRender(t *testing.T) {
	preset, _ := design.BackdropPresetByID("ocean")
	cases := map[string]Backdrop{
		"aurora":       DefaultBackdrop(),
		"preset":       {Mode: design.BackdropPreset, Preset: preset, Opacity: 1},
		"solid":        {Mode: design.BackdropSolid, From: ui.Hex("#336699"), Opacity: 0.6},
		"paper":        {Mode: design.BackdropPaper, Opacity: 1},
		"frosted":      {Mode: design.BackdropFrosted, Opacity: 1},
		"brutal":       {Mode: design.BackdropBrutal, Opacity: 1},
		"illustration": {Mode: design.BackdropIllustration, Preset: design.IllustrationPresets()[0], Opacity: 1},
		"glass":        {Mode: design.BackdropGlass, Opacity: 1},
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

// TestBackdropOpacityZeroHidesLayer 验证 0% 不透明度会把背景层完全淡出。
// 测试渲染器以不透明白底合成，因此 0% 应看到白色底而不是背景色。
func TestBackdropOpacityZeroHidesLayer(t *testing.T) {
	render := func(opacity float32) (uint32, uint32, uint32) {
		b := Backdrop{Mode: design.BackdropSolid, From: ui.RGB(255, 0, 0), Opacity: opacity}
		tt := ui.NewTester(func(c *ui.Context) { GlassBackdropWith(c, b) }, 100, 80)
		img := tt.Image()
		r, g, bl, _ := img.At(50, 40).RGBA()
		return r, g, bl
	}
	if r, g, b := render(1); r < 0xF000 || g > 0x1000 || b > 0x1000 {
		t.Fatalf("100%% 时应绘制纯红，得到 rgb(%d,%d,%d)", r, g, b)
	}
	if r, g, b := render(0); r < 0xE000 || g < 0xE000 || b < 0xE000 {
		t.Fatalf("0%% 时应完全淡出，得到 rgb(%d,%d,%d)", r, g, b)
	}
	if r, _, b := render(0.5); r < 0xF000 || b < 0x7000 || b > 0x9000 {
		t.Fatalf("50%% 时应与底色混合，得到 rgb(%d,_,%d)", r, b)
	}
}

// TestContentPaneWithOpacityDefaults 验证 alpha<0 沿用默认底色，0 表示完全透明。
func TestContentPaneWithOpacityDefaults(t *testing.T) {
	th := ui.LightTheme()
	want := design.ContentSurface(th)
	if got := design.ContentSurfaceAlpha(th, -1); got != want {
		t.Fatalf("alpha=-1 应沿用默认底色，得到 %v", got)
	}
	if got := design.ContentSurfaceAlpha(th, 0); got.A != 0 {
		t.Fatalf("alpha=0 应完全透明，得到 %v", got)
	}
}

// TestContentTintAlpha 验证磨砂底色的浓度：0 不叠底色，1 封顶在常量上，
// 负数（未设置）按最大值处理。
func TestContentTintAlpha(t *testing.T) {
	cases := []struct{ in, want float32 }{
		{-1, contentTintCeiling},
		{0, 0},
		{0.5, contentTintCeiling * 0.5},
		{1, contentTintCeiling},
		{2, contentTintCeiling},
	}
	for _, c := range cases {
		if got := contentTintAlpha(c.in); math.Abs(float64(got-c.want)) > 1e-6 {
			t.Errorf("不透明度 %v 的底色浓度 = %v，期望 %v", c.in, got, c.want)
		}
	}
}

// checkerPainter 返回绘制黑白棋盘的 Draw 回调。
//
// 参数：
//   - cell：每格边长（DIP）。
//
// 返回：可直接交给 Element.Draw 的绘制函数。
func checkerPainter(cell float32) func(p *ui.Painter, r ui.Rect) {
	return func(p *ui.Painter, r ui.Rect) {
		for y := r.Y; y < r.Y+r.H; y += cell {
			for x := r.X; x < r.X+r.W; x += cell {
				odd := (int((x-r.X)/cell)+int((y-r.Y)/cell))%2 == 1
				shade := ui.RGB(250, 250, 250)
				if odd {
					shade = ui.RGB(0, 0, 0)
				}
				p.Fill(ui.Rect{X: x, Y: y, W: cell, H: cell}, shade, 0)
			}
		}
	}
}

// hardEdges 统计区域内相邻像素亮度差超过 threshold 的次数。
// 未模糊的棋盘每个格边都是一处硬边；模糊后相邻像素平滑过渡，几乎为 0。
func hardEdges(img *image.RGBA, r image.Rectangle, threshold int) int {
	n := 0
	b := img.Bounds()
	for y := r.Min.Y; y < r.Max.Y && y < b.Max.Y; y++ {
		for x := r.Min.X; x+1 < r.Max.X && x+1 < b.Max.X; x++ {
			c0, _, _, _ := img.At(x, y).RGBA()
			c1, _, _, _ := img.At(x+1, y).RGBA()
			if diff := int(c0>>8) - int(c1>>8); diff > threshold || -diff > threshold {
				n++
			}
		}
	}
	return n
}

// TestContentPaneFrostsBackdrop 验证内容区是磨砂玻璃而不是半透明色块：
// 面板下的棋盘格边被模糊成平滑过渡，硬边数为 0；面板外仍是清晰的格子。
// 半透明色块只会整体压暗、不会抹平格边，因此这条断言能区分两种实现。
func TestContentPaneFrostsBackdrop(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			ui.Box(c).Fill().Draw(checkerPainter(30))
			ContentPaneWithOpacity(
				ui.Box(c).Absolute().Top(40).Left(40).Width(220).Height(120),
				c.Theme(), 1,
			)
		})
	}, 320, 220)
	img := tt.Image()

	inside := hardEdges(img, image.Rect(70, 70, 230, 140), 30)
	outside := hardEdges(img, image.Rect(70, 10, 230, 35), 30)
	if outside < 8 {
		t.Fatalf("面板外的棋盘没有格边（%d），测试前提不成立", outside)
	}
	if inside > 2 {
		t.Fatalf("内容区没有磨砂效果：面板内仍有 %d 处硬边，面板外 %d 处", inside, outside)
	}

	// 对照组：同样的位置叠一层半透明底色（旧实现），格边应当仍在，
	// 用来证明上面的断言确实在测「模糊」而不是「变淡」。
	plain := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			ui.Box(c).Fill().Draw(checkerPainter(30))
			ui.Box(c).Absolute().Top(40).Left(40).Width(220).Height(120).Radius(GlassPaneRadius).Clip().
				Background(design.ContentSurfaceAlpha(c.Theme(), 0.5))
		})
	}, 320, 220)
	if got := hardEdges(plain.Image(), image.Rect(70, 70, 230, 140), 30); got <= 2 {
		t.Fatalf("对照组的半透明底色也抹平了格边（%d 处），断言失去区分力", got)
	}
}
