// 文件：internal/ui/pages/settings/nav.go
// 功能：设置窗口左侧分类列表：分类按「偏好」「数据」分组，选中项即右侧显示的分类，
//       分隔线下方是「首次引导」按钮。
// 作者：Portal
// 日期：2026-11-15

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// 左侧列表的分组：使用习惯一组、本机数据的维护一组，「关于」不归组。
const (
	navGroupPrefs = "偏好"
	navGroupData  = "数据"
)

// Nav 构建左侧分类列表：相邻同组的分类收在同一个分组标题下。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - sections：全部分类；
//   - form：设置会话状态（选中项直接写回；调用方已保证是有效分类）。
func Nav(c *ui.Context, h Host, sections []Section, form *settingsstate.FormState) {
	t := c.Theme()
	box := ui.Box(c).Width(navWidthFor(c)).Shrink(0).FillHeight()
	box.Children(func() {
		ui.Column(c).FillWidth().FillHeight().
			Padding(design.SpaceSM).Gap(2).Children(func() {
			for i := 0; i < len(sections); {
				j := i + 1
				for j < len(sections) && sections[i].Group != "" && sections[j].Group == sections[i].Group {
					j++
				}
				group := sections[i:j]
				if group[0].Group != "" {
					ui.Text(c, group[0].Group).FontSize(design.SidebarGroupFont).FontWeight(600).
						TextColor(design.GraphiteText3()).LetterSpacing(0.6).
						Padding(design.SpaceMD, design.SpaceSM, design.SpaceXS, design.SpaceSM)
				}
				navItems(c, t, group, form)
				i = j
			}
			ui.Spacer(c)
			ui.Divider(c).Margin(design.SpaceXS, 0)
			onboardEntry(c, h)
		})
	})
	widget.GlassPane(box, 0).Border(1, widget.GlassHairline(c.Theme()))
	// 离开「快捷键」分类时结束录制：录制态会抑制全部快捷键，留着会让人莫名其妙。
	if form.SettingsSection != settingsstate.SectionKeys {
		h.SettingsStopShortcutRecord()
	}
}

// navItems 构建一组分类的列表项：选中项用强调色浅底与左侧竖条。
//
// 参数：
//   - c：绘制上下文；
//   - t：主题；
//   - sections：要列出的分类；
//   - form：设置会话状态（点击直接写回选中分类）。
func navItems(c *ui.Context, t *ui.Theme, sections []Section, form *settingsstate.FormState) {
	for _, sec := range sections {
		sec := sec
		active := form.SettingsSection == sec.ID
		item := ui.ButtonBase(c).Label("设置分类："+sec.Label).
			FillWidth().Height(34).Radius(design.RadiusMD).
			Padding(0, design.SpaceSM).Gap(design.SpaceMD).AlignItems(ui.Center)
		item.Draw(func(p *ui.Painter, r ui.Rect) {
			switch {
			case active:
				p.Fill(r, design.GraphiteAccentSoft(), design.RadiusMD)
				barY := r.Y + (r.H-16)/2
				p.Fill(ui.Rect{X: r.X - 8, Y: barY, W: 2, H: 16},
					design.GraphiteAccent(), 1)
			case item.Hovered():
				p.Fill(r, design.GraphiteRaised(), design.RadiusMD)
			}
		})
		item.FillWidth().Justify(ui.Start).Children(func() {
			color := design.GraphiteText2()
			if active {
				color = design.GraphiteText()
			}
			ui.Icon(c, sec.Icon).FontSize(15).Shrink(0).TextColor(color)
			label := ui.Text(c, sec.Label).FontSize(12.5).TextColor(color).SingleLine()
			if active {
				label.FontWeight(500)
			}
		})
		widget.FocusRing(item, design.RadiusMD)
		if item.Clicked() {
			form.SettingsSection = sec.ID
		}
	}
}

// onboardEntry 构建左栏底部的「首次引导」按钮：关闭设置窗口并打开引导窗口。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力。
func onboardEntry(c *ui.Context, h Host) {
	t := c.Theme()
	btn := ui.ButtonBase(c).Label("打开首次引导").Tooltip("在新窗口里重新查看首次引导").
		MinHeight(design.RowComfortable).Padding(0, design.SpaceSM).Radius(design.RadiusMD)
	btn.Draw(func(p *ui.Painter, r ui.Rect) {
		if btn.Hovered() {
			p.Fill(r, design.CardSurface(t), design.RadiusMD)
		}
	})
	btn.Children(func() {
		ui.Row(c).FillWidth().Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, onboardIcon).FontSize(design.IconInline).TextColor(t.TextMuted)
			ui.Text(c, "首次引导").FontSize(design.FontSmall).TextColor(t.TextMuted)
			ui.Spacer(c)
			ui.Icon(c, externalIcon).FontSize(design.IconInline).TextColor(t.TextMuted)
		})
	})
	widget.FocusRing(btn, design.RadiusMD)
	if btn.Clicked() {
		h.SettingsOpenOnboard()
	}
}

// navWidthFor 返回左栏宽度：至少 settingsstate.NavWidth；隐藏标题栏的窗口里还要放得下
// 窗口控件（红绿灯固定在窗口左上角，只有加宽左栏才能把它们包在栏内）。
//
// 参数：
//   - c：绘制上下文。
//
// 返回：左栏宽度（DIP）。
func navWidthFor(c *ui.Context) float32 {
	w := float32(settingsstate.NavWidth)
	if left := c.TitleBar().Left; left+12 > w {
		w = left + 12
	}
	return w
}
