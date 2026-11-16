// 文件：internal/ui/pages/overview/meta.go
// 功能：项目概览的左栏：项目信息卡的只读态、编辑态与标签芯片。
// 作者：Portal
// 日期：2026-11-15

package overview

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// infoCard 构建项目信息卡：默认只读展示，点「编辑」才切到表单。
// 概览页不再常驻一排输入框——常驻输入框会让人误以为改动还没保存。
//
// 参数：
//   - c：当前帧上下文；
//   - h：宿主能力；
//   - p：当前项目。
//
// 返回卡片容器，调用方负责它的宽度与高度分配。
func infoCard(c *ui.Context, h Host, p *domain.Project) ui.Element {
	t := c.Theme()
	return widget.Card(ui.Column(c).Gap(design.SpaceMD).Padding(design.SpaceMD), t).Children(func() {
		editing := h.OverviewEditing(p)
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "项目信息").FontSize(design.FontBody).FontWeight(600).TextColor(t.Text)
			ui.Spacer(c)
			if editing {
				if h.OverviewButton(c, Button{
					Icon: checkIcon, Text: "完成", Meaning: "完成项目信息编辑", Primary: true,
				}).Clicked() {
					h.OverviewSetEditing(p, false)
				}
				return
			}
			if h.OverviewButton(c, Button{
				Icon: editIcon, Text: "编辑", Meaning: "编辑项目名称、路径与备注",
			}).Clicked() {
				h.OverviewSetEditing(p, true)
			}
		})
		if editing {
			metaForm(c, h, p)
			return
		}
		metaReadOnly(c, h, p)
	})
}

// metaReadOnly 构建只读的项目信息：两列 label 上、value 下的卡片式排布。
// 描述、路径这类长字段占满整行，其余短字段两两成对。
// 空值写成灰色的「未填写」，不用高亮的破折号把视线引到空白上。
//
// 参数：
//   - c：当前帧上下文；
//   - h：宿主能力（归属空的占位文案由外壳决定）；
//   - p：当前项目。
func metaReadOnly(c *ui.Context, h Host, p *domain.Project) {
	t := c.Theme()
	value := func(label, text string, span int) widget.FormField {
		return widget.FormField{Label: label, Span: span, Build: func() {
			if trimmed := strings.TrimSpace(text); trimmed != "" {
				ui.Text(c, trimmed).FontSize(design.FontSmall).Wrap()
				return
			}
			ui.Text(c, "未填写").FontSize(design.FontSmall).TextColor(t.TextMuted)
		}}
	}
	widget.FormGrid(c,
		value("描述", p.Description, 12),
		value("所属", h.OverviewOwnerLabel(p.Owner), 6),
		value("标签", strings.Join(p.Tags, " · "), 6),
		value("本地路径", p.Path, 12),
		value("创建时间", formatDay(p.CreatedAt), 6),
		value("最近打开", formatDay(p.LastOpenedAt), 6),
	)
}

// metaForm 构建项目信息的编辑态：名称、所属、描述与标签，
// 改动即时落盘（与项目其它字段的保存方式一致），因此只需一个「完成」退出编辑。
//
// 参数：
//   - c：当前帧上下文；
//   - h：宿主能力；
//   - p：当前项目。
func metaForm(c *ui.Context, h Host, p *domain.Project) {
	widget.FormGrid(c,
		widget.FormField{Label: "名称", Span: 6, Build: func() {
			if ui.TextInput(c, &p.Name).Placeholder("项目名称").Label("项目名称").Changed() {
				h.OverviewSave(p)
			}
		}},
		widget.FormField{Label: "所属", Span: 6, Build: func() {
			choice := h.OverviewOwnerLabel(p.Owner)
			sel := ui.Combobox(c, &choice, h.OverviewOwnerOptions(p.Owner)).
				Label("项目所属").FillWidth()
			if sel.Changed() {
				if owner := h.OverviewOwnerValue(choice); owner != p.Owner {
					h.OverviewSetOwner(p, owner)
				}
			}
		}},
		widget.FormField{Label: "描述", Span: 12, Build: func() {
			if ui.TextInput(c, &p.Description).Placeholder("一句话描述这个项目").Label("项目描述").
				FillWidth().Changed() {
				h.OverviewSave(p)
			}
		}},
		widget.FormField{Label: "标签", Span: 12, Build: func() {
			tagChips(c, h, p)
			if input := ui.TextInput(c, h.OverviewTagDraft()).Placeholder("输入标签后回车添加").
				Label("添加标签").FillWidth(); input.Submitted() {
				h.OverviewAddTag(p, *h.OverviewTagDraft())
			}
		}},
	)
}

// tagChips 构建标签列表，每枚标签右侧的 × 用于移除。
// 移除统一在遍历结束后执行，避免遍历期间改动切片。
//
// 参数：
//   - c：当前帧上下文；
//   - h：宿主能力；
//   - p：当前项目。
func tagChips(c *ui.Context, h Host, p *domain.Project) {
	t := c.Theme()
	if len(p.Tags) == 0 {
		ui.Text(c, "暂无标签").FontSize(12).TextColor(t.TextMuted)
		return
	}
	remove := -1
	ui.Row(c).Gap(6).Children(func() {
		for i, tag := range p.Tags {
			ui.Row(c).Key(tag).Gap(6).AlignItems(ui.Center).Padding(3, 10).Radius(999).
				Background(design.CardSurface(t)).Border(1, t.Border).Children(func() {
				ui.Text(c, tag).FontSize(12)
				// × 是自绘图标按钮：给一点内边距与圆角，焦点环才不是贴着字形的一圈细方框，
				// 点击区域也从 12px 字形扩大到可用手指/触控板点中的尺寸。
				if h.OverviewIconOnlyButton(c, closeIcon, "", "移除标签 "+tag, "移除标签 "+tag).
					Padding(design.SpaceXXS, design.SpaceXS).MinWidth(18).MinHeight(18).
					Radius(design.RadiusSM).Clicked() {
					remove = i
				}
			})
		}
	})
	if remove >= 0 {
		h.OverviewRemoveTag(p, remove)
	}
}
