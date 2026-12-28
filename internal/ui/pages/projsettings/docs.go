// 文件：internal/ui/pages/projsettings/docs.go
// 功能：项目设置「文档排除」子分类：排除规则 chips、添加输入与规则说明。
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

// docExcludeSection 构建文档排除面板：规则 chips（带 × 移除）+ 输入添加。
func docExcludeSection(c *ui.Context, h Host, st *projsettingsstate.Controller, p *domain.Project) {
	t := c.Theme()
	sectionHead(c, "文档排除", "文档页与全局正文搜索会自动跳过该项目的部分目录。")
	widget.Card(ui.Column(c).FillWidth().Gap(design.SpaceMD).Padding(design.SpaceLG), t).Children(func() {
		ui.Text(c, "内置排除：node_modules、vendor、dist、build、target、Pods 等目录以及所有 . 开头的隐藏目录始终跳过；以下规则在其上额外叠加。").
			FontSize(design.FontSmall).TextColor(t.TextMuted).Wrap()
		ui.Text(c, "规则不含 / 时按目录名匹配任意层级（如 tmp）；含 / 时只排除相对项目根的那个路径及其下级（如 docs/草稿）。").
			FontSize(design.FontSmall).TextColor(t.TextMuted).Wrap()

		if len(p.DocExcludeDirs) == 0 {
			ui.Text(c, "还没有额外排除目录").FontSize(design.FontSmall).TextColor(t.TextMuted)
		} else {
			ui.Row(c).Wrap().GapX(design.SpaceSM).GapY(design.SpaceSM).Children(func() {
				for _, rule := range p.DocExcludeDirs {
					rule := rule
					ui.Row(c).Key(rule).Gap(design.SpaceXS).AlignItems(ui.Center).
						Padding(design.SpaceXXS, design.SpaceMD).Radius(design.RadiusFull).
						Background(design.GraphiteRaised()).Border(1, t.Border).Children(func() {
						ui.Icon(c, eyeOffIcon).FontSize(design.FontCaption).TextColor(t.TextMuted)
						ui.Text(c, rule).Font("monospace").FontSize(design.FontSmall).TextColor(t.Text)
						if h.ProjSettingsIconOnlyButton(c, closeIcon, "移除排除目录 "+rule, "从排除规则中移除 "+rule).
							Clicked() {
							st.RemoveDocRule(h, p.ID, rule)
						}
					})
				}
			})
		}

		ui.Row(c).FillWidth().Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
			input := ui.TextInput(c, &st.DocRuleDraft).Placeholder("如 tmp 或 docs/草稿，回车或点「添加」").
				Label("文档排除目录").Grow(1)
			if input.Changed() {
				st.DocRuleErr = ""
			}
			add := h.ProjSettingsButton(c, Button{
				Icon: plusIcon, Text: "添加", Label: "添加文档排除目录", Meaning: "额外排除该目录并重新扫描文档",
			})
			if input.Submitted() || add.Clicked() {
				st.AddDocRule(h, p.ID)
			}
		})
		if st.DocRuleErr != "" {
			ui.Text(c, st.DocRuleErr).FontSize(design.FontSmall).TextColor(t.Warning)
		}
	})
}
