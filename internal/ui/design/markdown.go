// 文件：internal/ui/design/markdown.go
// 功能：工作台笔记 Markdown 预览的主题令牌与风格预设：链接、行内代码底、代码块底、
//       表头底，内置预设表（Graphite 默认 / 紧凑 / GitHub 风格），以及叠加逐项覆盖
//       （链接色、正文大小、行高、代码高亮）的主题映射。颜色按 t.Dark 成对给出，
//       函数只读主题、不持有状态。
// 作者：Portal
// 日期：2026-12-29

package design

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"

	"cc.banmao.portal/portal/internal/domain"
)

// Markdown 预设 ID 与代码高亮取值；与 domain.MarkdownStyle 的存储值一致。
const (
	// MarkdownPresetGraphite 是默认的 Graphite 风格预设 ID；存储时归一为空串。
	MarkdownPresetGraphite = "graphite"
	// MarkdownPresetCompact 是紧凑风格预设：字号与间距更小，适合快速浏览长文。
	MarkdownPresetCompact = "compact"
	// MarkdownPresetGithub 是 GitHub 风格预设：正文更大、标题层级更明显、一二级标题带分隔线。
	MarkdownPresetGithub = "github"

	// MarkdownCodeAuto 表示代码块语法高亮跟随窗口主题（默认）。
	MarkdownCodeAuto = ""
	// MarkdownCodeContrast 表示把代码 token 颜色提亮，提高深色背景上的可读性。
	MarkdownCodeContrast = "contrast"
)

// Markdown 预览正文字号（DIP）与行高倍数的取值范围。
const (
	MarkdownFontSizeMin   float32 = 11
	MarkdownFontSizeMax   float32 = 18
	MarkdownLineHeightMin float32 = 1.3
	MarkdownLineHeightMax float32 = 2.0
)

// MarkdownPreset 是一套内置 Markdown 预览风格预设。
type MarkdownPreset struct {
	ID    string // 预设 ID，写入 domain.MarkdownStyle.Preset
	Label string // 设置页显示名
	// FontSize 是正文字号的默认值（DIP）。
	FontSize float32
	// LineHeight 是正文行高倍数，CodeLineHeight 是代码块行高倍数。
	LineHeight     float32
	CodeLineHeight float32
	// HeadingSizes 是 1~6 级标题相对正文的字号（em）。
	HeadingSizes [6]float32
	// HeadingWeight 是标题字重。
	HeadingWeight int
	// BlockSpacing 是块间距（em），ItemSpacing 是紧凑列表项间距（em）。
	BlockSpacing float32
	ItemSpacing  float32
	// QuoteBarWidth 是引用条宽度（DIP）。
	QuoteBarWidth float32
	// CodeBlockPadding 是代码块内边距（em），TableCellPadding 是表格单元格内边距（em）。
	CodeBlockPadding float32
	TableCellPadding [2]float32
	// HeadingRule 为真时一、二级标题下方加分隔线（GitHub 风格）。
	HeadingRule bool
	// LinkDark / LinkLight 是预设的链接色；零值表示沿用 WBLink(t)。
	LinkDark  ui.Color
	LinkLight ui.Color
}

// markdownPresets 是内置预设表；顺序即设置页里的展示顺序。
var markdownPresets = []MarkdownPreset{
	{
		ID: MarkdownPresetGraphite, Label: "Graphite 默认",
		FontSize: FontBody, LineHeight: LineRelaxed, CodeLineHeight: 1.5,
		HeadingSizes:  [6]float32{1.54, 1.31, 1.15, 1.0, 0.92, 0.92},
		HeadingWeight: 600,
		BlockSpacing:  0.75, ItemSpacing: 0.25,
		QuoteBarWidth:    2,
		CodeBlockPadding: 0.85, TableCellPadding: [2]float32{0.75, 0.5},
	},
	{
		ID: MarkdownPresetCompact, Label: "紧凑",
		FontSize: FontSmall, LineHeight: LineNormal, CodeLineHeight: 1.4,
		HeadingSizes:  [6]float32{1.4, 1.2, 1.08, 1.0, 0.94, 0.94},
		HeadingWeight: 600,
		BlockSpacing:  0.5, ItemSpacing: 0.15,
		QuoteBarWidth:    2,
		CodeBlockPadding: 0.65, TableCellPadding: [2]float32{0.55, 0.35},
	},
	{
		ID: MarkdownPresetGithub, Label: "GitHub 风格",
		FontSize: FontBody + 1, LineHeight: LineRelaxed, CodeLineHeight: 1.45,
		HeadingSizes:  [6]float32{2.0, 1.5, 1.25, 1.0, 0.875, 0.85},
		HeadingWeight: 600,
		BlockSpacing:  0.85, ItemSpacing: 0.25,
		QuoteBarWidth:    3,
		CodeBlockPadding: 0.8, TableCellPadding: [2]float32{0.6, 0.45},
		HeadingRule: true,
		LinkDark:    ui.Hex("#58A6FF"), LinkLight: ui.Hex("#0969DA"),
	},
}

