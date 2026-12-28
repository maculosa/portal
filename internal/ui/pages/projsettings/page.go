// 文件：internal/ui/pages/projsettings/page.go
// 功能：项目「设置」页签主视图：连续分块内容区 + 锚点平滑滚动与 scroll-spy 高亮 + 宽窄窗响应式导航，以及重命名弹层。
// 作者：Portal
// 日期：2026-12-28

package projsettings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/projsettingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// navWidth 是主窗口内嵌设置左栏的固定宽度（DIP，不使用独立设置窗口的红绿灯偏移）。
const navWidth float32 = 188

// 响应式与导航几何参数（DIP）：内容区可用宽度小于断点时切换为顶部横向紧凑导航。
const (
	compactNavBreakpoint float32 = 760
	compactNavBarHeight  float32 = 46
	compactChipHeight    float32 = 32
)

// Page 构建项目「设置」页签：自管唯一一个纵向内容滚动容器（TrackScroll），外层不再套 Scroll。
// 全部 5 个分块按 Sections() 顺序连续渲染；点击导航平滑滚动到锚点，手动滚动通过 spy 更新高亮。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现；
//   - p：当前项目。
func Page(c *ui.Context, h Host, p *domain.Project) {
	st := h.ProjSettingsController()
	st.EnsureProject(*p)

	// 在构建导航与滚动容器前处理上一帧几何上的锚点跳转与 spy，结果供本帧高亮使用。
	var rects [5]ui.Rect
	for i := range rects {
		if hnd := st.AnchorHandle(i); hnd != nil {
			rects[i] = hnd.Bounds(c)
		}
	}
	st.UpdateAnchorScroll(rects[:], st.Scroll.Bounds(c))

	// 外层根容器宽度不随「左栏 ↔ 顶部条」切换而改变，以其上一帧 Bounds().W 作断点避免临界宽度来回振荡。
	root := ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).FillWidth()
	root.Bind(st.LayoutHandle())
	width := root.Bounds().W
	if width <= 0 {
		// 首帧根容器尚无上一帧测量值，用窗口内容宽估算，下一帧按真实 Bounds().W 收敛。
		width, _ = c.Size()
	}
	if width < compactNavBreakpoint {
		root.Children(func() {
			compactNav(c, st)
			settingsScroll(c, h, st, p)
		})
	} else {
		root.Children(func() {
			// Row 默认交叉轴居中，必须 AlignItems(ui.Stretch) 让 Scroll 获得完整受限高度而不是自然内容高度。
			ui.Row(c).Grow(1).MinWidth(0).MinHeight(0).FillWidth().AlignItems(ui.Stretch).Children(func() {
				sideNav(c, st)
				settingsScroll(c, h, st, p)
			})
		})
	}
	st.EndAnchorFrame()
	renameModal(c, h, st, p.ID)
}

// settingsScroll 构建连续分块纵向滚动容器：5 个分块各包一层稳定 Key 与无障碍名的容器，分块间距 Space3XL。
func settingsScroll(c *ui.Context, h Host, st *projsettingsstate.Controller, p *domain.Project) {
	ui.Scroll(c).Key("settings-content-scroll").TrackScroll(&st.Scroll).
		Grow(1).MinWidth(0).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Padding(design.SpaceXL, design.Space2XL, design.Space3XL, design.Space2XL).
			Gap(design.Space3XL).Children(func() {
			for i, sec := range projsettingsstate.Sections() {
				i, sec := i, sec
				block := ui.Column(c).Key("settings-anchor-block-" + sec.ID).
					Label("设置分块：" + sec.Label).FillWidth().Gap(design.SpaceLG)
				block.Bind(st.AnchorHandle(i))
				block.Children(func() {
					renderSectionBlock(c, h, st, p, sec.ID)
				})
			}
		})
	})
}

