// 文件：sidebar.go
// 功能：各模块侧栏共用的布局骨架、标题行与分组标题，保持 Graphite v2 的间距和字号。
// 作者：Portal
// 日期：2026-12-04

package widget

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
)

// 侧栏留白与列表底圆角：列表底嵌在卡片里，圆角要按「卡片圆角 - 这层留白」收缩，
// 两圈圆角才同心；留白与内容区其他卡片的内边距一致。
const (
	// SidebarPadding 是侧栏内容与卡片边缘的间距（DIP）。
	SidebarPadding float32 = design.SpaceMD
	// SidebarListRadius 是嵌在侧栏中的列表底色圆角。
	SidebarListRadius float32 = GlassPaneRadius - SidebarPadding
	// SidebarPadTop 是侧栏顶部留白（DIP），对齐原型的标题行位置。
	SidebarPadTop float32 = 14
)

// SidebarShell 构建模块侧栏的外壳：填充、统一内边距与子元素间距。
//
// 参数：
//   - c：当前帧上下文。
//
// 返回：尚未填充子元素的列容器，调用方继续链式调用 Children。
func SidebarShell(c *ui.Context) ui.Element {
	return ui.Column(c).Fill().
		Padding(SidebarPadTop, SidebarPadding, SidebarPadding, SidebarPadding).
		Gap(design.SpaceSM)
}

// SidebarHeader 构建侧栏标题行：模块名、两位计数与右侧动作。
//
// 参数：
//   - c：当前帧上下文；
//   - title：模块名；
//   - count：条目数量；负数表示不显示计数；
//   - actions：右侧动作构建函数，nil 表示无动作。
func SidebarHeader(c *ui.Context, title string, count int, actions func()) {
	t := c.Theme()
	ui.Row(c).FillWidth().Height(design.SidebarHeadHeight).AlignItems(ui.Center).Gap(design.SpaceXS).Children(func() {
		ui.Text(c, title).FontSize(design.FontBody).FontWeight(600).TextColor(t.Text)
		if count >= 0 {
			ui.Textf(c, "%02d", count).FontSize(design.FontMicro).FontWeight(500).
				TextColor(design.GraphiteText3())
		}
		ui.Spacer(c)
		if actions != nil {
			actions()
		}
	})
}

// SidebarSectionHeader 构建分组标题；open 非 nil 时可点击切换折叠状态。
//
// 参数：
//   - c：当前帧上下文；
//   - title：分组标题；
//   - count：组内条目数；
//   - open：分组展开状态指针；nil 表示标题不可点击折叠。
//
// 返回：标题按钮元素，调用方可继续挂右键菜单或拖拽目标。
func SidebarSectionHeader(c *ui.Context, title string, count int, open *bool) ui.Element {
	head := ui.ButtonBase(c).FillWidth().Height(design.SidebarGroupHeight).
		AlignItems(ui.Center).Gap(design.SpaceSM).Padding(0, design.SpaceSM).
		Radius(design.RadiusMD).Label(title)
	if head.Hovered() {
		head.Background(design.GraphiteRaised())
	}
	head.Children(func() {
		ui.Text(c, title).FontSize(design.SidebarGroupFont).FontWeight(600).
			TextColor(design.GraphiteText3()).LetterSpacing(0.4).SingleLine()
		ui.Spacer(c)
		ui.Textf(c, "%02d", count).FontSize(design.FontMicro).FontWeight(500).
			TextColor(design.GraphiteDisabled())
	})
	if open != nil && head.Clicked() {
		*open = !*open
	}
	return head
}
