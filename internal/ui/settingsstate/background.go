// 文件：internal/ui/settingsstate/background.go
// 功能：窗口背景的取值映射、显示名与归一化；纯函数，不持有界面、不读写存储。
// 作者：Portal
// 日期：2026-11-16

package settingsstate

import (
	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
)

// BackgroundHistoryLimit 是「最近使用」保留的最大条数。
const BackgroundHistoryLimit = 8

// legacyBackgroundImageName 是 v1.5.1 及更早版本使用的固定图片文件名。
const legacyBackgroundImageName = "background"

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
	BackgroundAuroraLabel       = "极光（默认）"
	BackgroundPresetLabel       = "内置预设"
	BackgroundSolidLabel        = "纯色"
	BackgroundGradientLabel     = "渐变"
	BackgroundImageLabel        = "图片"
	BackgroundGlassLabel        = "液态玻璃"
	BackgroundPaperLabel        = "仿纸"
	BackgroundFrostedLabel      = "磨砂玻璃"
	BackgroundBrutalLabel       = "巨核（新粗野主义）"
	BackgroundIllustrationLabel = "插画"

	BackgroundFitCoverLabel   = "铺满"
	BackgroundFitContainLabel = "适应"
)

// BackgroundModeOptions 返回背景类型下拉的全部选项：从默认到特殊材质排列，
// 常用的在前的顺序便于扫读；字符串集合与持久化取值不变。
//
// 返回：按下拉顺序排列的显示名。
func BackgroundModeOptions() []string {
	return []string{
		BackgroundAuroraLabel,
		BackgroundPresetLabel,
		BackgroundIllustrationLabel,
		BackgroundSolidLabel,
		BackgroundGradientLabel,
		BackgroundImageLabel,
		BackgroundPaperLabel,
		BackgroundFrostedLabel,
		BackgroundBrutalLabel,
		BackgroundGlassLabel,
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
	case design.BackdropGlass:
		return BackgroundGlassLabel
	case design.BackdropPaper:
		return BackgroundPaperLabel
	case design.BackdropFrosted:
		return BackgroundFrostedLabel
	case design.BackdropBrutal:
		return BackgroundBrutalLabel
	case design.BackdropIllustration:
		return BackgroundIllustrationLabel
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
	case BackgroundGlassLabel:
		return design.BackdropGlass
	case BackgroundPaperLabel:
		return design.BackdropPaper
	case BackgroundFrostedLabel:
		return design.BackdropFrosted
	case BackgroundBrutalLabel:
		return design.BackdropBrutal
	case BackgroundIllustrationLabel:
		return design.BackdropIllustration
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
	case design.BackdropPaper, design.BackdropFrosted, design.BackdropBrutal:
	case design.BackdropIllustration:
		if _, ok := design.IllustrationPresetByID(b.Preset); !ok {
			out.Preset = design.IllustrationPresets()[0].ID
		}
	case design.BackdropSolid:
		out.Color = normalizeColor(b.Color, defaultSolidColor)
	case design.BackdropGradient:
		from, to := defaultGradientFrom, defaultGradientTo
		if p, ok := design.GradientPresetByID(b.Preset); ok {
			from, to = design.FormatHex(p.LightFrom), design.FormatHex(p.LightTo)
		}
		out.Color = normalizeColor(b.Color, from)
		out.Color2 = normalizeColor(b.Color2, to)
	case design.BackdropImage:
		if b.ImageFit != design.ImageFitContain {
			out.ImageFit = design.ImageFitCover
		}
	case design.BackdropGlass:
		// 玻璃模式没有额外参数，整层不绘制，由窗口材质透出。
		// 正文面板默认降到 70%：沿用主题默认（近100%）会把窗口材质整个盖住，
		// 用户会觉得「选了没生效」。手动调过的值不覆盖。
		if out.ContentOpacity == nil {
			glassOpacity := float32(0.7)
			out.ContentOpacity = &glassOpacity
		}
	default:
		out.Mode = design.BackdropAurora
	}

	if out.Angle == 0 {
		out.Angle = 135
	}
	out.Angle = clampFloat(out.Angle, 15, 360)
	out.GradientStart, out.GradientEnd = gradientRange(out.GradientStart, out.GradientEnd)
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

// MinWindowOpacity 是窗口整体不透明度的下限。背景可以调到完全透明，
// 但窗口本身不低于这个值，否则正文会整片浮在桌面之上、对比度不受控。
const MinWindowOpacity = 0.75

// WindowOpacity 把背景不透明度线性映射到窗口整体不透明度。
//
// 映射区间是 75%..100%：背景 100% 时整窗不透明，背景降到 0 时整窗停在
// 下限。用线性映射而不是直接取 max，是为了避免滑杆在低段完全不动
// （那样拖动时窗口毫无反馈），同时仍然保留下限。
//
// 参数：
//   - background：背景不透明度，取值 0..1，越界会被钳住。
//
// 返回：窗口不透明度，取值 MinWindowOpacity..1。
func WindowOpacity(background float32) float64 {
	v := float64(clampFloat(background, 0, 1))
	return MinWindowOpacity + (1-MinWindowOpacity)*v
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

// GradientRange 返回渐变起止位置的有效值，保证 start < end。
//
// 参数：
//   - bg：背景设置。
//
// 返回：起止位置（0~1）。
func GradientRange(bg domain.Background) (float32, float32) {
	return gradientRange(bg.GradientStart, bg.GradientEnd)
}

// gradientRange 归一化渐变起止位置：end 为 0 视为 1，且至少比 start 大 0.05。
func gradientRange(start, end float32) (float32, float32) {
	start = clampFloat(start, 0, 0.95)
	if end == 0 {
		end = 1
	}
	end = clampFloat(end, 0.05, 1)
	if end < start+0.05 {
		end = start + 0.05
	}
	if end > 1 {
		end = 1
		if start > 0.95 {
			start = 0.95
		}
	}
	return start, end
}

// BackgroundImageName 返回背景图片的文件名；未选择图片时为空串。
// 兼容旧数据：HasImage 为真但未记录文件名时，使用固定文件名 background。
//
// 参数：
//   - b：背景设置。
//
// 返回：数据目录内的文件名。
func BackgroundImageName(b domain.Background) string {
	if !b.HasImage {
		return ""
	}
	if b.Image != "" {
		return b.Image
	}
	return legacyBackgroundImageName
}

// BackgroundHistoryKey 返回判断「是否为同一套背景」的键。
// 只包含模式和颜色 / 预设 / 图片，不包含不透明度等可微调参数，
// 这样拖动滑杆只会更新最近一条记录，不会刷满历史。
//
// 参数：
//   - b：背景设置。
//
// 返回：稳定的字符串键；默认极光返回空串。
func BackgroundHistoryKey(b domain.Background) string {
	switch b.Mode {
	case design.BackdropAurora:
		return ""
	case design.BackdropPreset, design.BackdropIllustration:
		return b.Mode + "|" + b.Preset
	case design.BackdropSolid:
		return b.Mode + "|" + b.Color
	case design.BackdropGradient:
		return b.Mode + "|" + b.Color + "|" + b.Color2
	case design.BackdropImage:
		return b.Mode + "|" + BackgroundImageName(b)
	default:
		return b.Mode
	}
}

// NormalizeBackgroundHistory 归一化历史列表：逐条修正非法值，去掉默认极光、
// 按身份键去重（保留最新一条），并截断到上限。
//
// 参数：
//   - entries：portal.json 里的历史记录。
//
// 返回：可直接展示与回选的历史列表。
func NormalizeBackgroundHistory(entries []domain.Background) []domain.Background {
	out := make([]domain.Background, 0, min(len(entries), BackgroundHistoryLimit))
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		next := NormalizeBackground(entry)
		key := BackgroundHistoryKey(next)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, next)
		if len(out) >= BackgroundHistoryLimit {
			break
		}
	}
	return out
}

