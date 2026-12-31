// 文件：internal/ui/design/workbench_test.go
// 功能：工作台设计令牌测试：深浅两套取色、高对比度描边加强、
//       滚动边缘衬底与内容底色一致、徽标与条形图取值可区分。
// 作者：Portal
// 日期：2026-12-28

package design

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWBGlassTokensDarkAndLight(t *testing.T) {
	dark := ui.DarkTheme()
	dark.Dark = true
	light := ui.LightTheme()
	light.Dark = false

	if WBGlassRailTint(dark) == WBGlassRailTint(light) {
		t.Error("图标栏染色应在深色与浅色下不同")
	}
	if WBGlassPillTint(dark) == WBGlassPillTint(light) {
		t.Error("捕捉胶囊染色应在深色与浅色下不同")
	}
	if WBGlassToastTint(dark) == WBGlassToastTint(light) {
		t.Error("Toast 染色应在深色与浅色下不同")
	}
	// 退化实底必须完全不透明，才能盖住底下的内容。
	for _, c := range []ui.Color{
		WBGlassRailFallback(dark), WBGlassRailFallback(light),
		WBGlassPillFallback(dark), WBGlassPillFallback(light),
		WBGlassToastFallback(dark), WBGlassToastFallback(light),
	} {
		if c.A != 255 {
			t.Errorf("退化实底应为不透明色，得到 alpha=%d", c.A)
		}
	}
	if WBGlassRailFallback(dark) != GraphiteBase() {
		t.Error("深色图标栏退化底应为 GraphiteBase")
	}
	if WBGlassPillFallback(dark) != GraphitePanel() {
		t.Error("深色胶囊退化底应为 GraphitePanel")
	}
}

func TestWBGlassBordersHighContrast(t *testing.T) {
	dark := ui.DarkTheme()
	dark.Dark = true
	normal := ui.Preferences{}
	contrast := ui.Preferences{HighContrast: true}

	if WBGlassRailBorder(dark, normal).A == WBGlassRailBorder(dark, contrast).A {
		t.Error("高对比度下图标栏描边应更实")
	}
	if WBGlassToastBorder(dark, normal).A == WBGlassToastBorder(dark, contrast).A {
		t.Error("高对比度下 Toast 描边应更实")
	}
	if got := WBGlassPillBorder(dark, normal); got != dark.Accent.Alpha(0.30) {
		t.Errorf("胶囊描边常态应为强调色 0.30，得到 %+v", got)
	}
	if got := WBGlassPillBorder(dark, contrast); got != dark.Accent.Alpha(0.48) {
		t.Errorf("胶囊描边高对比度应为强调色 0.48，得到 %+v", got)
	}
}

func TestWBScrollEdgeMatchesContentSurface(t *testing.T) {
	dark := ui.DarkTheme()
	dark.Dark = true
	if WBScrollEdgeBackground(dark) != ContentSurface(dark) {
		t.Error("滚动边缘衬底必须等于内容底色，否则顶部会淡出更黑的口子")
	}
}

func TestWBItemAndBadgeColors(t *testing.T) {
	dark := ui.DarkTheme()
	dark.Dark = true
	if WBItemDoneText(dark) != GraphiteText3() {
		t.Error("深色已完成项应为 GraphiteText3（4.5:1）")
	}
	if WBItemDoneText(dark) == GraphiteDisabled() {
		t.Error("已完成项不得使用 Disabled（2.5:1）")
	}
	if WBAttention(dark) != GraphiteWarning() {
		t.Error("深色提醒色应为 warning")
	}
	if WBProjectBadgeText(dark) == dark.Text {
		t.Error("项目徽标文字不应抢标题（应比主文字弱一档）")
	}
	if WBInboxBadgeBackdrop(dark) != dark.Accent || WBInboxBadgeText(dark) != GraphiteOnAccent() {
		t.Error("收件箱徽标应为强调色底 + on/accent 文字")
	}
	if WBChartBarToday(dark) == WBChartBarRest(dark) {
		t.Error("今天那一根柱应与其余柱有区别")
	}
	if WBChartBaseline(dark) != GraphiteLine() {
		t.Error("条形图基线应为 GraphiteLine")
	}
	if WBRailAmbientCore(dark).A >= 20 {
		t.Error("环境光应极弱（alpha 约 0.05）")
	}
}

func TestWBGeometryTokens(t *testing.T) {
	if WBTodayHeroRadius != WBTodayHeroHeight/2 {
		t.Error("捕捉胶囊应为全圆角（半径 = 高的一半）")
	}
	if WBScrollEdgeHeight != WBTodayHeroHeight+WBTodayHeroTop+10 {
		t.Error("滚动边缘高度应为胶囊高 + 顶距 + 10")
	}
	if WBGlassRailRadius != Radius2XL {
		t.Error("图标栏圆角应与 Radius2XL 一致")
	}
	if WBItemBadgeHeight <= 0 || WBPageHeadHeight <= 0 || WBEmptyPadTop <= 0 {
		t.Error("几何令牌不应为零值")
	}
}

// TestNoteMarkdownTheme 验证笔记 Markdown 主题的语义：深浅两套链接色不同、
// 代码块与表头底色按主题区分、字号与正文编辑器同阶、标题 600 且颜色取主题文字色。
func TestNoteMarkdownTheme(t *testing.T) {
	dark := ui.DarkTheme()
	dark.Dark = true
	light := ui.LightTheme()
	light.Dark = false

	if WBLink(dark) == WBLink(light) {
		t.Error("链接色应在深色与浅色下不同")
	}
	if got := WBLink(dark); got != GraphiteInfo() {
		t.Errorf("深色链接色应为 GraphiteInfo：%+v", got)
	}
	if WBMDCodeBlockBg(dark) == WBMDCodeBlockBg(light) {
		t.Error("代码块底色应随主题变化")
	}
	if got := WBMDCodeBlockBg(dark); got != GraphitePanel() {
		t.Errorf("深色代码块底色应为 GraphitePanel：%+v", got)
	}
	if WBMDCodeBackground(dark) == WBMDCodeBackground(light) {
		t.Error("行内 code 底色应随主题变化")
	}
	if WBMDTableHeader(dark) == WBMDTableHeader(light) {
		t.Error("表头底色应随主题变化")
	}
	md := NoteMarkdownTheme(dark)
	if md.FontSize != FontBody || md.LineHeight != LineRelaxed {
		t.Errorf("正文字号与行高应沿用 FontBody × LineRelaxed：%v %v", md.FontSize, md.LineHeight)
	}
	for i, h := range md.Headings {
		if h.Size == 0 || h.Weight != 600 || h.Color != dark.Text {
			t.Errorf("标题 %d 应有字号、权重 600 与主题文字色：%+v", i+1, h)
		}
	}
	if md.Link != WBLink(dark) || md.CodeBlockBackground != WBMDCodeBlockBg(dark) ||
		md.TableHeader != WBMDTableHeader(dark) || md.CodeBlockRadius != RadiusLG ||
		md.QuoteBarWidth != 2 {
		t.Errorf("主题映射字段不对：%+v", md)
	}
}
