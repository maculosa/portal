// 文件：internal/ui/pages/settings/background_preset.go
// 功能：「窗口背景」的内置预设色块：渐变预览 + 选中描边。
// 作者：Portal
// 日期：2026-11-16

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
)

// backgroundPresetRow 构建内置预设色块：每块是一张渐变预览，选中的加一圈强调描边。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func backgroundPresetRow(c *ui.Context, h Host, st Status) {
	t := c.Theme()
	bg := st.Background
	ui.Row(c).Gap(design.SpaceSM).Children(func() {
		for _, p := range st.BackgroundPresets {
			preset := p
			selected := preset.ID == bg.Preset
			ui.Column(c).Gap(design.SpaceXS).AlignItems(ui.Center).Children(func() {
				card := ui.Box(c).Width(78).Height(46).Radius(design.RadiusMD).
					Focusable().Role(ui.RoleButton).Label("背景预设 " + preset.Label).
					Draw(func(pn *ui.Painter, r ui.Rect) {
						from, to := preset.Light[0], preset.Light[1]
						if t.Dark {
							from, to = preset.Dark[0], preset.Dark[1]
						}
						pn.FillGradient(r, ui.LinearGradient{
							From: from, To: to, Angle: 135, Oklab: true,
						}, design.RadiusMD)
						if selected {
							pn.Stroke(r, t.Accent, design.RadiusMD, 2)
						}
					})
				if card.Clicked() {
					next := bg
					next.Mode = design.BackdropPreset
					next.Preset = preset.ID
					h.SettingsApplyBackground(next)
				}
				ui.Text(c, preset.Label).FontSize(design.FontCaption).TextColor(t.TextMuted)
			})
		}
	})
}