// renderSectionBlock 渲染单个分块内容（各分块内部已自带 sectionHead 标题与说明）。
func renderSectionBlock(c *ui.Context, h Host, st *projsettingsstate.Controller, p *domain.Project, id string) {
	switch id {
	case projsettingsstate.SectionTasks:
		groupSection(c, h, st, p, projsettingsstate.GroupKindTask)
	case projsettingsstate.SectionServers:
		groupSection(c, h, st, p, projsettingsstate.GroupKindServer)
	case projsettingsstate.SectionAccounts:
		groupSection(c, h, st, p, projsettingsstate.GroupKindAccount)
	case projsettingsstate.SectionDocs:
		docExcludeSection(c, h, st, p)
	default:
		basicSection(c, h, st, p)
	}
}

// sideNav 构建左侧固定宽子导航：选中项用强调色浅底 + 左侧 2px 竖条 + 图标 + 文本。
func sideNav(c *ui.Context, st *projsettingsstate.Controller) {
	ui.Column(c).Width(navWidth).Shrink(0).FillHeight().Padding(design.SpaceMD, design.SpaceSM).
		Gap(2).Background(design.GraphiteContent()).BorderWidth(0, 1, 0, 0).BorderColor(c.Theme().Border).
		Children(func() {
			for _, sec := range projsettingsstate.Sections() {
				navItem(c, st, sec.ID, sec.Label)
			}
		})
}

// navItem 构建一个子分类导航按钮。
func navItem(c *ui.Context, st *projsettingsstate.Controller, id, label string) {
	active := st.Section == id
	item := ui.ButtonBase(c).Label("设置分类："+label).FillWidth().Height(34).
		Radius(design.RadiusMD).Padding(0, design.SpaceSM).Gap(design.SpaceSM).AlignItems(ui.Center)
	item.Draw(func(p *ui.Painter, r ui.Rect) {
		switch {
		case active:
			p.Fill(r, design.GraphiteAccentSoft(), design.RadiusMD)
			barY := r.Y + (r.H-16)/2
			p.Fill(ui.Rect{X: r.X - 8, Y: barY, W: 2, H: 16}, design.GraphiteAccent(), 1)
		case item.Hovered():
			p.Fill(r, design.GraphiteRaised(), design.RadiusMD)
		}
	})
	item.Justify(ui.Start).Children(func() {
		color := design.GraphiteText2()
		if active {
			color = design.GraphiteText()
		}
		ui.Icon(c, sectionIcon(id)).FontSize(14).Shrink(0).TextColor(color)
		txt := ui.Text(c, label).FontSize(design.FontSmall).TextColor(color).SingleLine()
		if active {
			txt.FontWeight(500)
		}
	})
	if active {
		item.Current(ui.CurrentLocation)
	}
	widget.FocusRing(item, design.RadiusMD)
	if item.Clicked() {
		st.SelectSection(id)
		c.Invalidate()
	}
}

// compactNav 构建窄窗口/窄分栏下的顶部横向锚点导航条：固定高度、底部发丝边框，超出宽度可横向滚动。
func compactNav(c *ui.Context, st *projsettingsstate.Controller) {
	ui.Column(c).Height(compactNavBarHeight).Shrink(0).FillWidth().
		Background(design.GraphiteContent()).BorderWidth(0, 0, 1, 0).BorderColor(c.Theme().Border).Children(func() {
		ui.ScrollHorizontal(c).FillWidth().FillHeight().Children(func() {
			ui.Row(c).FillHeight().Padding(design.SpaceXS, design.SpaceMD).
				Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
				for _, sec := range projsettingsstate.Sections() {
					compactNavChip(c, st, sec.ID, sec.Label)
				}
			})
		})
	})
}

