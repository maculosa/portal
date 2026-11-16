// 文件：internal/ui/pages/settings/background_history.go
// 功能：「窗口背景」的最近使用记录：缩略图回选与清空。
// 作者：Portal
// 日期：2026-11-16

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
)

// backgroundHistoryRow 构建「最近使用」：横向排列可点击的历史背景缩略图。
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
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "最近使用").FontSize(design.FontSmall).TextColor(t.TextMuted)
		ui.Spacer(c)
		if h.SettingsButton(c, Button{
			Icon: undoIcon, Text: "清空", Label: "清空背景历史",
			Meaning: "清空最近使用的背景记录",
		}).Clicked() {
			h.SettingsClearBackgroundHistory()
		}
	})
	ui.Row(c).Wrap().GapX(design.SpaceSM).GapY(design.SpaceSM).Children(func() {
		for i, item := range st.BackgroundHistory {
			backgroundHistoryChip(c, h, st, i, item)
		}
	})
}

// backgroundHistoryChip 构建单条历史背景：缩略图 + 名称，点击即回选。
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
		card := ui.Box(c).Width(78).Height(46).Radius(design.RadiusMD).Clip().
			Focusable().Role(ui.RoleButton).Label("历史背景 " + item.Label).
			Draw(func(p *ui.Painter, r ui.Rect) {
				if !drawHistoryPreview(p, r, item, t) {
					p.Fill(r, design.CardSurface(t), 0)
				}
				if selected {
					p.Stroke(r, t.Accent, design.RadiusMD, 2)
				}
			})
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
	switch bg.Mode {
	case design.BackdropPreset:
		from, to := item.Preset.LightFrom, item.Preset.LightTo
		if t.Dark {
			from, to = item.Preset.DarkFrom, item.Preset.DarkTo
		}
		p.FillGradient(r, ui.LinearGradient{From: from, To: to, Angle: 135, Oklab: true}, 0)
	case design.BackdropSolid:
		color, ok := design.ParseHexColor(bg.Color)
		if !ok {
			return false
		}
		p.Fill(r, color, 0)
	case design.BackdropGradient:
		from, okFrom := design.ParseHexColor(bg.Color)
		to, okTo := design.ParseHexColor(bg.Color2)
		if !okFrom || !okTo {
			return false
		}
		p.FillGradient(r, ui.LinearGradient{From: from, To: to, Angle: bg.Angle, Oklab: true}, 0)
	case design.BackdropImage:
		if item.Image == nil {
			return false
		}
		p.Image(item.Image, r, ui.Cover)
	default:
		return false
	}
	return true
}
