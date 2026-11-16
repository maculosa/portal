// 文件：internal/ui/settingsstate/background.go
// 功能：窗口背景的取值映射、显示名与归一化；纯函数，不持有界面、不读写存储。
// 作者：Portal
// 日期：2026-11-16

package settingsstate

import (
	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
)

// 背景不透明度 / 暗化 / 内容面板不透明度的取值范围。
// 不透明度允许 0（完全透明）；内容面板未设置时沿用主题默认值。
const (
	BackgroundOpacityMin = 0.0
	BackgroundOpacityMax = 1.0
	BackgroundDimMax     = 0.6
	ContentOpacityMin    = 0.0
	ContentOpacityMax    = 1.0
)

// 纯色与渐变的默认颜色：只在用户尚未选色时兜底，不随主题变化。
const (
	defaultSolidColor   = "#E9EEF6"
	defaultGradientFrom = "#E7EDF6"
	defaultGradientTo   = "#F1ECF5"
)

// 背景模式的显示名。
const (
	BackgroundAuroraLabel   = "极光（默认）"
	BackgroundPresetLabel   = "内置预设"
	BackgroundSolidLabel    = "纯色"
	BackgroundGradientLabel = "渐变"
	BackgroundImageLabel    = "图片"

	BackgroundFitCoverLabel   = "铺满"
	BackgroundFitContainLabel = "适应"
)

// BackgroundModeOptions 返回背景类型下拉的全部选项。
//
// 返回：按下拉顺序排列的显示名。
func BackgroundModeOptions() []string {
	return []string{
		BackgroundAuroraLabel,
		BackgroundPresetLabel,
		BackgroundSolidLabel,
		BackgroundGradientLabel,
		BackgroundImageLabel,
	}
}

// BackgroundModeLabel 返回模式对应的显示名；未知模式按极光处理。
//
// 参数：
//   - mode：design.Backdrop* 取值。
//
// 返回：下拉显示名。
func BackgroundModeLabel(mode string) string {
	switch mode {
	case design.BackdropPreset:
		return BackgroundPresetLabel
	case design.BackdropSolid:
		return BackgroundSolidLabel
	case design.BackdropGradient:
		return BackgroundGradientLabel
	case design.BackdropImage:
		return BackgroundImageLabel
	default:
		return BackgroundAuroraLabel
	}
}

// BackgroundModeOfLabel 把下拉显示名反解成模式；未知显示名回落极光。
//
// 参数：
//   - label：下拉里选中的显示名。
//
// 返回：design.Backdrop* 取值。
func BackgroundModeOfLabel(label string) string {
	switch label {
	case BackgroundPresetLabel:
		return design.BackdropPreset
	case BackgroundSolidLabel:
		return design.BackdropSolid
	case BackgroundGradientLabel:
		return design.BackdropGradient
	case BackgroundImageLabel:
		return design.BackdropImage
	default:
		return design.BackdropAurora
	}
}

// BackgroundPresetOptions 返回内置预设的显示名列表。
//
// 返回：按展示顺序排列的预设名。
func BackgroundPresetOptions() []string {
	presets := design.BackdropPresets()
	labels := make([]string, 0, len(presets))
	for _, p := range presets {
		labels = append(labels, p.Label)
	}
	return labels
}

// BackgroundPresetID 把预设显示名反解成 ID；未知显示名回落第一套。
//
// 参数：
//   - label：预设显示名。
//
// 返回：预设 ID。
func BackgroundPresetID(label string) string {
	for _, p := range design.BackdropPresets() {
		if p.Label == label {
			return p.ID
		}
	}
	return firstPresetID()
}

// BackgroundPresetLabel 返回预设 ID 的显示名；未知 ID 回落第一套。
//
// 参数：
//   - id：预设 ID。
//
// 返回：预设显示名。
func BackgroundPresetName(id string) string {
	if p, ok := design.BackdropPresetByID(id); ok {
		return p.Label
	}
	if p, ok := design.BackdropPresetByID(firstPresetID()); ok {
		return p.Label
	}
	return ""
}

// BackgroundFitOptions 返回图片填充方式下拉的选项。
//
// 返回：铺满 / 适应。
func BackgroundFitOptions() []string {
	return []string{BackgroundFitCoverLabel, BackgroundFitContainLabel}
}

