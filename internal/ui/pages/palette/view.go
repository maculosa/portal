// 文件：internal/ui/pages/palette/view.go
// 功能：命令面板（⌘K）的界面：输入框 + 分组结果列表 + 底部按键提示。
//       打开即聚焦输入框；↑↓ 移动、↵ 执行并关闭、⌘↵ 执行后保留面板、esc 关闭。
//       状态与执行逻辑在 ui/palettestate，这里只负责渲染与输入接管。
// 作者：Portal
// 日期：2026-11-06

package palette

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/icon"
	"cc.banmao.portal/portal/internal/ui/palettestate"
)

// 命令面板的尺寸规格（DIP）。
const (
	Width               float32 = 560  // 面板宽度上限
	paletteMaxHeight    float32 = 480  // 面板高度上限
	paletteMinHeight    float32 = 240  // 窗口过矮时的最小高度
	paletteHeightGutter float32 = 160  // 面板高度与窗口下沿之间的余量
	TopRatio            float32 = 0.18 // 面板顶边在窗口高度中的位置
	paletteInputHeight  float32 = 48   // 输入框高度
	paletteRowHeight    float32 = 40   // 每条结果的行高
	paletteFooterHeight float32 = 36   // 底部按键提示行的高度
	paletteDetailWidth  float32 = 220  // 结果行右侧说明的最大宽度
	paletteGroupGap     float32 = 16   // 分组之间的留白
)

// 分组图标（随二进制发布的静态资源，包初始化时解析一次）。
var (
	folderIcon = icon.Must("folder") // 项目
	serverIcon = icon.Must("server") // 服务器
	personIcon = icon.Must("person") // 账号
	playIcon   = icon.Must("play")   // 动作
	helpIcon   = icon.Must("help")   // 未知分组兜底
)

// View 构建命令面板：遮罩 + 顶部对齐的面板（输入框 / 结果 / 提示）。
// 未打开时什么都不画。
//
// 参数：
//   - c：当前构建上下文；
//   - h：宿主能力。
func View(c *ui.Context, h Host) {
	ctl := h.PaletteController()
	st := ctl.State()
	if !st.Open {
		return
	}
	t := c.Theme()
	winW, winH := c.Size()
	panelW := min(Width, float32(winW)-2*design.SpaceXL)
	panelH := min(paletteMaxHeight, max(paletteMinHeight, float32(winH)-paletteHeightGutter))
	left := (float32(winW) - panelW) / 2
	top := float32(winH) * TopRatio

	groups := palettestate.Rank(st.Query, h.PaletteController().Candidates(), palettestate.Limit)
	flat := palettestate.Flatten(groups)
	empty := len(flat) == 0
	if empty {
		flat = palettestate.CreateHits(strings.TrimSpace(st.Query), h.PaletteHasProject())
	}
	if st.Cursor >= len(flat) {
		st.Cursor = max(0, len(flat)-1)
		st.Reveal = false
	}

	ui.DialogBase(c, &st.Open, func(backdrop, panel ui.Element) {
		backdrop.Background(design.OverlayColor(t))
		panel.Absolute().Left(left).Top(top).Width(panelW).Height(panelH).
			Background(design.CardSurface(t)).Radius(design.RadiusXL).Border(1, t.Border).
			Shadow(0, design.ShadowModalY, design.ShadowModalBlur, 0, ui.RGBA(0, 0, 0, design.ShadowModalAlpha)).
			Children(func() {
				searchRow(c, h, len(flat))
				ui.Scroll(c).Grow(1).MinHeight(0).Padding(design.SpaceXS, design.SpaceMD).Children(func() {
					if empty {
						createRows(c, h, flat)
						return
					}
					groupRows(c, h, groups)
				})
				footerRow(c)
			})
	})
}

// searchRow 构建面板顶部的输入框，并接管 ↑↓ / ↵ / ⌘↵ / esc。
//
// 参数：
//   - c：构建上下文；
//   - h：宿主能力；
//   - count：当前可选结果条数。
func searchRow(c *ui.Context, h Host, count int) {
	st := h.PaletteController().State()
	t := c.Theme()
	input := ui.TextInput(c, &st.Query).Label("命令面板").
		Placeholder("搜索项目、服务器、账号或动作…").
		FillWidth().Height(paletteInputHeight).FontSize(design.FontTitle).
		Padding(design.SpaceMD, design.SpaceLG).Radius(design.RadiusLG).
		Background(t.Surface).Border(1, t.Border)
	if input.Changed() {
		st.Cursor = 0 // 查询变了，选中项回到第一条
	}
	input.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputKeyDown {
			return false
		}
		switch ev.Key {
		case ui.KeyDown:
			h.PaletteController().MoveCursor(1, count)
			return true
		case ui.KeyUp:
			h.PaletteController().MoveCursor(-1, count)
			return true
		case ui.KeyEnter:
			h.PaletteController().Select(count, ev.Mods&ui.Cmd != 0)
			return true
		case ui.KeyEscape:
			h.PaletteController().Close()
			return true
		}
		return false
	})
	if st.Focus {
		input.Focus()
		st.Focus = false
	}
	ui.Box(c).Height(design.SpaceSM) // 输入框与结果之间的留白
}

