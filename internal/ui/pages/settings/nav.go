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
	var sb ui.Element
	widget.WithNeutralSelection(c, func() {
		sb = ui.Sidebar(c, &form.SettingsSection, func() {
			for i := 0; i < len(sections); {
				j := i + 1
				for j < len(sections) && sections[i].Group != "" && sections[j].Group == sections[i].Group {
					j++
				}
				group := sections[i:j]
				if group[0].Group == "" {
					navItems(c, group)
				} else {
					ui.SidebarSection(c, group[0].Group, nil, func() { navItems(c, group) })
				}
				i = j
			}
			// 首次引导是动作而不是分类：用分隔线和普通按钮与分类区分开，
			// 尾部的外链图标提示它会打开另一个窗口，点击也不会改变选中项。
			ui.Divider(c).Margin(design.SpaceXS, 0)
			onboardEntry(c, h)
		})
	})
	sb.Width(navWidthFor(c)).Label("设置分类")
	widget.GlassPane(sb, widget.GlassPaneRadius).Border(1, widget.GlassHairline(c.Theme()))
	// 离开「快捷键」分类时结束录制：录制态会抑制全部快捷键，留着会让人莫名其妙。
	if form.SettingsSection != settingsstate.SectionKeys {
		h.SettingsStopShortcutRecord()
	}
}

// navItems 构建一组分类的列表项。
//
// 参数：
//   - c：绘制上下文；
//   - sections：要列出的分类。
func navItems(c *ui.Context, sections []Section) {
	for _, sec := range sections {
		// 文本是分类名；无障碍名加前缀，避免与右侧内容里的同名文字混淆。
		item := ui.SidebarItem(c, sec.ID, sec.Icon, sec.Label).Label("设置分类：" + sec.Label)
		item.MinHeight(design.RowComfortable)
		widget.FocusRing(item, design.RadiusMD)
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
