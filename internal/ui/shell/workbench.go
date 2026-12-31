// 文件：internal/ui/shell/workbench.go
// 功能：个人工作台的 shell 适配层：控制器接线、四页的路由分派、写操作（捕捉、
//       完成、安排、归档、转笔记、删除）与命令面板 / 快捷键需要的入口。
//       视图在同目录的 workbench_*.go 里；纯派生逻辑在 ui/workstate。
// 作者：Portal
// 日期：2026-12-28

package shell

import (
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/workstate"
)

// noteDebounce 是笔记编辑器停止输入后自动保存的等待时间。
const noteDebounce = 500 * time.Millisecond

// workbenchPage 按路由分派到工作台的四页；未知的 /w/* 路径落到今日页。
//
// 参数：
//   - c：当前帧上下文；
//   - r：当前路由。
func (a *App) workbenchPage(c *ui.Context, r *ui.Route) {
	a.workCtl.Ensure(workstate.TodayStr())
	switch r.Path() {
	case pathInbox:
		a.inboxPage(c, r)
	case pathNotes:
		a.notesPage(c, r)
	case pathReview:
		a.reviewPage(c, r)
	default:
		a.todayPage(c, r)
	}
}

// wbPageHead 构建工作台页头：大标题 + 副信息（日期 / 计数 / 保存状态）+ 右侧动作区。
//
// 参数：
//   - c：当前帧上下文；
//   - r：当前路由（用于设置窗口标题）；
//   - title：页标题（「今日」「收件箱」「笔记」「回顾」）；
//   - subtitle：标题右侧的副信息，空表示不显示；
//   - actions：右侧动作区，可为 nil。
func (a *App) wbPageHead(c *ui.Context, r *ui.Route, title, subtitle string, actions func()) {
	a.setPageTitle(r, title)
	t := c.Theme()
	ui.Row(c).FillWidth().Height(design.WBPageHeadHeight).Shrink(0).AlignItems(ui.Center).
		Gap(design.SpaceMD).Padding(0, design.SpaceLG, 0, design.SpaceLG).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		ui.Text(c, title).FontSize(design.FontPageTitle).FontWeight(600).Shrink(0)
		if subtitle != "" {
			ui.Text(c, subtitle).FontSize(design.FontCaption).TextColor(design.GraphiteText3()).
				SingleLine().Ellipsis("…").Shrink(1)
		}
		ui.Spacer(c)
		if actions != nil {
			actions()
		}
	})
}

// wbEmpty 构建工作台页面的空态块：图标 + 标题 + 说明 + 可选的主 / 次按钮。
//
// 参数：
//   - c：当前帧上下文；
//   - icon：顶部线性图标；
//   - title：空态标题；
//   - desc：说明文案，空表示不显示；
//   - actions：底部按钮区，可为 nil。
func wbEmpty(c *ui.Context, icon *ui.SVG, title, desc string, actions func()) {
	t := c.Theme()
	ui.Column(c).Grow(1).AlignItems(ui.Center).PaddingTop(design.WBEmptyPadTop).
		Gap(design.SpaceMD).PaddingLeft(design.Space2XL).PaddingRight(design.Space2XL).
		Children(func() {
			ui.Icon(c, icon).FontSize(design.WBEmptyIconSize).TextColor(design.GraphiteDisabled())
			ui.Text(c, title).FontSize(design.FontTitle).FontWeight(600)
			if desc != "" {
				ui.Text(c, desc).FontSize(design.FontBody).TextColor(t.TextMuted).
					Wrap().MaxWidth(380).TextAlign(ui.Center)
			}
			if actions != nil {
				ui.Row(c).Gap(design.SpaceSM).Children(actions)
			}
		})
}

// wbProject 按 ID 返回工作项归属的项目；ID 为空或项目已被移除时返回 nil。
//
// 参数：
//   - id：项目 ID。
func (a *App) wbProject(id string) *domain.Project {
	if id == "" {
		return nil
	}
	p, ok := a.store.ByID(id)
	if !ok {
		return nil
	}
	return p
}

