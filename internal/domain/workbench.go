// 文件：internal/domain/workbench.go
// 功能：个人工作台的数据模型与纯规则函数（工作项 / 笔记 / 回顾）。
//       工作项是一条实体从「捕捉 → 整理 → 完成 / 归档」的唯一记录；
//       本文件零 IO、零 UI，只做内存结构与归一化，供 storage 与界面共用。
// 作者：Portal
// 日期：2026-12-28

package domain

import (
	"strings"
	"time"
)

// 工作项状态：一条实体从「捕捉」走到「完成 / 归档」，不拆成多张表。
const (
	ItemInbox    = "inbox"    // 收件箱待整理
	ItemOpen     = "open"     // 已整理待做；DueOn 决定它出现在今日 / 已过期 / 以后再说
	ItemDone     = "done"     // 已完成
	ItemArchived = "archived" // 归档（不再出现在今日与收件箱）
)

// 工作项来源：只用于展示与统计，不影响状态机。
const (
	SourceCapture = "capture" // 捕捉框 / 命令面板
	SourceInbox   = "inbox"   // 收件箱里手动新建
)

// 文本上限（rune 计数），避免输入框塞进整篇文章。
const (
	MaxItemTitle = 120   // 工作项标题上限
	MaxItemBody  = 4000  // 工作项备注上限
	MaxNoteTitle = 120   // 笔记标题上限
	MaxNoteBody  = 20000 // 笔记正文上限
)

// Workbench 是工作台的根容器：三个切片，全部按追加顺序保存。
// 全部字段可空：旧文件没有这个对象时按零值处理（空工作台），无需迁移搬运。
type Workbench struct {
	Items   []WorkItem `json:"items,omitempty"`
	Notes   []Note     `json:"notes,omitempty"`
	Reviews []Review   `json:"reviews,omitempty"`
}

// WorkItem 是一条工作项：捕捉进收件箱、整理成待办、做完、归档都用同一条记录。
type WorkItem struct {
	ID          string    `json:"id"`                   // NewID()；一经创建不变
	Title       string    `json:"title"`                // 必填，≤120 rune
	Body        string    `json:"body,omitempty"`       // 备注，纯文本
	Status      string    `json:"status"`               // ItemInbox / ItemOpen / ItemDone / ItemArchived
	DueOn       string    `json:"dueOn,omitempty"`      // YYYY-MM-DD（本地日期）；收件箱与归档条目不带
	ProjectID   string    `json:"projectId,omitempty"`  // 关联项目；空 = 不关联
	TaskID      string    `json:"taskId,omitempty"`     // 关联项目任务（与 ProjectID 成对）
	NoteID      string    `json:"noteId,omitempty"`     // 由本条转出的笔记（归档后保留回溯）
	Source      string    `json:"source,omitempty"`     // SourceCapture / SourceInbox
	Tags        []string  `json:"tags,omitempty"`       // P1 预留：本轮不上界面
	CreatedAt   time.Time `json:"createdAt"`            // 创建时间（按它排序与统计捕捉数）
	UpdatedAt   time.Time `json:"updatedAt,omitzero"`   // 最近修改时间
	CompletedAt time.Time `json:"completedAt,omitzero"` // 完成时间（仅 ItemDone 非零）
	ArchivedAt  time.Time `json:"archivedAt,omitzero"`  // 归档时间（仅 ItemArchived 非零）
}

// Note 是工作台笔记：标题可空，正文是纯文本 / Markdown 原文。
type Note struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`               // 可空；列表显示时回落到正文首行
	Body      string    `json:"body"`                // ≤20000 rune
	ProjectID string    `json:"projectId,omitempty"` // 关联项目；空 = 不关联
	ItemID    string    `json:"itemId,omitempty"`    // 来源工作项（收件箱「转为笔记」）
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt,omitzero"`
}

