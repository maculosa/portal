// 文件：internal/ui/workstate/controller.go
// 功能：工作台四个页面的会话状态与控制器（只在内存，不落盘也不读取存储）。
//       规则：草稿与选中项由 Sync* 在同一帧对齐，禁止在列表点击回调里改草稿；
//       页面在构建详情 / 编辑器之前调用 Sync，看到的就是当前选中项的值。
// 作者：Portal
// 日期：2026-12-28

package workstate

import (
	"strings"
	"time"

	"cc.banmao.portal/portal/internal/domain"
	"github.com/egoist/mygo/ui"
)

// 收件箱分段下标（ui.Segmented）。
const (
	InboxFilterOpen     = 0 // 待整理
	InboxFilterArchived = 1 // 已归档
)

// 笔记编辑器模式（编辑 / Markdown 预览）；模式跨笔记沿用，新建与删除后回到编辑态。
const (
	NoteModeEdit    = 0 // 编辑 Markdown 原文
	NoteModePreview = 1 // 渲染预览
)

// 回顾区间下标（ui.Segmented）。
const (
	RangeWeek  = 0 // 本周
	RangeMonth = 1 // 本月
)

// 安排到分段下标（ui.Segmented）。
const (
	DueToday    = 0 // 今天
	DueTomorrow = 1 // 明天
	DueSomeday  = 2 // 以后再说
)

// Controller 持有工作台四页的全部会话状态（内存，不落盘）。
type Controller struct {
	Today  TodayState  // 今日页
	Inbox  InboxState  // 收件箱页
	Notes  NotesState  // 笔记页
	Review ReviewState // 回顾页
}

// TodayState 是今日页的会话状态。
type TodayState struct {
	Date         string          // 查看的日期（YYYY-MM-DD）；空表示今天
	Capture      string          // 捕捉输入框草稿
	CaptureFocus bool            // 下一帧把焦点交给捕捉框（只消费一次）
	Selected     string          // 选中的工作项 ID
	Collapsed    map[string]bool // 分段折叠：overdue / someday 为真表示折叠
}

// InboxState 是收件箱页的会话状态。
type InboxState struct {
	Filter   int             // 0 = 待整理，1 = 已归档
	Query    string          // 搜索词
	Selected string          // 选中项 ID
	List     ui.ListState    // 左侧列表状态（Key = 条目 ID）
	Draft    ItemDraft       // 详情草稿
	DraftFor string          // 草稿对应的条目 ID；与 Selected 不一致时重新装载
	Checked  map[string]bool // 批量勾选的条目 ID
}

// ItemDraft 是收件箱详情的编辑草稿。
type ItemDraft struct {
	Title     string // 标题（必填）
	Body      string // 备注
	ProjectID string // 归属项目；空 = 不关联
	DuePreset int    // 0 = 今天，1 = 明天，2 = 以后再说
	Touched   bool   // 是否点过「安排」（用于显示「标题不能为空」）
}

// NotesState 是笔记页的会话状态。
type NotesState struct {
	Query         string       // 搜索词
	Selected      string       // 选中的笔记 ID；空表示没有笔记被选中
	Creating      bool         // 处于「新建笔记」态：SyncNotes 不自动选中已有笔记
	Title         string       // 编辑器标题草稿
	Body          string       // 编辑器正文草稿
	ProjectID     string       // 归属项目
	DraftFor      string       // 编辑器当前装载的笔记 ID（"" = 新建）
	Dirty         bool         // 有未保存改动
	SaveAt        time.Time    // 最近一次成功保存时间
	SaveErr       string       // 最近一次保存失败的原因；空表示没有失败
	LastEdit      time.Time    // 最近一次编辑时间（防抖保存用）
	Focus         bool         // 上一帧是否有笔记输入框持有焦点（失焦立即保存用）
	Mode          int          // 编辑器模式：NoteModeEdit / NoteModePreview
	ModeFocus     bool         // 下一帧把焦点交给切换后的控件（只消费一次）
	Caret         int          // 正文光标 rune 偏移（切到预览时定位到所在块）
	PreviewAnchor int          // 待滚到的顶层块下标（0 表示不定位，消费后清零）
	List          ui.ListState // 侧栏列表状态（Key = 笔记 ID）
}

// ReviewState 是回顾页的会话状态。
type ReviewState struct {
	Range     int             // 0 = 本周，1 = 本月
	Note      string          // 小结草稿
	NoteFor   string          // 小结草稿对应的日期；与今天不一致时重新装载
	Collapsed map[string]bool // 按天清单的折叠状态（键为日期，值 true 为折叠）
}

