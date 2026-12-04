// 文件：internal/ui/pages/overview/notes.go
// 功能：项目概览的右栏：备注卡片与高度估算。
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

// 备注框的高度范围（DIP）：内容少时保持紧凑，行数多时逐步长高，
// 超过上限后交给文本框自己滚动。
const (
	NotesMinHeight  float32 = 120 // 最小高度：空备注也留出几行可写
	NotesMaxHeight  float32 = 320 // 最大高度：再长就滚动，避免撑开整页
	NotesLineHeight float32 = 20  // 每行文本的估算高度（含行距）
	NotesPadding    float32 = 24  // 上下内边距的余量
)

// NotesAreaHeight 按内容行数估算备注框高度，结果夹在 [NotesMinHeight, NotesMaxHeight]。
//
// 参数：
//   - text：当前备注文本。
//
// 返回：估算出的高度（DIP）。
func NotesAreaHeight(text string) float32 {
	lines := 1 + strings.Count(text, "\n")
	height := float32(lines)*NotesLineHeight + NotesPadding
	return max(NotesMinHeight, min(height, NotesMaxHeight))
}

// notesCard 构建备注卡片：与「项目信息」并排的右栏，Markdown 文本，失焦或停止输入后自动保存。
// 卡片高度由两栏的 Stretch 对齐，输入区用 Grow 吃掉剩余高度：备注写得多时再按内容抬高。
//
// 参数：
//   - c：当前帧上下文；
//   - h：宿主能力；
//   - p：当前项目。
//
// 返回卡片容器，调用方负责它的宽度与高度分配。
func notesCard(c *ui.Context, h Host, p *domain.Project) ui.Element {
	t := c.Theme()
	text := h.OverviewNotesText(p)
	return widget.Card(ui.Column(c).Gap(design.SpaceSM).Padding(design.SpaceMD), t).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "备注").FontSize(design.FontBody).FontWeight(600).TextColor(t.Text)
			ui.Spacer(c)
			ui.Text(c, "Markdown · 停止输入后自动保存").FontSize(design.FontCaption).TextColor(t.TextMuted)
		})
		area := ui.TextArea(c, text).
			Placeholder("记录这个项目的维护要点、环境差异、待办（支持 Markdown）").
			Label("备注编辑区").FillWidth().
			MinHeight(NotesAreaHeight(*text)).Grow(1)
		h.OverviewTrackNotes(c, p, area)
	})
}
