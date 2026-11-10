// 文件：overviewnotes.go
// 功能：项目备注的编辑、自动保存与跟踪。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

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
	a.syncNotes(p)
	return widget.Card(ui.Column(c).Gap(design.SpaceSM).Padding(design.SpaceMD), t).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "备注").FontSize(design.FontBody).FontWeight(600).TextColor(t.Text)
			ui.Spacer(c)
			ui.Text(c, "停止输入后自动保存").FontSize(design.FontCaption).TextColor(t.TextMuted)
		})
		area := ui.TextArea(c, &a.notes.text).
			Placeholder("记录这个项目的维护要点、环境差异、待办（支持 Markdown）").
			Label("备注编辑区").FillWidth().
			MinHeight(notesAreaHeight(a.notes.text)).Grow(1)
		a.trackNotes(c, p, area)
	})
}

// syncNotes 在切换到另一个项目时落盘旧草稿并装载新项目的备注。
func (a *App) syncNotes(p *domain.Project) {
	if a.notes.id == p.ID {
		return
	}
	a.flushNotes()
	a.notes = notesDraft{id: p.ID, text: p.Notes, seen: p.Notes}
}

// trackNotes 维护备注草稿：记录输入停止时间，失焦或静置 notesDebounce 后落盘。
func (a *App) trackNotes(c *ui.Context, p *domain.Project, area *ui.Element) {
	if a.notes.text != a.notes.seen {
		a.notes.seen = a.notes.text
		a.notes.at = time.Now()
	}
	focused := area.Focused()
	if a.notes.text == p.Notes { // 草稿与已保存内容一致，无需保存
		a.notes.edited = focused
		return
	}

	blurred := a.notes.edited && !focused
	a.notes.edited = focused
	switch {
	case blurred:
		a.saveNotes(p)
	case time.Since(a.notes.at) >= notesDebounce:
		a.saveNotes(p)
	default:
		c.After(notesDebounce) // 到点后再要一帧，触发上面的保存
	}
}

// saveNotes 把备注草稿写回项目并落盘。
func (a *App) saveNotes(p *domain.Project) {
	text := a.notes.text
	a.store.Update(p.ID, func(q *domain.Project) { q.Notes = text })
	a.notes.seen = text
	a.persist()
}

// flushNotes 立即落盘当前备注草稿（切换项目、离开概览页或退出前调用）。
// 草稿与已保存内容一致时不产生写入。
func (a *App) flushNotes() {
	if a.notes.id == "" {
		return
	}
	p, ok := a.store.ByID(a.notes.id)
	if !ok || p.Notes == a.notes.text {
		return
	}
	a.saveNotes(p)
}

// flushNotesIfHidden 在概览页不在前台时落盘备注草稿（切页签、切项目、回欢迎页）。
func (a *App) flushNotesIfHidden() {
	if a.notes.id == "" {
		return
	}
	if a.currentProjectID() == a.notes.id && a.currentTab() == tabNames[0] {
		return
	}
	a.flushNotes()
}

// bumpAndSave 记录项目内容刚被修改（界面控件已就地写入字段）并落盘。
func (a *App) bumpAndSave(id string) {
	a.store.Bump(id)
	a.persist()
}
