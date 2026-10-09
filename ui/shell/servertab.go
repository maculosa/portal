package shell

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"portal/store"
)

// serverTabPage 构建项目页的「服务器」页签：左侧引用列表，右侧命令区与实时输出。
// 与任务页一样自管滚动，外层不再套 Scroll。
func (a *App) serverTabPage(c *ui.Context, p *store.Project) {
	s := a.remoteStateOf(p.ID)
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
func (a *App) remoteListPane(c *ui.Context, p *store.Project, s *remoteState) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Padding(4, 10).Children(func() {
		ui.Text(c, "本项目引用的服务器").FontSize(12).TextColor(t.TextMuted)
		a.remoteRefList(c, p, s)
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, "＋ 引用服务器").Clicked() {
				s.adding = !s.adding
			}
			if a.hasDanglingRefs(p) && ui.Button(c, "清理已移除的引用").Clicked() {
				a.cleanDanglingRefs(p.ID)
			}
		})
		if s.adding {
			a.remoteCandidates(c, p, s)
		}
	})
}

// remoteRefList 构建引用列表：状态标记 + 名称，点选查看，双击即运行。
func (a *App) remoteRefList(c *ui.Context, p *store.Project, s *remoteState) {
	t := c.Theme()
	s.listRow = remoteRowIndex(p.Servers, s.selected)
	s.list.Selected = &s.listRow
	s.list.Key = func(i int) any { return p.Servers[i].ServerID }
	s.list.Label = func(i int) string { return a.remoteRefName(p.Servers[i]) }

	list := ui.List(c, &s.list, len(p.Servers), func(i int) {
		ref := p.Servers[i]
		srv, ok := a.store.ServerByID(ref.ServerID)
		a.remoteRefRow(c, ref, srv, ok, s.runs[ref.ServerID])
	}).Grow(1).Label("服务器列表")
	list.Children(func() {
		if len(p.Servers) == 0 {
			ui.Text(c, "还没有引用服务器，点「＋ 引用服务器」添加").FontSize(12).TextColor(t.TextMuted).Padding(10)
		}
	})
	if list.Changed() && s.listRow >= 0 && s.listRow < len(p.Servers) {
		s.selected = p.Servers[s.listRow].ServerID
	}
	if list.Submitted() && s.listRow >= 0 && s.listRow < len(p.Servers) {
		a.runRemote(p.ID, p.Servers[s.listRow].ServerID)
	}
}

// remoteRefRow 构建引用列表的一行：状态标记与名称，第二行是状态说明；
// 服务器已删除时显示占位行。
func (a *App) remoteRefRow(c *ui.Context, ref store.ProjectServer, srv *store.Server, found bool, run *execRun) {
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

// remoteRowStatus 返回引用列表行的状态说明；已移除的服务器给出清理提示。
func remoteRowStatus(found bool, run *execRun) string {
	if !found {
		return "引用已失效，可一键清理"
	}
	return remoteStatusText(run)
}

// remoteRefName 返回引用列表里显示的名称；服务器已删除时返回占位名。
func (a *App) remoteRefName(ref store.ProjectServer) string {
	if srv, ok := a.store.ServerByID(ref.ServerID); ok {
		return srv.Name
	}
	return "已移除的服务器"
}

// remoteRowIndex 返回选中服务器在引用列表里的行号；不在列表里时返回 -1。
func remoteRowIndex(refs []store.ProjectServer, serverID string) int {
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
func (a *App) remoteCandidates(c *ui.Context, p *store.Project, s *remoteState) {
	t := c.Theme()
	cands := a.unreferencedServers(p)
	ui.Column(c).Gap(4).Padding(8).Radius(8).Border(1, t.Border).Children(func() {
		if len(cands) == 0 {
			ui.Text(c, "全局库里没有更多可引用的服务器").FontSize(12).TextColor(t.TextMuted)
			if ui.Button(c, "去新建服务器").Clicked() {
				a.router.Push(serverNewRoute)
			}
			return
		}
		ui.Text(c, "选择要引用的服务器").FontSize(12).TextColor(t.TextMuted)
		for _, srv := range cands {
			if ui.Button(c, srv.Name).Label("引用 " + srv.Name).Clicked() {
				a.addRemoteRef(p.ID, srv.ID)
			}
		}
	})
}

// remoteDetailPane 构建右侧面板：工具行、命令区、历史下拉与输出面板；
// 没有选中引用时给出引导，服务器已删除时提供清理入口。
func (a *App) remoteDetailPane(c *ui.Context, p *store.Project, s *remoteState) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(10).Padding(4, 10).Children(func() {
		ref, ok := projectRefOf(p, s.selected)
		if !ok {
			ui.Text(c, "还没有选中服务器，点左侧的服务器查看输出，双击即运行").FontSize(12).TextColor(t.TextMuted)
			return
		}
		srv, found := a.store.ServerByID(ref.ServerID)
		if !found {
			a.removedRefPane(c, p.ID)
			return
		}
		a.remoteToolbar(c, p, srv)
		run := s.runs[srv.ID]
		_, color := remoteStatusMarker(t, run)
		ui.Text(c, remoteStatusText(run)).FontSize(12).TextColor(color)
		a.remoteCommandRow(c, p, s, srv)
		a.remoteHistoryRow(c, s, srv.ID)
		outputPanel(c, run, "命令输出")
	})
}

// removedRefPane 构建服务器已被删除时的占位内容：说明并一键清理引用。
func (a *App) removedRefPane(c *ui.Context, projectID string) {
	t := c.Theme()
	ui.Column(c).Gap(10).Children(func() {
		ui.Text(c, "这台服务器已被删除").FontSize(15).Bold()
		ui.Text(c, "引用已失效，清理后列表不再显示它").FontSize(12).TextColor(t.TextMuted)
		if ui.Button(c, "清理引用").Clicked() {
			a.cleanDanglingRefs(projectID)
		}
	})
}

// remoteToolbar 构建工具行：服务器名与目标，以及测试连接 / 在终端中打开 / 移除引用。
func (a *App) remoteToolbar(c *ui.Context, p *store.Project, srv *store.Server) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, srv.Name).FontSize(15).Bold().SingleLine()
		ui.Text(c, remoteTargetText(srv)).FontSize(12).TextColor(t.TextMuted).Grow(1)
		if ui.Button(c, "测试连接").Clicked() {
			a.testConnection(srv.ID)
		}
		if ui.Button(c, "在终端中打开").Clicked() {
			a.openServerTerminal(srv.ID)
		}
		if ui.Button(c, "移除引用").Clicked() {
			a.removeRemoteRef(p.ID, srv.ID)
		}
	})
}