// MarkdownPresets 返回全部内置 Markdown 预览预设；顺序即设置页展示顺序。
//
// 返回：预设的表副本（调用方可以安全修改）。
func MarkdownPresets() []MarkdownPreset {
	return append([]MarkdownPreset(nil), markdownPresets...)
}

// MarkdownPresetByID 按 ID 查内置预设；空串按默认 Graphite 预设处理。
//
// 参数：
//   - id：预设 ID（domain.MarkdownStyle.Preset）。
//
// 返回：匹配到的预设与是否找到；未知 ID 返回 false。
func MarkdownPresetByID(id string) (MarkdownPreset, bool) {
	if id == "" {
		id = MarkdownPresetGraphite
	}
	for _, p := range markdownPresets {
		if p.ID == id {
			return p, true
		}
	}
	return MarkdownPreset{}, false
}

// markdownPresetOrDefault 返回 ID 对应的预设；未知 ID 回落默认 Graphite 预设。
func markdownPresetOrDefault(id string) MarkdownPreset {
	if p, ok := MarkdownPresetByID(id); ok {
		return p
	}
	if p, ok := MarkdownPresetByID(MarkdownPresetGraphite); ok {
		return p
	}
	return MarkdownPreset{FontSize: FontBody, LineHeight: LineRelaxed, HeadingWeight: 600}
}

// WBLink 返回 Markdown 预览里链接的文字色：深色用 GraphiteInfo（#63A9FF，约 6.4:1），
// 浅色用 #0969DA（白底约 5.4:1），比主题强调色更贴近「可点击文本」的惯例。
//
// 参数：
//   - t：当前主题。
//
// 返回：链接文字色。
func WBLink(t *ui.Theme) ui.Color {
	if t.Dark {
		return GraphiteInfo()
	}
	return ui.Hex("#0969DA")
}

// WBMDCodeBlockBg 返回 Markdown 预览里代码块的底色：深色用 GraphitePanel（#11161B，
// 比内容底亮一档），浅色用 #F4F6F8。
//
// 参数：
//   - t：当前主题。
//
// 返回：代码块底色。
func WBMDCodeBlockBg(t *ui.Theme) ui.Color {
	if t.Dark {
		return GraphitePanel()
	}
	return ui.Hex("#F4F6F8")
}

// WBMDCodeBackground 返回 Markdown 预览里行内 code 的底色：深色 rgba(232,240,245,0.06)，
// 浅色 rgba(14,21,26,0.06)，与正文文字同色系压一档。
//
// 参数：
//   - t：当前主题。
//
// 返回：行内 code 底色。
func WBMDCodeBackground(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGBA(232, 240, 245, 0.06)
	}
	return ui.RGBA(14, 21, 26, 0.06)
}

// WBMDTableHeader 返回 Markdown 预览里表格表头行的底色：深色 rgba(232,240,245,0.04)，
// 浅色 rgba(14,21,26,0.04)，只比行底轻提一点，不抢表头文字。
//
// 参数：
//   - t：当前主题。
//
// 返回：表头底色。
func WBMDTableHeader(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGBA(232, 240, 245, 0.04)
	}
	return ui.RGBA(14, 21, 26, 0.04)
}

// NoteMarkdownLink 返回叠加了用户覆盖（LinkColor）与预设链接色之后的链接文字色：
// 合法的自定义颜色优先，其次预设的深浅链接色，都未设置时回落 WBLink(t)。
//
// 参数：
//   - t：当前主题；
//   - style：Markdown 显示设置（只读取 Preset 与 LinkColor）。
//
// 返回：链接文字色。
func NoteMarkdownLink(t *ui.Theme, style domain.MarkdownStyle) ui.Color {
	return markdownLink(t, markdownPresetOrDefault(style.Preset), style)
}

// markdownLink 按「自定义颜色 > 预设链接色 > WBLink」的优先级取链接色。
func markdownLink(t *ui.Theme, preset MarkdownPreset, style domain.MarkdownStyle) ui.Color {
	if style.LinkColor != "" {
		if color, ok := ParseColor(style.LinkColor); ok {
			return color
		}
	}
	if t.Dark {
		if preset.LinkDark != (ui.Color{}) {
			return preset.LinkDark
		}
	} else if preset.LinkLight != (ui.Color{}) {
		return preset.LinkLight
	}
	return WBLink(t)
}

// NoteMarkdownTheme 返回默认 Graphite 风格的 Markdown 预览主题，等价于不带任何
// 覆盖的 NoteMarkdownThemeWith(t, domain.MarkdownStyle{})。既有调用点与测试沿用。
//
// 参数：
//   - t：当前主题。
//
// 返回：新的 Markdown 主题（调用方负责按主题与设置缓存，避免每帧重建段落缓存）。
func NoteMarkdownTheme(t *ui.Theme) *markdown.Theme {
	return NoteMarkdownThemeWith(t, domain.MarkdownStyle{})
}

