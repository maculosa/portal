package widget

import (
	"bytes"
	"image"
	"testing"

	"cc.banmao.portal/portal/internal/ui/design"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

func renderBackdropStyle(b Backdrop, dark, preview bool) *image.RGBA {
	tt := ui.NewTester(func(c *ui.Context) {
		if preview {
			ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
				PaintBackdropPreview(p, r, b, c.Theme())
			})
		} else {
			GlassBackdropWith(c, b)
		}
	}, 240, 160)
	tt.SetDark(dark)
	return tt.Image()
}

func backdropPixelDiff(a, b *image.RGBA) int {
	n := 0
	for y := range a.Bounds().Dy() {
		for x := range a.Bounds().Dx() {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				n++
			}
		}
	}
	return n
}

func backdropBrightness(img *image.RGBA) float64 {
	var sum float64
	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			c := img.RGBAAt(x, y)
			sum += 0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)
		}
	}
	return sum / float64(img.Bounds().Dx()*img.Bounds().Dy())
}

func TestBackdropPreviewSharesWindowPainting(t *testing.T) {
	cases := []Backdrop{
		DefaultBackdrop(),
		{Mode: design.BackdropPreset, Preset: design.BackdropPresets()[1], Opacity: 1},
		{Mode: design.BackdropSolid, From: ui.Hex("#466C92"), Opacity: 1},
		{Mode: design.BackdropGradient, From: ui.Hex("#DBA681"), To: ui.Hex("#8B72AB"), Angle: 75, Start: 0.2, End: 0.8, Opacity: 1},
		{Mode: design.BackdropImage, Image: testBitmap(), Fit: ui.Contain, Dim: 0.2, Opacity: 1},
		{Mode: design.BackdropImage, Opacity: 1},
		{Mode: design.BackdropPaper, Opacity: 1},
		{Mode: design.BackdropFrosted, Opacity: 1},
		{Mode: design.BackdropBrutal, Opacity: 1},
		{Mode: design.BackdropGlass, Opacity: 1},
	}
	for _, preset := range design.IllustrationPresets() {
		cases = append(cases, Backdrop{Mode: design.BackdropIllustration, Preset: preset, Opacity: 1})
	}
	for _, b := range cases {
		for _, dark := range []bool{false, true} {
			window := renderBackdropStyle(b, dark, false)
			preview := renderBackdropStyle(b, dark, true)
			if !bytes.Equal(window.Pix, preview.Pix) {
				t.Errorf("模式 %q/%q dark=%v 的预览与窗口不一致（%d 像素）", b.Mode, b.Preset.ID, dark, backdropPixelDiff(window, preview))
			}
		}
	}
}

func TestIllustrationScenesHaveDifferentGeometry(t *testing.T) {
	// 强制四个场景使用相同调色板，证明像素差异来自矢量场景而非换色渐变。
	for _, dark := range []bool{false, true} {
		var images []*image.RGBA
		for _, preset := range design.IllustrationPresets() {
			preset.LightFrom, preset.DarkFrom = ui.Hex("#8CA5BD"), ui.Hex("#142538")
			preset.LightTo, preset.DarkTo = ui.Hex("#E3DDCC"), ui.Hex("#38465A")
			preset.LightBlobs = [3]ui.Color{ui.Hex("#87A0A0"), ui.Hex("#456E77"), ui.Hex("#F7ECC4")}
			preset.DarkBlobs = [3]ui.Color{ui.Hex("#42576B"), ui.Hex("#1E3447"), ui.Hex("#E1DABE")}
			images = append(images, renderBackdropStyle(Backdrop{Mode: design.BackdropIllustration, Preset: preset, Opacity: 1}, dark, true))
		}
		for i, a := range images {
			for j := i + 1; j < len(images); j++ {
				if diff := backdropPixelDiff(a, images[j]); diff < 240*160/8 {
					t.Errorf("插画 %d 与 %d dark=%v 的几何差异不足：%d 像素", i, j, dark, diff)
				}
			}
		}
	}
}

func TestBackdropStylesAdaptToDarkTheme(t *testing.T) {
	cases := []Backdrop{
		{Mode: design.BackdropPaper, Opacity: 1},
		{Mode: design.BackdropFrosted, Opacity: 1},
		{Mode: design.BackdropBrutal, Opacity: 1},
		{Mode: design.BackdropGlass, Opacity: 1},
	}
	for _, preset := range design.IllustrationPresets() {
		cases = append(cases, Backdrop{Mode: design.BackdropIllustration, Preset: preset, Opacity: 1})
	}
	for _, b := range cases {
		light := renderBackdropStyle(b, false, true)
		dark := renderBackdropStyle(b, true, true)
		if diff := backdropPixelDiff(light, dark); diff < 240*160/2 {
			t.Errorf("%s/%s 明暗像素差异不足：%d", b.Mode, b.Preset.ID, diff)
		}
		if l, d := backdropBrightness(light), backdropBrightness(dark); d >= l-25 {
			t.Errorf("%s/%s 暗色未变暗：浅色 %.1f，暗色 %.1f", b.Mode, b.Preset.ID, l, d)
		}
	}
}

func TestGradientUsesExplicitEndpoints(t *testing.T) {
	b := Backdrop{Mode: design.BackdropGradient, Preset: design.GradientPresets()[0], From: ui.Hex("#AC3819"), To: ui.Hex("#163A97"), Angle: 90, Opacity: 1}
	for _, dark := range []bool{false, true} {
		got := renderBackdropStyle(b, dark, true)
		b.Preset = design.Preset{}
		if want := renderBackdropStyle(b, dark, true); !bytes.Equal(got.Pix, want.Pix) {
			t.Fatal("渐变不能使用预设颜色替代显式 From/To")
		}
		if left, right := got.RGBAAt(1, 80), got.RGBAAt(238, 80); left.R < 150 || right.B < 135 {
			t.Fatalf("渐变端点没有使用配置的红/蓝颜色：%v / %v", left, right)
		}
	}
}

