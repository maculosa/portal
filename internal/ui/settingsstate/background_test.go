// 文件：internal/ui/settingsstate/background_test.go
// 功能：验证背景设置的模式映射、预设映射与归一化 / 钳制逻辑。
// 作者：Portal
// 日期：2026-11-16

package settingsstate

import (
	"fmt"
	"reflect"
	"testing"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
)

// TestBackgroundModeMappings 验证模式显示名与取值可以双向还原。
func TestBackgroundModeMappings(t *testing.T) {
	for _, mode := range []string{
		design.BackdropAurora, design.BackdropPreset, design.BackdropSolid,
		design.BackdropGradient, design.BackdropImage, design.BackdropGlass,
		design.BackdropPaper, design.BackdropFrosted, design.BackdropBrutal, design.BackdropIllustration,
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

// TestBackgroundModeOptionsOrder 锁住背景类型下拉的顺序与集合完整性：
// 默认极光在前，四种特殊材质在后；显示名与 BackgroundModeLabel 一一对应，
// 收藏与持久化取值不因排序调整而变化。
func TestBackgroundModeOptionsOrder(t *testing.T) {
	want := []struct{ label, mode string }{
		{BackgroundAuroraLabel, design.BackdropAurora},
		{BackgroundPresetLabel, design.BackdropPreset},
		{BackgroundIllustrationLabel, design.BackdropIllustration},
		{BackgroundSolidLabel, design.BackdropSolid},
		{BackgroundGradientLabel, design.BackdropGradient},
		{BackgroundImageLabel, design.BackdropImage},
		{BackgroundPaperLabel, design.BackdropPaper},
		{BackgroundFrostedLabel, design.BackdropFrosted},
		{BackgroundBrutalLabel, design.BackdropBrutal},
		{BackgroundGlassLabel, design.BackdropGlass},
	}
	got := BackgroundModeOptions()
	if len(got) != len(want) {
		t.Fatalf("背景类型下拉有 %d 项，期望 %d 项：%q", len(got), len(want), got)
	}
	seen := map[string]bool{}
	for i, item := range want {
		if got[i] != item.label {
			t.Fatalf("第 %d 项 = %q，期望 %q", i, got[i], item.label)
		}
		if mode := BackgroundModeOfLabel(item.label); mode != item.mode {
			t.Fatalf("显示名 %q 反解为 %q，期望 %q", item.label, mode, item.mode)
		}
		if back := BackgroundModeLabel(item.mode); back != item.label {
			t.Fatalf("模式 %q 回译显示名 %q，期望 %q", item.mode, back, item.label)
		}
		if seen[item.mode] {
			t.Fatalf("模式 %q 在下拉里出现多次", item.mode)
		}
		seen[item.mode] = true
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
			want: domain.Background{Mode: design.BackdropAurora, Opacity: Float32Ptr(0.5), Angle: 135, GradientEnd: 1},
		},
		{
			name: "未知预设回落第一套",
			in:   domain.Background{Mode: design.BackdropPreset, Preset: "missing", Opacity: Float32Ptr(1)},
			want: domain.Background{
				Mode: design.BackdropPreset, Preset: firstPresetID(), Opacity: Float32Ptr(1), Angle: 135, GradientEnd: 1,
			},
		},
		{
			name: "纯色非法颜色用默认色",
			in:   domain.Background{Mode: design.BackdropSolid, Color: "#xyz", Opacity: Float32Ptr(1)},
			want: domain.Background{
				Mode: design.BackdropSolid, Color: defaultSolidColor, Opacity: Float32Ptr(1), Angle: 135, GradientEnd: 1,
			},
		},
		{
			name: "渐变非法颜色用默认色",
			in:   domain.Background{Mode: design.BackdropGradient, Opacity: Float32Ptr(1)},
			want: domain.Background{
				Mode: design.BackdropGradient, Color: defaultGradientFrom, Color2: defaultGradientTo,
				Opacity: Float32Ptr(1), Angle: 135, GradientEnd: 1,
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
				Angle: 15, GradientEnd: 1, Dim: BackgroundDimMax, ContentOpacity: Float32Ptr(ContentOpacityMin),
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

// TestBackgroundImageName 验证图片文件名解析与旧数据兼容。
func TestBackgroundImageName(t *testing.T) {
	if got := BackgroundImageName(domain.Background{}); got != "" {
		t.Fatalf("未选择图片时应为空，得到 %q", got)
	}
	if got := BackgroundImageName(domain.Background{HasImage: true}); got != "background" {
		t.Fatalf("旧数据应回退固定文件名，得到 %q", got)
	}
	if got := BackgroundImageName(domain.Background{HasImage: true, Image: "background-1"}); got != "background-1" {
		t.Fatalf("应返回记录的文件名，得到 %q", got)
	}
}

// TestAppendBackgroundHistory 验证历史去重、置顶与上限。
func TestAppendBackgroundHistory(t *testing.T) {
	var history []domain.Background
	ocean := domain.Background{Mode: design.BackdropPreset, Preset: "ocean"}
	history = AppendBackgroundHistory(history, ocean)
	history = AppendBackgroundHistory(history, domain.Background{Mode: design.BackdropSolid, Color: "#112233"})
	if len(history) != 2 || history[0].Mode != design.BackdropSolid {
		t.Fatalf("新记录应置顶：%+v", history)
	}

	// 同一身份再次使用：移动并更新参数，不新增。
	oceanAgain := ocean
	oceanAgain.Opacity = Float32Ptr(0.5)
	history = AppendBackgroundHistory(history, oceanAgain)
	if len(history) != 2 {
		t.Fatalf("重复背景不应新增：%+v", history)
	}
	if history[0].Preset != "ocean" || BackgroundOpacity(history[0]) != 0.5 {
		t.Fatalf("重复背景应置顶并更新参数：%+v", history[0])
	}

	// 默认极光不进入历史。
	history = AppendBackgroundHistory(history, domain.Background{})
	if len(history) != 2 {
		t.Fatalf("默认极光不应进入历史：%+v", history)
	}

	// 超过上限时截断。
	for i := range BackgroundHistoryLimit + 3 {
		history = AppendBackgroundHistory(history, domain.Background{
			Mode: design.BackdropSolid, Color: fmt.Sprintf("#%06X", i+1),
		})
	}
	if len(history) != BackgroundHistoryLimit {
		t.Fatalf("历史应截断到 %d 条，得到 %d", BackgroundHistoryLimit, len(history))
	}
}

// TestNormalizeBackgroundHistory 验证历史中的非法项被丢弃或修正。
func TestNormalizeBackgroundHistory(t *testing.T) {
	entries := []domain.Background{
		{}, // 默认极光，丢弃
		{Mode: design.BackdropSolid, Color: "#112233"},
		{Mode: design.BackdropSolid, Color: "#112233"}, // 重复
		{Mode: "unknown", Opacity: Float32Ptr(2)},      // 回落极光后丢弃
	}
	got := NormalizeBackgroundHistory(entries)
	if len(got) != 1 {
		t.Fatalf("应只剩一条有效记录，得到 %+v", got)
	}
	if got[0].Mode != design.BackdropSolid || got[0].Color != "#112233" {
		t.Fatalf("有效记录不正确：%+v", got[0])
	}
}

func TestNewBackgroundNormalization(t *testing.T) {
	for _, mode := range []string{design.BackdropPaper, design.BackdropFrosted, design.BackdropBrutal, design.BackdropIllustration} {
		bg := NormalizeBackground(domain.Background{Mode: mode, Preset: "missing"})
		if bg.Mode != mode {
			t.Fatalf("合法模式被回退：%q", mode)
		}
		if mode == design.BackdropIllustration && bg.Preset != design.IllustrationPresets()[0].ID {
			t.Fatal("未知插画预设未归一化")
		}
		changed := bg
		changed.Color, changed.Color2, changed.Image = "#123456", "#ABCDEF", "background-other"
		changed.Opacity = Float32Ptr(0.3)
		if BackgroundHistoryKey(bg) != BackgroundHistoryKey(changed) {
			t.Fatal("无关颜色/图片或不透明度不应产生新的风格历史")
		}
	}
	bg := NormalizeBackground(domain.Background{Mode: design.BackdropSolid, Color: "rgb(10 116 232)"})
	if bg.Color != "#0A74E8" {
		t.Fatal("合法颜色应保存为统一 HEX")
	}
	for _, preset := range design.GradientPresets() {
		bg := NormalizeBackground(domain.Background{Mode: design.BackdropGradient, Preset: preset.ID})
		if bg.Color != design.FormatHex(preset.LightFrom) || bg.Color2 != design.FormatHex(preset.LightTo) {
			t.Fatal("渐变预设缺省颜色未填充")
		}
	}
}