// compactNavChip 构建顶部横向导航的胶囊按钮：高亮为强调色浅底 + 强调色文字/短下划线，支持键盘焦点环。
func compactNavChip(c *ui.Context, st *projsettingsstate.Controller, id, label string) {
	active := st.Section == id
	chip := ui.ButtonBase(c).Label("设置分类："+label).Height(compactChipHeight).Shrink(0).
		Radius(design.RadiusFull).Padding(0, design.SpaceMD).AlignItems(ui.Center).Justify(ui.Center)
	chip.Draw(func(p *ui.Painter, r ui.Rect) {
		switch {
		case active:
			p.Fill(r, design.GraphiteAccentSoft(), design.RadiusFull)
			p.Fill(ui.Rect{X: r.X + r.W*0.25, Y: r.Y + r.H - 3, W: r.W * 0.5, H: 2}, design.GraphiteAccent(), 1)
		case chip.Hovered():
			p.Fill(r, design.GraphiteRaised(), design.RadiusFull)
		}
	})
	color := design.GraphiteText2()
	if active {
		color = design.GraphiteAccent()
	}
	chip.Children(func() {
		ui.Text(c, label).FontSize(design.FontSmall).TextColor(color).SingleLine().FontWeight(500)
	})
	if active {
		chip.Current(ui.CurrentLocation)
	}
	widget.FocusRing(chip, design.RadiusFull)
	if active && st.TakeCompactChipReveal(id) {
		// Block=ScrollNearest：chip 本就在视口内，不会带动外层纵向内容滚动；只做横向就近居中。
		chip.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollNearest, Inline: ui.ScrollCenter})
	}
	if chip.Clicked() {
		st.SelectSection(id)
		c.Invalidate()
	}
}

// sectionIcon 返回子分类对应的图标。
func sectionIcon(id string) *ui.SVG {
	switch id {
	case projsettingsstate.SectionTasks:
		return listIcon
	case projsettingsstate.SectionServers:
		return serverIcon
	case projsettingsstate.SectionAccounts:
		return personIcon
	case projsettingsstate.SectionDocs:
		return folderIcon
	default:
		return prefsIcon
	}
}

// sectionHead 构建右侧小节标题与说明。
func sectionHead(c *ui.Context, title, desc string) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(design.SpaceXS).Children(func() {
		ui.Text(c, title).FontSize(design.FontHeading).FontWeight(600).TextColor(t.Text)
		ui.Text(c, desc).FontSize(design.FontSmall).TextColor(t.TextMuted).Wrap()
	})
}

// renameModal 构建分组重命名弹层：回车或点「保存分组」提交，Esc/点外部取消。
func renameModal(c *ui.Context, h Host, st *projsettingsstate.Controller, projectID string) {
	if !st.RenameOpen {
		return
	}
	t := c.Theme()
	open := true
	submit, cancel := false, false
	ui.Modal(c, &open, func() {
		ui.Text(c, "重命名分组").FontSize(design.FontHeading).FontWeight(600)
		ui.Text(c, "只修改分组名称，成员归属自动同步到新名称；留空或为「未分组」无效。").
			FontSize(design.FontSmall).TextColor(t.TextMuted)
		input := ui.TextInput(c, &st.RenameName).Placeholder("新分组名称").
			Label("分组新名称").Width(320).AutoFocus()
		if input.Changed() {
			st.RenameErr = ""
		}
		if input.Submitted() {
			submit = true
		}
		if st.RenameErr != "" {
			ui.Text(c, st.RenameErr).FontSize(design.FontSmall).TextColor(t.Danger)
		}
		ui.Row(c).Gap(design.SpaceSM).Justify(ui.End).Children(func() {
			if h.ProjSettingsButton(c, Button{
				Icon: closeIcon, Text: "取消", Label: "取消重命名分组", Meaning: "放弃分组重命名",
			}).Clicked() {
				cancel = true
			}
			if h.ProjSettingsButton(c, Button{
				Icon: checkIcon, Text: "保存分组", Label: "保存分组重命名", Meaning: "确认新的分组名称", Primary: true,
			}).Clicked() {
				submit = true
			}
		})
	})
	switch {
	case cancel || !open:
		st.CloseRename()
	case submit:
		st.SubmitRename(h, projectID)
	}
}