// NewController 创建空的工作台控制器。
//
// 返回：零状态控制器（今日日期由 Ensure 补默认值）。
func NewController() *Controller { return &Controller{} }

// Ensure 补齐会话状态的默认值：今日页默认看今天、折叠表与勾选表就绪。
//
// 参数：
//   - today：今天的日期字符串（YYYY-MM-DD）。
func (c *Controller) Ensure(today string) {
	if c.Today.Date == "" {
		c.Today.Date = today
	}
	if c.Today.Collapsed == nil {
		c.Today.Collapsed = map[string]bool{}
	}
	if c.Inbox.Checked == nil {
		c.Inbox.Checked = map[string]bool{}
	}
	if c.Review.Collapsed == nil {
		c.Review.Collapsed = map[string]bool{}
	}
}

// ResetDate 把今日页的查看日期恢复为今天（「回到今天」）。
//
// 参数：
//   - today：今天。
func (c *Controller) ResetDate(today string) {
	c.Today.Date = today
	c.Today.Selected = ""
}

// SelectDate 切换今日页查看的日期。
//
// 参数：
//   - date：目标日期（YYYY-MM-DD）；空串表示今天。
func (c *Controller) SelectDate(date string) {
	c.Today.Date = date
	c.Today.Selected = ""
}

// ToggleCollapsed 折叠或展开某个分段。
//
// 参数：
//   - section：分段标识（SectionOverdue / SectionSomeday）。
func (c *Controller) ToggleCollapsed(section string) {
	if c.Today.Collapsed == nil {
		c.Today.Collapsed = map[string]bool{}
	}
	c.Today.Collapsed[section] = !c.Today.Collapsed[section]
}

// Collapsed 报告某个分段是否折叠。
//
// 参数：
//   - section：分段标识。
//
// 返回：折叠时返回 true。
func (c *Controller) Collapsed(section string) bool { return c.Today.Collapsed[section] }

// SyncInbox 把收件箱的选中项与详情草稿对齐当前列表：
// 选中项不在列表里时改选第一条（列表为空则清空），选中项变化时重新装载草稿。
//
// 参数：
//   - visible：当前分段（按 Filter）下的可见条目（顺序即列表顺序）；
//   - today：今天，用于把已有 dueOn 换算成「安排到」分段的下标。
func (c *Controller) SyncInbox(visible []domain.WorkItem, today string) {
	st := &c.Inbox
	if st.Filter == InboxFilterArchived {
		// 已归档段只读，选中项仅用于展示，不装载草稿。
		if !containsItem(visible, st.Selected) {
			if len(visible) > 0 {
				st.Selected = visible[0].ID
			} else {
				st.Selected = ""
			}
		}
		return
	}
	if !containsItem(visible, st.Selected) {
		if len(visible) > 0 {
			st.Selected = visible[0].ID
		} else {
			st.Selected = ""
		}
	}
	if st.Selected == "" {
		st.DraftFor = ""
		st.Draft = ItemDraft{}
		return
	}
	if st.DraftFor == st.Selected {
		return
	}
	for _, it := range visible {
		if it.ID != st.Selected {
			continue
		}
		st.Draft = ItemDraft{
			Title:     it.Title,
			Body:      it.Body,
			ProjectID: it.ProjectID,
			DuePreset: presetOf(it.DueOn, today),
		}
		st.DraftFor = st.Selected
		return
	}
}

// presetOf 把已有 dueOn 换算成「安排到」分段下标。
func presetOf(dueOn, today string) int {
	switch {
	case dueOn == "" || dueOn == today:
		// 分段默认「今天」：没有到期日的条目一按「安排」就落到今天。
		return DueToday
	case dueOn == ShiftDate(today, 1):
		return DueTomorrow
	default:
		return DueSomeday
	}
}

// containsItem 报告 ID 是否在列表里。
func containsItem(items []domain.WorkItem, id string) bool {
	if id == "" {
		return false
	}
	for _, it := range items {
		if it.ID == id {
			return true
		}
	}
	return false
}

// CheckedIDs 返回当前勾选的条目 ID（按列表顺序）。
//
// 参数：
//   - visible：当前分段的可见条目。
//
// 返回：被勾选的条目 ID 列表。
func (c *Controller) CheckedIDs(visible []domain.WorkItem) []string {
	out := make([]string, 0, len(c.Inbox.Checked))
	for _, it := range visible {
		if c.Inbox.Checked[it.ID] {
			out = append(out, it.ID)
		}
	}
	return out
}

