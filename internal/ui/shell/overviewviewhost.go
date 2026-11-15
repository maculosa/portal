// 文件：overviewviewhost.go
// 功能：把 App 的项目概览能力适配成视图包需要的宿主接口（overviewpage.Host）。
//       视图包只依赖接口，因此 ui/pages/overview 不会反向引用外壳。
// 作者：Portal
// 日期：2026-11-15

package shell

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/dock"
	overviewpage "cc.banmao.portal/portal/internal/ui/pages/overview"
)

// 编译期断言：App 实现了项目概览视图的宿主接口。
var _ overviewpage.Host = (*App)(nil)

// overview 构建项目概览页：状态摘要、项目信息与备注两栏。
//
// 参数：
//   - c：当前帧上下文；
//   - p：当前项目。
func (a *App) overview(c *ui.Context, p *domain.Project) { overviewpage.Page(c, a, p) }

// OverviewProbe 返回项目的探测快照。
//
// 参数：
//   - p：当前项目。
//
// 返回：视图层的探测快照。
func (a *App) OverviewProbe(p *domain.Project) overviewpage.Probe {
	info, found, probing := a.probeCtl.State(p.ID)
	return overviewpage.Probe{
		Found:      found,
		Probing:    probing,
		PathExists: info.PathExists,
		Err:        info.Err,
		Info: overviewpage.Info{
			IsGit:  info.IsGit,
			Branch: info.Branch,
			Dirty:  info.Dirty,
			Stacks: info.Stacks,
		},
	}
}

// OverviewStartProbe 重新探测项目目录。
//
// 参数：
//   - p：当前项目。
func (a *App) OverviewStartProbe(p *domain.Project) { a.probeCtl.Start(p.ID) }

// OverviewEditing 报告项目信息是否处于编辑态。
//
// 参数：
//   - p：当前项目。
//
// 返回：该项目的元信息处于编辑态时为 true。
func (a *App) OverviewEditing(p *domain.Project) bool { return a.formsCtl.MetaEditing == p.ID }

// OverviewSetEditing 进入 / 退出项目信息编辑态。
//
// 参数：
//   - p：当前项目；
//   - editing：true 进入编辑，false 退出。
func (a *App) OverviewSetEditing(p *domain.Project, editing bool) {
	if editing {
		a.formsCtl.MetaEditing = p.ID
		return
	}
	a.formsCtl.MetaEditing = ""
}

// OverviewTagDraft 返回标签输入框的会话草稿。
//
// 返回：草稿字符串指针。
func (a *App) OverviewTagDraft() *string { return &a.formsCtl.TagDraft }

// OverviewOwners 返回归属清单。
//
// 返回：全部归属名。
func (a *App) OverviewOwners() []string { return a.store.Owners() }

// OverviewOwnerOptions 返回归属下拉的选项。
//
// 参数：
//   - current：当前归属值（不在清单时并入，避免打开表单就丢值）。
//
// 返回：下拉选项。
func (a *App) OverviewOwnerOptions(current string) []string {
	return ownerOptions(a.store.Owners(), current)
}

// OverviewOwnerLabel 把归属值转成下拉显示值。
//
// 参数：
//   - owner：归属值。
//
// 返回：显示文本（空值显示为占位）。
func (a *App) OverviewOwnerLabel(owner string) string { return ownerChoiceLabel(owner) }

// OverviewOwnerValue 把下拉显示值转回归属值。
//
// 参数：
//   - choice：下拉显示值。
//
// 返回：归属值（占位还原为空串）。
func (a *App) OverviewOwnerValue(choice string) string { return ownerChoiceValue(choice) }

// OverviewSave 记录项目内容已被修改并落盘。
//
// 参数：
//   - p：当前项目。
func (a *App) OverviewSave(p *domain.Project) { a.bumpAndSave(p.ID) }

// OverviewSetOwner 修改项目所属并落盘。
//
// 参数：
//   - p：当前项目；
//   - owner：新的归属值。
func (a *App) OverviewSetOwner(p *domain.Project, owner string) {
	a.store.Update(p.ID, func(q *domain.Project) { q.Owner = owner })
	a.persist()
}

// OverviewAddTag 添加标签并落盘。
//
// 参数：
//   - p：当前项目；
//   - tag：标签文本。
func (a *App) OverviewAddTag(p *domain.Project, tag string) { a.addTag(p, tag) }

// OverviewRemoveTag 移除指定下标的标签并落盘。
//
// 参数：
//   - p：当前项目；
//   - index：标签下标。
func (a *App) OverviewRemoveTag(p *domain.Project, index int) { a.removeTag(p, index) }

// OverviewOpen 用外部程序打开路径。
//
// 参数：
//   - kind：打开方式；
//   - path：目标路径。
func (a *App) OverviewOpen(kind overviewpage.OpenKind, path string) {
	a.openIn(dockOpenKind(kind), path)
}

// dockOpenKind 把视图层的打开方式映射回平台枚举。
//
// 参数：
//   - kind：视图层打开方式。
//
// 返回：dock 包对应的打开方式。
func dockOpenKind(kind overviewpage.OpenKind) dock.OpenKind {
	switch kind {
	case overviewpage.OpenTerminal:
		return dock.KindTerminal
	case overviewpage.OpenEditor:
		return dock.KindEditor
	default:
		return dock.KindFinder
	}
}

// OverviewNotesText 返回项目备注的当前文本指针（读取前会与项目同步）。
//
// 参数：
//   - p：当前项目。
//
// 返回：控制器持有的备注文本指针。
func (a *App) OverviewNotesText(p *domain.Project) *string {
	a.notesCtl.Sync(p)
	return a.notesCtl.Text()
}

// OverviewTrackNotes 接管备注编辑区。
//
// 参数：
//   - c：当前帧上下文；
//   - p：当前项目；
//   - area：备注编辑区元素。
func (a *App) OverviewTrackNotes(c *ui.Context, p *domain.Project, area *ui.Element) {
	a.notesCtl.Track(c, p, area)
}

// OverviewButton 构建概览页上的「图标 + 文字」按钮。
//
// 参数：
//   - c：当前帧上下文；
//   - b：按钮描述。
//
// 返回：可链式判断点击的按钮。
func (a *App) OverviewButton(c *ui.Context, b overviewpage.Button) *ui.Element {
	return a.iconButton(c, buttonSpec{
		icon: b.Icon, text: b.Text, label: b.Label, meaning: b.Meaning, primary: b.Primary,
	})
}

// OverviewIconOnlyButton 构建概览页上的纯图标按钮。
//
// 参数与返回值同 OverviewButton。
func (a *App) OverviewIconOnlyButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) *ui.Element {
	return a.iconOnlyButton(c, ic, action, label, meaning)
}
