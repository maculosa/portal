package shell

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"portal/internal/storage"
	"portal/internal/ui/widget"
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
func (a *App) remoteRefRow(c *ui.Context, ref storage.ProjectServer, srv *storage.Server, found bool, run *execRun) {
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
func remoteRowStatus(found bool, run *execRun) string {
	if !found {
		return "引用已失效，可一键清理"
	}
	if isConnectFailure(run) {
		return "连接失败 · " + elapsedText(run.elapsed())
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

// remoteCommandBlock 构建「远端命令」小节：标题行右侧紧贴运行状态，
// 下面是远端目录、命令行与最近历史。
func (a *App) remoteCommandBlock(c *ui.Context, p *storage.Project, s *remoteState, srv *storage.Server) {
	run := s.runs[srv.ID]
	_, color := remoteStatusMarker(c.Theme(), run)
	sectionHead(c, "远端命令", remoteStatusText(run), color)
	a.remoteCommandRow(c, p, s, srv)
	a.remoteHistoryRow(c, s, srv.ID)
}

// deployBlock 构建「部署」小节：标题行右侧紧贴部署状态，下一行是一键部署 / 停止与
// 参数折叠；参数区展开后就地编辑并落盘（与远端目录同一做法）。
func (a *App) deployBlock(c *ui.Context, p *storage.Project, s *remoteState, srv *storage.Server) {
	run := s.deploys[srv.ID]
	running := run != nil && run.status == statusRunning
	sectionHead(c, "部署", deployStatusText(run), deployStatusColor(c.Theme(), run))
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if running {
			if a.iconOnlyButton(c, stopIcon, actServerDeploy, "停止部署", "停止正在进行的部署").Clicked() {
				a.stopDeploy(p.ID, srv.ID)
			}
		} else {
			if a.primaryIconOnlyButton(c, rocketIcon, actServerDeploy, "一键部署",
				"构建、上传、切换、发布并做健康检查").Clicked() {
				a.startDeploy(p.ID, srv.ID)
			}
			if a.iconOnlyButton(c, undoIcon, "", "回滚上一版", "把线上版本回滚到上一个版本").Clicked() {
				a.askRollback(p.ID, srv.ID)
			}
		}
		toggle := "部署参数"
		toggleMeaning := "展开部署参数"
		if s.showDeploy {
			toggleMeaning = "收起部署参数"
		}
		// 前一个按钮在运行 / 空闲之间切换，用 Key 固定参数按钮的身份，避免丢点击。
		if a.iconOnlyButton(c, slidersIcon, "", toggle, toggleMeaning).
			Key("deploy-toggle").Clicked() {
			s.showDeploy = !s.showDeploy
		}
		ui.Spacer(c)
		fieldHint(c, "构建 → 上传 → 切换 → 发布 → 健康检查，可在参数里配置")
	})
	if len(p.Servers) >= 2 || (s.batch != nil && !s.batch.done) {
		a.deployBatchRow(c, p, s)
	}
	if s.showDeploy {
		a.deployParams(c, p, s, srv)
	}
}

// remoteOutputBlock 构建输出区：标题行放分段控件（命令输出 / 部署输出 / 部署历史），
// 下方是共用输出面板；部署开始时自动切到部署输出（在启动部署处切换）。
func (a *App) remoteOutputBlock(c *ui.Context, p *storage.Project, s *remoteState, srv *storage.Server) {
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "输出").FontSize(13).FontWeight(600).Shrink(0)
		ui.Segmented(c, &s.outView, "命令输出", "部署输出", "部署历史").Label("输出内容")
	})
	switch s.outView {
	case outViewDeployHistory:
		a.deployHistoryBlock(c, p, s, srv)
	case outViewDeploy:
		deployOutputPanel(c, s.deploys[srv.ID])
	default:
		outputPanel(c, s.runs[srv.ID], "命令输出")
	}
}

// deployParams 构建部署参数区：构建命令、上传内容、排除规则、删除开关与发布后命令。
func (a *App) deployParams(c *ui.Context, p *storage.Project, s *remoteState, srv *storage.Server) {
	i := projectRefIndex(p, srv.ID)
	if i < 0 {
		return
	}
	ref := &p.Servers[i]
	s.syncExcludesDraft(srv.ID, ref)
	ui.Column(c).Padding(10).Radius(c.Theme().Radius).Border(1, c.Theme().Border).Children(func() {
		ui.Form(c, func() {
			// 注意：Field 的内容列是垂直布局，TextInput 必须用 FillWidth 撑宽；
			// 用 Grow(1) 会在垂直方向生效，输入框宽度塌陷为 0 而不可见。
			ui.Field(c, "构建命令", func() {
				if ui.TextInput(c, &ref.Build).Placeholder("在项目根执行，留空跳过").
					Font("monospace").FillWidth().Changed() {
					a.persist()
				}
			})
			ui.Field(c, "上传内容", func() {
				if ui.TextInput(c, &ref.Source).Placeholder("项目内相对目录，留空为项目根").
					Font("monospace").FillWidth().Changed() {
					a.persist()
				}
			})
			ui.Field(c, "排除规则", func() {
				area := ui.TextArea(c, &s.excludesDraft).Placeholder("每行一条，如 node_modules、*.log").
					Font("monospace").Height(60).Grow(1)
				if area.Changed() {
					ref.Excludes = parseEnvLines(s.excludesDraft)
					a.persist()
				}
			})
			ui.Field(c, "删除远端多余文件", func() {
				if ui.Checkbox(c, &ref.DeleteExtraneous, "不可逆：会删掉远端目录里不在本地内容中的文件").
					Changed() {
					a.persist()
				}
			})
			ui.Field(c, "发布后命令", func() {
				if ui.TextInput(c, &ref.Post).Placeholder("在远端目录内执行，留空跳过").
					Font("monospace").FillWidth().Changed() {
					a.persist()
				}
			})
			ui.Field(c, "健康检查命令", func() {
				if ui.TextInput(c, &ref.Health).
					Placeholder("在 current 内执行，非 0 退出即失败；留空跳过，建议自带超时").
					Font("monospace").FillWidth().Changed() {
					a.persist()
				}
			})
			ui.Field(c, "健康检查失败自动回滚", func() {
				if ui.Checkbox(c, &ref.AutoRollback, "失败时把 current 切回上一个发布版本").
					Changed() {
					a.persist()
				}
			})
			ui.Field(c, "保留版本数", func() {
				s.syncKeepDraft(srv.ID, ref)
				if ui.NumberInput(c, &s.keepDraft, 0, 100, 1).Changed() {
					ref.KeepReleases = int(s.keepDraft)
					a.persist()
				}
				fieldHint(c, "0 表示不清理；当前版本与上一个版本始终保留")
			})
		})
	})
}