// AppendBackgroundHistory 把一条背景写入历史最前面：已存在则移动并更新，
// 不重复添加，并截断到上限。
//
// 参数：
//   - history：现有历史；
//   - entry：新的背景快照。
//
// 返回：更新后的历史；默认极光不会进入历史。
func AppendBackgroundHistory(history []domain.Background, entry domain.Background) []domain.Background {
	next := NormalizeBackground(entry)
	key := BackgroundHistoryKey(next)
	if key == "" {
		return NormalizeBackgroundHistory(history)
	}
	out := make([]domain.Background, 0, min(len(history)+1, BackgroundHistoryLimit))
	out = append(out, next)
	for _, old := range history {
		normalized := NormalizeBackground(old)
		if BackgroundHistoryKey(normalized) == key {
			continue
		}
		out = append(out, normalized)
		if len(out) >= BackgroundHistoryLimit {
			break
		}
	}
	return out
}

// firstPresetID 返回第一套内置预设的 ID；预设表为空时返回空串。
func firstPresetID() string {
	if presets := design.BackdropPresets(); len(presets) > 0 {
		return presets[0].ID
	}
	return ""
}

// normalizeColor 返回合法颜色文本；非法或为空时用 fallback。
func normalizeColor(value, fallback string) string {
	if color, ok := design.ParseColor(value); ok {
		return design.FormatHex(color)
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