// groupRows 按分组渲染结果。
//
// 参数：
//   - c：构建上下文；
//   - h：宿主能力；
//   - groups：palettestate.Rank 的输出。
func groupRows(c *ui.Context, h Host, groups []palettestate.Group) {
	st := h.PaletteController().State()
	t := c.Theme()
	ui.Column(c).Gap(paletteGroupGap).Children(func() {
		index := 0
		for _, group := range groups {
			ui.Column(c).Gap(design.SpaceXXS).Children(func() {
				ui.Row(c).Padding(design.SpaceXS, design.SpaceMD).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
					ui.Text(c, group.Title).FontSize(design.FontCaption).TextColor(t.TextMuted)
					if group.Total > len(group.Hits) {
						ui.Textf(c, "查看全部（%d）", group.Total).
							FontSize(design.FontCaption).TextColor(t.Accent)
					}
				})
				for _, hit := range group.Hits {
					row(c, h, st, hit, index)
					index++
				}
			})
		}
	})
}

// createRows 渲染无结果时的创建入口。
//
// 参数：
//   - c：构建上下文；
//   - h：宿主能力；
//   - hits：palettestate.CreateHits 的输出。
func createRows(c *ui.Context, h Host, hits []palettestate.Hit) {
	st := h.PaletteController().State()
	t := c.Theme()
	ui.Column(c).Gap(design.SpaceXXS).Children(func() {
		ui.Text(c, "没有匹配的结果").
			FontSize(design.FontCaption).TextColor(t.TextMuted).Padding(design.SpaceXS, design.SpaceMD)
		for i, hit := range hits {
			row(c, h, st, hit, i)
		}
	})
}

// row 渲染一条可点击的结果行；选中或悬停时铺淡色底。
//
// 参数：
//   - c：构建上下文；
//   - h：宿主能力；
//   - st：面板会话状态（选中项与滚动揭示）；
//   - hit：结果；
//   - index：在扁平结果里的下标（点击时同步光标）。
func row(c *ui.Context, h Host, st *palettestate.State, hit palettestate.Hit, index int) {
	t := c.Theme()
	selected := index == st.Cursor
	el := ui.ButtonBase(c).Key("palette-row:"+hit.Candidate.ID).
		Label(hit.Candidate.Title).
		FillWidth().Height(paletteRowHeight).Shrink(0).
		Padding(0, design.SpaceMD).Radius(design.RadiusMD).
		AlignItems(ui.Center).Gap(design.SpaceSM)
	switch {
	case selected:
		el.Background(design.AccentSoft(t))
	case el.Hovered():
		el.Background(t.Surface)
	}
	el.Children(func() {
		ui.Icon(c, categoryIcon(hit.Candidate.Category)).FontSize(design.IconInline).
			TextColor(t.TextMuted).Shrink(0)
		ui.Text(c, hit.Candidate.Title).FontSize(design.FontBody).Grow(1).
			SingleLine().Ellipsis("…")
		// 正文命中时优先展示片段：用户需要看到是备注 / 命令里的哪一句命中的。
		detail := hit.Candidate.Detail
		if hit.Snippet != "" {
			detail = hit.Snippet
		}
		if detail != "" {
			ui.Text(c, detail).FontSize(design.FontCaption).TextColor(t.TextMuted).
				Shrink(0).MaxWidth(paletteDetailWidth).SingleLine().Ellipsis("…")
		}
	})
	if selected && st.Reveal {
		el.ScrollIntoView()
		st.Reveal = false
	}
	if el.Clicked() {
		st.Cursor = index
		h.PaletteController().RunHit(hit, false)
	}
}

// footerRow 构建底部的按键提示行。
// 参数：
//   - c：构建上下文。
func footerRow(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).FillWidth().Height(paletteFooterHeight).Shrink(0).
		Padding(0, design.SpaceLG).Gap(design.SpaceMD).AlignItems(ui.Center).
		Background(t.Surface).Children(func() {
		ui.Text(c, "↑↓ 移动").FontSize(design.FontCaption).TextColor(t.TextMuted)
		ui.Text(c, "↵ 执行").FontSize(design.FontCaption).TextColor(t.TextMuted)
		ui.Text(c, cmdEnterHint()).FontSize(design.FontCaption).TextColor(t.TextMuted)
		ui.Spacer(c)
		ui.Text(c, "esc 关闭").FontSize(design.FontCaption).TextColor(t.TextMuted)
	})
}

// cmdEnterHint 返回「执行并保留面板」的按键提示，随平台显示 ⌘↵ 或 Ctrl+↵。
func cmdEnterHint() string {
	if runtime.GOOS == "darwin" {
		return "⌘↵ 连续执行"
	}
	return "Ctrl+↵ 连续执行"
}

// categoryIcon 返回命令面板分组对应的图标。
//
// 参数：
//   - category：分组标题（见 palettestate.Group* 常量）。
//
// 返回：该分组的图标；未知分组用帮助图标兜底。
func categoryIcon(category string) *ui.SVG {
	switch category {
	case palettestate.GroupProject:
		return folderIcon
	case palettestate.GroupServer:
		return serverIcon
	case palettestate.GroupAccount:
		return personIcon
	case palettestate.GroupAction:
		return playIcon
	}
	return helpIcon
}