// wbProjectOptions 返回「归属项目」下拉的选项与对应项目 ID：第一项固定是
// 「不关联」（ID 为空）；项目重名时在后缀补路径末段，避免选错。
//
// 返回：
//   - names：选项文案；
//   - ids：与 names 一一对应的项目 ID。
func (a *App) wbProjectOptions() (names, ids []string) {
	names = []string{"不关联"}
	ids = []string{""}
	projects := a.store.Projects()
	count := make(map[string]int, len(projects))
	for _, p := range projects {
		count[p.Name]++
	}
	for _, p := range projects {
		name := p.Name
		if count[p.Name] > 1 {
			name = p.Name + " · " + filepath.Base(p.Path)
		}
		names = append(names, name)
		ids = append(ids, p.ID)
	}
	return names, ids
}

// wbProjectSelect 构建「归属项目」下拉框，把选中的名字写回 *projectID。
//
// 参数：
//   - c：当前帧上下文；
//   - projectID：当前归属项目 ID（绑定值）；
//   - label：无障碍名。
func (a *App) wbProjectSelect(c *ui.Context, projectID *string, label string) ui.Element {
	names, ids := a.wbProjectOptions()
	sel := names[0]
	for i, id := range ids {
		if id != "" && id == *projectID {
			sel = names[i]
			break
		}
	}
	e := ui.Select(c, &sel, names).Label(label)
	for i, name := range names {
		if name == sel {
			*projectID = ids[i]
			break
		}
	}
	return e
}

// captureFromText 把一段文本存成收件箱条目并落盘。
//
// 参数：
//   - text：用户输入的文本（可为前后空白）。
//
// 返回：是否真正建了条目（空文本被忽略）。
func (a *App) captureFromText(text string) bool {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return false
	}
	_, truncated := domain.TruncateRunes(trimmed, domain.MaxItemTitle)
	it := domain.CaptureWorkItem(trimmed, time.Now())
	a.store.AddItem(it)
	a.persist()
	if truncated {
		a.notifySuccess("已存入收件箱（标题已截断）")
	} else {
		a.notifySuccess("已存入收件箱")
	}
	return true
}

// captureItem 提交今日页捕捉框里的文本：成功则清空输入、保持焦点。
func (a *App) captureItem() {
	if !a.captureFromText(a.workCtl.Today.Capture) {
		return
	}
	a.workCtl.Today.Capture = ""
	a.workCtl.Today.CaptureFocus = true
	a.invalidate()
}

// CaptureItem 直接建一条收件箱条目（命令面板用，不依赖今日页的捕捉框）。
//
// 参数：
//   - text：条目文本。
func (a *App) CaptureItem(text string) {
	if a.captureFromText(text) {
		a.invalidate()
	}
}

// setItemDone 切换一条工作项的完成状态并落盘。
//
// 参数：
//   - id：工作项 ID；
//   - done：true 置为已完成，false 回到未完成。
func (a *App) setItemDone(id string, done bool) {
	now := time.Now()
	if !a.store.UpdateItem(id, func(it *domain.WorkItem) { domain.SetItemDone(it, done, now) }) {
		return
	}
	a.persist()
	a.invalidate()
}

// toggleItemDone 翻转一条工作项的完成状态。
func (a *App) toggleItemDone(id string, done bool) { a.setItemDone(id, !done) }

// archiveItem 把一条工作项归档并落盘。
//
// 参数：
//   - id：工作项 ID。
func (a *App) archiveItem(id string) {
	now := time.Now()
	if !a.store.UpdateItem(id, func(it *domain.WorkItem) { domain.ArchiveItem(it, now) }) {
		return
	}
	a.persist()
	a.notify("已归档")
	a.invalidate()
}

