// 文件：internal/ui/pages/projsettings/basic.go
// 功能：项目设置「基本信息」子分类：名称、描述、归属、标签与只读路径表单。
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

// basicSection 构建基本信息编辑卡片：独立草稿，点「保存」才落盘。
func basicSection(c *ui.Context, h Host, st *projsettingsstate.Controller, p *domain.Project) {
	t := c.Theme()
	dirty := st.DirtyBasic(*p)
	sectionHead(c, "基本信息", "修改名称、描述、归属与标签；改动先留在草稿里，点击「保存」后写入项目。")
	widget.Card(ui.Column(c).FillWidth().Gap(design.SpaceLG).Padding(design.SpaceLG), t).Children(func() {
		basicField(c, "名称", func() {
			input := ui.TextInput(c, &st.Basic.Name).Placeholder("项目名称，不能为空").
				Label("项目名称").FillWidth()
			if input.Changed() {
				st.BasicErr = ""
			}
		})
		basicField(c, "描述", func() {
			ui.TextInput(c, &st.Basic.Description).Placeholder("一句话说明这个项目").
				Label("项目描述").FillWidth()
		})
		basicField(c, "归属", func() {
			ui.TextInput(c, &st.Basic.Owner).Placeholder("可选：选择下方候选或手动输入").
				Label("项目归属").FillWidth()
			owners := h.ProjSettingsOwners()
			if len(owners) > 0 {
				ui.Row(c).Wrap().GapX(design.SpaceSM).GapY(design.SpaceSM).Children(func() {
					for _, owner := range owners {
						owner := owner
						selected := st.Basic.Owner == owner
						chip := ui.ButtonBase(c).Label("选择归属："+owner).
							Padding(design.SpaceXXS, design.SpaceMD).Radius(design.RadiusFull).
							AlignItems(ui.Center)
						if selected {
							chip.Background(design.GraphiteAccentSoft()).Border(1, design.GraphiteAccentLine())
						} else {
							chip.Background(design.GraphiteRaised()).Border(1, t.Border)
						}
						chip.Children(func() {
							ui.Text(c, owner).FontSize(design.FontSmall).TextColor(t.Text).SingleLine()
						})
						if chip.Clicked() {
							st.Basic.Owner = owner
						}
					}
				})
			}
		})
		basicField(c, "标签", func() {
			ui.TextInput(c, &st.Basic.TagsText).Placeholder("用逗号或空格分隔，如 go, 后端").
				Label("项目标签").FillWidth()
			ui.Text(c, "保存时自动拆分标签、去掉空项并去重").FontSize(design.FontCaption).TextColor(t.TextMuted)
		})
		basicField(c, "本地路径（只读）", func() {
			ui.Row(c).FillWidth().Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
				ui.Text(c, p.Path).Font("monospace").FontSize(design.FontSmall).
					TextColor(t.TextMuted).SingleLine().Ellipsis("…").Grow(1)
				if h.ProjSettingsButton(c, Button{
					Icon: copyIcon, Text: "复制", Label: "复制项目本地路径", Meaning: "复制项目路径到剪贴板",
				}).Clicked() {
					h.ProjSettingsCopyPath(c, p.Path)
				}
			})
		})

		if st.BasicErr != "" {
			ui.Text(c, st.BasicErr).FontSize(design.FontSmall).TextColor(t.Danger)
		}
		ui.Row(c).FillWidth().Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
			save := h.ProjSettingsButton(c, Button{
				Icon: saveIcon, Text: "保存", Meaning: "保存项目基本信息", Primary: true,
			})
			save.Disabled(!dirty)
			if save.Clicked() {
				st.SaveBasic(h, p.ID)
			}
			reset := h.ProjSettingsButton(c, Button{
				Icon: resetIcon, Text: "放弃更改", Meaning: "放弃未保存的修改并恢复当前项目值",
			})
			reset.Disabled(!dirty)
			if reset.Clicked() {
				st.ResetBasic(*p)
			}
			ui.Spacer(c)
			status := "已保存"
			if dirty {
				status = "有未保存的更改"
			}
			ui.Text(c, status).FontSize(design.FontSmall).TextColor(t.TextMuted)
		})
	})
}

// basicField 构建「标题在上、控件在下」的表单字段容器。
func basicField(c *ui.Context, label string, build func()) {
	ui.Column(c).FillWidth().Gap(design.SpaceXS).Children(func() {
		ui.Text(c, label).FontSize(design.FontSmall).FontWeight(500).TextColor(c.Theme().TextMuted)
		build()
	})
}
