// 文件：sidebarsort.go
// 功能：侧栏排序的纯逻辑：项目与账号的上下移动、跨分组移动与展示顺序。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"slices"
)

// moveAccountTo 处理拖拽落到某张卡片上：把拖拽的账号移到目标账号的位置（同段才生效）。
func (a *App) moveAccountTo(draggedID, targetID string) {
	a.applyAccountOrder(accountMoveOrder(a.store.Accounts(), draggedID, targetID))
}

// moveAccountToSectionEnd 处理拖拽落到列表空白：把账号移到所在段的末尾。
func (a *App) moveAccountToSectionEnd(draggedID string) {
	a.applyAccountOrder(accountMoveToSectionEnd(a.store.Accounts(), draggedID))
}

// applyAccountOrder 把新的显示顺序写回账号库并落盘；nil（无效拖拽）时什么都不做。
func (a *App) applyAccountOrder(ids []string) {
	if ids == nil || !a.store.SetAccountOrder(ids) {
		return
	}
	a.persist()
}

// accountMoveOrder 计算把 draggedID 移到 targetID 位置后的显示顺序。
// 两个账号必须同属置顶区或同一个普通分组；跨区 / 跨组、找不到或落到自己身上返回 nil。
// 返回完整的扁平显示顺序，可直接交给 Store.SetAccountOrder 回写。
func accountMoveOrder(accounts []domain.Account, draggedID, targetID string) []string {
	display := accountsInListOrder(accounts)
	from, to := accountIndex(display, draggedID), accountIndex(display, targetID)
	if from < 0 || to < 0 || from == to {
		return nil
	}
	if !accountSameDragSection(display[from], display[to]) {
		return nil // 跨置顶区 / 跨分组拖拽无效：分组由右键菜单维护
	}
	return accountIDs(moveInDisplay(display, from, to))
}

// accountMoveToSectionEnd 计算把 draggedID 移到所在段末尾后的显示顺序；
// 找不到账号或已在段末时返回 nil。
func accountMoveToSectionEnd(accounts []domain.Account, draggedID string) []string {
	display := accountsInListOrder(accounts)
	from := accountIndex(display, draggedID)
	if from < 0 {
		return nil
	}
	end := from
	for i := from + 1; i < len(display); i++ {
		if !accountSameDragSection(display[from], display[i]) {
			break
		}
		end = i
	}
	if from == end {
		return nil
	}
	return accountIDs(moveInDisplay(display, from, end))
}

// accountSameDragSection 报告两个账号是否允许直接拖拽换位：
// 必须同时处于置顶区，或同属一个普通分组（含都未分组）。
func accountSameDragSection(a, b domain.Account) bool {
	aPinned, bPinned := !a.PinnedAt.IsZero(), !b.PinnedAt.IsZero()
	if aPinned != bPinned {
		return false
	}
	if aPinned {
		return true
	}
	return domain.NormalizeAccountGroup(a.Group) == domain.NormalizeAccountGroup(b.Group)
}

// moveInDisplay 返回把下标 from 的元素移动到下标 to 后的新顺序
// （拖拽项占据 to 处元素的位置，其余顺移）；项目与账号列表共用。
func moveInDisplay[T any](display []T, from, to int) []T {
	moved := display[from]
	display = slices.Delete(display, from, from+1)
	return slices.Insert(display, to, moved)
}

// accountIndex 返回账号在清单里的下标；找不到返回 -1。
func accountIndex(accounts []domain.Account, id string) int {
	return slices.IndexFunc(accounts, func(a domain.Account) bool { return a.ID == id })
}

// accountIDs 取出账号清单的 ID 序列。
func accountIDs(accounts []domain.Account) []string {
	ids := make([]string, 0, len(accounts))
	for _, acc := range accounts {
		ids = append(ids, acc.ID)
	}
	return ids
}

// moveProjectTo 处理拖拽落到某个项目上：把拖拽的项目移到目标项目的位置（同组才生效）。
func (a *App) moveProjectTo(draggedID, targetID string) {
	a.applyProjectOrder(projectMoveOrder(a.store.Projects(), draggedID, targetID))
}

// applyProjectOrder 把新的显示顺序写回项目清单并落盘；nil（无效拖拽）时什么都不做。
func (a *App) applyProjectOrder(ids []string) {
	if ids == nil || !a.store.SetProjectOrder(ids) {
		return
	}
	a.persist()
}

// projectMoveOrder 计算把 draggedID 移到 targetID 位置后的显示顺序。
// 两者必须同段：都置顶，或都未置顶且同属一个标签组（第一个标签相同，含都未分组）；
// 跨段 / 跨组、找不到或落到自己身上返回 nil。返回完整的显示顺序（与侧栏渲染一致），
// 可直接交给 Store.SetProjectOrder 回写。
func projectMoveOrder(projects []domain.Project, draggedID, targetID string) []string {
	display := projectDisplayOrder(projects)
	from, to := projectIndex(display, draggedID), projectIndex(display, targetID)
	if from < 0 || to < 0 || from == to {
		return nil
	}
	if !projectSameSection(display[from], display[to]) {
		return nil
	}
	return projectIDs(moveInDisplay(display, from, to))
}

// projectSameSection 报告两个项目是否属于同一拖拽范围：都置顶，或都未置顶且
// 归属相同（都未归属按同组算）。
func projectSameSection(a, b domain.Project) bool {
	aPinned, bPinned := !a.PinnedAt.IsZero(), !b.PinnedAt.IsZero()
	if aPinned != bPinned {
		return false
	}
	if aPinned {
		return true
	}
	return projectOwner(a) == projectOwner(b)
}

// projectDisplayOrder 返回项目列表的完整显示顺序（与侧栏渲染一致）：
// 置顶区（库内顺序）+ 各归属组（组间按归属名排序、未归属最后；组内按库内顺序，
// 有归属的单项目分组同样按标题成组）+ 「未归属」的孤项平铺在最后。
func projectDisplayOrder(projects []domain.Project) []domain.Project {
	var pinned, rest []domain.Project
	for _, p := range projects {
		if p.PinnedAt.IsZero() {
			rest = append(rest, p)
		} else {
			pinned = append(pinned, p)
		}
	}
	out := pinned
	var singles []domain.Project
	for _, g := range groupByOwner(rest) {
		if len(g.projects) == 1 && g.title == unowned {
			singles = append(singles, g.projects[0]) // 与渲染一致：未归属的孤项平铺在最后
			continue
		}
		out = append(out, g.projects...)
	}
	return append(out, singles...)
}

// projectIndex 返回项目在清单里的下标；找不到返回 -1。
func projectIndex(projects []domain.Project, id string) int {
	return slices.IndexFunc(projects, func(p domain.Project) bool { return p.ID == id })
}

// projectIDs 取出项目清单的 ID 序列。
func projectIDs(projects []domain.Project) []string {
	ids := make([]string, 0, len(projects))
	for _, p := range projects {
		ids = append(ids, p.ID)
	}
	return ids
}
