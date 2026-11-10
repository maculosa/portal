// 文件：noteshost.go
// 功能：把 App 的内部能力适配成备注模块需要的宿主接口（notes.Host）。
//       模块只依赖接口，避免子包反向引用 shell。
// 作者：Portal
// 日期：2026-11-10

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/shell/notes"
)

// 编译期断言：App 实现了备注模块的宿主接口。
var _ notes.Host = (*App)(nil)

// Project 按 ID 返回项目。
//
// 参数：
//   - id：项目 ID。
//
// 返回：
//   - 项目指针；不存在时为 nil；
//   - 项目是否存在。
func (a *App) Project(id string) (*domain.Project, bool) {
	return a.store.ByID(id)
}

// UpdateNotes 把备注写回项目（不落盘）。
//
// 参数：
//   - id：项目 ID；
//   - text：新的备注文本。
func (a *App) UpdateNotes(id, text string) {
	a.store.Update(id, func(p *domain.Project) { p.Notes = text })
}

// PersistNotes 把备注变更落盘。
func (a *App) PersistNotes() {
	a.persist()
}

// NotesVisible 报告备注区是否在前台：当前项目等于 id 且停在概览页签。
//
// 参数：
//   - id：草稿所属的项目 ID。
//
// 返回：备注区当前是否可见。
func (a *App) NotesVisible(id string) bool {
	return a.currentProjectID() == id && a.currentTab() == tabNames[0]
}
