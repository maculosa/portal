// 文件：serverdeploytab.go
// 功能：服务器页签的命令、部署参数与输出区块。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/shell/exec"
	remotepkg "cc.banmao.portal/portal/internal/ui/shell/remote"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// remoteCommandBlock 构建「远端命令」小节：标题行右侧紧贴运行状态，
// 下面是远端目录、命令行与最近历史。
func (a *App) remoteCommandBlock(c *ui.Context, p *domain.Project, s *remotepkg.State, srv *domain.Server) {
	run := s.Runs[srv.ID]
	_, color := remoteStatusMarker(c.Theme(), run)
	widget.SectionHead(c, "远端命令", remoteStatusText(run), color)
	a.remoteCommandRow(c, p, s, srv)
	a.remoteHistoryRow(c, s, srv.ID)
}

// deployBlock 构建「部署」小节：标题行右侧紧贴部署状态，下一行是一键部署 / 停止与
// 参数折叠；参数区展开后就地编辑并落盘（与远端目录同一做法）。
func (a *App) deployBlock(c *ui.Context, p *domain.Project, s *remotepkg.State, srv *domain.Server) {
	run := s.Deploys[srv.ID]
	running := run != nil && run.Status == exec.StatusRunning
	widget.SectionHead(c, "部署", deployStatusText(run), deployStatusColor(c.Theme(), run))
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if running {
			if a.iconOnlyButton(c, stopIcon, actServerDeploy, "停止部署", "停止正在进行的部署").Clicked() {
				a.remoteCtl.StopDeploy(p.ID, srv.ID)
			}
		} else {
			if a.primaryIconOnlyButton(c, rocketIcon, actServerDeploy, "一键部署",
				"构建、上传、切换、发布并做健康检查").Clicked() {
				a.remoteCtl.StartDeploy(p.ID, srv.ID)
			}
			if a.iconOnlyButton(c, undoIcon, "", "回滚上一版", "把线上版本回滚到上一个版本").Clicked() {
				a.remoteCtl.AskRollback(p.ID, srv.ID)
			}
		}
		toggle := "部署参数"
		toggleMeaning := "展开部署参数"
		if s.ShowDeploy {
			toggleMeaning = "收起部署参数"
		}
		// 前一个按钮在运行 / 空闲之间切换，用 Key 固定参数按钮的身份，避免丢点击。
		if a.iconOnlyButton(c, slidersIcon, "", toggle, toggleMeaning).
			Key("deploy-toggle").Clicked() {
			s.ShowDeploy = !s.ShowDeploy
		}
		ui.Spacer(c)
		widget.FieldHint(c, "构建 → 上传 → 切换 → 发布 → 健康检查，可在参数里配置")
	})
	if len(p.Servers) >= 2 || (s.Batch != nil && !s.Batch.Done) {
		a.deployBatchRow(c, p, s)
	}
	if s.ShowDeploy {
		a.deployParams(c, p, s, srv)
	}
}

// remoteOutputBlock 构建输出区：标题行放分段控件（命令输出 / 部署输出 / 部署历史），
// 下方是共用输出面板；部署开始时自动切到部署输出（在启动部署处切换）。
func (a *App) remoteOutputBlock(c *ui.Context, p *domain.Project, s *remotepkg.State, srv *domain.Server) {
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "输出").FontSize(13).FontWeight(600).Shrink(0)
		ui.Segmented(c, &s.OutView, "命令输出", "部署输出", "部署历史").Label("输出内容")
	})
	switch s.OutView {
	case outViewDeployHistory:
		a.deployHistoryBlock(c, p, s, srv)
	case outViewDeploy:
		deployOutputPanel(c, s.Deploys[srv.ID])
	default:
		outputPanel(c, s.Runs[srv.ID], "命令输出")
	}
}

// deployParams 构建部署参数区：构建命令、上传内容、排除规则、删除开关与发布后命令。
func (a *App) deployParams(c *ui.Context, p *domain.Project, s *remotepkg.State, srv *domain.Server) {
	i := remotepkg.RefIndex(p, srv.ID)
	if i < 0 {
		return
	}
	ref := &p.Servers[i]
	s.SyncExcludesDraft(srv.ID, ref)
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
				area := ui.TextArea(c, &s.ExcludesDraft).Placeholder("每行一条，如 node_modules、*.log").
					Font("monospace").Height(60).Grow(1)
				if area.Changed() {
					ref.Excludes = domain.ParseEnvLines(s.ExcludesDraft)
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
				s.SyncKeepDraft(srv.ID, ref)
				if ui.NumberInput(c, &s.KeepDraft, 0, 100, 1).Changed() {
					ref.KeepReleases = int(s.KeepDraft)
					a.persist()
				}
				widget.FieldHint(c, "0 表示不清理；当前版本与上一个版本始终保留")
			})
		})
	})
}

