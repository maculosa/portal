// 文件：internal/ui/design/workbench.go
// 功能：个人工作台（今日 / 收件箱 / 笔记 / 回顾）的 Liquid Glass 令牌与专用尺寸：
//       三处玻璃的染色 / 退化实底 / 描边、图标栏下方的环境光、今日页捕捉胶囊、
//       收件箱徽标与回顾页条形图的尺寸。所有颜色都按 t.Dark 成对给出，函数只读
//       主题、不持有状态；不替换 Graphite v2 既有的石墨阶与通用阶梯。
// 作者：Portal
// 日期：2026-12-28

package design

import "github.com/egoist/mygo/ui"

// ── 玻璃：染色 / 退化实底 / 描边 ─────────────────────────────────────────

// WBGlassRailTint 返回图标栏玻璃的染色：深色向冷黑压一档、浅色向白提一档，
// 让玻璃在纯色 canvas 上也读得出「一块材质」而不是一片空洞。
//
// 参数：
//   - t：当前主题。
//
// 返回：玻璃染色。
func WBGlassRailTint(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGBA(10, 14, 18, 0.30)
	}
	return ui.RGBA(255, 255, 255, 0.34)
}

// WBGlassRailFallback 返回图标栏在「减弱透明」下的不透明底色。
//
// 参数：
//   - t：当前主题。
//
// 返回：退化态底色。
func WBGlassRailFallback(t *ui.Theme) ui.Color {
	if t.Dark {
		return GraphiteBase()
	}
	return ui.Hex("#F6F8F9")
}

// WBGlassPillTint 返回今日页捕捉胶囊的染色（唯一的青绿玻璃）。
//
// 参数：
//   - t：当前主题。
//
// 返回：玻璃染色。
func WBGlassPillTint(t *ui.Theme) ui.Color {
	if t.Dark {
		return t.Accent.Alpha(0.10)
	}
	return t.Accent.Alpha(0.08)
}

// WBGlassPillFallback 返回今日页捕捉胶囊在「减弱透明」下的不透明底色。
//
// 参数：
//   - t：当前主题。
//
// 返回：退化态底色。
func WBGlassPillFallback(t *ui.Theme) ui.Color {
	if t.Dark {
		return GraphitePanel()
	}
	return ui.Hex("#FFFFFF")
}

// WBGlassToastTint 返回 Toast 玻璃的染色。
//
// 参数：
//   - t：当前主题。
//
// 返回：玻璃染色。
func WBGlassToastTint(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGBA(10, 14, 18, 0.34)
	}
	return ui.RGBA(255, 255, 255, 0.46)
}

// WBGlassToastFallback 返回 Toast 在「减弱透明」下的不透明底色。
//
// 参数：
//   - t：当前主题。
//
// 返回：退化态底色。
func WBGlassToastFallback(t *ui.Theme) ui.Color {
	if t.Dark {
		return GraphiteRaised()
	}
	return ui.Hex("#FFFFFF")
}

// wbHairline 返回玻璃退化态的一条发丝线：深色用浅色线、浅色用深色线；
// 系统要求「提高对比度」时把不透明度提到 2.2 倍（上限 0.55），
// 保证不透明玻璃仍能从内容底上分辨出来。
func wbHairline(t *ui.Theme, p ui.Preferences, alpha float32) ui.Color {
	c := ui.RGBA(232, 240, 245, alpha)
	if !t.Dark {
		c = ui.RGBA(14, 21, 26, alpha)
	}
	if p.HighContrast {
		return c.Alpha(min(alpha*2.2, 0.55))
	}
	return c
}

// WBGlassRailBorder 返回图标栏退化态的 1px 描边。
//
// 参数：
//   - t：当前主题；
//   - p：系统偏好（高对比度会加粗线的不透明度）。
//
// 返回：描边色。
func WBGlassRailBorder(t *ui.Theme, p ui.Preferences) ui.Color { return wbHairline(t, p, 0.16) }

// WBGlassToastBorder 返回 Toast 退化态的 1px 描边。
//
// 参数：
//   - t：当前主题；
//   - p：系统偏好。
//
// 返回：描边色。
func WBGlassToastBorder(t *ui.Theme, p ui.Preferences) ui.Color { return wbHairline(t, p, 0.20) }

