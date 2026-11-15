// 文件：overviewnotes.go
// 功能：项目备注高度的兼容包装与保存动作；备注卡片在 ui/pages/overview。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	overviewpage "cc.banmao.portal/portal/internal/ui/pages/overview"
)

// 备注框尺寸常量留在视图包；这里保留短名，既有测试与调用点不变。
const (
	notesMinHeight  = overviewpage.NotesMinHeight
	notesMaxHeight  = overviewpage.NotesMaxHeight
	notesLineHeight = overviewpage.NotesLineHeight
	notesPadding    = overviewpage.NotesPadding
)

// notesAreaHeight 按内容行数估算备注框高度（包装视图包，保持既有测试与调用点不变）。
//
// 参数：
//   - text：当前备注文本。
//
// 返回：估算出的高度（DIP）。
func notesAreaHeight(text string) float32 { return overviewpage.NotesAreaHeight(text) }

// bumpAndSave 记录项目内容刚被修改（界面控件已就地写入字段）并落盘。
//
// 参数：
//   - id：项目 ID。
func (a *App) bumpAndSave(id string) {
	a.store.Bump(id)
	a.persist()
}
