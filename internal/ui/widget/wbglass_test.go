// 文件：internal/ui/widget/wbglass_test.go
// 功能：工作台三处玻璃表面的退化行为测试：系统要求「减弱透明」时，
//       图标栏 / 捕捉胶囊 / Toast 都退化为不透明底 + 1px 描边，
//       不透明底的像素值等于对应的 WBGlass*Fallback。
// 作者：Portal
// 日期：2026-12-28

package widget

import (
	"image/color"
	"testing"

	"cc.banmao.portal/portal/internal/ui/design"
	"github.com/egoist/mygo/ui"
)

// wbGlassSampleRendered 在「减弱透明」下渲染一块玻璃表面，返回中心像素。
func wbGlassSampleRendered(t *testing.T, build func(c *ui.Context) ui.Element) color.RGBA {
	t.Helper()
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(design.GraphiteContent()).Children(func() {
			build(c)
		})
	}, 160, 80)
	tt.SetDark(true)
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	return tt.Image().RGBAAt(80, 40)
}

func TestWBGlassReducesTransparency(t *testing.T) {
	dark := ui.DarkTheme()
	dark.Dark = true

	cases := []struct {
		name     string
		build    func(c *ui.Context) ui.Element
		fallback ui.Color
	}{
		{"图标栏", func(c *ui.Context) ui.Element {
			return WBRailGlass(c, ui.Row(c).Fill().Background(ui.Transparent))
		}, design.WBGlassRailFallback(dark)},
		{"捕捉胶囊", func(c *ui.Context) ui.Element {
			return WBTodayHeroGlass(c, ui.Row(c).Fill().Background(ui.Transparent))
		}, design.WBGlassPillFallback(dark)},
		{"Toast", func(c *ui.Context) ui.Element {
			return WBToastGlass(c, ui.Row(c).Fill().Background(ui.Transparent))
		}, design.WBGlassToastFallback(dark)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			px := wbGlassSampleRendered(t, tc.build)
			if px.A != 255 {
				t.Fatalf("%s 退化后应完全不透明，得到 alpha=%d", tc.name, px.A)
			}
			if px.R != tc.fallback.R || px.G != tc.fallback.G || px.B != tc.fallback.B {
				t.Errorf("%s 退化底应为 %v，得到 %v", tc.name,
					[3]uint8{tc.fallback.R, tc.fallback.G, tc.fallback.B}, [3]uint8{px.R, px.G, px.B})
			}
		})
	}
}

func TestWBGlassTransparentModePaintsAboveCanvas(t *testing.T) {
	// 玻璃态（不减弱透明）下材质会盖住底下的内容底色：中心像素不应等于纯内容底。
	dark := ui.DarkTheme()
	dark.Dark = true
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(design.GraphiteContent()).Children(func() {
			WBRailGlass(c, ui.Row(c).Fill().Background(ui.Transparent).Children(func() {
				ui.Box(c).Width(40).Height(40).Background(design.GraphiteAccent())
			}))
		})
	}, 160, 80)
	tt.SetDark(true)
	shot := tt.Image()
	px := shot.RGBAAt(80, 40)
	fb := design.WBGlassRailFallback(dark)
	if px.R == fb.R && px.G == fb.G && px.B == fb.B {
		t.Error("玻璃态不应直接画成退化实底（说明没有走 glass 材质）")
	}
}

func TestReducedTransparencyHelper(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		on := ReducedTransparency(c)
		ui.Text(c, map[bool]string{true: "退化", false: "玻璃"}[on])
	}, 120, 40)
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	if !tt.HasText("退化") {
		t.Errorf("减弱透明时应报告退化：%q", tt.Texts())
	}
	tt.SetPreferences(ui.Preferences{})
	tt.Frame()
	if !tt.HasText("玻璃") {
		t.Errorf("默认应报告玻璃：%q", tt.Texts())
	}
}
