// 文件：servertab.go
// 功能：项目服务器页签的引用列表、详情与历史。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"time"

	"github.com/egoist/mygo/ui"

	"portal/internal/storage"
	"portal/internal/ui/widget"
	"portal/ui/shell/exec"
)

// serverTabPage 构建项目页的「服务器」页签：左侧引用列表，右侧命令区与实时输出。
// 与任务页一样自管滚动，外层不再套 Scroll。
func (a *App) serverTabPage(c *ui.Context, p *storage.Project) {
	s := a.remoteStateOf(p.ID)
	a.serverTabShortcuts(c, p, s)
	if s.selected == "" && len(p.Servers) > 0 {
		s.selected = p.Servers[0].ServerID // 首次进入选中第一个引用，右侧直接可用
	}
	if s.runningCount() > 0 {
		c.After(time.Second) // 有命令在运行时每秒重绘一次，让耗时持续走动
	}
	ui.Split(c, &a.remotePaneW,
		func() { a.remoteListPane(c, p, s) },
		func() { a.remoteDetailPane(c, p, s) },
	).Fill()
}

// remoteListPane 构建左侧面板：引用列表与「＋ 引用服务器」入口。
func (a *App) remoteListPane(c *ui.Context, p *storage.Project, s *remoteState) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Padding(4, 10).Children(func() {
		ui.Text(c, "本项目引用的服务器").FontSize(12).TextColor(t.TextMuted)
		a.remoteRefList(c, p, s)
		ui.Row(c).Gap(8).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: plusIcon, text: "引用服务器", meaning: "从全局服务器库里引用一台服务器",
			}).Clicked() {
				s.adding = !s.adding
			}
			if a.hasDanglingRefs(p) && a.iconButton(c, buttonSpec{
				icon: unlinkIcon, text: "清理已移除的引用", meaning: "移除指向已删除服务器的引用",
			}).Clicked() {
				a.cleanDanglingRefs(p.ID)
			}
		})
		if s.adding {
			a.remoteCandidates(c, p, s)
		}
	})
}

// remoteRefList 构建引用列表：状态标记 + 名称，点选查看，双击即运行。
func (a *App) remoteRefList(c *ui.Context, p *storage.Project, s *remoteState) {
	t := c.Theme()
	s.listRow = remoteRowIndex(p.Servers, s.selected)
	s.list.Selected = &s.listRow
	s.list.Key = func(i int) any { return p.Servers[i].ServerID }
	s.list.Label = func(i int) string { return a.remoteRefName(p.Servers[i]) }

	var list *ui.Element
	widget.WithNeutralSelection(c, func() {
		list = ui.List(c, &s.list, len(p.Servers), func(i int) {
			ref := p.Servers[i]
			srv, ok := a.store.ServerByID(ref.ServerID)
			a.remoteRefRow(c, ref, srv, ok, s.runs[ref.ServerID])
		})
	})
	list.Grow(1).Label("服务器列表")
	list.Children(func() {
		if len(p.Servers) == 0 {
			ui.Text(c, "还没有引用服务器，点「引用服务器」添加").FontSize(12).TextColor(t.TextMuted).Padding(10)
		}
	})
	if list.Changed() && s.listRow >= 0 && s.listRow < len(p.Servers) {
		a.followBatchSwitch(p.ID, p.Servers[s.listRow].ServerID) // 手动切服务器即停止批次跟随
		s.selected = p.Servers[s.listRow].ServerID
	}
	if list.Submitted() && s.listRow >= 0 && s.listRow < len(p.Servers) {
		a.runRemote(p.ID, p.Servers[s.listRow].ServerID)
	}
}

// remoteRefRow 构建引用列表的一行：状态标记与名称，第二行是状态说明；
// 服务器已删除时显示占位行。
func (a *App) remoteRefRow(c *ui.Context, ref storage.ProjectServer, srv *storage.Server, found bool, run *exec.Run) {
	t := c.Theme()
	name := "已移除的服务器"
	marker, color := "!", t.Danger
	if found {
		marker, color = remoteStatusMarker(t, run)
		name = srv.Name
	}
	ui.Column(c).Gap(2).Padding(6, 8).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, marker).FontSize(12).TextColor(color).Width(14)
			ui.Text(c, name).SingleLine().Grow(1)
		})
		if meta := remoteRowStatus(found, run); meta != "" {
			ui.Text(c, meta).FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
	})
}