// Review 是一次回顾确认：一天最多一条，同日重复确认覆盖。
// DoneCount / Captured / NoteCount 是「当时的快照」——历史条目以后被归档或删除，
// 不应改写当时看到的事实，因此这里是刻意的冗余。
type Review struct {
	Date      string    `json:"date"`           // YYYY-MM-DD，唯一键
	DoneCount int       `json:"doneCount"`      // 当天 completedAt 落在该日的工作项数
	Captured  int       `json:"captured"`       // 当天 createdAt 落在该日的工作项数
	NoteCount int       `json:"noteCount"`      // 当天新建 / 更新的笔记数
	Note      string    `json:"note,omitempty"` // 一句话小结，可空
	At        time.Time `json:"at"`             // 确认时间
}

// ValidItemStatus 报告状态值是否属于四个合法取值之一。
//
// 参数：
//   - status：待校验的状态字符串。
//
// 返回：合法返回 true。
func ValidItemStatus(status string) bool {
	switch status {
	case ItemInbox, ItemOpen, ItemDone, ItemArchived:
		return true
	}
	return false
}

// TruncateRunes 按 rune 截断文本到最多 n 个字符。
//
// 参数：
//   - s：原始文本；
//   - n：最大字符数；≤0 表示不截断。
//
// 返回：
//   - 截断后的文本；
//   - 是否真的发生了截断（调用方据此提示「已截断」）。
func TruncateRunes(s string, n int) (string, bool) {
	if n <= 0 {
		return s, false
	}
	r := []rune(s)
	if len(r) <= n {
		return s, false
	}
	return string(r[:n]), true
}

// NormalizeItemTitle 归一化工作项标题：去首尾空白并按上限截断。
//
// 参数：
//   - title：原始标题。
//
// 返回：
//   - 归一化后的标题（可能为空串，表示必填校验不通过）；
//   - 是否发生了截断。
func NormalizeItemTitle(title string) (string, bool) {
	return TruncateRunes(strings.TrimSpace(title), MaxItemTitle)
}

// NormalizeNoteTitle 归一化笔记标题：去首尾空白并按上限截断（允许为空）。
//
// 参数：
//   - title：原始标题。
//
// 返回：归一化后的标题与是否截断。
func NormalizeNoteTitle(title string) (string, bool) {
	return TruncateRunes(strings.TrimSpace(title), MaxNoteTitle)
}

// NormalizeWorkItem 就地把一条工作项归一化为合法状态：
// 标题去空白截断、备注截断、非法状态回落为收件箱、收件箱与归档状态清空 DueOn、
// 补零值时间戳；Done 与 Archived 的时间戳只在对应状态下保留。
//
// DueOn 在已完成状态下保留：今日页把已完成的条目留在「今日」段末尾以便再点取消，
// 清掉 dueOn 会让取消完成后它掉回「以后再说」。
//
// 参数：
//   - it：待归一化的工作项指针；
//   - now：当前时间，用于补齐 CreatedAt / UpdatedAt。
func NormalizeWorkItem(it *WorkItem, now time.Time) {
	title, _ := NormalizeItemTitle(it.Title)
	it.Title = title
	it.Body, _ = TruncateRunes(strings.TrimSpace(it.Body), MaxItemBody)
	if !ValidItemStatus(it.Status) {
		it.Status = ItemInbox
	}
	if it.Status == ItemInbox || it.Status == ItemArchived {
		it.DueOn = ""
	}
	if it.ProjectID == "" {
		it.TaskID = ""
	}
	if it.Status != ItemDone {
		it.CompletedAt = time.Time{}
	}
	if it.Status != ItemArchived {
		it.ArchivedAt = time.Time{}
	}
	if it.CreatedAt.IsZero() {
		it.CreatedAt = now
	}
	if it.UpdatedAt.IsZero() {
		it.UpdatedAt = it.CreatedAt
	}
}

