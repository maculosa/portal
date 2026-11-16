// 文件：internal/ui/settingsstate/background_test.go
// 功能：验证背景设置的模式映射、预设映射与归一化 / 钳制逻辑。
// 作者：Portal
// 日期：2026-11-16

package settingsstate

import (
	"reflect"
	"testing"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
)

// TestBackgroundModeMappings 验证模式显示名与取值可以双向还原。
func TestBackgroundModeMappings(t *testing.T) {
	for _, mode := range []string{
		design.BackdropAurora, design.BackdropPreset, design.BackdropSolid,
		design.BackdropGradient, design.BackdropImage,
	} {
		label := BackgroundModeLabel(mode)
		if got := BackgroundModeOfLabel(label); got != mode {
			t.Fatalf("模式 %q 显示名 %q 反解为 %q", mode, label, got)
		}
	}
	if got := BackgroundModeOfLabel("不存在的选项"); got != design.BackdropAurora {
		t.Fatalf("未知显示名应回落极光，得到 %q", got)
	}
}

// TestBackgroundPresetMappings 验证预设显示名与 ID 可以双向还原。
func TestBackgroundPresetMappings(t *testing.T) {
	for _, p := range design.BackdropPresets() {
		label := BackgroundPresetName(p.ID)
		if label != p.Label {
			t.Fatalf("预设 %q 显示名 = %q，期望 %q", p.ID, label, p.Label)
		}
		if got := BackgroundPresetID(label); got != p.ID {
			t.Fatalf("预设显示名 %q 反解为 %q，期望 %q", label, got, p.ID)
		}
	}
	if got := BackgroundPresetID("不存在"); got != firstPresetID() {
		t.Fatalf("未知预设应回落第一套，得到 %q", got)
	}
}

// TestNormalizeBackgroundDefaults 验证零值等价于默认极光。
func TestNormalizeBackgroundDefaults(t *testing.T) {
	got := NormalizeBackground(domain.Background{})
	if got.Mode != design.BackdropAurora {
		t.Fatalf("零值模式 = %q，期望极光", got.Mode)
	}
	if got.Opacity != nil {
		t.Fatalf("未设置不透明度时应保持 nil，得到 %v", *got.Opacity)
	}
	if BackgroundOpacity(got) != 1 || got.Angle != 135 {
		t.Fatalf("默认值不正确：%+v", got)
	}
}

// TestNormalizeBackgroundClamps 验证非法与越界值被修正。
func TestNormalizeBackgroundClamps(t *testing.T) {
	cases := []struct {
		name string
		in   domain.Background
		want domain.Background
	}{
		{
			name: "未知模式回落极光",
			in:   domain.Background{Mode: "unknown", Opacity: Float32Ptr(0.5)},
			want: domain.Background{Mode: design.BackdropAurora, Opacity: Float32Ptr(0.5), Angle: 135},
		},
		{
			name: "未知预设回落第一套",
			in:   domain.Background{Mode: design.BackdropPreset, Preset: "missing", Opacity: Float32Ptr(1)},
			want: domain.Background{
				Mode: design.BackdropPreset, Preset: firstPresetID(), Opacity: Float32Ptr(1), Angle: 135,
			},
		},
		{
			name: "纯色非法颜色用默认色",
			in:   domain.Background{Mode: design.BackdropSolid, Color: "#xyz", Opacity: Float32Ptr(1)},
			want: domain.Background{
				Mode: design.BackdropSolid, Color: defaultSolidColor, Opacity: Float32Ptr(1), Angle: 135,
			},
		},
		{
			name: "渐变非法颜色用默认色",
			in:   domain.Background{Mode: design.BackdropGradient, Opacity: Float32Ptr(1)},
			want: domain.Background{
				Mode: design.BackdropGradient, Color: defaultGradientFrom, Color2: defaultGradientTo,
				Opacity: Float32Ptr(1), Angle: 135,
			},
		},
		{
			name: "数值越界被钳制",
			in: domain.Background{
				Mode: design.BackdropImage, ImageFit: "stretch", Opacity: Float32Ptr(2),
				Angle: -5, Dim: 0.9, ContentOpacity: Float32Ptr(-1),
			},
			want: domain.Background{
				Mode: design.BackdropImage, ImageFit: design.ImageFitCover, Opacity: Float32Ptr(1),
				Angle: 15, Dim: BackgroundDimMax, ContentOpacity: Float32Ptr(ContentOpacityMin),
			},
		},
	}
	for _, tc := range cases {
		if got := NormalizeBackground(tc.in); !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%s：得到 %+v，期望 %+v", tc.name, got, tc.want)
		}
	}
}

// TestBackgroundOpacityHelpers 验证未设置与显式 0 的区别。
func TestBackgroundOpacityHelpers(t *testing.T) {
	if got := BackgroundOpacity(domain.Background{}); got != 1 {
		t.Fatalf("未设置背景不透明度应为 1，得到 %v", got)
	}
	if got := BackgroundOpacity(domain.Background{Opacity: Float32Ptr(0)}); got != 0 {
		t.Fatalf("显式 0 应保持完全透明，得到 %v", got)
	}
	if got := BackgroundContentOpacity(domain.Background{}, 0.94); got != 0.94 {
		t.Fatalf("未设置内容不透明度应使用主题默认值，得到 %v", got)
	}
	if got := BackgroundContentOpacity(domain.Background{ContentOpacity: Float32Ptr(0)}, 0.94); got != 0 {
		t.Fatalf("显式 0 应保持完全透明，得到 %v", got)
	}
}

// TestBackgroundFitMappings 验证填充方式显示名与取值可以双向还原。
func TestBackgroundFitMappings(t *testing.T) {
	for _, value := range []string{design.ImageFitCover, design.ImageFitContain} {
		label := BackgroundFitLabel(value)
		if got := BackgroundFitOfLabel(label); got != value {
			t.Fatalf("填充方式 %q 显示名 %q 反解为 %q", value, label, got)
		}
	}
}
