// 文件：overviewnotes.go
// 功能：项目备注卡片的构建与高度估算。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// notesAreaHeight 按内容行数估算备注框高度，结果夹在 [notesMinHeight, notesMaxHeight]。
//
// 参数：
//   - text：当前备注文本；
//
// 返回：估算出的高度（DIP）。
func notesAreaHeight(text string) float32 {
	lines := 1 + strings.Count(text, "\n")
	height := float32(lines)*notesLineHeight + notesPadding
	return max(notesMinHeight, min(height, notesMaxHeight))
}

// notesCard 构建备注卡片：与「项目信息」并排的右栏，Markdown 文本，失焦或停止输入后自动保存。
// 卡片高度由两栏的 Stretch 对齐，输入区用 Grow 吃掉剩余高度：备注写得多时再按内容抬高。
//
// 参数：
//   - c：当前帧上下文；
//   - p：当前项目。
//
// 返回卡片容器，调用方负责它的宽度与高度分配。
func (a *App) notesCard(c *ui.Context, p *domain.Project) *ui.Element {
	t := c.Theme()
	a.notesCtl.Sync(p)
	return widget.Card(ui.Column(c).Gap(design.SpaceSM).Padding(design.SpaceMD), t).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "备注").FontSize(design.FontBody).FontWeight(600).TextColor(t.Text)
			ui.Spacer(c)
			ui.Text(c, "停止输入后自动保存").FontSize(design.FontCaption).TextColor(t.TextMuted)
		})
		area := ui.TextArea(c, a.notesCtl.Text()).
			Placeholder("记录这个项目的维护要点、环境差异、待办（支持 Markdown）").
			Label("备注编辑区").FillWidth().
			MinHeight(notesAreaHeight(*a.notesCtl.Text())).Grow(1)
		a.notesCtl.Track(c, p, area)
	})
}

// bumpAndSave 记录项目内容刚被修改（界面控件已就地写入字段）并落盘。
func (a *App) bumpAndSave(id string) {
	a.store.Bump(id)
	a.persist()
}
