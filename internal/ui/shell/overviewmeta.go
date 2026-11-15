// 文件：overviewmeta.go
// 功能：项目标签的增删动作；概览页的信息表单在 ui/pages/overview。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"slices"
	"strings"

	"cc.banmao.portal/portal/internal/domain"
)

// addTag 添加标签：忽略空串与重复，成功后清空输入草稿并落盘。
//
// 参数：
//   - p：当前项目；
//   - tag：标签文本。
func (a *App) addTag(p *domain.Project, tag string) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return
	}
	a.formsCtl.TagDraft = ""
	if slices.Contains(p.Tags, tag) {
		a.notifyError("标签已存在：" + tag)
		return
	}
	a.store.Update(p.ID, func(q *domain.Project) { q.Tags = append(q.Tags, tag) })
	a.persist()
}

// removeTag 移除指定下标的标签并落盘。
//
// 参数：
//   - p：当前项目；
//   - index：标签下标。
func (a *App) removeTag(p *domain.Project, index int) {
	a.store.Update(p.ID, func(q *domain.Project) {
		if index >= 0 && index < len(q.Tags) {
			q.Tags = slices.Delete(q.Tags, index, index+1)
		}
	})
	a.persist()
}