// MarkdownFontSize 返回生效的正文字号（DIP）：显式覆盖优先并夹到合法区间，
// 未覆盖（0）时取预设默认值，未知预设回落 FontBody。
//
// 参数：
//   - style：Markdown 显示设置。
//
// 返回：11~18 之间的正文字号。
func MarkdownFontSize(style domain.MarkdownStyle) float32 {
	if style.FontSize > 0 {
		return clampRange(style.FontSize, MarkdownFontSizeMin, MarkdownFontSizeMax)
	}
	preset := markdownPresetOrDefault(style.Preset)
	if preset.FontSize > 0 {
		return preset.FontSize
	}
	return FontBody
}

// MarkdownLineHeight 返回生效的正文行高倍数：显式覆盖优先并夹到合法区间，
// 未覆盖（0）时取预设默认值，未知预设回落 LineRelaxed。
//
// 参数：
//   - style：Markdown 显示设置。
//
// 返回：1.3~2.0 之间的行高倍数。
func MarkdownLineHeight(style domain.MarkdownStyle) float32 {
	if style.LineHeight > 0 {
		return clampRange(style.LineHeight, MarkdownLineHeightMin, MarkdownLineHeightMax)
	}
	preset := markdownPresetOrDefault(style.Preset)
	if preset.LineHeight > 0 {
		return preset.LineHeight
	}
	return LineRelaxed
}

// NoteMarkdownThemeWith 返回叠加了预设与逐项覆盖的 Markdown 预览主题：
// 先取内置预设（未知 ID 回落 Graphite 默认），再用 FontSize / LineHeight / LinkColor /
// CodeTheme 覆盖对应字段并夹到合法区间；其余字段与零值仍由 mygo 的 resolve 从
// 窗口默认主题补齐（文本色、引用条、提示块色等）。
//
// 参数：
//   - t：当前主题；
//   - style：Markdown 显示设置（零值表示默认预设且无覆盖）。
//
// 返回：新的 Markdown 主题（调用方按主题与设置缓存）。
func NoteMarkdownThemeWith(t *ui.Theme, style domain.MarkdownStyle) *markdown.Theme {
	preset := markdownPresetOrDefault(style.Preset)
	fontSize := MarkdownFontSize(style)
	lineHeight := MarkdownLineHeight(style)
	weight := preset.HeadingWeight
	if weight == 0 {
		weight = 600
	}
	var headings [6]markdown.HeadingStyle
	for i, size := range preset.HeadingSizes {
		headings[i] = markdown.HeadingStyle{
			Size:   size,
			Weight: weight,
			Color:  t.Text,
			Rule:   preset.HeadingRule && i < 2,
		}
	}
	return &markdown.Theme{
		FontSize:            fontSize,
		LineHeight:          lineHeight,
		CodeLineHeight:      preset.CodeLineHeight,
		Text:                t.Text,
		Muted:               t.TextMuted,
		Link:                markdownLink(t, preset, style),
		Strong:              t.Text,
		StrongWeight:        600,
		Code:                t.Text,
		CodeBackground:      WBMDCodeBackground(t),
		BlockSpacing:        preset.BlockSpacing,
		ItemSpacing:         preset.ItemSpacing,
		Headings:            headings,
		QuoteBar:            t.Border,
		QuoteText:           t.TextMuted,
		QuoteBarWidth:       preset.QuoteBarWidth,
		Rule:                t.Border,
		CodeBlockBackground: WBMDCodeBlockBg(t),
		CodeBlockBorder:     t.Border,
		CodeBlockRadius:     RadiusLG,
		CodeBlockPadding:    preset.CodeBlockPadding,
		CodeColors:          markdownCodeColors(t, style.CodeTheme),
		TableBorder:         t.Border,
		TableHeader:         WBMDTableHeader(t),
		TableCellPadding:    preset.TableCellPadding,
		Checkbox:            t.Accent,
	}
}

// markdownCodeColors 返回代码块语法高亮配色：默认跟随窗口主题（editor.DefaultTheme）；
// MarkdownCodeContrast 把非空 token 颜色在 Oklab 空间向白色混一档，提亮深色底上的标记。
//
// 参数：
//   - t：当前主题；
//   - codeTheme：代码高亮取值（MarkdownCodeAuto / MarkdownCodeContrast）。
//
// 返回：新的编辑器主题（不与默认主题共享内存）。
func markdownCodeColors(t *ui.Theme, codeTheme string) *editor.Theme {
	if codeTheme != MarkdownCodeContrast {
		return nil
	}
	ct := editor.DefaultTheme(t)
	white := ui.RGB(255, 255, 255)
	for k := range ct.Tokens {
		if ct.Tokens[k].Color.A == 0 {
			continue
		}
		ct.Tokens[k].Color = ct.Tokens[k].Color.MixOklab(white, 0.32)
	}
	return ct
}

// clampRange 把 v 限制在 [lo, hi] 区间内。
func clampRange(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
