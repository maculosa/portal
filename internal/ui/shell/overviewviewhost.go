// 文件：overviewviewhost.go
// 功能：把 App 的项目概览能力适配成视图包需要的宿主接口（overviewpage.Host）。
//       视图包只依赖接口，因此 ui/pages/overview 不会反向引用外壳。
// 作者：Portal
// 日期：2026-11-15

package shell

import (
	"os"
	"time"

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
func (a *App) OverviewTrackNotes(c *ui.Context, p *domain.Project, area ui.Element) {
	a.notesCtl.Track(c, p, area)
}

// OverviewNotesPreview 报告备注卡片是否处于 Markdown 只读预览态。
//
// 参数：
//   - p：当前项目。
//
// 返回：预览态为 true。
func (a *App) OverviewNotesPreview(p *domain.Project) bool {
	a.notesCtl.Sync(p)
	return a.notesCtl.Preview()
}

// OverviewSetNotesPreview 切换备注卡片的编辑 / 预览态并请求重绘。
//
// 参数：
//   - p：当前项目；
//   - on：true 进入 Markdown 预览，false 回到编辑。
func (a *App) OverviewSetNotesPreview(p *domain.Project, on bool) {
	a.notesCtl.Sync(p)
	a.notesCtl.SetPreview(on)
	a.invalidate()
}

// OverviewNotesMarkdown 以只读方式渲染备注的 Markdown 预览。
//
// 参数：
//   - c：当前帧上下文；
//   - text：备注原文。
func (a *App) OverviewNotesMarkdown(c *ui.Context, text string) {
	a.noteOverviewMarkdown(c, text)
}

// OverviewButton 构建概览页上的「图标 + 文字」按钮。
//
// 参数：
//   - c：当前帧上下文；
//   - b：按钮描述。
//
// 返回：可链式判断点击的按钮。
func (a *App) OverviewButton(c *ui.Context, b overviewpage.Button) ui.Element {
	return a.iconButton(c, buttonSpec{
		icon: b.Icon, action: b.Action, text: b.Text, label: b.Label, meaning: b.Meaning, primary: b.Primary,
	})
}

// OverviewIconOnlyButton 构建概览页上的纯图标按钮。
//
// 参数与返回值同 OverviewButton。
func (a *App) OverviewIconOnlyButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) ui.Element {
	return a.iconOnlyButton(c, ic, action, label, meaning)
}

// OverviewCopyPath 把项目路径复制到剪贴板并提示。
//
// 参数：
//   - c：当前帧上下文；
//   - p：当前项目。
func (a *App) OverviewCopyPath(c *ui.Context, p *domain.Project) {
	c.WriteClipboard(p.Path)
	a.notifySuccess("路径已复制到剪贴板")
}

// OverviewRuns 返回项目的全部运行记录（最新在前）。
func (a *App) OverviewRuns(p *domain.Project) []overviewpage.Run {
	recs := a.store.ProjectRuns(p.ID)
	out := make([]overviewpage.Run, 0, len(recs))
	for _, r := range recs {
		state := overviewpage.RunSuccess
		switch {
		case r.Status == domain.RunStatusStopped:
			state = overviewpage.RunStopped
		case r.Code != 0:
			state = overviewpage.RunFailed
		}
		dur := r.EndedAt.Sub(r.StartedAt)
		if dur < 0 {
			dur = 0
		}
		out = append(out, overviewpage.Run{
			TaskID: r.TaskID, Name: r.TaskName, Command: r.Command,
			State: state, StartedAt: r.StartedAt, EndedAt: r.EndedAt, Duration: dur,
		})
	}
	return out
}

// OverviewRunWindow 返回运行统计的时间窗口（14 或 30 天）。
func (a *App) OverviewRunWindow(*domain.Project) int {
	if a.ovWindow == 30 {
		return 30
	}
	return 14
}

// OverviewSetRunWindow 切换运行统计的时间窗口。
func (a *App) OverviewSetRunWindow(_ *domain.Project, days int) {
	if days == 30 {
		a.ovWindow = 30
		return
	}
	a.ovWindow = 14
}

