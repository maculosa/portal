// 文件：internal/ui/design/markdown_style_test.go
// 功能：验证 Markdown 预览的风格预设、逐项覆盖与字号 / 行高夹取语义。
// 作者：Portal
// 日期：2026-12-30

package design

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"cc.banmao.portal/portal/internal/domain"
)

// TestMarkdownPresetDefaults 验证默认预设就是 Graphite 风格，未知 ID 也回落默认，
// 且内置预设至少有默认、紧凑与 GitHub 风格三套。
func TestMarkdownPresetDefaults(t *testing.T) {
	presets := MarkdownPresets()
	if len(presets) < 3 {
		t.Fatalf("应至少有 3 套内置预设，得到 %d", len(presets))
	}
	for _, id := range []string{"", MarkdownPresetGraphite, "missing"} {
		p, ok := MarkdownPresetByID(id)
		if id == "missing" {
			if ok {
				t.Fatal("未知预设不应命中")
			}
			continue
		}
		if !ok || p.ID != MarkdownPresetGraphite {
			t.Fatalf("%q 应映射到 Graphite 默认预设：%+v %v", id, p, ok)
		}
	}
	if got := NoteMarkdownThemeWith(ui.DarkTheme(), domain.MarkdownStyle{}); got.FontSize != FontBody ||
		got.LineHeight != LineRelaxed || got.CodeBlockPadding != 0.85 || got.QuoteBarWidth != 2 {
		t.Fatalf("零值应等于默认 Graphite 风格：%+v", got)
	}
	if got := NoteMarkdownThemeWith(ui.DarkTheme(), domain.MarkdownStyle{Preset: "missing"}); got.FontSize != FontBody {
		t.Fatalf("未知预设应回落默认：%+v", got)
	}
}

// TestMarkdownPresetStylesDiffer 验证紧凑与 GitHub 风格的参数与默认风格不同：
// 紧缩小字密排，GitHub 正文更大且一、二级标题带分隔线。
func TestMarkdownPresetStylesDiffer(t *testing.T) {
	dark := ui.DarkTheme()
	dark.Dark = true
	def := NoteMarkdownThemeWith(dark, domain.MarkdownStyle{})
	compact := NoteMarkdownThemeWith(dark, domain.MarkdownStyle{Preset: MarkdownPresetCompact})
	gh := NoteMarkdownThemeWith(dark, domain.MarkdownStyle{Preset: MarkdownPresetGithub})

	if compact.FontSize >= def.FontSize || compact.LineHeight >= def.LineHeight {
		t.Fatalf("紧凑风格应比默认更小更紧：%v/%v 对 %v/%v",
			compact.FontSize, compact.LineHeight, def.FontSize, def.LineHeight)
	}
	if compact.BlockSpacing >= def.BlockSpacing || compact.CodeBlockPadding >= def.CodeBlockPadding {
		t.Error("紧凑风格的块间距与代码内边距应更小")
	}
	if gh.FontSize <= def.FontSize || gh.Headings[0].Size <= def.Headings[0].Size {
		t.Fatalf("GitHub 风格正文与标题应更大：%v/%v", gh.FontSize, gh.Headings[0].Size)
	}
	if !gh.Headings[0].Rule || !gh.Headings[1].Rule || gh.Headings[2].Rule {
		t.Error("GitHub 风格应只给一、二级标题加分隔线")
	}
	if def.Headings[0].Rule {
		t.Error("默认风格标题不应有分隔线")
	}
	if gh.Link == def.Link {
		t.Error("GitHub 风格的链接色应与默认不同")
	}
}

