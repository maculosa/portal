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

func TestBackdropStyleModes(t *testing.T) {
	modes := map[string]string{
		"paper": BackdropPaper, "frosted": BackdropFrosted,
		"brutal": BackdropBrutal, "illustration": BackdropIllustration,
	}
	for want, got := range modes {
		if got != want {
			t.Errorf("背景存储值 = %q，期望 %q", got, want)
		}
	}
}

func TestBackgroundPresetFamilies(t *testing.T) {
	seen := map[string]bool{}
	families := []struct {
		name   string
		list   func() []Preset
		lookup func(string) (Preset, bool)
		labels []string
		ids    []string
	}{
		{"legacy", BackdropPresets, BackdropPresetByID,
			[]string{"深海", "晨曦", "紫夜", "森野", "石墨"},
			[]string{"ocean", "sunrise", "violet", "forest", "graphite"}},
		{"gradient", GradientPresets, GradientPresetByID,
			[]string{"海盐", "落日", "紫霞", "青柠"},
			[]string{"gradient-seasalt", "gradient-sunset", "gradient-violet", "gradient-lime"}},
		{"illustration", IllustrationPresets, IllustrationPresetByID,
			[]string{"山峦", "海岸", "沙丘", "夜空"},
			[]string{"illustration-mountains", "illustration-coast", "illustration-dunes", "illustration-night-sky"}},
	}
	for _, family := range families {
		t.Run(family.name, func(t *testing.T) {
			presets := family.list()
			if len(presets) != len(family.labels) {
				t.Fatalf("预设数量 = %d，期望 %d", len(presets), len(family.labels))
			}
			for i, p := range presets {
				if p.ID != family.ids[i] || p.Label != family.labels[i] || seen[p.ID] {
					t.Fatalf("预设 ID/名称不稳定或重复：%+v", p)
				}
				seen[p.ID] = true
				if got, ok := family.lookup(p.ID); !ok || got != p {
					t.Fatalf("查询未返回完整预设 %q", p.ID)
				}
				if p.LightFrom == p.LightTo || p.DarkFrom == p.DarkTo || p.LightFrom == p.DarkFrom {
					t.Fatalf("预设 %q 缺少不同的明暗渐变端点", p.ID)
				}
			}
			for _, id := range []string{"", "missing", "other-family"} {
				if got, ok := family.lookup(id); ok || got != (Preset{}) {
					t.Fatalf("未知 ID %q 应返回零值、false", id)
				}
			}
		})
	}
	if _, ok := BackdropPresetByID(GradientPresets()[0].ID); ok {
		t.Fatal("渐变预设不能污染旧预设表")
	}
	if _, ok := GradientPresetByID(IllustrationPresets()[0].ID); ok {
		t.Fatal("插画预设不能污染渐变预设表")
	}
	if _, ok := IllustrationPresetByID(BackdropPresets()[0].ID); ok {
		t.Fatal("旧预设不能污染插画预设表")
	}
}

func TestNewPresetListsDoNotExposeStorage(t *testing.T) {
	for _, list := range []func() []Preset{GradientPresets, IllustrationPresets} {
		original := list()[0]
		copy := list()
		copy[0].ID = "changed"
		if list()[0] != original {
			t.Fatal("修改返回切片不应修改稳定预设表")
		}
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