// remoteRowStatus 返回引用列表行的状态说明；已移除的服务器给出清理提示，
// 空闲（未运行）时为空——列表不必每行重复「未运行」。
func remoteRowStatus(found bool, run *exec.Run) string {
	if !found {
		return "引用已失效，可一键清理"
	}
	if isConnectFailure(run) {
		return "连接失败 · " + elapsedText(run.Elapsed())
	}
	return listStatusText(run)
}

// remoteRefName 返回引用列表里显示的名称；服务器已删除时返回占位名。
func (a *App) remoteRefName(ref storage.ProjectServer) string {
	if srv, ok := a.store.ServerByID(ref.ServerID); ok {
		return srv.Name
	}
	return "已移除的服务器"
}

// remoteRowIndex 返回选中服务器在引用列表里的行号；不在列表里时返回 -1。
func remoteRowIndex(refs []storage.ProjectServer, serverID string) int {
	if serverID == "" {
		return -1
	}
	for i, ref := range refs {
		if ref.ServerID == serverID {
			return i
		}
	}
	return -1
}

// remoteCandidates 构建可引用的服务器清单，点击即加入引用。
func (a *App) remoteCandidates(c *ui.Context, p *storage.Project, s *remoteState) {
	t := c.Theme()
	cands := a.unreferencedServers(p)
	widget.Card(ui.Column(c).Gap(4).Padding(8), t).Children(func() {
		if len(cands) == 0 {
			ui.Text(c, "全局库里没有更多可引用的服务器").FontSize(12).TextColor(t.TextMuted)
			if a.iconButton(c, buttonSpec{
				icon: plusIcon, text: "去新建服务器", meaning: "到服务器模块新建一台服务器",
			}).Clicked() {
				a.router.Push(serverNewRoute)
			}
			return
		}
		ui.Text(c, "选择要引用的服务器").FontSize(12).TextColor(t.TextMuted)
		for _, srv := range cands {
			if a.iconButton(c, buttonSpec{
				icon: serverIcon, text: srv.Name, label: "引用 " + srv.Name,
				meaning: "把 " + srv.Name + " 引用到本项目",
			}).Clicked() {
				a.addRemoteRef(p.ID, srv.ID)
			}
		}
	})
}

// remoteDetailPane 构建右侧面板：顶部信息条、远端命令与部署两个小节、输出区；
// 没有选中引用时给出引导，服务器已删除时提供清理入口。
func (a *App) remoteDetailPane(c *ui.Context, p *storage.Project, s *remoteState) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(10).Padding(4, 10).Children(func() {
		ref, ok := projectRefOf(p, s.selected)
		if !ok {
			// 一条引用都没有时，引导指向「引用服务器」入口而不是空列表。
			if len(p.Servers) == 0 {
				ui.Text(c, "引用服务器后，这里执行远端命令与部署").FontSize(12).TextColor(t.TextMuted)
			} else {
				ui.Text(c, "点左侧选择服务器，查看输出；双击即运行").FontSize(12).TextColor(t.TextMuted)
			}
			return
		}
		srv, found := a.store.ServerByID(ref.ServerID)
		if !found {
			a.removedRefPane(c, p.ID)
			return
		}
		a.remoteToolbar(c, p, srv)
		ui.Divider(c)
		a.remoteCommandBlock(c, p, s, srv)
		ui.Divider(c)
		a.deployBlock(c, p, s, srv)
		ui.Divider(c)
		a.remoteOutputBlock(c, p, s, srv)
	})
}

// removedRefPane 构建服务器已被删除时的占位内容：说明并一键清理引用。
func (a *App) removedRefPane(c *ui.Context, projectID string) {
	t := c.Theme()
	ui.Column(c).Gap(10).Children(func() {
		ui.Text(c, "这台服务器已被删除").FontSize(15).Bold()
		ui.Text(c, "引用已失效，清理后列表不再显示它").FontSize(12).TextColor(t.TextMuted)
		if a.iconButton(c, buttonSpec{
			icon: unlinkIcon, text: "清理引用", meaning: "移除这条已失效的服务器引用",
		}).Clicked() {
			a.cleanDanglingRefs(projectID)
		}
	})
}

// projectRefIndex 返回项目里对某台服务器的引用下标；未引用时返回 -1。
func projectRefIndex(p *storage.Project, serverID string) int {
	for i, ref := range p.Servers {
		if ref.ServerID == serverID {
			return i
		}
	}
	return -1
}
