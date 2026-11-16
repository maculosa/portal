// 文件：internal/ui/pages/settings/shortcuts.go
// 功能：「快捷键」分类的展示：按分组列出动作行、键位胶囊、重置按钮与录制提示。
// 作者：Portal
// 日期：2026-11-15

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
)

// shortcutKeyWidth 是键位按钮组的固定宽度：每行的按钮组都贴右、等宽，因此整页纵向对齐；
// 动作名占满剩余宽度，过长时省略。
const shortcutKeyWidth = 128

// shortcutRowLayout 返回一条快捷键行的 Row 容器：左边动作名，右边键位按钮组。
//
// 参数：
//   - c：绘制上下文。
//
// 返回：Row 容器。
func shortcutRowLayout(c *ui.Context) ui.Element {
	return ui.Row(c).FillWidth().Gap(design.SpaceMD).Justify(ui.SpaceBetween).AlignItems(ui.Center)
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
	ui.Column(c).Gap(design.SpaceLG).Children(func() {
		for _, row := range g.Rows {
			shortcutRow(c, h, row)
		}
	})
}

// shortcutRow 构建一行：动作名（占满剩余宽度）+ 定宽按钮组（键位按钮，点击进入录制；
// 有自定义时带重置图标，录制中带取消按钮）。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - row：该动作的展示快照。
func shortcutRow(c *ui.Context, h Host, row ShortcutRow) {
	t := c.Theme()
	recording := row.Recording

	shortcutRowLayout(c).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(design.SpaceXS).Children(func() {
			ui.Text(c, row.Label).SingleLine().Ellipsis("…").FillWidth()
			ui.Text(c, row.Description).FontSize(design.FontCaption).TextColor(t.TextMuted).Wrap().FillWidth()
		})

		// 按钮组：键位按钮 + 取消按钮（录制态）用 Gap(0) 贴合，圆角分别控制内外角。
		ui.Row(c).Gap(0).AlignItems(ui.Center).Width(shortcutKeyWidth).Shrink(0).
			Border(1, t.Border).Radius(design.RadiusMD).Children(func() {
			// 键位按钮：左侧圆角、右侧直角（与取消按钮拼接）。
			label := row.Keys
			hint := "快捷键：" + row.Label
			tooltip := "点击修改快捷键\n当前键位：" + row.Keys
			if recording {
				label, hint = "键入新快捷键", "正在录制"+row.Label+"的快捷键，Esc 取消"
				tooltip = "正在录制快捷键，按 Esc 取消"
			}
			btn := ui.ButtonBase(c).Key("shortcut-"+row.ID).Label(hint).Tooltip(tooltip).
				Padding(design.SpaceXS, design.SpaceMD).Background(t.Background.Alpha(0)).
				FillWidth().Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, label).SingleLine().Ellipsis("…")
			})
			if recording {
				// 录制中：左侧圆角、右侧直角，与取消按钮无缝衔接。
				btn.Radius(design.RadiusMD, 0, 0, design.RadiusMD)
			} else {
				btn.Radius(design.RadiusMD)
			}
			if recording {
				// 录制中：聚焦并接管按键（应用快捷键此时都被抑制，见 App.shortcut）。
				btn.Focusable().Focus()
				btn.HandleInput(h.SettingsCaptureShortcut)
			}
			if btn.Clicked() && !recording {
				h.SettingsStartShortcutRecord(row.ID)
			}

			if recording {
				// 取消按钮：独立 ButtonBase，左侧 border 去掉避免双线，左侧直角、右侧圆角。
				if ui.ButtonBase(c).Label("取消快捷键录制").Tooltip("按 Esc 或点击这里取消录制").
					Padding(design.SpaceXS).BorderWidth(0, 0, 0, 1).BorderColor(t.Border).
					Background(t.Background.Alpha(0)).
					Radius(0, design.RadiusMD, design.RadiusMD, 0).Children(func() {
					ui.Icon(c, closeIcon).FontSize(design.IconInline).TextColor(t.TextMuted)
				}).Clicked() {
					h.SettingsStopShortcutRecord()
				}
			} else {
				if row.Custom {
					if ui.ButtonBase(c).Key("reset-" + row.ID).Label("重置" + row.Label + "的快捷键").
						Tooltip("恢复" + row.Label + "的默认快捷键").
						Padding(design.SpaceXS).Radius(design.RadiusFull).Children(func() {
						ui.Icon(c, undoIcon).FontSize(design.IconInline).TextColor(t.TextMuted)
					}).Clicked() {
						h.SettingsResetShortcut(row.ID)
					}
				}
			}
		})
	})
	// 录制提示紧跟正在录制的行：靠上的行录制时也不用滚到页面底部去找。
	if recording {
		ui.Text(c, "按下新组合键，Esc 取消").FontSize(design.FontCaption).TextColor(t.Accent).SingleLine()
	}
}

// shortcutFooter 构建「快捷键」分类底部的动作区：有自定义时给「全部恢复默认」。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func shortcutFooter(c *ui.Context, h Host, st Status) {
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
