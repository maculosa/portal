// 文件：internal/storage/workbench.go
// 功能：个人工作台数据的读写与索引：工作项 / 笔记 / 回顾的增删改查、
//       同日回顾覆盖保存，以及项目被移除时对悬空引用的清理。
//       所有方法只改内存，落盘由调用方在合适时机调用 Save。
// 作者：Portal
// 日期：2026-12-28

package storage

import (
	"slices"
	"time"

	"cc.banmao.portal/portal/internal/domain"
)

// Workbench 返回工作台数据的只读视图（切片为内部数据，调用方只读、不得修改）。
func (s *Store) Workbench() domain.Workbench { return s.doc.Workbench }

// Items 返回全部工作项（内部切片，调用方只读、不得修改）。
func (s *Store) Items() []domain.WorkItem { return s.doc.Workbench.Items }

// ItemByID 返回 ID 对应的工作项，便于在原地读取字段。
// 指针指向内部切片，在下一次 AddItem / RemoveItem 之后可能失效，不要跨帧保存。
//
// 参数：
//   - id：工作项 ID。
//
// 返回：命中时返回指针与 true。
func (s *Store) ItemByID(id string) (*domain.WorkItem, bool) {
	for i := range s.doc.Workbench.Items {
		if s.doc.Workbench.Items[i].ID == id {
			return &s.doc.Workbench.Items[i], true
		}
	}
	return nil, false
}

// AddItem 把一条工作项追加到工作台末尾；ID 为空时自动生成，写入前统一归一化。
//
// 参数：
//   - it：待写入的工作项（字段可为零值，由本方法补齐）。
//
// 返回：写入后的工作项指针（不要跨变更保存）。
func (s *Store) AddItem(it domain.WorkItem) *domain.WorkItem {
	now := time.Now()
	if it.ID == "" {
		it.ID = NewID()
	}
	domain.NormalizeWorkItem(&it, now)
	if it.CreatedAt.IsZero() {
		it.CreatedAt = now
	}
	s.doc.Workbench.Items = append(s.doc.Workbench.Items, it)
	return &s.doc.Workbench.Items[len(s.doc.Workbench.Items)-1]
}

// UpdateItem 就地修改 ID 对应的工作项并刷新更新时间；写入后统一归一化。
//
// 参数：
//   - id：工作项 ID；
//   - fn：修改函数（在归一化之前执行）。
//
// 返回：找到并修改成功返回 true。
func (s *Store) UpdateItem(id string, fn func(*domain.WorkItem)) bool {
	it, ok := s.ItemByID(id)
	if !ok {
		return false
	}
	fn(it)
	now := time.Now()
	it.UpdatedAt = now
	domain.NormalizeWorkItem(it, now)
	return true
}

// RemoveItem 删除 ID 对应的工作项；未找到返回 false。
//
// 参数：
//   - id：工作项 ID。
func (s *Store) RemoveItem(id string) bool {
	idx := slices.IndexFunc(s.doc.Workbench.Items, func(it domain.WorkItem) bool { return it.ID == id })
	if idx < 0 {
		return false
	}
	s.doc.Workbench.Items = slices.Delete(s.doc.Workbench.Items, idx, idx+1)
	return true
}

// Notes 返回全部笔记（内部切片，调用方只读、不得修改）。
func (s *Store) Notes() []domain.Note { return s.doc.Workbench.Notes }

// NoteByID 返回 ID 对应的笔记。指针指向内部切片，在下一次 AddNote / RemoveNote
// 之后可能失效，不要跨帧保存。
//
// 参数：
//   - id：笔记 ID。
//
// 返回：命中时返回指针与 true。
func (s *Store) NoteByID(id string) (*domain.Note, bool) {
	for i := range s.doc.Workbench.Notes {
		if s.doc.Workbench.Notes[i].ID == id {
			return &s.doc.Workbench.Notes[i], true
		}
	}
	return nil, false
}

// AddNote 把一条笔记追加到工作台末尾；ID 为空时自动生成，写入前统一归一化。
//
// 参数：
//   - n：待写入的笔记。
//
// 返回：写入后的笔记指针（不要跨变更保存）。
func (s *Store) AddNote(n domain.Note) *domain.Note {
	now := time.Now()
	if n.ID == "" {
		n.ID = NewID()
	}
	domain.NormalizeNote(&n, now)
	s.doc.Workbench.Notes = append(s.doc.Workbench.Notes, n)
	return &s.doc.Workbench.Notes[len(s.doc.Workbench.Notes)-1]
}

// UpdateNote 就地修改 ID 对应的笔记并刷新更新时间；写入后统一归一化。
//
// 参数：
//   - id：笔记 ID；
//   - fn：修改函数（在归一化之前执行）。
//
// 返回：找到并修改成功返回 true。
func (s *Store) UpdateNote(id string, fn func(*domain.Note)) bool {
	n, ok := s.NoteByID(id)
	if !ok {
		return false
	}
	fn(n)
	now := time.Now()
	n.UpdatedAt = now
	domain.NormalizeNote(n, now)
	return true
}

// RemoveNote 删除 ID 对应的笔记；未找到返回 false。
//
// 参数：
//   - id：笔记 ID。
func (s *Store) RemoveNote(id string) bool {
	idx := slices.IndexFunc(s.doc.Workbench.Notes, func(n domain.Note) bool { return n.ID == id })
	if idx < 0 {
		return false
	}
	s.doc.Workbench.Notes = slices.Delete(s.doc.Workbench.Notes, idx, idx+1)
	return true
}

// Reviews 返回全部回顾记录（内部切片，调用方只读、不得修改）。
func (s *Store) Reviews() []domain.Review { return s.doc.Workbench.Reviews }

// ReviewByDate 返回指定日期的回顾记录。
//
// 参数：
//   - date：YYYY-MM-DD。
//
// 返回：命中时返回指针与 true；指针不要跨变更保存。
func (s *Store) ReviewByDate(date string) (*domain.Review, bool) {
	for i := range s.doc.Workbench.Reviews {
		if s.doc.Workbench.Reviews[i].Date == date {
			return &s.doc.Workbench.Reviews[i], true
		}
	}
	return nil, false
}

// SaveReview 保存一次回顾确认：同一天已有记录则整条覆盖（日期是唯一键），
// 否则追加到末尾。At 为零值时补当前时间。
//
// 参数：
//   - rv：待保存的回顾记录。
func (s *Store) SaveReview(rv domain.Review) {
	if rv.At.IsZero() {
		rv.At = time.Now()
	}
	if rv.Date == "" {
		rv.Date = rv.At.Format("2006-01-02")
	}
	if cur, ok := s.ReviewByDate(rv.Date); ok {
		*cur = rv
		return
	}
	s.doc.Workbench.Reviews = append(s.doc.Workbench.Reviews, rv)
}

// clearWorkbenchProjectRefs 清理指向某个项目的悬空引用：工作项的 projectId / taskId
// 与笔记的 projectId 置空，条目本身保留（用户写下的字比项目元数据更值钱）。
//
// 参数：
//   - projectID：被移除的项目 ID。
func (s *Store) clearWorkbenchProjectRefs(projectID string) {
	if projectID == "" {
		return
	}
	for i := range s.doc.Workbench.Items {
		it := &s.doc.Workbench.Items[i]
		if it.ProjectID == projectID {
			it.ProjectID = ""
			it.TaskID = ""
		}
	}
	for i := range s.doc.Workbench.Notes {
		n := &s.doc.Workbench.Notes[i]
		if n.ProjectID == projectID {
			n.ProjectID = ""
		}
	}
}