// BackgroundFitLabel 返回填充方式的显示名；未知值按铺满处理。
//
// 参数：
//   - value：design.ImageFit* 取值。
//
// 返回：下拉显示名。
func BackgroundFitLabel(value string) string {
	if value == design.ImageFitContain {
		return BackgroundFitContainLabel
	}
	return BackgroundFitCoverLabel
}

// BackgroundFitOfLabel 把填充方式显示名反解成取值；未知显示名回落铺满。
//
// 参数：
//   - label：下拉里选中的显示名。
//
// 返回：design.ImageFit* 取值。
func BackgroundFitOfLabel(label string) string {
	if label == BackgroundFitContainLabel {
		return design.ImageFitContain
	}
	return design.ImageFitCover
}

// NormalizeBackground 把存储值归一成可安全绘制的设置：未知模式 / 预设回退默认，
// 数值钳到合法区间，非法颜色用默认色，图片填充方式只接受铺满 / 适应。
// 零值仍表示内置极光背景。
//
// 参数：
//   - b：portal.json 里的原始设置。
//
// 返回：归一化后的设置。
func NormalizeBackground(b domain.Background) domain.Background {
	out := b
	switch b.Mode {
	case design.BackdropPreset:
		if _, ok := design.BackdropPresetByID(b.Preset); !ok {
			out.Preset = firstPresetID()
		}
	case design.BackdropSolid:
		out.Color = normalizeColor(b.Color, defaultSolidColor)
	case design.BackdropGradient:
		out.Color = normalizeColor(b.Color, defaultGradientFrom)
		out.Color2 = normalizeColor(b.Color2, defaultGradientTo)
	case design.BackdropImage:
		if b.ImageFit != design.ImageFitContain {
			out.ImageFit = design.ImageFitCover
		}
	default:
		out.Mode = design.BackdropAurora
	}

	if out.Angle == 0 {
		out.Angle = 135
	}
	out.Angle = clampFloat(out.Angle, 15, 360)
	if out.Opacity != nil {
		opacity := clampFloat(*out.Opacity, BackgroundOpacityMin, BackgroundOpacityMax)
		out.Opacity = &opacity
	}
	out.Dim = clampFloat(out.Dim, 0, BackgroundDimMax)
	if out.ContentOpacity != nil {
		opacity := clampFloat(*out.ContentOpacity, ContentOpacityMin, ContentOpacityMax)
		out.ContentOpacity = &opacity
	}
	return out
}

// BackgroundOpacity 返回背景不透明度的有效值：未设置时视为完全不透明。
//
// 参数：
//   - b：背景设置。
//
// 返回：0~1 的不透明度。
func BackgroundOpacity(b domain.Background) float32 {
	if b.Opacity == nil {
		return 1
	}
	return clampFloat(*b.Opacity, BackgroundOpacityMin, BackgroundOpacityMax)
}

// BackgroundContentOpacity 返回内容面板不透明度的有效值。
//
// 参数：
//   - b：背景设置；
//   - fallback：未设置时的主题默认值。
//
// 返回：0~1 的不透明度；0 表示完全透明。
func BackgroundContentOpacity(b domain.Background, fallback float32) float32 {
	if b.ContentOpacity == nil {
		return fallback
	}
	return clampFloat(*b.ContentOpacity, ContentOpacityMin, ContentOpacityMax)
}

// Float32Ptr 返回 v 的指针，便于构造可选浮点设置。
//
// 参数：
//   - v：数值。
//
// 返回：指向 v 的指针。
func Float32Ptr(v float32) *float32 { return &v }

// firstPresetID 返回第一套内置预设的 ID；预设表为空时返回空串。
func firstPresetID() string {
	if presets := design.BackdropPresets(); len(presets) > 0 {
		return presets[0].ID
	}
	return ""
}

// normalizeColor 返回合法颜色文本；非法或为空时用 fallback。
func normalizeColor(value, fallback string) string {
	if _, ok := design.ParseHexColor(value); ok {
		return value
	}
	return fallback
}

// clampFloat 把 v 限制在 [lo, hi] 区间内。
func clampFloat(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
