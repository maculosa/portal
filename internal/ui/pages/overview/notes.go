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

// 备注卡片右上角「预览 / 编辑」切换按钮的无障碍名：与项目信息卡的「编辑」
// 区分开，测试与读屏都按纯动作名定位。
const (
	notesPreviewLabel = "预览备注"
	notesEditLabel    = "编辑备注"
)

// notesActionID 是备注卡片「预览 / 编辑」按钮挂的快捷键动作（⌘E，与笔记页同一动作，
// 只在概览页与笔记页各自分派）。与 ui/shell/shortcut.ActWbNoteToggle 保持一致；
// 视图包不依赖 shell，只在宿主侧对上。
const notesActionID = "wb.noteToggle"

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
	preview := h.OverviewNotesPreview(p)
	return widget.Card(ui.Column(c).Gap(design.SpaceSM).Padding(design.SpaceSM, design.SpaceMD), t).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
			ui.Text(c, "备注").FontSize(design.FontBody).FontWeight(600).TextColor(t.Text)
			ui.Spacer(c)
			hint := "Markdown · 停止输入后自动保存"
			if preview {
				hint = "Markdown 预览"
			}
			ui.Text(c, hint).FontSize(design.FontCaption).TextColor(t.TextMuted).SingleLine()
			notesModeButton(c, h, p, preview)
		})
		if preview {
			// 预览区按编辑区同样的高度范围滚动，长备注不会把右栏撑开。
			ui.Scroll(c).FillWidth().MinHeight(NotesAreaHeight(*text)).MaxHeight(NotesMaxHeight).
				Label("备注预览").Children(func() {
				h.OverviewNotesMarkdown(c, *text)
			})
			return
		}
		area := ui.TextArea(c, text).
			Placeholder("记录这个项目的维护要点、环境差异、待办（支持 Markdown）").
			Label("备注编辑区").FillWidth().
			MinHeight(NotesAreaHeight(*text)).Grow(1)
		h.OverviewTrackNotes(c, p, area)
	})
}

// notesModeButton 构建备注卡片头部的编辑 / 预览切换按钮：编辑态显示「预览」
// （eye 图标），预览态显示「编辑」（edit 图标），与笔记页的切换按钮同款语义。
//
// 参数：
//   - c：当前帧上下文；
//   - h：宿主能力；
//   - p：当前项目；
//   - preview：当前是否处于预览态。
func notesModeButton(c *ui.Context, h Host, p *domain.Project, preview bool) {
	b := Button{Icon: eyeIcon, Action: notesActionID, Text: "预览", Label: notesPreviewLabel,
		Meaning: "预览备注的 Markdown"}
	if preview {
		b = Button{Icon: editIcon, Action: notesActionID, Text: "编辑", Label: notesEditLabel,
			Meaning: "返回编辑备注"}
	}
	// 卡片头行保持紧凑（18 高），避免把备注输入区挤到视口外。
	btn := h.OverviewButton(c, b).Padding(0, design.SpaceXS).Height(18)
	if btn.Clicked() {
		h.OverviewSetNotesPreview(p, !preview)
	}
}

// 说明：预览渲染由宿主注入（OverviewNotesMarkdown），视图包不直接依赖
// ui/markdown 的选项与链接打开；空备注的占位提示也由宿主统一给出。
