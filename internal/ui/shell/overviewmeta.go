// 文件：overviewmeta.go
// 功能：项目元信息表单与标签芯片。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// projectMetaReadOnly 构建只读的项目信息：两列 label 上、value 下的卡片式排布。
// 描述、路径这类长字段占满整行，其余短字段两两成对。
// 空值写成灰色的「未填写」，不用高亮的破折号把视线引到空白上。
//
// 参数：
//   - c：当前帧上下文；
//   - p：当前项目。
func (a *App) projectMetaReadOnly(c *ui.Context, p *domain.Project) {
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
		value("所属", ownerChoiceLabel(p.Owner), 6),
		value("标签", strings.Join(p.Tags, " · "), 6),
		value("本地路径", p.Path, 12),
		value("创建时间", formatDay(p.CreatedAt), 6),
		value("最近打开", formatDay(p.LastOpenedAt), 6),
	)
}

// projectMetaForm 构建项目信息的编辑态：名称、所属、描述与标签，
// 改动即时落盘（与项目其它字段的保存方式一致），因此只需一个「完成」退出编辑。
//
// 参数：
//   - c：当前帧上下文；
//   - p：当前项目。
func (a *App) projectMetaForm(c *ui.Context, p *domain.Project) {
	widget.FormGrid(c,
		widget.FormField{Label: "名称", Span: 6, Build: func() {
			if ui.TextInput(c, &p.Name).Placeholder("项目名称").Label("项目名称").Changed() {
				a.bumpAndSave(p.ID)
			}
		}},
		widget.FormField{Label: "所属", Span: 6, Build: func() {
			choice := ownerChoiceLabel(p.Owner)
			sel := ui.Combobox(c, &choice, ownerOptions(a.store.Owners(), p.Owner)).
				Label("项目所属").FillWidth()
			if sel.Changed() {
				if owner := ownerChoiceValue(choice); owner != p.Owner {
					a.store.Update(p.ID, func(q *domain.Project) { q.Owner = owner })
					a.persist()
				}
			}
		}},
		widget.FormField{Label: "描述", Span: 12, Build: func() {
			if ui.TextInput(c, &p.Description).Placeholder("一句话描述这个项目").Label("项目描述").
				FillWidth().Changed() {
				a.bumpAndSave(p.ID)
			}
		}},
		widget.FormField{Label: "标签", Span: 12, Build: func() {
			a.tagChips(c, p)
			if input := ui.TextInput(c, &a.formsCtl.TagDraft).Placeholder("输入标签后回车添加").
				Label("添加标签").FillWidth(); input.Submitted() {
				a.addTag(p, a.formsCtl.TagDraft)
			}
		}},
	)
}

// tagChips 构建标签列表，每枚标签右侧的 × 用于移除。
// 移除统一在遍历结束后执行，避免遍历期间改动切片。
func (a *App) tagChips(c *ui.Context, p *domain.Project) {
	t := c.Theme()
	if len(p.Tags) == 0 {
		ui.Text(c, "暂无标签").FontSize(12).TextColor(t.TextMuted)
		return
	}
	remove := -1
	ui.Row(c).Gap(6).Children(func() {
		for i, tag := range p.Tags {
			ui.Row(c).Key(tag).Gap(6).AlignItems(ui.Center).Padding(3, 10).Radius(999).Background(t.Surface).Children(func() {
				ui.Text(c, tag).FontSize(12)
				// × 是自绘图标按钮：给一点内边距与圆角，焦点环才不是贴着字形的一圈细方框，
				// 点击区域也从 12px 字形扩大到可用手指/触控板点中的尺寸。
				if a.iconOnlyButton(c, closeIcon, "", "移除标签 "+tag, "移除标签 "+tag).
					Padding(design.SpaceXXS, design.SpaceXS).MinWidth(18).MinHeight(18).
					Radius(design.RadiusSM).Clicked() {
					remove = i
				}
			})
		}
	})
	if remove >= 0 {
		a.removeTag(p, remove)
	}
}

// addTag 添加标签：忽略空串与重复，成功后清空输入草稿并落盘。
func (a *App) addTag(p *domain.Project, tag string) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return
	}
	a.formsCtl.TagDraft = ""
	if slices.Contains(p.Tags, tag) {
		a.notifyError("标签已存在：" + tag)
		return
	}
	a.store.Update(p.ID, func(q *domain.Project) { q.Tags = append(q.Tags, tag) })
	a.persist()
}

// removeTag 移除指定下标的标签并落盘。
func (a *App) removeTag(p *domain.Project, index int) {
	a.store.Update(p.ID, func(q *domain.Project) {
		if index >= 0 && index < len(q.Tags) {
			q.Tags = slices.Delete(q.Tags, index, index+1)
		}
	})
	a.persist()
}
