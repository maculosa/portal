// 文件：internal/ui/design/background_test.go
// 功能：验证内置预设查询、十六进制颜色解析与内容面板不透明度计算。
// 作者：Portal
// 日期：2026-11-16

package design

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestParseHexColor 覆盖合法与非法颜色文本，确保非法输入不 panic。
func TestParseHexColor(t *testing.T) {
	cases := []struct {
		in   string
		want ui.Color
		ok   bool
	}{
		{"#0a74e8", ui.RGB(10, 116, 232), true},
		{"0A74E8", ui.RGB(10, 116, 232), true},
		{" #abc ", ui.RGB(170, 187, 204), true},
		{"#12345", ui.Color{}, false},
		{"#gggggg", ui.Color{}, false},
		{"", ui.Color{}, false},
	}
	for _, tc := range cases {
		got, ok := ParseHexColor(tc.in)
		if ok != tc.ok {
			t.Fatalf("ParseHexColor(%q) ok = %v，期望 %v", tc.in, ok, tc.ok)
		}
		if ok && got != tc.want {
			t.Fatalf("ParseHexColor(%q) = %v，期望 %v", tc.in, got, tc.want)
		}
	}
}

// TestBackdropPresetByID 验证预设按 ID 命中，未知 ID 返回 false。
func TestBackdropPresetByID(t *testing.T) {
	for _, p := range BackdropPresets() {
		got, ok := BackdropPresetByID(p.ID)
		if !ok || got.ID != p.ID {
			t.Fatalf("预置 %q 未命中", p.ID)
		}
	}
	if _, ok := BackdropPresetByID("missing"); ok {
		t.Fatal("未知预设不应命中")
	}
}

// TestContentSurfaceAlpha 验证只替换透明度，保留 RGB；负数表示未设置，0 表示完全透明。
func TestContentSurfaceAlpha(t *testing.T) {
	for _, th := range []*ui.Theme{ui.LightTheme(), ui.DarkTheme()} {
		base := ContentSurface(th)
		if got := ContentSurfaceAlpha(th, -1); got != base {
			t.Fatalf("未设置时应沿用默认底色：base=%v got=%v", base, got)
		}
		got := ContentSurfaceAlpha(th, 0.8)
		if got.R != base.R || got.G != base.G || got.B != base.B {
			t.Fatalf("RGB 不应变化：base=%v got=%v", base, got)
		}
		if got.A >= base.A {
			t.Fatalf("透明度未降低：base.A=%d got.A=%d", base.A, got.A)
		}
		if transparent := ContentSurfaceAlpha(th, 0); transparent.A != 0 {
			t.Fatalf("0 应为完全透明，得到 A=%d", transparent.A)
		}
	}
}

// TestFormatHex 验证颜色格式化为 #RRGGBB，且忽略透明度。
func TestFormatHex(t *testing.T) {
	cases := []struct {
		in   ui.Color
		want string
	}{
		{ui.RGBA(10, 116, 232, 255), "#0A74E8"},
		{ui.RGBA(0, 0, 0, 0), "#000000"},
		{ui.RGB(255, 255, 255), "#FFFFFF"},
	}
	for _, tc := range cases {
		if got := FormatHex(tc.in); got != tc.want {
			t.Fatalf("FormatHex(%v) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}
