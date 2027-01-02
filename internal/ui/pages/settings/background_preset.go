// 文件：internal/ui/pages/settings/background_preset.go
// 功能：窗口背景预设的缩略图与选择入口。
// 作者：Portal
// 日期：2026-11-16

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// backgroundPresetRow 构建预设缩略图行：按当前背景模式展示内置预设 / 渐变预设 /
// 插画预设，选中项用 2px 强调色描边，鼠标悬停有淡描边，键盘聚焦有焦点环。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func backgroundPresetRow(c *ui.Context, h Host, st Status) {
	t := c.Theme()
	bg := st.Background
	presets := design.BackdropPresets()
	switch bg.Mode {
	case design.BackdropGradient:
		presets = design.GradientPresets()
	case design.BackdropIllustration:
		presets = design.IllustrationPresets()
	}
	ui.Row(c).Wrap().GapX(design.SpaceSM).GapY(design.SpaceMD).Children(func() {
		for _, preset := range presets {
			from, to := preset.LightFrom, preset.LightTo
			if t.Dark {
				from, to = preset.DarkFrom, preset.DarkTo
			}
			selected := preset.ID == bg.Preset
			if bg.Mode == design.BackdropGradient {
				selected = selected && bg.Color == design.FormatHex(from) && bg.Color2 == design.FormatHex(to)
			}
			ui.Column(c).Gap(design.SpaceXS).AlignItems(ui.Center).Children(func() {
				card := ui.Box(c).Width(appearanceThumbW).Height(appearanceThumbH).
					Radius(design.RadiusMD).Clip().
					Focusable().Role(ui.RoleButton).Label("背景预设 " + preset.Label)
				card.Draw(func(p *ui.Painter, r ui.Rect) {
					widget.PaintBackdropPreview(p, r, widget.Backdrop{
						Mode: bg.Mode, Preset: preset, From: from, To: to, Angle: 135, End: 1,
					}, t)
					switch {
					case selected:
						p.Stroke(r, t.Accent, design.RadiusMD, 2)
					case card.Hovered():
						p.Stroke(r, t.Text.Alpha(0.35), design.RadiusMD, 1)
					}
				})
				widget.FocusRing(card, design.RadiusMD)
				if card.Clicked() {
					next := bg
					next.Preset = preset.ID
					if bg.Mode == design.BackdropGradient {
						next.Color, next.Color2 = design.FormatHex(from), design.FormatHex(to)
						next.Angle, next.GradientStart, next.GradientEnd = 135, 0, 1
					}
					for i := range h.SettingsForm().Background.Colors {
						h.SettingsForm().Background.Colors[i].Open = false
					}
					h.SettingsApplyBackground(next)
				}
				ui.Text(c, preset.Label).FontSize(design.FontCaption).TextColor(t.TextMuted)
			})
		}
	})
}
