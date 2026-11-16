// 文件：internal/ui/design/color_test.go
// 功能：验证颜色输入的合法/非法结构、格式化精度与任意输入安全性。
// 作者：Portal
// 日期：2026-11-16

package design

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestParseColorValid(t *testing.T) {
	cases := []struct {
		in   string
		want ui.Color
	}{
		{"#abc", ui.RGB(170, 187, 204)},
		{"ABC", ui.RGB(170, 187, 204)},
		{"#0a74e8", ui.RGB(10, 116, 232)},
		{"0A74E8", ui.RGB(10, 116, 232)},
		{" \t#AbC\n", ui.RGB(170, 187, 204)},
		{"rgb(10,116,232)", ui.RGB(10, 116, 232)},
		{" RGB( 10 , 116 , 232 ) \n", ui.RGB(10, 116, 232)},
		{"rgb(10 116 232)", ui.RGB(10, 116, 232)},
		{"rgb(\t10\n116\r\n232\f)", ui.RGB(10, 116, 232)},
		{"rgb(100% 0% 0%)", ui.RGB(255, 0, 0)},
		{"rgb(100%, 50%, 0%)", ui.RGB(255, 128, 0)},
		{"rgb(255 50% 0)", ui.RGB(255, 128, 0)},
		{"rgb(+1e1 1.16E2 232)", ui.RGB(10, 116, 232)},
		{"rgb(.5, 1.5, 254.5)", ui.RGB(1, 2, 255)},
		{"rgb(-0, +0, 0)", ui.RGB(0, 0, 0)},
		{"rgb(+1e2% 0% 0%)", ui.RGB(255, 0, 0)},
		{"hsl(210, 60%, 50%)", ui.RGB(51, 128, 204)},
		{"hsl(210deg 60% 50%)", ui.RGB(51, 128, 204)},
		{" HSL(210DEG, 60%, 50%) ", ui.RGB(51, 128, 204)},
		{"hsl(-150 60% 50%)", ui.RGB(51, 128, 204)},
		{"hsl(930deg, 60%, 50%)", ui.RGB(51, 128, 204)},
		{"hsl(360000000000210deg 60% 50%)", ui.RGB(51, 128, 204)},
		{"hsl(.5turn 100% 50%)", ui.RGB(0, 255, 255)},
		{"hsl(-.5TURN, 100%, 50%)", ui.RGB(0, 255, 255)},
		{"hsl(2.5turn 100% 50%)", ui.RGB(0, 255, 255)},
		{"hsl(3.141592653589793rad 100% 50%)", ui.RGB(0, 255, 255)},
		{"hsl(-3.141592653589793RAD, 100%, 50%)", ui.RGB(0, 255, 255)},
		{"hsl(7.853981633974483rad 100% 50%)", ui.RGB(128, 255, 0)},
		{"hsl(+2.1e2deg 6e1% 5e1%)", ui.RGB(51, 128, 204)},
		{"hsl(\n210\t60%\f50%\r)", ui.RGB(51, 128, 204)},
		{"hsl(120, 0%, 50%)", ui.RGB(128, 128, 128)},
		{"hsl(0 100% 0%)", ui.RGB(0, 0, 0)},
		{"hsl(0 100% 100%)", ui.RGB(255, 255, 255)},
		{"hsl(-720, 100%, 50%)", ui.RGB(255, 0, 0)},
		// 有限大色相先取模，不能因 float32 转换或单位换算而变成 Inf。
		{"hsl(1e308turn 100% 50%)", ui.RGB(255, 0, 0)},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got, ok := ParseColor(tc.in)
			if !ok || got != tc.want {
				t.Fatalf("ParseColor(%q) = %v, %v; want %v, true", tc.in, got, ok, tc.want)
			}
		})
	}
}