// remoteToolbar 构建顶部信息条：服务器名、目标文本、连接徽章，以及
// 测试连接 / 在终端中打开与 ⋯ 溢出菜单（移除引用收进 ⋯）。
func (a *App) remoteToolbar(c *ui.Context, p *domain.Project, srv *domain.Server) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		// 名称优先完整显示，空间不足时先压缩目标文本
		ui.Text(c, srv.Name).FontSize(15).Bold().SingleLine().Shrink(0)
		ui.Text(c, remoteTargetText(srv)).FontSize(12).TextColor(t.TextMuted).SingleLine()
		a.connectionBadge(c, srv.ID)
		ui.Spacer(c)
		if a.iconOnlyButton(c, plugIcon, "", "测试连接", "测试与这台服务器的 SSH 连接").Clicked() {
			a.serverCtl.TestConnection(srv.ID)
		}
		if a.iconOnlyButton(c, terminalIcon, "", "在终端中打开", "为这台服务器打开系统终端").Clicked() {
			a.serverCtl.OpenTerminal(srv.ID)
		}
		overflowMenu(c, "更多远端操作", "更多远端操作", func(m *ui.Menu) {
			if m.Item("移除引用").Chosen() {
				a.remoteCtl.AskRemoveRemoteRef(p, srv)
			}
		})
	})
}

// remoteTargetText 返回信息条显示的目标：deploy@host:22（端口为 0 时省略）。
func remoteTargetText(srv *domain.Server) string {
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
func (a *App) remoteCommandRow(c *ui.Context, p *domain.Project, s *remotepkg.State, srv *domain.Server) {
	run := s.Runs[srv.ID]
	running := run != nil && run.Status == exec.StatusRunning
	// 目标为空（外部改动数据）时不允许运行：ssh 无目标可用。
	ready := strings.TrimSpace(s.Cmd) != "" && strings.TrimSpace(srv.Host) != ""
	ui.Column(c).Gap(6).Children(func() {
		a.remoteDirInput(c, p, srv)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			input := ui.TextInput(c, &s.Cmd).Placeholder("回车即运行").Label("远端命令").Font("monospace").Grow(1)
			if input.Submitted() && ready {
				a.remoteCtl.RunRemote(p.ID, srv.ID)
			}
			if running {
				if a.iconOnlyButton(c, stopIcon, actServerRun, "停止", "停止远端命令").Clicked() {
					a.remoteCtl.StopRemote(p.ID, srv.ID)
				}
			} else if a.iconOnlyButton(c, playIcon, actServerRun, "运行", "在服务器上运行远端命令").
				Disabled(!ready).Clicked() {
				// 次要样式：页面的唯一主色按钮留给「一键部署」。
				a.remoteCtl.RunRemote(p.ID, srv.ID)
			}
			if a.iconOnlyButton(c, eraserIcon, "", "清空", "清空远端命令输出").Clicked() {
				a.remoteCtl.ClearRemoteOutput(p.ID, srv.ID)
			}
			if a.iconOnlyButton(c, copyIcon, "", "复制", "复制远端命令输出到剪贴板").Clicked() {
				a.copyRemoteOutput(c, p.ID, srv.ID)
			}
		})
	})
}

// remoteDirInput 构建项目在这台服务器上的远端目录输入：留空时用服务器的默认目录。
// 就地写入项目引用并落盘（与项目名称的编辑方式一致）。
func (a *App) remoteDirInput(c *ui.Context, p *domain.Project, srv *domain.Server) {
	i := remotepkg.RefIndex(p, srv.ID)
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

// remoteHistoryRow 构建历史下拉：每台服务器最近执行的命令，选中即填入命令输入。
func (a *App) remoteHistoryRow(c *ui.Context, s *remotepkg.State, serverID string) {
	t := c.Theme()
	hist := s.History[serverID]
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "最近").FontSize(12).TextColor(t.TextMuted)
		if len(hist) == 0 {
			// 历史为空时下拉不可用，只作提示。
			none := "暂无历史"
			ui.Select(c, &none, []string{none}).Label("历史命令").Disabled(true)
			return
		}
		if ui.Select(c, &s.HistorySel, hist).Label("历史命令").Changed() {
			s.Cmd = s.HistorySel
		}
	})
}
