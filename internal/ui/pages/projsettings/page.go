// 文件：internal/ui/pages/projsettings/page.go
// 功能：项目「设置」页签主视图：左侧固定宽子导航 + 右侧滚动内容，以及重命名分组模态弹层。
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

// Page 构建项目「设置」页签：自管右侧滚动，外层不再套 Scroll。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现；
//   - p：当前项目。
func Page(c *ui.Context, h Host, p *domain.Project) {
	st := h.ProjSettingsController()
	st.EnsureProject(*p)
	ui.Row(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
		sideNav(c, st)
		ui.Scroll(c).Grow(1).MinWidth(0).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Padding(design.SpaceXL, design.Space2XL, design.Space3XL, design.Space2XL).
				Gap(design.SpaceLG).Children(func() {
				switch st.Section {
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
			})
		})
	})
	renameModal(c, h, st, p.ID)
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
	widget.FocusRing(item, design.RadiusMD)
	if item.Clicked() {
		st.SelectSection(id)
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
