// 文件：pagetabs.go
// 功能：项目页的页签条：原型 Graphite v2 的 43 高页签、计数与强调色下划线。
// 作者：Portal
// 日期：2026-11-25

package shell

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
)

// pageTabs 构建项目页签条：每个页签按需带计数，选中页签用 2px 强调色下划线。
//
// 参数：
//   - c：当前帧上下文；
//   - p：当前项目，用于统计任务 / 文档 / 服务器 / 账号数量；
//   - tab：当前页签名。
func (a *App) pageTabs(c *ui.Context, p *domain.Project, tab string) {
	t := c.Theme()
	active := tabIndex(tab)
	hint := a.hint(tab)

	ui.Row(c).FillWidth().Height(design.TabBarHeight).Shrink(0).
		AlignItems(ui.Stretch).Gap(design.TabGap).
		Padding(0, design.PageHeadPadX, 0, design.PageHeadPadX).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).
		Children(func() {
			for i, label := range tabLabels {
				btn := tabsButton(c, label, a.tabCount(p, i), i == active)
				if btn.Clicked() && i != active {
					a.router.Push(projectRoute(p.ID, tabName(i)))
				}
			}
			ui.Spacer(c)
			if hint != "" {
				ui.Text(c, hint).FontSize(design.FontMicro).
					TextColor(design.GraphiteDisabled())
			}
		})
}

// tabsButton 构建单个页签：文字 + 可选计数，选中时底部一条 2px 强调色线。
//
// 参数：
//   - c：当前帧上下文；
//   - label：页签显示名；
//   - count：右侧计数，0 表示不显示；
//   - active：是否为当前页签。
//
// 返回：页签按钮元素，调用方据此读取 Clicked。
func tabsButton(c *ui.Context, label string, count int, active bool) ui.Element {
	t := c.Theme()
	btn := ui.ButtonBase(c).Height(design.TabBarHeight).Shrink(0).
		Justify(ui.Center).AlignItems(ui.Center).Gap(design.SpaceXS).
		Padding(0, 0, 1, 0).Label(label).
		BorderWidth(0, 0, design.TabUnderline, 0)
	textColor := design.GraphiteText2()
	numColor := design.GraphiteDisabled()
	if active {
		btn.BorderColor(t.Accent)
		textColor = t.Text
		numColor = t.Accent
	} else {
		btn.BorderColor(ui.Transparent)
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(design.FontTab).FontWeight(500).
			TextColor(textColor).SingleLine()
		if count > 0 {
			ui.Text(c, fmt.Sprintf("%d", count)).FontSize(design.FontMicro).
				TextColor(numColor).SingleLine()
		}
	})
	if btn.Hovered() && !active {
		btn.Background(design.GraphiteRaised())
	}
	return btn
}

// tabCount 返回某个页签的计数：任务、文档、服务器与账号有数量，其余页签返回 0。
//
// 参数：
//   - p：当前项目；
//   - index：页签名在 tabNames / tabLabels 中的下标。
//
// 返回：计数；无法统计时为 0（页签不显示数字）。
func (a *App) tabCount(p *domain.Project, index int) int {
	switch index {
	case 1:
		return len(p.Tasks)
	case 3:
		a.docCtl.EnsureLoaded(p.ID)
		return len(a.docCtl.StateOf(p.ID).Docs)
	case 4:
		return len(p.Servers)
	case 5:
		return len(p.Accounts)
	default:
		return 0
	}
}