// NormalizeNote 就地把一条笔记归一化为合法状态：标题进标题字段（超长截断到
// 标题上限后余下内容并入正文首行）、正文按上限截断、补齐时间戳。
//
// 参数：
//   - n：待归一化的笔记指针；
//   - now：当前时间，用于补齐 CreatedAt / UpdatedAt。
func NormalizeNote(n *Note, now time.Time) {
	title, _ := NormalizeNoteTitle(n.Title)
	n.Title = title
	n.Body, _ = TruncateRunes(n.Body, MaxNoteBody)
	if n.CreatedAt.IsZero() {
		n.CreatedAt = now
	}
	if n.UpdatedAt.IsZero() {
		n.UpdatedAt = n.CreatedAt
	}
}

// CaptureWorkItem 构造一条新捕捉的工作项：状态为收件箱、标题截断、来源记为 `capture`。
//
// 参数：
//   - text：捕捉框或命令面板输入的文字；
//   - now：创建时间。
//
// 返回：待写入存储的工作项（ID 由存储层分配）。
func CaptureWorkItem(text string, now time.Time) WorkItem {
	title, _ := NormalizeItemTitle(text)
	it := WorkItem{
		Title:     title,
		Status:    ItemInbox,
		Source:    SourceCapture,
		CreatedAt: now,
	}
	NormalizeWorkItem(&it, now)
	return it
}

// SetItemDone 切换工作项的完成状态：完成时记 completedAt，取消时清空。
// 收件箱条目与归档条目不参与完成切换（保持原状态）。
//
// 参数：
//   - it：工作项指针；
//   - done：true 标记完成，false 回到待做；
//   - now：操作时间。
//
// 返回：状态是否真的发生了变化。
func SetItemDone(it *WorkItem, done bool, now time.Time) bool {
	switch it.Status {
	case ItemInbox, ItemArchived:
		return false
	}
	if done {
		if it.Status == ItemDone {
			return false
		}
		it.Status = ItemDone
		it.CompletedAt = now
		it.UpdatedAt = now
		return true
	}
	if it.Status != ItemDone {
		return false
	}
	it.Status = ItemOpen
	it.CompletedAt = time.Time{}
	it.UpdatedAt = now
	return true
}

// ScheduleItem 把工作项安排到某个日期（状态置为待做）。
//
// 参数：
//   - it：工作项指针；
//   - dueOn：目标日期（YYYY-MM-DD）；空串表示「以后再说」；
//   - now：操作时间。
func ScheduleItem(it *WorkItem, dueOn string, now time.Time) {
	it.Status = ItemOpen
	it.DueOn = dueOn
	it.CompletedAt = time.Time{}
	it.ArchivedAt = time.Time{}
	it.UpdatedAt = now
}

// ArchiveItem 把工作项归档：记 archivedAt，清掉完成时间之外的时间戳语义。
//
// 参数：
//   - it：工作项指针；
//   - now：操作时间。
func ArchiveItem(it *WorkItem, now time.Time) {
	it.Status = ItemArchived
	it.ArchivedAt = now
	it.UpdatedAt = now
}

// RestoreItem 把已归档的工作项放回收件箱。
//
// 参数：
//   - it：工作项指针；
//   - now：操作时间。
func RestoreItem(it *WorkItem, now time.Time) {
	it.Status = ItemInbox
	it.ArchivedAt = time.Time{}
	it.UpdatedAt = now
}

// NoteFromItem 以一条工作项为来源创建笔记（收件箱「转为笔记」）。
//
// 参数：
//   - it：来源工作项；
//   - now：创建时间。
//
// 返回：待写入存储的笔记（ID 由存储层分配，ItemID 记来源）。
func NoteFromItem(it WorkItem, now time.Time) Note {
	n := Note{
		Title:     it.Title,
		Body:      it.Body,
		ProjectID: it.ProjectID,
		ItemID:    it.ID,
		CreatedAt: now,
	}
	NormalizeNote(&n, now)
	return n
}
