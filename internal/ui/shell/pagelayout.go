// 文件：pagelayout.go
// 功能：页面骨架的共享布局：卡片左右分栏与切换路由时的入场动效。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// 分栏线的尺寸与上下限（DIP）。
const (
	minSidebarWidth  = 160 // 侧栏最窄：搜索框与列表仍可读
	minContentWidth  = 360 // 内容区最窄：正文不被侧栏吃掉
	sidebarGrip      = 7   // 分栏线的可拖动命中区（画出来只有 1 DIP 宽）
	sidebarNudge     = 12  // Tab 到分栏线后，方向键每步的宽度
	sidebarSplitLine = 1   // 分栏线的可见宽度
)

// sideSplit 把卡片左右分栏：first 占 a.layoutCtl.Sidebar 宽，中间的分栏线可按住拖动，
// Tab 到它之后用左右方向键微调；拖动结果写进 a.layoutCtl.Sidebar，退出时持久化（见 Flush）。
// 没有直接用 ui.Split：它的上下限是「离两边各 40 DIP」，把 208 DIP 的列表压到 40 也算合法，
// 这里按本应用的可用性给上下限，并给分栏线一个中文无障碍名（页面里的分栏线仍叫 Divider）。
func (a *App) sideSplit(c *ui.Context, first, second func()) {
	t := c.Theme()
	row := ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch)

	// 上限按上一帧量到的整行宽度给；首帧还没量到（宽为 0）时只夹下限，
	// 免得把设置里恢复的宽度在第一帧就压掉。
	lo := float32(minSidebarWidth)
	hi := float32(0)
	if w := row.Bounds().W; w > 0 {
		hi = max(lo, w-sidebarSplitLine-minContentWidth)
	}
	clamp := func(v float32) float32 {
		v = max(v, lo)
		if hi > 0 {
			v = min(v, hi)
		}
		return v
	}
	a.layoutCtl.Sidebar = clamp(a.layoutCtl.Sidebar)

	row.Children(func() {
		ui.Box(c).Width(a.layoutCtl.Sidebar).Shrink(0).Clip().Children(first)

		// 分栏线本身：1 DIP 宽，夹在两栏之间，Tab 得到它后可用方向键微调。
		div := ui.Box(c).Width(sidebarSplitLine).Shrink(0).Focusable().
			Role(ui.RoleSplitter).Label("调整侧栏宽度").
			Range(float64(lo), float64(max(hi, lo)), float64(a.layoutCtl.Sidebar))
		if div.Shortcut(0, ui.KeyLeft) {
			a.layoutCtl.Sidebar = clamp(a.layoutCtl.Sidebar - sidebarNudge)
		}
		if div.Shortcut(0, ui.KeyRight) {
			a.layoutCtl.Sidebar = clamp(a.layoutCtl.Sidebar + sidebarNudge)
		}

		ui.Box(c).Grow(1).Shrink(1).MinWidth(0).Clip().Children(second)

		// 命中区盖在分栏线上、左右各让出一半：指针落在旁边几 DIP 也能拖。
		handle := ui.Box(c).Absolute().Top(0).Bottom(0).
			Left(a.layoutCtl.Sidebar - (sidebarGrip-sidebarSplitLine)/2).Width(sidebarGrip).
			Cursor(ui.CursorResizeEW)
		hovered := handle.Hovered()
		dx, _, held := handle.Dragged()
		if held {
			div.Focus()
			a.layoutCtl.Sidebar = clamp(a.layoutCtl.Sidebar + dx)
		}
		div.Draw(func(p *ui.Painter, r ui.Rect) {
			line := t.Border
			if held || hovered {
				line = t.Accent
			}
			p.Fill(r, line, 0)
		})
		handle.Draw(func(p *ui.Painter, r ui.Rect) {
			if div.FocusVisible() {
				p.FocusRing(r, [4]float32{})
			}
		})
	})
}

// pageEnter 是切换路由时新页面的入场动效：从下方 8 DIP 淡入。
// 只做入场、不做退场——退场是对旧页面做一份副本盖在新页面上，
// 列表、输入框这类页面重影明显，反而更乱。
var pageEnter = ui.ElementTransition{
	Duration: 180 * time.Millisecond,
	Enter:    &ui.Motion{Y: 8},
}
