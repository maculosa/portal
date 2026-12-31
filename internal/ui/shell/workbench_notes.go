// 文件：internal/ui/shell/workbench_notes.go
// 功能：笔记页（/w/notes）：页头（保存状态 + 新建笔记）+ 标题 / 正文编辑器。
//       输入后 500ms 防抖自动保存，失焦立即保存，离开笔记页由 FlushIfHidden 落盘。
// 作者：Portal
// 日期：2026-12-28

package shell

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
	"cc.banmao.portal/portal/internal/ui/workstate"
)

// notesPage 构建笔记页主区。
//
// 参数：
//   - c：当前帧上下文；
//   - r：当前路由。
func (a *App) notesPage(c *ui.Context, r *ui.Route) {
	today := workstate.TodayStr()
	a.workCtl.Ensure(today)
	st := &a.workCtl.Notes
	list := workstate.NoteEntries(a.store.Notes(), st.Query)
	a.workCtl.SyncNotes(list)
	a.wbPageHead(c, r, "笔记", a.notesSaveLabel(), func() {
		if len(list) == 0 {
			return // 空态的主按钮已在空态块里，避免两个主按钮
		}
		if a.iconButton(c, buttonSpec{
			icon: plusIcon, text: "新建笔记", meaning: "新建一条空笔记", primary: true,
		}).Clicked() {
			a.saveNoteDraft()
			a.workCtl.NewNoteDraft()
			a.invalidate()
			return
		}
		overflowMenu(c, "更多笔记操作", "更多笔记操作", func(m *ui.Menu) {
			label := "预览 Markdown"
			if st.Mode == workstate.NoteModePreview {
				label = "返回编辑"
			}
			if m.Item(label).Shortcut(a.menuShortcut(actWbNoteToggle)).Chosen() {
				a.toggleNoteMode(c)
			}
			m.Separator()
			if m.Item("删除当前笔记").Chosen() {
				if id := a.workCtl.Notes.DraftFor; id != "" {
					a.deleteNote(id)
				}
			}
		})
	})
	if len(list) == 0 && !st.Creating && st.DraftFor == "" {
		wbEmpty(c, notebookIcon, "还没有笔记",
			"按 "+bindingLabel(ui.Cmd, ui.KeyN)+" 记一条，或在收件箱把一条念头转为笔记。", func() {
				if a.iconButton(c, buttonSpec{
					icon: plusIcon, text: "新建笔记", meaning: "新建一条空笔记", primary: true,
				}).Clicked() {
					a.workCtl.NewNoteDraft()
					a.invalidate()
				}
			})
		return
	}
	beforeTitle, beforeBody, beforeProject := st.Title, st.Body, st.ProjectID
	t := c.Theme()
	preview := st.Mode == workstate.NoteModePreview
	var titleEl, bodyEl ui.Element
	ui.Column(c).Grow(1).MinHeight(0).Padding(design.SpaceLG, design.WBNotePadX).
		Gap(design.SpaceSM).Children(func() {
		placeholder := "未命名笔记"
		if preview {
			placeholder = "" // 预览态不暗示可以输入
		}
		titleEl = ui.TextInput(c, &st.Title).Label("笔记标题").Placeholder(placeholder).
			Height(34).FontSize(design.FontHeading).FontWeight(600).
			Background(ui.Transparent).Border(0, ui.Transparent)
		if src := a.noteSourceLabel(); src != "" {
			// Column 默认横向拉伸子项：来源行必须左对齐，否则整行按钮被拉到全宽、
			// 文案居中飘在编辑器中间（与「归属项目」一行对不上）。
			srcBtn := a.noteSourceButton(c, src)
			srcBtn.AlignSelf(ui.Start)
			if srcBtn.Clicked() {
				a.openNoteSource()
				return
			}
		}
		ui.Row(c).AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
			ui.Text(c, "归属项目").FontSize(design.FontCaption).TextColor(design.GraphiteText3())
			a.wbProjectSelect(c, &st.ProjectID, "归属项目")
			ui.Spacer(c)
			a.noteModeButton(c)
		})
		ui.Box(c).FillWidth().Height(1).Shrink(0).Background(t.Border)
		if preview {
			ui.Scroll(c).Grow(1).MinHeight(0).
				Padding(design.SpaceXS, design.SpaceSM, design.ContentPadBot, design.SpaceSM).
				Children(func() {
					anchor := ""
					if st.PreviewAnchor > 0 {
						anchor = widget.CaretAnchor(st.PreviewAnchor)
					}
					a.noteMarkdownView(c, st.Body, anchor, anchor != "")
					st.PreviewAnchor = 0 // 定位只消费一次
				})
		} else {
			bodyEl = ui.TextArea(c, &st.Body).Label("笔记正文").Placeholder("写点什么…").
				Grow(1).MinHeight(120).FontSize(design.FontBody).LineHeight(1.6).
				Background(ui.Transparent).Border(0, ui.Transparent)
			if st.ModeFocus {
				bodyEl.Focus()
				st.ModeFocus = false // 焦点交接只消费一次
			}
			// 正文有焦点时记下光标位置：切到预览时按它所在的块定位滚动。
			// 没聚焦过正文时不更新，避免把文本框初始化时的末尾光标当作用户位置。
			if bodyEl.Focused() {
				if _, caret := bodyEl.TextAnchorCaret(); caret > 0 {
					st.Caret = caret
				}
			}

		}
	})
	if st.Title != beforeTitle || st.Body != beforeBody || st.ProjectID != beforeProject {
		a.workCtl.Edit(c.Now())
	}
	a.trackNoteDraft(c, titleEl, bodyEl)
}