// ClearChecked 清空批量勾选。
func (c *Controller) ClearChecked() { c.Inbox.Checked = map[string]bool{} }

// SyncNotes 把笔记编辑器对齐到选中项：选中的笔记不在列表里时改选第一条，
// 编辑器装载的笔记与选中项不一致时重新装载（此时覆盖未保存的草稿）。
//
// 参数：
//   - list：当前可见的笔记列表（顺序即侧栏顺序，已排序）。
func (c *Controller) SyncNotes(list []domain.Note) {
	st := &c.Notes
	if st.Selected != "" && !containsNote(list, st.Selected) {
		st.Selected = ""
	}
	if st.Selected == "" && len(list) > 0 && st.DraftFor == "" && !st.Creating {
		st.Selected = list[0].ID
	}
	if st.Selected == "" {
		if st.DraftFor != "" {
			st.DraftFor = ""
			st.Title, st.Body, st.ProjectID = "", "", ""
			st.Dirty = false
			st.SaveErr = ""
			st.Mode, st.ModeFocus = NoteModeEdit, false
			st.Caret, st.PreviewAnchor = 0, 0
		}
		return
	}
	if st.DraftFor == st.Selected {
		return
	}
	for _, n := range list {
		if n.ID != st.Selected {
			continue
		}
		st.Title, st.Body, st.ProjectID = n.Title, n.Body, n.ProjectID
		st.DraftFor = st.Selected
		st.Dirty = false
		st.SaveErr = ""
		st.Caret, st.PreviewAnchor = 0, 0
		return
	}
}

// containsNote 报告笔记 ID 是否在列表里。
func containsNote(notes []domain.Note, id string) bool {
	if id == "" {
		return false
	}
	for _, n := range notes {
		if n.ID == id {
			return true
		}
	}
	return false
}

// NewNoteDraft 把编辑器切到「新建笔记」状态：清空选中项与草稿，并回到编辑态。
func (c *Controller) NewNoteDraft() {
	st := &c.Notes
	st.Selected = ""
	st.Creating = true
	st.DraftFor = ""
	st.Title, st.Body, st.ProjectID = "", "", ""
	st.Dirty = false
	st.SaveAt = time.Time{}
	st.SaveErr = ""
	st.Mode = NoteModeEdit
	st.ModeFocus = false
	st.Caret, st.PreviewAnchor = 0, 0
}

// SelectNote 由用户点击侧栏里的笔记时调用：退出新建态并选中该笔记
// （草稿在下一帧由 SyncNotes 装载）。
//
// 参数：
//   - id：笔记 ID。
func (c *Controller) SelectNote(id string) {
	st := &c.Notes
	st.Creating = false
	st.Selected = id
}

// Edit 记录一次编辑器输入：更新草稿时间并置脏（防抖保存据此判断）。
//
// 参数：
//   - now：当前时间。
func (c *Controller) Edit(now time.Time) {
	st := &c.Notes
	st.Dirty = true
	st.LastEdit = now
}

// NoteDue 报告笔记草稿是否到了该保存的时间（停止输入 500ms）。
//
// 参数：
//   - now：当前时间；
//   - delay：防抖时长。
//
// 返回：有未保存改动且已静默超过 delay 时返回 true。
func (c *Controller) NoteDue(now time.Time, delay time.Duration) bool {
	st := &c.Notes
	if !st.Dirty || st.LastEdit.IsZero() {
		return false
	}
	return now.Sub(st.LastEdit) >= delay
}

// SyncReviewNote 把回顾小结草稿对齐到今天保存过的记录：
// 今天已确认过回顾时回填当时的小结，避免切换页面后草稿丢失。
//
// 参数：
//   - reviews：全部回顾记录；
//   - today：今天。
func (c *Controller) SyncReviewNote(reviews []domain.Review, today string) {
	st := &c.Review
	if st.NoteFor == today {
		return
	}
	st.NoteFor = today
	if r, ok := ReviewFor(reviews, today); ok {
		st.Note = r.Note
		return
	}
	st.Note = ""
}

// ItemDraftTitle 返回可以落盘的标题：去首尾空白，空串表示必填校验不通过。
//
// 返回：非空标题或空串。
func (d ItemDraft) ItemDraftTitle() string { return strings.TrimSpace(d.Title) }
