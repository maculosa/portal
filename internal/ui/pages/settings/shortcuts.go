// 文件：internal/ui/pages/settings/shortcuts.go
// 功能：「快捷键」分类的展示：按分组列出动作行、键位胶囊、重置按钮与录制提示。
// 作者：Portal
// 日期：2026-11-15

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
)

// 快捷键行按 12 列栅格分配：动作名 5 列、键位 3 列、重置 1 列、录制提示 3 列。
// 每行用同一组轨道，键位按钮因此在整页纵向对齐，不用再写死标签宽度。
const (
	shortcutActionSpan = 5
	shortcutKeySpan    = 3
	shortcutResetSpan  = 1
	shortcutHintSpan   = 12 - shortcutActionSpan - shortcutKeySpan - shortcutResetSpan
)

// shortcutRowGrid 返回一条快捷键行的栅格容器（4 段轨道，跨行对齐）。
//
// 参数：
//   - c：绘制上下文。
//
// 返回：栅格容器。
func shortcutRowGrid(c *ui.Context) *ui.Element {
	return ui.Grid(c).FillWidth().GapX(design.SpaceMD).AlignItems(ui.Center).ColumnTracks(
		ui.Fr(shortcutActionSpan), ui.Fr(shortcutKeySpan),
		ui.Fr(shortcutResetSpan), ui.Fr(shortcutHintSpan),
	)
}

// shortcutSubs 把各分组做成小节：小节名即分组名，内容是该组的动作行。
//
// 参数：
//   - h：宿主能力；
//   - st：本帧状态快照。
//
// 返回：快捷键分类下的小节列表。
func shortcutSubs(h Host, st Status) []Sub {
	subs := make([]Sub, 0, len(st.ShortcutGroups))
	for _, group := range st.ShortcutGroups {
		g := group
		subs = append(subs, Sub{
			Title: g.Title,
			Body:  func(c *ui.Context) { shortcutGroupRows(c, h, g) },
		})
	}
	return subs
}

// shortcutGroupRows 构建一个分组里的全部动作行（顺序同注册表）。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - g：分组快照。
func shortcutGroupRows(c *ui.Context, h Host, g ShortcutGroup) {
	ui.Column(c).Gap(design.SpaceXS).Children(func() {
		for _, row := range g.Rows {
			shortcutRow(c, h, row)
		}
	})
}

// shortcutRow 构建一行：动作名（5 列）+ 键位胶囊按钮（3 列，点击进入录制）
// + 圆形重置图标（1 列，有自定义时才显示）+ 录制提示（3 列）。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - row：该动作的展示快照。
func shortcutRow(c *ui.Context, h Host, row ShortcutRow) {
	t := c.Theme()
	recording := row.Recording

	grid := shortcutRowGrid(c)
	grid.Children(func() {
		ui.Text(c, row.Label).SingleLine().Ellipsis("…")

		// 键位按钮：胶囊样式（背景 + 圆角），录制中显示「按下组合键…」。
		// 固定 Key，避免邻帧布局变化让点击身份漂移（既有教训）。
		label := row.Keys
		hint := "快捷键：" + row.Label
		if recording {
			label, hint = "按下组合键…", "正在录制"+row.Label+"的快捷键，Esc 取消"
		}
		btn := ui.Button(c, label).Key("shortcut-"+row.ID).Label(hint).
			Padding(design.SpaceXS, design.SpaceMD).Radius(design.RadiusMD).Background(t.Surface)
		if recording {
			// 录制中：聚焦并接管按键（应用快捷键此时都被抑制，见 App.shortcut）。
			btn.Focusable().Focus()
			btn.HandleInput(h.SettingsCaptureShortcut)
		}
		if btn.Clicked() && !recording {
			h.SettingsStartShortcutRecord(row.ID)
		}

		// 重置：有自定义时才显示，用圆形图标按钮替代文字「重置」。
		if row.Custom {
			if ui.ButtonBase(c).Key("reset-" + row.ID).Label("重置" + row.Label + "的快捷键").
				Tooltip("恢复" + row.Label + "的默认快捷键").
				Padding(design.SpaceXS).Radius(design.RadiusFull).Children(func() {
				ui.Icon(c, resetIcon).FontSize(design.IconInline).TextColor(t.TextMuted)
			}).Clicked() {
				h.SettingsResetShortcut(row.ID)
			}
		}

		if recording {
			ui.Text(c, "按 Esc 取消").FontSize(design.FontCaption).TextColor(t.TextMuted).SingleLine()
		}
	})
}

// shortcutHead 构建「快捷键」分类底部的动作区：
// 有自定义时给「全部恢复默认」，录制中给出提示（行内也会显示「按 Esc 取消」）。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func shortcutHead(c *ui.Context, h Host, st Status) {
	t := c.Theme()
	if st.ShortcutRecording {
		ui.Text(c, "录制中：按下新组合键，Esc 取消").FontSize(design.FontCaption).TextColor(t.Accent).SingleLine()
	}
	if !st.HasCustomShortcuts {
		return
	}
	if h.SettingsButton(c, Button{
		Icon: undoIcon, Text: "全部恢复默认", Label: "全部恢复默认的快捷键",
		Meaning: "把所有自定义快捷键恢复成默认键位",
	}).Clicked() {
		h.SettingsResetAllShortcuts()
	}
}