// noteModeButton 构建「预览 / 编辑」切换按钮：与文档页切换按钮同款样式，
// 文案是目标态（编辑态显示「预览」，预览态显示「编辑」），图标同样随态切换
// （编辑态 eye 表示去看渲染结果，预览态 edit 表示回去改原文）。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) noteModeButton(c *ui.Context) {
	st := &a.workCtl.Notes
	label, meaning, ic := "预览", "预览 Markdown", eyeIcon
	if st.Mode == workstate.NoteModePreview {
		label, meaning, ic = "编辑", "返回编辑", editIcon
	}
	btn := ui.Button(c, label).Label(label).FontSize(design.FontSmall).
		Padding(design.SpaceXXS, design.SpaceSM).Radius(design.RadiusSM).
		Gap(design.SpaceXXS).
		MinWidth(design.WBNoteToggleMinWidth).Height(design.WBNoteToggleHeight).
		Shrink(0).Tooltip(a.buttonTip(actWbNoteToggle, meaning))
	btn.Children(func() {
		ui.Icon(c, ic).FontSize(design.IconInline).Shrink(0)
		ui.Text(c, label).FontSize(design.FontSmall).SingleLine()
	})
	if btn.Clicked() {
		a.toggleNoteMode(c)
		return
	}
	if st.Mode == workstate.NoteModePreview && st.ModeFocus {
		// 编辑 → 预览：焦点交给刚建出来的切换按钮，键盘可继续操作。
		btn.Focus()
		st.ModeFocus = false
	}
}

// trackNoteDraft 维护笔记草稿的自动保存：失焦立即保存，否则静置 noteDebounce 后保存。
//
// 参数：
//   - c：当前帧上下文；
//   - titleEl、bodyEl：标题与正文输入框（用于判断焦点）。
func (a *App) trackNoteDraft(c *ui.Context, titleEl, bodyEl ui.Element) {
	st := &a.workCtl.Notes
	focused := titleEl.Focused() || bodyEl.Focused()
	was := st.Focus
	st.Focus = focused
	if !st.Dirty {
		return
	}
	switch {
	case was && !focused:
		a.saveNoteDraft()
	case a.workCtl.NoteDue(c.Now(), noteDebounce):
		a.saveNoteDraft()
	default:
		c.After(noteDebounce) // 到点后再要一帧，触发上面的保存
	}
}

// notesSaveLabel 返回页头的保存状态文案：未保存 / 已保存 hh:mm，无状态时为空。
func (a *App) notesSaveLabel() string {
	st := &a.workCtl.Notes
	switch {
	case st.SaveErr != "":
		return "未保存"
	case st.Dirty:
		return "未保存…"
	case !st.SaveAt.IsZero():
		return "已保存 " + st.SaveAt.Format("15:04")
	}
	return ""
}

// noteSourceLabel 返回来源行的文案（「来自收件箱 · 12-26」）；没有来源时返回空串。
func (a *App) noteSourceLabel() string {
	st := &a.workCtl.Notes
	if st.DraftFor == "" {
		return ""
	}
	n, ok := a.store.NoteByID(st.DraftFor)
	if !ok || n.ItemID == "" {
		return ""
	}
	label := "来自收件箱"
	if it, ok := a.store.ItemByID(n.ItemID); ok {
		if d := workstate.MonthDay(workstate.DateOf(it.CreatedAt)); d != "" {
			label += " · " + d
		}
	}
	return label
}

// noteSourceButton 构建可点的来源行：点它跳回收件箱并选中那条来源条目。
//
// 参数：
//   - c：当前帧上下文；
//   - label：来源文案。
func (a *App) noteSourceButton(c *ui.Context, label string) ui.Element {
	b := ui.ButtonBase(c).Label(label).Tooltip("回到收件箱查看来源条目").
		Height(22).Padding(0, design.SpaceXS).Radius(design.RadiusSM).AlignItems(ui.Center)
	if b.Hovered() {
		b.Background(design.GraphiteRaised())
	}
	b.Children(func() {
		ui.Icon(c, inboxIcon).FontSize(design.FontCaption).TextColor(design.GraphiteText3())
		ui.Text(c, label).FontSize(design.FontCaption).TextColor(design.GraphiteText3()).SingleLine()
	})
	return b
}

// openNoteSource 跳到笔记的来源条目：收件箱里选中它（已归档的落在已归档段）。
func (a *App) openNoteSource() {
	st := &a.workCtl.Notes
	n, ok := a.store.NoteByID(st.DraftFor)
	if !ok || n.ItemID == "" {
		return
	}
	a.saveNoteDraft()
	a.OpenItem(n.ItemID)
}
