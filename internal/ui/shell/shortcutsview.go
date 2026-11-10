package shell

import (
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/pages"
	"github.com/egoist/mygo/ui"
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
func shortcutRowGrid(c *ui.Context) *ui.Element {
	return ui.Grid(c).FillWidth().GapX(design.SpaceMD).AlignItems(ui.Center).ColumnTracks(
		ui.Fr(shortcutActionSpan), ui.Fr(shortcutKeySpan),
		ui.Fr(shortcutResetSpan), ui.Fr(shortcutHintSpan),
	)
}

// shortcutGroupOrder 返回设置页里分组的展示顺序。
func shortcutGroupOrder() []string {
	return []string{
		groupGlobal, groupNav, groupProject, groupTask, groupGit, groupDoc, groupServer, groupAccount,
	}
}

// shortcutSubs 把各分组做成小节：小节名即分组名，内容是该组的动作行。
func (a *App) shortcutSubs() []pages.Sub {
	var subs []pages.Sub
	for _, group := range shortcutGroupOrder() {
		subs = append(subs, pages.Sub{
			Title: group,
			Body:  func(c *ui.Context) { a.shortcutGroupRows(c, group) },
		})
	}
	return subs
}

// shortcutGroupRows 构建一个分组里的全部动作行（顺序同注册表）。
func (a *App) shortcutGroupRows(c *ui.Context, group string) {
	ui.Column(c).Gap(design.SpaceXS).Children(func() {
		for _, act := range shortcutActions() {
			if act.group == group {
				a.shortcutRow(c, act)
			}
		}
	})
}

// shortcutRow 构建一行：动作名（5 列）+ 键位胶囊按钮（3 列，点击进入录制）
// + 圆形重置图标（1 列，有自定义时才显示）+ 录制提示（3 列）。
func (a *App) shortcutRow(c *ui.Context, act shortcutAction) {
	t := c.Theme()
	recording := a.shortcutCtl.Recording() == act.id
	mods, key, _ := a.binding(act.id)

	row := shortcutRowGrid(c)
	row.Children(func() {
		ui.Text(c, act.label).SingleLine().Ellipsis("…")

		// 键位按钮：胶囊样式（背景 + 圆角），录制中显示「按下组合键…」。
		// 固定 Key，避免邻帧布局变化让点击身份漂移（既有教训）。
		label := bindingLabel(mods, key)
		hint := "快捷键：" + act.label
		if recording {
			label, hint = "按下组合键…", "正在录制"+act.label+"的快捷键，Esc 取消"
		}
		btn := ui.Button(c, label).Key("shortcut-"+act.id).Label(hint).
			Padding(design.SpaceXS, design.SpaceMD).Radius(design.RadiusMD).Background(t.Surface)
		if recording {
			// 录制中：聚焦并接管按键（应用快捷键此时都被抑制，见 App.shortcut）。
			btn.Focusable().Focus()
			btn.HandleInput(a.captureShortcut)
		}
		if btn.Clicked() && !recording {
			a.shortcutCtl.StartRecord(act.id)
		}

		// 重置：有自定义时才显示，用圆形图标按钮替代文字「重置」。
		if a.customShortcut(act.id) {
			if ui.ButtonBase(c).Key("reset-" + act.id).Label("重置" + act.label + "的快捷键").
				Tooltip("恢复" + act.label + "的默认快捷键").
				Padding(design.SpaceXS).Radius(design.RadiusFull).Children(func() {
				ui.Icon(c, resetIcon).FontSize(design.IconInline).TextColor(t.TextMuted)
			}).Clicked() {
				a.resetShortcut(act.id)
			}
		}

		if recording {
			ui.Text(c, "按 Esc 取消").FontSize(design.FontCaption).TextColor(t.TextMuted).SingleLine()
		}
	})
}

// shortcutHead 构建「快捷键」分类底部的动作区：
// 有自定义时给「全部恢复默认」，录制中给出提示（行内也会显示「按 Esc 取消」）。
func (a *App) shortcutHead(c *ui.Context) {
	t := c.Theme()
	if a.shortcutCtl.Recording() != "" {
		ui.Text(c, "录制中：按下新组合键，Esc 取消").FontSize(design.FontCaption).TextColor(t.Accent).SingleLine()
	}
	if !a.hasCustomShortcuts() {
		return
	}
	if a.iconButton(c, buttonSpec{
		icon: undoIcon, text: "全部恢复默认", label: "全部恢复默认的快捷键",
		meaning: "把所有自定义快捷键恢复成默认键位",
	}).Clicked() {
		a.resetAllShortcuts()
		a.notifySettingsSuccess("已恢复默认快捷键")
	}
}

// captureShortcut 处理录制中的一次输入：Esc 取消，其余按键尝试落成新键位。
// 返回是否吃掉了事件（吃掉后不会再传给快捷键与其它处理）。
func (a *App) captureShortcut(ev ui.InputEvent) bool {
	if a.shortcutCtl.Recording() == "" || ev.Kind != ui.InputKeyDown {
		return false
	}
	id := a.shortcutCtl.Recording()
	if ev.Key == ui.KeyEscape && ev.Mods&acceptableMods == 0 {
		a.shortcutCtl.StopRecord()
		a.notifySettingsSuccess("已取消录制")
		return true
	}
	if why := a.recordShortcut(id, ev.Mods, ev.Key); why != "" {
		a.notifySettingsError(why) // 不合法：保持录制，等下一个键
		return true
	}
	act, _ := shortcutActionOf(id)
	mods, key, _ := a.binding(id)
	a.shortcutCtl.StopRecord()
	a.notifySettingsSuccess("「" + act.label + "」已改为 " + bindingLabel(mods, key))
	return true
}

// resetShortcut 把单个动作恢复默认键位并提示。
func (a *App) resetShortcut(id string) {
	act, ok := shortcutActionOf(id)
	if !ok {
		return
	}
	a.store.SetShortcut(id, "")
	a.shortcutCtl.Invalidate()
	a.notifySettingsSuccess("「" + act.label + "」已恢复默认：" + bindingLabel(act.mods, act.key))
}
