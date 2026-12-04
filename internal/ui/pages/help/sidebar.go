// 文件：sidebar.go
// 功能：使用帮助模块的左侧栏：搜索、主题分组、选中态与版本脚注。
//       只描述视图；搜索框焦点和图标按钮样式由外壳通过接口适配。
// 作者：Portal
// 日期：2026-12-04

package help

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/helpstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// SidebarHost 是帮助侧栏依赖的宿主能力。
type SidebarHost interface {
	// HelpState 返回搜索词与当前选中主题。
	HelpState() *helpstate.State
	// HelpInfo 返回版本信息，用于侧栏脚注。
	HelpInfo() Info
	// HelpOpenDocs 打开本地 Code Wiki。
	HelpOpenDocs()
	// HelpSearchField 构建带焦点处理的侧栏搜索框。
	HelpSearchField(c *ui.Context, value *string) ui.Element
	// HelpDocsButton 构建侧栏顶部的文档图标按钮。
	HelpDocsButton(c *ui.Context) ui.Element
}

// Sidebar 构建帮助模块侧栏。
//
// 参数：
//   - c：当前帧上下文；
//   - h：搜索框、版本信息与外部动作的宿主适配。
func Sidebar(c *ui.Context, h SidebarHost) {
	state := h.HelpState()
	topics := Sections()
	widget.SidebarShell(c).Children(func() {
		widget.SidebarHeader(c, "帮助", len(topics), func() {
			if h.HelpDocsButton(c).Clicked() {
				h.HelpOpenDocs()
			}
		})
		h.HelpSearchField(c, &state.Query)
		ui.Scroll(c).Grow(1).Gap(2).Children(func() {
			for _, group := range []string{"入门", "使用", "维护"} {
				items := make([]Section, 0, 3)
				for _, topic := range topics {
					if topic.Group == group {
						items = append(items, topic)
					}
				}
				if len(items) == 0 {
					continue
				}
				widget.SidebarSectionHeader(c, group, len(items), nil)
				for _, item := range items {
					sidebarItem(c, state, item)
				}
			}
		})
		ui.Box(c).FillWidth().Height(1).Shrink(0).Background(design.GraphiteLine())
		ui.Row(c).FillWidth().Height(design.SidebarFootHeight).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "内容随版本内置").FontSize(design.FontMicro).TextColor(design.GraphiteText3())
			ui.Spacer(c)
			ui.Text(c, h.HelpInfo().Version).FontSize(design.FontMicro).TextColor(design.GraphiteDisabled())
		})
	})
}

// sidebarItem 构建一条帮助主题：图标、标题与说明，并处理点击选中。
//
// 参数：
//   - c：当前帧上下文；
//   - state：帮助会话状态；
//   - item：待渲染的主题数据。
func sidebarItem(c *ui.Context, state *helpstate.State, item Section) {
	chosen := state.Selected == item.Title
	el := ui.SidebarItem(c, item.Title, nil, "").Label(item.Title).
		MinHeight(design.SidebarRowHeight).Wrap().GapY(1).Padding(6, 8).
		Radius(design.RadiusMD).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
			ui.Icon(c, item.Icon).FontSize(15).TextColor(design.GraphiteText3()).Shrink(0)
			ui.Column(c).Gap(0).MinWidth(0).Children(func() {
				ui.Text(c, item.Title).FontSize(12.5).FontWeight(500).
					TextColor(design.GraphiteText2()).SingleLine()
				ui.Text(c, item.Desc).FontSize(design.FontMicro).TextColor(design.GraphiteText3()).
					SingleLine().Ellipsis("…")
			})
		})
	})
	if chosen {
		el.Background(design.GraphiteAccentSoft()).BorderWidth(0, 0, 0, 2).
			BorderColor(c.Theme().Accent)
	}
	if el.Clicked() {
		state.Selected = item.Title
	}
}
