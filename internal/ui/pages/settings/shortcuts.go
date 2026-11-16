// 文件：internal/ui/pages/settings/shortcuts.go
// 功能：「快捷键」分类的展示：按分组列出动作行、键位胶囊、重置按钮与录制提示。
// 作者：Portal
// 日期：2026-11-15

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
)

// 快捷键行的 flex-grow 比例：动作名 5、键位按钮 3、右侧容器 4，共 12。
// 每行用同一组 Grow 比例，键位按钮因此在整页纵向对齐，不用再写死标签宽度。
const (
	shortcutActionGrow = 6
	shortcutKeyGrow    = 3
	shortcutRightGrow  = 6
)

// shortcutRowLayout 返回一条快捷键行的 Row 容器（flex 布局，三段子元素按 Grow 比例分配）。
//
// 参数：
//   - c：绘制上下文。
//
// 返回：Row 容器。
func shortcutRowLayout(c *ui.Context) *ui.Element {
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
	ui.Column(c).Gap(design.SpaceXS).Children(func() {
		for _, row := range g.Rows {
			shortcutRow(c, h, row)
		}
	})
}

// shortcutRow 构建一行：动作名（Grow 5）+ 键位胶囊按钮（Grow 3，点击进入录制）
// + 右侧容器（Grow 4：重置图标 + 录制提示，JustifySelf 推到 cell 右端）。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - row：该动作的展示快照。
func shortcutRow(c *ui.Context, h Host, row ShortcutRow) {
	t := c.Theme()
	recording := row.Recording

	shortcutRowLayout(c).Children(func() {
		ui.Text(c, row.Label).SingleLine().Ellipsis("…").Grow(shortcutActionGrow)

		// 右侧容器：Justify(End) 让 Row 内部靠右，Grow(shortcutRightGrow) 吃剩余比例。
		ui.Row(c).Gap(design.SpaceXS).Justify(ui.End).AlignItems(ui.Center).Grow(12).Children(func() {
			// 按钮组：键位按钮 + 取消按钮（录制态）用 Gap(0) 贴合，圆角分别控制内外角。
			ui.Row(c).Gap(0).AlignItems(ui.Center).Width(160).Border(1, t.Border).Radius(design.RadiusMD).Children(func() {
				// 键位按钮：左侧圆角、右侧直角（与取消按钮拼接）。
				label := row.Keys
				hint := "快捷键：" + row.Label
				if recording {
					label, hint = "键入新快捷键", "正在录制"+row.Label+"的快捷键，Esc 取消"
				}
				btn := ui.ButtonBase(c).Key("shortcut-"+row.ID).Label(hint).
					Padding(design.SpaceXS, design.SpaceMD).Background(t.Background.Alpha(0)).
					FillWidth().Grow(shortcutKeyGrow).Children(func() {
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
						ui.Icon(c, resetIcon).FontSize(design.IconInline).TextColor(t.TextMuted)
					}).Clicked() {
						h.SettingsStopShortcutRecord()
					}
				} else {
					if row.Custom {
						if ui.ButtonBase(c).Key("reset-" + row.ID).Label("重置" + row.Label + "的快捷键").
							Tooltip("恢复" + row.Label + "的默认快捷键").
							Padding(design.SpaceXS).Radius(design.RadiusFull).Children(func() {
							ui.Icon(c, resetIcon).FontSize(design.IconInline).TextColor(t.TextMuted)
						}).Clicked() {
							h.SettingsResetShortcut(row.ID)
						}
					}
				}
			})
			// 重置：有自定义时才显示，用圆形图标按钮替代文字「重置」。
		})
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