func TestParseColorInvalid(t *testing.T) {
	cases := []string{
		"", " \t\n", "red", "transparent", "#", "#12", "#abcd", "#12345",
		"#12345678", "12345678", "#gggggg", "##abc", "#a bc",
		"rgb", "rgb(", "rgb)", "rgb()", "rgb(10,116,232", "rgb10,116,232)",
		"rgb (10 116 232)", "rgb(10 116 232))", "rgb((10 116 232))", "rgb(10 116 232)junk",
		"rgb(10 116)", "rgb(10,116)", "rgb(10 116 232 1)", "rgb(10,116,232,1)",
		"rgb(10,116 232)", "rgb(10 116,232)", "rgb(10,116,232 1)",
		"rgb(10,,232)", "rgb(,116,232)", "rgb(10,116,)", "rgb(10,116,232,)",
		"rgb(10;116;232)", "rgb(10/116/232)", "rgb(10\v116 232)", "rgb(10\u00a0116 232)",
		"rgb(-1 0 0)", "rgb(0 -0.1 0)", "rgb(0 0 256)", "rgb(255.001 0 0)",
		"rgb(100.001% 0% 0%)", "rgb(0% -1% 0%)", "rgb(0% 0% 101%)",
		"rgb(100%,0,0)", "rgb(255,0%,0%)", "rgb(10 %,0%,0%)", "rgb(10%% 0% 0%)",
		"rgb(10deg 116 232)", "rgb(0x10 0 0)", "rgb(0x1p2 0 0)", "rgb(1_0 0 0)",
		"rgb(1. 0 0)", "rgb(. 0 0)", "rgb(1e 0 0)", "rgb(1e+ 0 0)", "rgb(--1 0 0)",
		"rgb(NaN 0 0)", "rgb(0 INF 0)", "rgb(0 0 -Infinity)", "rgb(1e309 0 0)",
		"rgb(1e309% 0% 0%)", "rgb(" + strings.Repeat("9", 400) + " 0 0)",
		"rgba(10,116,232,1)", "rgba(10 116 232)", "rgb(10 116 232 / 1)",
		"rgb(10 116 232/0)", "rgb(10,116,232 / 100%)", "rgb(10 116 232 /)",
		"hsl()", "hsl(210 60% 50%", "hsl 210 60% 50%)", "hsl(210 60% 50%))",
		"hsl(210 60%)", "hsl(210 60% 50% 1)", "hsl(210,60%,50%,1)",
		"hsl(210,60% 50%)", "hsl(210 60%,50%)", "hsl(210,,50%)", "hsl(210,60%,)",
		"hsl(210 60 50%)", "hsl(210 60% 50)", "hsl(210 -1% 50%)", "hsl(210 101% 50%)",
		"hsl(210 60% -0.1%)", "hsl(210 60% 100.001%)", "hsl(210% 60% 50%)",
		"hsl(210 deg 60% 50%)", "hsl(210grad 60% 50%)", "hsl(210degrad 60% 50%)",
		"hsl(210 60 % 50%)", "hsl(210 60%% 50%)", "hsl(0x1p2 60% 50%)",
		"hsl(NaN 60% 50%)", "hsl(Infdeg 60% 50%)", "hsl(-Infturn 60% 50%)",
		"hsl(210 NaN% 50%)", "hsl(210 60% Infinity%)", "hsl(210 1e309% 50%)",
		"hsl(1e309 60% 50%)", "hsl(-1e309deg 60% 50%)", "hsl(1e309turn 60% 50%)",
		"hsl(1e309rad 60% 50%)", "hsl(" + strings.Repeat("9", 400) + "deg 60% 50%)",
		"hsla(210,60%,50%,1)", "hsla(210 60% 50%)", "hsl(210 60% 50% / 1)",
		"hsl(210,60%,50%,100%)", "hsl(210 60% 50%/0)", "hsl(210 60% 50% /)",
		"rgb(\x00 0 0)", "\xffrgb(0 0 0)", "hsl(\xff 0% 0%)",
	}
	for _, in := range cases {
		t.Run(in, func(t *testing.T) {
			if got, ok := ParseColor(in); ok || got != (ui.Color{}) {
				t.Fatalf("ParseColor(%q) = %v, %v; want zero, false", in, got, ok)
			}
		})
	}
}

func TestFormatRGB(t *testing.T) {
	cases := []struct {
		in   ui.Color
		want string
	}{
		{ui.RGB(10, 116, 232), "rgb(10, 116, 232)"},
		{ui.RGB(255, 255, 255), "rgb(255, 255, 255)"},
		{ui.RGBA(0, 0, 0, 0), "rgb(0, 0, 0)"},
		{ui.RGBA(10, 116, 232, 0.5), "rgb(10, 116, 232)"},
	}
	for _, tc := range cases {
		if got := FormatRGB(tc.in); got != tc.want {
			t.Fatalf("FormatRGB(%v) = %q; want %q", tc.in, got, tc.want)
		}
	}
}