func TestFrostedBackdropReallySamplesSource(t *testing.T) {
	for _, dark := range []bool{false, true} {
		b := Backdrop{Mode: design.BackdropFrosted, Opacity: 1}
		got := renderBackdropStyle(b, dark, false)
		raw := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
				paintFrostedSource(p, r, c.Theme().Dark)
			})
		}, 240, 160)
		raw.SetDark(dark)
		if diff := backdropPixelDiff(got, raw.Image()); diff < 240*160/5 {
			t.Fatalf("磨砂没有真实模糊取样源（dark=%v，差异 %d）", dark, diff)
		}
		// 独立 Material 对照：应与窗口背景中的真实 18 DIP 取样完全一致。
		reference := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
				paintFrostedSource(p, r, c.Theme().Dark)
			}).Radius(design.RadiusMD).Clip().Children(func() {
				ui.Box(c).Absolute().Fill().Material(glass.Blur{Radius: 18})
			})
		}, 240, 160)
		reference.SetDark(dark)
		if !bytes.Equal(got.Pix, reference.Image().Pix) {
			t.Fatal("窗口磨砂不等于采样背景的 glass.Blur{Radius: 18}")
		}
	}
	// 正文不属于背景组：不受其透明度或 Blur 影响。
	tt := ui.NewTester(func(c *ui.Context) {
		GlassBackdropWith(c, Backdrop{Mode: design.BackdropFrosted, Opacity: 0.3}).Children(func() {
			ui.Box(c).Width(40).Height(40).Background(ui.RGB(255, 0, 0))
		})
	}, 240, 160)
	if c := tt.Image().RGBAAt(39, 20); c.R != 255 || c.G != 0 || c.B != 0 {
		t.Fatalf("正文边缘被模糊或变透明：%v", c)
	}
}

func TestPaperHasDeterministicFibers(t *testing.T) {
	for _, dark := range []bool{false, true} {
		b := Backdrop{Mode: design.BackdropPaper, Opacity: 1}
		got := renderBackdropStyle(b, dark, true)
		if again := renderBackdropStyle(b, dark, true); !bytes.Equal(got.Pix, again.Pix) {
			t.Fatal("仿纸纹理不能逐帧随机闪烁")
		}
		plain := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
				from, to := ui.Hex("#F4EFE4"), ui.Hex("#EAE1D0")
				if c.Theme().Dark {
					from, to = ui.Hex("#282623"), ui.Hex("#211F1C")
				}
				p.FillGradient(r, ui.LinearGradient{From: from, To: to, Angle: 135, Oklab: true}, 0)
			})
		}, 240, 160)
		plain.SetDark(dark)
		if diff := backdropPixelDiff(got, plain.Image()); diff < 500 {
			t.Fatalf("纸张缺少可见颗粒/纤维（dark=%v，差异 %d）", dark, diff)
		}
	}
}

func TestBrutalHasHardBorderAndShadow(t *testing.T) {
	for _, dark := range []bool{false, true} {
		img := renderBackdropStyle(Backdrop{Mode: design.BackdropBrutal, Opacity: 1}, dark, true)
		ink := ui.Hex("#161616")
		if dark {
			ink = ui.Hex("#F4EEDB")
		}
		for _, pt := range []image.Point{{7, 80}, {101, 40}} {
			c := img.RGBAAt(pt.X, pt.Y)
			if c.R != ink.R || c.G != ink.G || c.B != ink.B {
				t.Errorf("粗边框/硬阴影 dark=%v 在 %v 应为墨色，得到 %v", dark, pt, c)
			}
		}
	}
}

func TestBackdropPreviewClipsOffsetScenes(t *testing.T) {
	for _, mode := range []string{design.BackdropPaper, design.BackdropFrosted, design.BackdropBrutal, design.BackdropIllustration} {
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Background(ui.RGB(255, 0, 255)).Draw(func(p *ui.Painter, _ ui.Rect) {
				b := Backdrop{Mode: mode, Preset: design.IllustrationPresets()[0], Opacity: 1}
				PaintBackdropPreview(p, ui.Rect{X: 30, Y: 20, W: 180, H: 110}, b, c.Theme())
				PaintBackdropPreview(p, ui.Rect{W: 0, H: 0}, b, nil)
			})
		}, 240, 160)
		img := tt.Image()
		for _, pt := range []image.Point{{29, 80}, {210, 80}, {120, 19}, {120, 130}} {
			if c := img.RGBAAt(pt.X, pt.Y); c.R != 255 || c.G != 0 || c.B != 255 {
				t.Errorf("预览 %s 越过 r 绘制：%v = %v", mode, pt, c)
			}
		}
	}
}

func TestIllustrationUnknownIDFallsBackToMountains(t *testing.T) {
	b := Backdrop{Mode: design.BackdropIllustration, Preset: design.Preset{ID: "missing"}, Opacity: 1}
	got := renderBackdropStyle(b, false, true)
	b.Preset = design.IllustrationPresets()[0]
	if want := renderBackdropStyle(b, false, true); !bytes.Equal(got.Pix, want.Pix) {
		t.Fatal("未知插画 ID 应回退至山峦场景")
	}
}