// restoreItem 把一条已归档的工作项放回收件箱并落盘。
//
// 参数：
//   - id：工作项 ID。
func (a *App) restoreItem(id string) {
	now := time.Now()
	if !a.store.UpdateItem(id, func(it *domain.WorkItem) { domain.RestoreItem(it, now) }) {
		return
	}
	a.persist()
	a.notify("已放回收件箱")
	a.invalidate()
}

// archiveChecked 批量归档收件箱里勾选的条目并落盘。
//
// 参数：
//   - ids：要归档的条目 ID；空列表什么都不做。
func (a *App) archiveChecked(ids []string) {
	if len(ids) == 0 {
		return
	}
	now := time.Now()
	n := 0
	for _, id := range ids {
		if a.store.UpdateItem(id, func(it *domain.WorkItem) { domain.ArchiveItem(it, now) }) {
			n++
		}
	}
	a.workCtl.ClearChecked()
	if n > 0 {
		a.persist()
		a.notifySuccess("已归档 " + strconv.Itoa(n) + " 条")
	}
	a.invalidate()
}

// itemToNote 把一条收件箱条目转为笔记：新建笔记并把原条目归档、记下来源。
//
// 参数：
//   - id：工作项 ID。
func (a *App) itemToNote(id string) {
	it, ok := a.store.ItemByID(id)
	if !ok {
		return
	}
	now := time.Now()
	item := *it
	note := a.store.AddNote(domain.NoteFromItem(item, now))
	a.store.UpdateItem(id, func(w *domain.WorkItem) {
		domain.ArchiveItem(w, now)
		w.NoteID = note.ID
	})
	a.persist()
	a.notifySuccess("已转为笔记")
	a.invalidate()
}

// askDeleteItem 二次确认后删除一条工作项。
//
// 参数：
//   - id：工作项 ID。
func (a *App) askDeleteItem(id string) {
	it, ok := a.store.ItemByID(id)
	if !ok {
		return
	}
	title := it.Title
	a.askConfirm("删除条目", "确定删除「"+title+"」吗？删除后无法恢复。", "删除", func() {
		if !a.store.RemoveItem(id) {
			return
		}
		a.workCtl.Inbox.DraftFor = ""
		a.persist()
		a.notify("已删除")
		a.invalidate()
	})
}

// deferOverdue 把已过期段里的所有条目顺延到今天。
//
// 参数：
//   - date：今日页当前查看的日期（顺延到这一天）。
func (a *App) deferOverdue(date string) {
	now := time.Now()
	n := 0
	for _, it := range a.store.Items() {
		if it.Status != domain.ItemOpen || it.DueOn == "" {
			continue
		}
		if workstate.DateCmp(it.DueOn, date) >= 0 {
			continue
		}
		id := it.ID
		if a.store.UpdateItem(id, func(w *domain.WorkItem) { domain.ScheduleItem(w, date, now) }) {
			n++
		}
	}
	if n == 0 {
		return
	}
	a.persist()
	a.notify("已顺延 " + strconv.Itoa(n) + " 条到今天")
	a.invalidate()
}

// saveNoteDraft 把笔记编辑器的草稿写入存储并落盘。
//
// 返回：保存成功（或无需保存）返回 true。
func (a *App) saveNoteDraft() bool {
	st := &a.workCtl.Notes
	if !st.Dirty {
		return true
	}
	now := time.Now()
	title, body, project := st.Title, st.Body, st.ProjectID
	empty := strings.TrimSpace(title) == "" && strings.TrimSpace(body) == ""
	if st.DraftFor == "" && empty { // 新建态下什么都没写：不产生空笔记
		st.Dirty = false
		return true
	}
	var id string
	switch st.DraftFor {
	case "":
		n := a.store.AddNote(domain.Note{Title: title, Body: body, ProjectID: project,
			CreatedAt: now, UpdatedAt: now})
		id = n.ID
		st.Creating = false
		st.Selected = id
	default:
		id = st.DraftFor
		if !a.store.UpdateNote(id, func(n *domain.Note) {
			n.Title, n.Body, n.ProjectID = title, body, project
		}) {
			st.Dirty = false // 笔记已被删除，草稿没有落点
			return false
		}
	}
	st.DraftFor = id
	st.Dirty = false
	st.SaveAt = now
	if err := a.svc.Persist(); err != nil {
		st.SaveErr = err.Error()
		a.notifyError("保存失败：" + err.Error() + "。数据仍在内存，下次改动会重试。")
		return false
	}
	st.SaveErr = ""
	a.lastSave = now
	return true
}