func TestFormatHSL(t *testing.T) {
	cases := []struct {
		in   ui.Color
		want string
	}{
		{ui.RGB(0, 0, 0), "hsl(0, 0%, 0%)"},
		{ui.RGB(255, 255, 255), "hsl(0, 0%, 100%)"},
		{ui.RGB(128, 128, 128), "hsl(0, 0%, 50.196%)"},
		{ui.RGB(255, 0, 0), "hsl(0, 100%, 50%)"},
		{ui.RGB(0, 255, 0), "hsl(120, 100%, 50%)"},
		{ui.RGB(0, 0, 255), "hsl(240, 100%, 50%)"},
		{ui.RGB(255, 0, 255), "hsl(300, 100%, 50%)"},
		{ui.RGBA(0, 255, 255, 0), "hsl(180, 100%, 50%)"},
		{ui.RGBA(255, 255, 0, 0.5), "hsl(60, 100%, 50%)"},
		{ui.RGB(10, 116, 232), "hsl(211.351, 91.736%, 47.451%)"},
	}
	for _, tc := range cases {
		if got := FormatHSL(tc.in); got != tc.want {
			t.Fatalf("FormatHSL(%v) = %q; want %q", tc.in, got, tc.want)
		}
	}
}

func checkColorRoundTrip(t *testing.T, c ui.Color) {
	t.Helper()
	formats := []struct {
		text      string
		tolerance int
	}{
		{FormatHex(c), 0}, {FormatRGB(c), 0}, {FormatHSL(c), 1},
	}
	for _, format := range formats {
		got, ok := ParseColor(format.text)
		if !ok || got.A != 255 {
			t.Fatalf("ParseColor(%q) = %v, %v; want opaque color", format.text, got, ok)
		}
		wantRGB := [3]uint8{c.R, c.G, c.B}
		gotRGB := [3]uint8{got.R, got.G, got.B}
		for i, want := range wantRGB {
			delta := int(gotRGB[i]) - int(want)
			if delta < -format.tolerance || delta > format.tolerance {
				t.Fatalf("roundtrip %v -> %q -> %v: channel %d error %d", c, format.text, got, i, delta)
			}
		}
	}
}

func TestColorRoundTrip(t *testing.T) {
	// 色立方覆盖极值、接近极值、近灰和所有色相分支。
	levels := []uint8{0, 1, 2, 7, 15, 31, 63, 64, 127, 128, 191, 192, 223, 239, 247, 253, 254, 255}
	for _, r := range levels {
		for _, g := range levels {
			for _, b := range levels {
				checkColorRoundTrip(t, ui.RGB(r, g, b))
			}
		}
	}
	for v := 0; v < 256; v++ {
		checkColorRoundTrip(t, ui.RGB(uint8(v), uint8(v), uint8(v)))
	}
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 4096; i++ {
		checkColorRoundTrip(t, ui.RGBA(uint8(rng.Intn(256)), uint8(rng.Intn(256)), uint8(rng.Intn(256)), rng.Float32()))
	}
}

func FuzzParseColor(f *testing.F) {
	for _, seed := range []string{
		"", "#abc", "0A74E8", " RGB(10,116,232) ", "rgb(10 116 232)",
		"rgb(100% 0% 0%)", "rgb(255 50% 0)", "rgb(.5 1.5 254.5)",
		"hsl(210,60%,50%)", "HSL(-150deg 60% 50%)", "hsl(.5turn 100% 50%)",
		"hsl(3.141592653589793rad 100% 50%)", "hsl(1e308turn 100% 50%)",
		"rgb(1,2 3)", "rgb(1 2 3 / 1)", "rgba(1,2,3,1)", "#12345678",
		"hsl(210 60 50%)", "hsl(1e309deg 60% 50%)", "rgb(NaN 0 0)",
		"rgb(" + strings.Repeat("9", 400) + " 0 0)", "rgb(\xff 0 0)", "\x00\xff",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		c, ok := ParseColor(s) // panic 会直接导致 fuzz 失败，无需 recover 掩盖。
		if !ok {
			if c != (ui.Color{}) {
				t.Fatalf("invalid input %q returned nonzero color %v", s, c)
			}
			return
		}
		if c.A != 255 {
			t.Fatalf("input %q returned nonopaque color %v", s, c)
		}
		checkColorRoundTrip(t, c)
	})
}
