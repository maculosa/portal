// 文件：internal/ui/settingsstate/markdown.go
// 功能：Markdown 预览显示设置的取值映射、显示名与归一化；纯函数，不持有界面、不读写存储。
// 作者：Portal
// 日期：2026-12-30

package settingsstate

import (
	"math"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
)

// Markdown 代码高亮下拉的显示名。
const (
	MarkdownCodeAutoLabel     = "跟随主题（默认）"
	MarkdownCodeContrastLabel = "提亮标记（高对比）"
)

// MarkdownPresetOptions 返回 Markdown 预设下拉的全部选项。
//
// 返回：按 design.MarkdownPresets() 顺序排列的显示名。
func MarkdownPresetOptions() []string {
	presets := design.MarkdownPresets()
	labels := make([]string, 0, len(presets))
	for _, p := range presets {
		labels = append(labels, p.Label)
	}
	return labels
}

// MarkdownPresetID 把预设显示名反解成 ID；未知显示名回落默认 Graphite 预设。
//
// 参数：
//   - label：下拉里选中的显示名。
//
// 返回：预设 ID（非默认预设的 ID 才需要落盘，默认预设归一为空串）。
func MarkdownPresetID(label string) string {
	for _, p := range design.MarkdownPresets() {
		if p.Label == label {
			return p.ID
		}
	}
	return design.MarkdownPresetGraphite
}

// MarkdownPresetLabel 返回预设 ID 的显示名；未知 ID 回落默认 Graphite 预设的显示名。
//
// 参数：
//   - id：预设 ID（空串表示默认预设）。
//
// 返回：下拉显示名。
func MarkdownPresetLabel(id string) string {
	if p, ok := design.MarkdownPresetByID(id); ok {
		return p.Label
	}
	if p, ok := design.MarkdownPresetByID(design.MarkdownPresetGraphite); ok {
		return p.Label
	}
	return "Graphite 默认"
}

// MarkdownCodeThemeOptions 返回代码高亮下拉的全部选项。
//
// 返回：跟随主题、提亮标记。
func MarkdownCodeThemeOptions() []string {
	return []string{MarkdownCodeAutoLabel, MarkdownCodeContrastLabel}
}

// MarkdownCodeThemeLabel 返回代码高亮取值的显示名；未知取值按跟随主题处理。
//
// 参数：
//   - value：design.MarkdownCode* 取值。
//
// 返回：下拉显示名。
func MarkdownCodeThemeLabel(value string) string {
	if value == design.MarkdownCodeContrast {
		return MarkdownCodeContrastLabel
	}
	return MarkdownCodeAutoLabel
}

// MarkdownCodeThemeOfLabel 把代码高亮显示名反解成取值；未知显示名回落跟随主题。
//
// 参数：
//   - label：下拉里选中的显示名。
//
// 返回：design.MarkdownCode* 取值。
func MarkdownCodeThemeOfLabel(label string) string {
	if label == MarkdownCodeContrastLabel {
		return design.MarkdownCodeContrast
	}
	return design.MarkdownCodeAuto
}

// NormalizeMarkdownStyle 把存储值归一成可安全渲染的设置：未知预设回落默认，
// 非法链接色清空，字号与行高夹到合法区间并与预设默认值相等时归零（不写盘），
// 未知代码高亮回落跟随主题。
//
// 参数：
//   - style：portal.json 里的原始设置。
//
// 返回：归一化后的设置；零值等价于默认 Graphite 风格。
func NormalizeMarkdownStyle(style domain.MarkdownStyle) domain.MarkdownStyle {
	out := style
	if out.Preset == design.MarkdownPresetGraphite {
		out.Preset = ""
	}
	if _, ok := design.MarkdownPresetByID(out.Preset); !ok {
		out.Preset = ""
	}
	if out.LinkColor != "" {
		if color, ok := design.ParseColor(out.LinkColor); ok {
			out.LinkColor = design.FormatHex(color)
		} else {
			out.LinkColor = ""
		}
	}
	if out.FontSize > 0 {
		out.FontSize = clampFloat(out.FontSize, design.MarkdownFontSizeMin, design.MarkdownFontSizeMax)
	}
	if out.LineHeight > 0 {
		out.LineHeight = clampFloat(out.LineHeight, design.MarkdownLineHeightMin, design.MarkdownLineHeightMax)
	}
	if out.CodeTheme != design.MarkdownCodeContrast {
		out.CodeTheme = design.MarkdownCodeAuto
	}
	// 与预设默认值相同的覆盖不算自定义，归零以保持存储精简。
	base := domain.MarkdownStyle{Preset: out.Preset}
	if out.FontSize > 0 && almostEqual(out.FontSize, design.MarkdownFontSize(base)) {
		out.FontSize = 0
	}
	if out.LineHeight > 0 && almostEqual(out.LineHeight, design.MarkdownLineHeight(base)) {
		out.LineHeight = 0
	}
	return out
}

// MarkdownHasCustom 判断设置里是否有任何偏离默认的项（非默认预设、链接色、
// 字号、行高或代码高亮覆盖）。
//
// 参数：
//   - style：已归一化的 Markdown 显示设置。
//
// 返回：有自定义时为 true。
func MarkdownHasCustom(style domain.MarkdownStyle) bool {
	return style.Preset != "" || style.LinkColor != "" || style.FontSize > 0 ||
		style.LineHeight > 0 || style.CodeTheme != ""
}

// almostEqual 判断两个字号 / 行高值是否视为相等（容忍浮点误差）。
func almostEqual(a, b float32) bool {
	return math.Abs(float64(a-b)) < 0.005
}