// WBGlassPillBorder 返回捕捉胶囊退化态的 1px 描边：用强调色，因为它是全应用
// 唯一一枚「主操作级」玻璃；提高对比度时从 0.30 提到 0.48。
//
// 参数：
//   - t：当前主题；
//   - p：系统偏好。
//
// 返回：描边色。
func WBGlassPillBorder(t *ui.Theme, p ui.Preferences) ui.Color {
	a := float32(0.30)
	if p.HighContrast {
		a = 0.48
	}
	return t.Accent.Alpha(a)
}

// ── 图标栏玻璃下方的环境光（L0） ────────────────────────────────────────

// WBRailAmbientCore 返回环境光斑的中心色：深色 alpha 0.05、浅色 0.04。
// 只有贴着窗口左缘的图标栏玻璃会采样到它，其余区域被不透明面板覆盖。
//
// 参数：
//   - t：当前主题。
//
// 返回：光斑中心色。
func WBRailAmbientCore(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGBA(53, 214, 168, 0.05)
	}
	return ui.RGBA(16, 185, 129, 0.04)
}

// WBRailAmbientGlow 返回环境光斑的外发光色。
//
// 参数：
//   - t：当前主题。
//
// 返回：外发光色。
func WBRailAmbientGlow(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGBA(53, 214, 168, 0.03)
	}
	return ui.RGBA(16, 185, 129, 0.025)
}

// ── 内容面语义色 ────────────────────────────────────────────────────────

// WBScrollEdgeBackground 返回今日页滚动边缘的衬底色。必须显式传给
// glass.ScrollEdge.Background：它的默认值是主题的 Background（canvas #050708），
// 会在内容区（#0C1014）顶部淡出一圈更黑的口子。
//
// 参数：
//   - t：当前主题。
//
// 返回：内容底色。
func WBScrollEdgeBackground(t *ui.Theme) ui.Color { return ContentSurface(t) }

// WBItemDoneText 返回已完成工作项标题的颜色：深色 #6E7D89（约 4.5:1）+
// 调用方加删除线；浅色用 #5F6E79（约 4.8:1，替换 #7C8B96 的 3.2:1）。
// 不使用 GraphiteDisabled（2.5:1），已完成项仍然要能读。
//
// 参数：
//   - t：当前主题。
//
// 返回：已完成项的标题色。
func WBItemDoneText(t *ui.Theme) ui.Color {
	if t.Dark {
		return GraphiteText3()
	}
	return ui.Hex("#5F6E79")
}

// WBAttention 返回「已搁置 / 逾期」提示的圆点与文字色：深色 warning、
// 浅色加深到 #A9691A 以保证白底 4.5:1。
//
// 参数：
//   - t：当前主题。
//
// 返回：提示色。
func WBAttention(t *ui.Theme) ui.Color {
	if t.Dark {
		return GraphiteWarning()
	}
	return ui.Hex("#A9691A")
}

// WBInboxBadgeBackdrop 返回图标栏收件箱徽标的底色。
//
// 参数：
//   - t：当前主题。
//
// 返回：徽标底色。
func WBInboxBadgeBackdrop(t *ui.Theme) ui.Color { return t.Accent }

// WBInboxBadgeText 返回徽标数字色：深色用 on/accent（约 10.5:1）。
//
// 参数：
//   - t：当前主题。
//
// 返回：徽标数字色。
func WBInboxBadgeText(t *ui.Theme) ui.Color {
	if t.Dark {
		return GraphiteOnAccent()
	}
	return ui.Hex("#FFFFFF")
}

// WBProjectBadgeBackdrop 返回项目徽标的底色：比行底亮一档的中性面，
// 让徽标可读但不抢标题（不是强调色）。
//
// 参数：
//   - t：当前主题。
//
// 返回：徽标底色。
func WBProjectBadgeBackdrop(t *ui.Theme) ui.Color {
	if t.Dark {
		return GraphiteRaised()
	}
	return ui.Hex("#EDF1F3")
}

// WBProjectBadgeText 返回项目徽标的文字色。
//
// 参数：
//   - t：当前主题。
//
// 返回：徽标文字色。
func WBProjectBadgeText(t *ui.Theme) ui.Color {
	if t.Dark {
		return GraphiteText2()
	}
	return ui.Hex("#4F5F6B")
}

// ── 回顾页条形图 ────────────────────────────────────────────────────────