// OverviewRunTask 运行指定任务并切到任务页。
func (a *App) OverviewRunTask(p *domain.Project, taskID string) {
	a.taskCtl.EnsureLoaded(p.ID)
	if s := a.taskCtl.StateOf(p.ID); s.RunFor(taskID) == nil {
		a.taskCtl.Start(p.ID, taskID)
	}
	a.router.Push(projectRoute(p.ID, tabNames[1]))
	a.invalidate()
}

// OverviewTaskRunning 报告指定任务是否正在运行。
func (a *App) OverviewTaskRunning(p *domain.Project, taskID string) bool {
	return a.taskCtl.StateOf(p.ID).RunFor(taskID) != nil
}

// OverviewOpenTasks 切到当前项目的任务页。
func (a *App) OverviewOpenTasks(p *domain.Project) { a.overviewTab(p, tabNames[1]) }

// OverviewOpenGit 切到当前项目的 Git 页。
func (a *App) OverviewOpenGit(p *domain.Project) { a.overviewTab(p, tabNames[2]) }

// OverviewOpenDocs 切到当前项目的文档页。
func (a *App) OverviewOpenDocs(p *domain.Project) { a.overviewTab(p, tabNames[docTabIndex]) }

// OverviewOpenServers 切到当前项目的服务器页。
func (a *App) OverviewOpenServers(p *domain.Project) { a.overviewTab(p, tabNames[4]) }

// overviewTab 切到当前项目的指定页签。
func (a *App) overviewTab(p *domain.Project, tab string) {
	a.router.Push(projectRoute(p.ID, tab))
	a.invalidate()
}

// OverviewOpenServer 打开某台服务器的详情页。
func (a *App) OverviewOpenServer(serverID string) {
	a.router.Push(serverRoute(serverID))
	a.invalidate()
}

// OverviewDeploy 返回项目最近一次部署的快照；没有记录时 Found 为 false。
func (a *App) OverviewDeploy(p *domain.Project) overviewpage.Deploy {
	recs := a.store.ProjectDeploys(p.ID)
	if len(recs) == 0 {
		return overviewpage.Deploy{}
	}
	r := recs[0]
	out := overviewpage.Deploy{
		Found:       true,
		ServerID:    r.ServerID,
		ServerName:  r.ServerName,
		Release:     r.Release,
		Commit:      r.Commit,
		FailedStage: r.Stage,
		Build:       r.Config.Build != "",
		Health:      r.Config.Health,
		StartedAt:   r.StartedAt,
		EndedAt:     r.EndedAt,
		Duration:    r.EndedAt.Sub(r.StartedAt),
	}
	switch r.Status {
	case domain.DeployStatusFailed:
		out.State = overviewpage.DeployFailed
	case domain.DeployStatusStopped:
		out.State = overviewpage.DeployStopped
	default:
		out.State = overviewpage.DeploySucceeded
	}
	if out.Duration <= 0 {
		var total time.Duration
		for _, s := range r.Stages {
			total += time.Duration(s.DurationMS) * time.Millisecond
		}
		out.Duration = total
	}
	for _, s := range r.Stages {
		out.Stages = append(out.Stages, s.Step)
	}
	if srv, ok := a.store.ServerByID(r.ServerID); ok {
		out.Host = srv.Host
		out.Env = srv.Company
		if out.Env == "" {
			out.Env = srv.Region
		}
	}
	return out
}

// OverviewOwnerCount 返回归属下的项目数。
func (a *App) OverviewOwnerCount(owner string) int {
	if owner == "" {
		return 0
	}
	n := 0
	for _, p := range a.store.Projects() {
		if p.Owner == owner {
			n++
		}
	}
	return n
}

// OverviewGoLabel 返回当前运行时版本标签，如「Go 1.27」。
func (a *App) OverviewGoLabel() string { return goVersionLabel() }

// OverviewHome 返回用户主目录，用于把路径缩短成 ~/…。
func (a *App) OverviewHome() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}
