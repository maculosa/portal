// 文件：internal/ui/pages/settings/background_history.go
// 功能：「窗口背景」的最近使用记录：标题行（含清空）、说明与缩略图回选。
// 作者：Portal
// 日期：2026-11-16

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// backgroundHistoryRow 构建「最近使用」区块：分隔线 + 标题行（清空动作）+
// 一句说明 + 可换行的历史缩略图。没有任何历史时整块不占位。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func backgroundHistoryRow(c *ui.Context, h Host, st Status) {
	if len(st.BackgroundHistory) == 0 {
		return
	}
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(design.SpaceSM).Children(func() {
		ui.Divider(c)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
			ui.Text(c, "最近使用").FontSize(design.FontBody).FontWeight(600).TextColor(t.Text)
			ui.Spacer(c)
			if cardAction(c, "清空", "清空背景历史", trashIcon, false) {
				h.SettingsClearBackgroundHistory()
			}
		})
		mutedHint(c, "点按切回之前的背景，描边标出当前使用的一项。")
		ui.Row(c).Wrap().GapX(design.SpaceSM).GapY(design.SpaceMD).Children(func() {
			for i, item := range st.BackgroundHistory {
				backgroundHistoryChip(c, h, st, i, item)
			}
		})
	})
}

// backgroundHistoryChip 构建单条历史背景：缩略图 + 名称，点击即回选；
// 当前使用的背景用 2px 强调色描边标出，鼠标悬停有淡描边。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照；
//   - index：历史下标；
//   - item：历史项。
func backgroundHistoryChip(c *ui.Context, h Host, st Status, index int, item BackgroundHistoryItem) {
	t := c.Theme()
	selected := settingsstate.BackgroundHistoryKey(st.Background) ==
		settingsstate.BackgroundHistoryKey(item.Background)
	label := item.Label
	labelColor := t.TextMuted
	if item.Missing {
		label = item.Label + "（缺失）"
		labelColor = t.Warning
	}
	ui.Column(c).Gap(design.SpaceXS).AlignItems(ui.Center).Children(func() {
		card := ui.Box(c).Width(appearanceThumbW).Height(appearanceThumbH).
			Radius(design.RadiusMD).Clip().
			Focusable().Role(ui.RoleButton).Label("历史背景 " + item.Label)
		card.Draw(func(p *ui.Painter, r ui.Rect) {
			if !drawHistoryPreview(p, r, item, t) {
				p.Fill(r, design.CardSurface(t), 0)
			}
			switch {
			case selected:
				p.Stroke(r, t.Accent, design.RadiusMD, 2)
			case card.Hovered():
				p.Stroke(r, t.Text.Alpha(0.35), design.RadiusMD, 1)
			}
		})
		widget.FocusRing(card, design.RadiusMD)
		if card.Clicked() {
			h.SettingsApplyBackgroundHistory(index)
		}
		ui.Text(c, label).FontSize(design.FontCaption).TextColor(labelColor)
	})
}

// drawHistoryPreview 绘制历史缩略图；图片缺失时返回 false，由调用方铺底色。
//
// 参数：
//   - p：绘制器；
//   - r：缩略图区域；
//   - item：历史项；
//   - t：当前主题。
//
// 返回：是否成功绘制了背景内容。
func drawHistoryPreview(p *ui.Painter, r ui.Rect, item BackgroundHistoryItem, t *ui.Theme) bool {
	bg := item.Background
	if bg.Mode == design.BackdropImage && item.Image == nil {
		return false
	}
	start, end := settingsstate.GradientRange(bg)
	widget.PaintBackdropPreview(p, r, widget.Backdrop{
		Mode: bg.Mode, Preset: item.Preset,
		From: previewColor(bg.Color), To: previewColor(bg.Color2),
		Angle: bg.Angle, Start: start, End: end,
		Image: item.Image, Fit: ui.Cover, Dim: bg.Dim,
	}, t)
	return true
}