// syncExcludesDraft 把排除规则草稿与当前服务器的引用同步（切换服务器时重载）。
func (s *remoteState) syncExcludesDraft(serverID string, ref *storage.ProjectServer) {
	if s.excludesFor == serverID {
		return
	}
	s.excludesFor = serverID
	s.excludesDraft = strings.Join(ref.Excludes, "\n")
}

// syncKeepDraft 把保留版本数草稿与当前服务器的引用同步（切换服务器时重载）。
func (s *remoteState) syncKeepDraft(serverID string, ref *storage.ProjectServer) {
	if s.keepFor == serverID {
		return
	}
	s.keepFor = serverID
	s.keepDraft = float64(ref.KeepReleases)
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

// remoteToolbar 构建顶部信息条：服务器名、目标文本、连接徽章，以及
// 测试连接 / 在终端中打开与 ⋯ 溢出菜单（移除引用收进 ⋯）。
func (a *App) remoteToolbar(c *ui.Context, p *storage.Project, srv *storage.Server) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		// 名称优先完整显示，空间不足时先压缩目标文本
		ui.Text(c, srv.Name).FontSize(15).Bold().SingleLine().Shrink(0)
		ui.Text(c, remoteTargetText(srv)).FontSize(12).TextColor(t.TextMuted).SingleLine()
		a.connectionBadge(c, srv.ID)
		ui.Spacer(c)
		if a.iconOnlyButton(c, plugIcon, "", "测试连接", "测试与这台服务器的 SSH 连接").Clicked() {
			a.testConnection(srv.ID)
		}
		if a.iconOnlyButton(c, terminalIcon, "", "在终端中打开", "为这台服务器打开系统终端").Clicked() {
			a.openServerTerminal(srv.ID)
		}
		overflowMenu(c, "更多远端操作", "更多远端操作", func(m *ui.Menu) {
			if m.Item("移除引用").Chosen() {
				a.askRemoveRemoteRef(p, srv)
			}
		})
	})
}

// remoteTargetText 返回信息条显示的目标：deploy@host:22（端口为 0 时省略）。
func remoteTargetText(srv *storage.Server) string {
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
func (a *App) remoteCommandRow(c *ui.Context, p *storage.Project, s *remoteState, srv *storage.Server) {
	run := s.runs[srv.ID]
	running := run != nil && run.status == statusRunning
	// 目标为空（外部改动数据）时不允许运行：ssh 无目标可用。
	ready := strings.TrimSpace(s.cmd) != "" && strings.TrimSpace(srv.Host) != ""
	ui.Column(c).Gap(6).Children(func() {
		a.remoteDirInput(c, p, srv)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			input := ui.TextInput(c, &s.cmd).Placeholder("回车即运行").Label("远端命令").Font("monospace").Grow(1)
			if input.Submitted() && ready {
				a.runRemote(p.ID, srv.ID)
			}
			if running {
				if a.iconOnlyButton(c, stopIcon, actServerRun, "停止", "停止远端命令").Clicked() {
					a.stopRemote(p.ID, srv.ID)
				}
			} else if a.iconOnlyButton(c, playIcon, actServerRun, "运行", "在服务器上运行远端命令").
				Disabled(!ready).Clicked() {
				// 次要样式：页面的唯一主色按钮留给「一键部署」。
				a.runRemote(p.ID, srv.ID)
			}
			if a.iconOnlyButton(c, eraserIcon, "", "清空", "清空远端命令输出").Clicked() {
				a.clearRemoteOutput(p.ID, srv.ID)
			}
			if a.iconOnlyButton(c, copyIcon, "", "复制", "复制远端命令输出到剪贴板").Clicked() {
				a.copyRemoteOutput(c, p.ID, srv.ID)
			}
		})
	})
}

// remoteDirInput 构建项目在这台服务器上的远端目录输入：留空时用服务器的默认目录。
// 就地写入项目引用并落盘（与项目名称的编辑方式一致）。
func (a *App) remoteDirInput(c *ui.Context, p *storage.Project, srv *storage.Server) {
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
func projectRefIndex(p *storage.Project, serverID string) int {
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