// flushNotesIfHidden 在笔记编辑器不在前台时立刻把草稿落盘（离开笔记页或切模块）。
func (a *App) flushNotesIfHidden() {
	if a.workCtl == nil || a.router.Path() == pathNotes || !a.workCtl.Notes.Dirty {
		return
	}
	a.saveNoteDraft()
}

// deleteNote 删除当前编辑的笔记并落盘。
//
// 参数：
//   - id：笔记 ID。
func (a *App) deleteNote(id string) {
	if !a.store.RemoveNote(id) {
		return
	}
	st := &a.workCtl.Notes
	if st.DraftFor == id {
		st.DraftFor, st.Title, st.Body, st.ProjectID, st.Dirty = "", "", "", "", false
		st.Mode, st.ModeFocus = workstate.NoteModeEdit, false
	}
	if st.Selected == id {
		st.Selected = ""
	}
	a.persist()
	a.notify("已删除笔记")
	a.invalidate()
}

// Workbench 返回工作台数据（命令面板候选用）。
func (a *App) Workbench() domain.Workbench { return a.store.Workbench() }

// SwitchToToday 切换到工作台今日页。
func (a *App) SwitchToToday() { a.openWorkbench(pathToday) }

// SwitchToInbox 切换到工作台收件箱页。
func (a *App) SwitchToInbox() { a.openWorkbench(pathInbox) }

// SwitchToNotes 切换到工作台笔记页。
func (a *App) SwitchToNotes() { a.openWorkbench(pathNotes) }

// SwitchToReview 切换到工作台回顾页。
func (a *App) SwitchToReview() { a.openWorkbench(pathReview) }

// FocusCapture 跳到今日页并把焦点交给捕捉框（命令面板「捕捉到收件箱」用）。
func (a *App) FocusCapture() {
	a.openWorkbench(pathToday)
	a.workCtl.Today.CaptureFocus = true
}

// OpenItem 跳到工作项所在页面并选中它（命令面板候选用）。
//
// 参数：
//   - id：工作项 ID。
func (a *App) OpenItem(id string) {
	it, ok := a.store.ItemByID(id)
	if !ok {
		return
	}
	switch it.Status {
	case domain.ItemInbox, domain.ItemArchived:
		a.openWorkbench(pathInbox)
		a.workCtl.Inbox.Filter = workstate.InboxFilterOpen
		if it.Status == domain.ItemArchived {
			a.workCtl.Inbox.Filter = workstate.InboxFilterArchived
		}
		a.workCtl.Inbox.Selected = id
		a.workCtl.Inbox.DraftFor = ""
	case domain.ItemOpen:
		a.openWorkbench(pathToday)
		a.workCtl.Today.Date = ""
		if it.DueOn != "" {
			a.workCtl.Today.Date = it.DueOn
		}
		a.workCtl.Today.Selected = id
	default: // 已完成的条目留在它到期那天的今日页里
		a.openWorkbench(pathToday)
		a.workCtl.Today.Date = it.DueOn
		a.workCtl.Today.Selected = id
	}
	a.invalidate()
}

// OpenNote 跳到笔记页并选中指定笔记（命令面板候选用）。
//
// 参数：
//   - id：笔记 ID。
func (a *App) OpenNote(id string) {
	a.openWorkbench(pathNotes)
	a.workCtl.Notes.Query = ""
	a.workCtl.SelectNote(id)
	a.invalidate()
}