// TestMarkdownOverrides 验证逐项覆盖优先于预设，非法链接色回落预设默认。
func TestMarkdownOverrides(t *testing.T) {
	dark := ui.DarkTheme()
	dark.Dark = true
	style := domain.MarkdownStyle{
		Preset:     MarkdownPresetCompact,
		LinkColor:  "#FF8800",
		FontSize:   17,
		LineHeight: 1.9,
	}
	md := NoteMarkdownThemeWith(dark, style)
	if md.Link != ui.Hex("#FF8800") {
		t.Errorf("链接色覆盖未生效：%+v", md.Link)
	}
	if md.FontSize != 17 || md.LineHeight != 1.9 {
		t.Errorf("字号 / 行高覆盖未生效：%v %v", md.FontSize, md.LineHeight)
	}
	// 覆盖不影响预设其他字段：紧凑风格的块间距与标题仍来自预设。
	compact := NoteMarkdownThemeWith(dark, domain.MarkdownStyle{Preset: MarkdownPresetCompact})
	if md.BlockSpacing != compact.BlockSpacing || md.Headings[0].Size != compact.Headings[0].Size {
		t.Error("覆盖不应改动预设的其它字段")
	}

	bad := NoteMarkdownThemeWith(dark, domain.MarkdownStyle{LinkColor: "not-a-color"})
	if bad.Link != WBLink(dark) {
		t.Errorf("非法链接色应回落默认链接色：%+v", bad.Link)
	}
	if got := NoteMarkdownLink(dark, domain.MarkdownStyle{Preset: MarkdownPresetGithub}); got != ui.Hex("#58A6FF") {
		t.Errorf("GitHub 预设深色链接色不对：%+v", got)
	}
	if got := NoteMarkdownLink(ui.LightTheme(), domain.MarkdownStyle{Preset: MarkdownPresetGithub}); got != ui.Hex("#0969DA") {
		t.Errorf("GitHub 预设浅色链接色不对：%+v", got)
	}
}

// TestMarkdownClampsAndCodeTheme 验证字号 / 行高越界被夹到合法区间，
// 高对比代码高亮会生成提亮后的独立 Token 配色，跟随主题时不覆盖 CodeColors。
func TestMarkdownClampsAndCodeTheme(t *testing.T) {
	dark := ui.DarkTheme()
	dark.Dark = true
	low := NoteMarkdownThemeWith(dark, domain.MarkdownStyle{FontSize: 1, LineHeight: 0.2})
	if low.FontSize != MarkdownFontSizeMin || low.LineHeight != MarkdownLineHeightMin {
		t.Errorf("下限夹取不对：%v %v", low.FontSize, low.LineHeight)
	}
	high := NoteMarkdownThemeWith(dark, domain.MarkdownStyle{FontSize: 99, LineHeight: 9})
	if high.FontSize != MarkdownFontSizeMax || high.LineHeight != MarkdownLineHeightMax {
		t.Errorf("上限夹取不对：%v %v", high.FontSize, high.LineHeight)
	}
	if MarkdownFontSize(domain.MarkdownStyle{}) != FontBody || MarkdownLineHeight(domain.MarkdownStyle{}) != LineRelaxed {
		t.Error("未设置时应回落 Graphite 默认字号与行高")
	}

	if auto := NoteMarkdownThemeWith(dark, domain.MarkdownStyle{}); auto.CodeColors != nil {
		t.Error("跟随主题时不应覆盖 CodeColors（交由 mygo 默认）")
	}
	hi := NoteMarkdownThemeWith(dark, domain.MarkdownStyle{CodeTheme: MarkdownCodeContrast})
	if hi.CodeColors == nil {
		t.Fatal("高对比代码高亮应生成 CodeColors")
	}
	// 与默认编辑器主题相比，非空 token 颜色应更亮，空 token 保持为空（由 mygo 回落）。
	base := editor.DefaultTheme(dark)
	for k := range hi.CodeColors.Tokens {
		got, want := hi.CodeColors.Tokens[k].Color, base.Tokens[k].Color
		if want.A == 0 {
			if got.A != 0 {
				t.Errorf("token %d 原本为空不应被填色", k)
			}
			continue
		}
		if got == want {
			t.Errorf("token %d 颜色未提亮：%+v", k, got)
		}
		sum := func(c ui.Color) int { return int(c.R) + int(c.G) + int(c.B) }
		if sum(got) <= sum(want) {
			t.Errorf("token %d 应更亮：%+v → %+v", k, want, got)
		}
	}
}