// WBChartBarToday 返回「今天」那一根柱的颜色（强调色实色）。
//
// 参数：
//   - t：当前主题。
//
// 返回：柱体色。
func WBChartBarToday(t *ui.Theme) ui.Color { return t.Accent }

// WBChartBarRest 返回其余柱的颜色（强调色 0.35，退一档不抢今天）。
//
// 参数：
//   - t：当前主题。
//
// 返回：柱体色。
func WBChartBarRest(t *ui.Theme) ui.Color { return t.Accent.Alpha(0.35) }

// WBChartBaseline 返回条形图基线的颜色。
//
// 参数：
//   - t：当前主题。
//
// 返回：基线色。
func WBChartBaseline(t *ui.Theme) ui.Color {
	if t.Dark {
		return GraphiteLine()
	}
	return ui.Hex("#DCE3E8")
}

// ── 尺寸（DIP / 百分比）───────────────────────────────────────────────
const (
	// WBGlassRailRadius 是图标栏玻璃右侧两角的圆角；左侧贴窗口边缘保持直角。
	WBGlassRailRadius float32 = Radius2XL

	WBPageHeadHeight    float32 = 52 // 工作台四页页头高度
	WBSectionHeadHeight float32 = 26 // 今日页分组头高度
	WBItemRowHeight     float32 = 40 // 今日页工作项行（单行）
	WBItemIndent        float32 = 12 // 工作项行左右内边距
	WBItemGap           float32 = 8  // 工作项行内间距
	WBItemBadgeHeight   float32 = 18 // 项目徽标高度

	WBRailDividerWidth  float32 = 40 // 图标栏分隔线宽度（与图标方块同宽）
	WBRailDividerHeight float32 = 17 // 分隔块高度：线 1 居中 → 上下视觉间距 12
	WBRailDividerLine   float32 = 1  // 分隔线粗细

	WBRailBadgeSize  float32 = 16 // 收件箱徽标最小边长
	WBRailBadgeInset float32 = 2  // 徽标距图块右上角
	WBRailBadgePadX  float32 = 4  // 徽标左右内边距
	WBRailBadgeMax   int     = 99 // 超过显示 99+

	WBTodayHeroHeight  float32 = 56 // 捕捉胶囊高度
	WBTodayHeroTop     float32 = 12 // 胶囊距内容区顶部
	WBTodayHeroPadX    float32 = 24 // 胶囊左右距内容区边（= ContentPadX）
	WBTodayHeroRadius  float32 = 28 // 胶囊圆角（= 高的一半，全圆角）
	WBTodayHeroGap     float32 = 8  // 胶囊内间距
	WBScrollEdgeHeight float32 = 78 // 滚动边缘高度：56 + 12 + 10

	WBInboxRowHeight  float32 = 52         // 收件箱列表行（双行）
	WBInboxRowGap     float32 = 2          // 行内标题与副行的间距
	WBInboxListBasis  float32 = 40         // 列表列宽百分比
	WBInboxListMinW   float32 = 260        // 列表列最小宽
	WBInboxDetailMinW float32 = 360        // 详情列最小宽
	WBActionBarHeight float32 = RowToolbar // 详情底部动作条（44）
	WBFormGap         float32 = 12         // 详情表单字段间距

	WBNoteRowHeight      float32 = 48 // 笔记列表行
	WBNotePadX           float32 = 24 // 笔记正文左右内边距
	WBNoteToggleHeight   float32 = 24 // 笔记「编辑 / 预览」切换按钮高度（与文档页同款）
	WBNoteToggleMinWidth float32 = 46 // 笔记「编辑 / 预览」切换按钮最小宽（与文档页同款）

	WBChartMaxHeight     float32 = 120 // 柱体最高
	WBChartMinHeight     float32 = 4   // 非零值的最小可见高度
	WBChartBarWidth      float32 = 28  // 本周柱宽
	WBChartBarGap        float32 = 12  // 本周柱间距
	WBChartMonthBarWidth float32 = 8   // 本月柱宽
	WBChartMonthBarGap   float32 = 4   // 本月柱间距
	WBChartLabelHeight   float32 = 18  // 柱下标签行高

	WBEmptyIconSize float32 = 28 // 空态线性图标尺寸
	WBEmptyPadTop   float32 = 72 // 空态块距内容区顶部
)