// workbenchShortcuts 注册工作台快捷键（键位见 keymap.go）：四页切换、捕捉、
// 完成 / 取消完成、归档、转为笔记。每帧无条件注册，只在动作体里判断当前模块与状态
// （仓库既有教训：把注册放进条件会吞掉状态刚变化后的第一次按键）。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) workbenchShortcuts(c *ui.Context) {
	path := a.router.Path()
	inWB := moduleOf(path) == moduleWorkbench
	// ⌘1–⌘4 只在工作台与欢迎页注册：项目页的同一组键属于页签切换（pageShortcuts）。
	if inWB || path == pathWelcome {
		switch {
		case a.shortcut(c, actWbToday):
			a.openWorkbench(pathToday)
		case a.shortcut(c, actWbInbox):
			a.openWorkbench(pathInbox)
		case a.shortcut(c, actWbNotes):
			a.openWorkbench(pathNotes)
		case a.shortcut(c, actWbReview):
			a.openWorkbench(pathReview)
		}
	}
	// ⌘N 捕捉：项目任务页（新建任务）、服务器模块（新建服务器）、账号模块（新建账号）
	// 都把 ⌘N 用在自己的新建上，那几处不注册，避免抢走它们的键位。
	if captureKeyFree(path) && a.shortcut(c, actWbCapture) {
		a.FocusCapture()
	}
	if !inWB {
		return
	}
	// Esc 清空今日页捕捉框里的草稿。
	if path == pathToday && c.Shortcut(0, ui.KeyEscape) {
		a.workCtl.Today.Capture = ""
	}
	done := a.shortcut(c, actWbDone)
	archive := a.shortcut(c, actWbArchive)
	toNote := a.shortcut(c, actWbToNote)
	switch path {
	case pathToday:
		target := a.todayShortcutTarget()
		switch {
		case done && target != "":
			if it, ok := a.store.ItemByID(target); ok {
				a.setItemDone(target, it.Status != domain.ItemDone)
			}
		case archive && target != "":
			a.archiveItem(target)
		}
	case pathInbox:
		target := a.workCtl.Inbox.Selected
		switch {
		case done && target != "":
			a.planInboxDraft(workstate.TodayStr())
		case archive && target != "":
			a.archiveItem(target)
			a.workCtl.Inbox.DraftFor = ""
		case toNote && target != "":
			a.itemToNote(target)
		}
	case pathNotes:
		if a.shortcut(c, actWbNoteToggle) {
			a.toggleNoteMode(c)
		}
	}
}

// todayShortcutTarget 返回今日页快捷键作用的条目：优先用当前选中的条目，
// 没有选中时退回「今日」段里的第一条未完成项。
//
// 返回：工作项 ID；今日段没有任何条目时返回空串。
func (a *App) todayShortcutTarget() string {
	if id := a.workCtl.Today.Selected; id != "" {
		return id
	}
	date := a.workCtl.Today.Date
	if date == "" {
		date = workstate.TodayStr()
	}
	for _, e := range workstate.TodayEntries(a.store.Items(), date, workstate.TodayStr()) {
		if e.Header || e.Section != workstate.SectionToday {
			continue
		}
		return e.Item.ID
	}
	return ""
}

// captureKeyFree 报告 ⌘N 是否可用作「捕捉到收件箱」：工作台模块、欢迎页与项目概览页可用；
// 项目其它页签、服务器模块与账号模块各有自己的新建动作（新建任务 / 新建服务器 / 新建账号）。
//
// 参数：
//   - path：当前路由路径。
func captureKeyFree(path string) bool {
	switch moduleOf(path) {
	case moduleWorkbench:
		return true
	case moduleProjects:
		rest, _ := strings.CutPrefix(path, "/p/")
		_, tab, _ := strings.Cut(rest, "/")
		// 项目页里只有概览页让出 ⌘N：任务页是「新建任务」、账号页是「新建账号」。
		return tab == "" || tab == tabNames[0]
	case "":
		return path == pathWelcome
	}
	return false
}
