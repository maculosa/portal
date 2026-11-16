// 文件：internal/ui/pages/settings/nav.go
// 功能：设置窗口左侧分类列表：选中项即右侧显示的分类，末尾追加「首次引导」入口。
// 作者：Portal
// 日期：2026-11-15

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// Nav 构建左侧分类列表。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - sections：全部分类；
//   - form：设置会话状态（选中项直接写回）。
func Nav(c *ui.Context, h Host, sections []Section, form *settingsstate.FormState) {
	if SectionOf(sections, form.SettingsSection) == nil {
		form.SettingsSection = sections[0].ID // 首次打开落在第一个分类
	}
	var sb ui.Element
	widget.WithNeutralSelection(c, func() {
		sb = ui.Sidebar(c, &form.SettingsSection, func() {
			for _, sec := range sections {
				// 文本是分类名；无障碍名加前缀，避免与右侧内容里的同名文字混淆。
				item := ui.SidebarItem(c, sec.ID, sec.Icon, sec.Label).Label("设置分类：" + sec.Label)
				item.MinHeight(design.RowComfortable)
				widget.FocusRing(item, design.RadiusMD)
			}
			// 首次引导：独立入口，点击直接打开引导窗口。
			onboard := ui.SidebarItem(c, settingsstate.SectionOnboard, onboardIcon, "首次引导").
				Label("设置分类：首次引导")
			onboard.MinHeight(design.RowComfortable)
			widget.FocusRing(onboard, design.RadiusMD)
		})
	})
	sb.Width(navWidthFor(c)).Label("设置分类")
	widget.GlassPane(sb, widget.GlassPaneRadius).Border(1, widget.GlassHairline(c.Theme()))
	// 点击「首次引导」时关闭设置窗口并打开引导窗口。
	if sb.Changed() && form.SettingsSection == settingsstate.SectionOnboard {
		h.SettingsOpenOnboard()
	}
	// 离开「快捷键」分类时结束录制：录制态会抑制全部快捷键，留着会让人莫名其妙。
	if form.SettingsSection != settingsstate.SectionKeys {
		h.SettingsStopShortcutRecord()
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