// remoteTargetText 返回工具行显示的目标：deploy@host:22（端口为 0 时省略）。
func remoteTargetText(srv *store.Server) string {
	text := srv.Host
	if srv.User != "" {
		text = srv.User + "@" + text
	}
	if srv.Port > 0 {
		text += ":" + strconv.Itoa(srv.Port)
	}
	return text
}

// remoteCommandRow 构建命令行：单行输入（回车即运行）、运行 / 停止、清空与复制。
func (a *App) remoteCommandRow(c *ui.Context, p *store.Project, s *remoteState, srv *store.Server) {
	run := s.runs[srv.ID]
	running := run != nil && run.status == statusRunning
	// 目标为空（外部改动数据）时不允许运行：ssh 无目标可用。
	ready := strings.TrimSpace(s.cmd) != "" && strings.TrimSpace(srv.Host) != ""
	ui.Column(c).Gap(6).Children(func() {
		a.remoteDirInput(c, p, srv)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			input := ui.TextInput(c, &s.cmd).Placeholder("远端命令，回车即运行").Label("远端命令").Font("monospace").Grow(1)
			if input.Submitted() && ready {
				a.runRemote(p.ID, srv.ID)
			}
			if running {
				if ui.Button(c, "停止").Clicked() {
					a.stopRemote(p.ID, srv.ID)
				}
			} else if ui.PrimaryButton(c, "运行").Disabled(!ready).Clicked() {
				a.runRemote(p.ID, srv.ID)
			}
			if ui.Button(c, "清空").Clicked() {
				a.clearRemoteOutput(p.ID, srv.ID)
			}
			if ui.Button(c, "复制").Clicked() {
				a.copyRemoteOutput(c, p.ID, srv.ID)
			}
		})
	})
}

// remoteDirInput 构建项目在这台服务器上的远端目录输入：留空时用服务器的默认目录。
// 就地写入项目引用并落盘（与项目名称的编辑方式一致）。
func (a *App) remoteDirInput(c *ui.Context, p *store.Project, srv *store.Server) {
	i := projectRefIndex(p, srv.ID)
	if i < 0 {
		return
	}
	input := ui.TextInput(c, &p.Servers[i].Dir).
		Placeholder("远端目录：留空用服务器的默认目录（" + dirOrLogin(srv.Dir) + "）").
		Label("项目远端目录").Font("monospace").Width(420)
	if input.Changed() {
		a.persist()
	}
}

// dirOrLogin 返回服务器默认目录的说明文案：为空时表示远端登录目录。
func dirOrLogin(dir string) string {
	if dir == "" {
		return "登录目录"
	}
	return dir
}

// projectRefIndex 返回项目里对某台服务器的引用下标；未引用时返回 -1。
func projectRefIndex(p *store.Project, serverID string) int {
	for i, ref := range p.Servers {
		if ref.ServerID == serverID {
			return i
		}
	}
	return -1
}

// remoteHistoryRow 构建历史下拉：每台服务器最近执行的命令，选中即填入命令输入。
func (a *App) remoteHistoryRow(c *ui.Context, s *remoteState, serverID string) {
	t := c.Theme()
	hist := s.history[serverID]
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "最近").FontSize(12).TextColor(t.TextMuted)
		if len(hist) == 0 {
			// 历史为空时下拉不可用，只作提示。
			none := "暂无历史"
			ui.Select(c, &none, []string{none}).Label("历史命令").Disabled(true)
			return
		}
		if ui.Select(c, &s.historySel, hist).Label("历史命令").Changed() {
			s.cmd = s.historySel
		}
	})
}
