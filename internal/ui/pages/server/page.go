// 文件：page.go
// 功能：项目「服务器」页签的展示层结构：左侧引用列表，右侧命令区、部署区与输出。
//       只描述「长什么样」并读取传入的状态，不持有会话状态、不读写存储；
//       宿主能力（按钮、菜单、剪贴板、路由）通过 Host 接口注入。
// 作者：Portal
// 日期：2026-11-15

package server

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/exec"
	"cc.banmao.portal/portal/internal/ui/icon"
	"cc.banmao.portal/portal/internal/ui/pages/runview"
	"cc.banmao.portal/portal/internal/ui/remotestate"
	"cc.banmao.portal/portal/internal/ui/serverstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// 服务器页签用到的图标（随二进制发布的静态资源，包初始化时解析一次）。
var (
	plusIcon      = icon.Must("plus")
	playIcon      = icon.Must("play")
	stopIcon      = icon.Must("stop")
	unlinkIcon    = icon.Must("unlink")
	serverIcon    = icon.Must("server")
	plugIcon      = icon.Must("plug")
	terminalIcon  = icon.Must("terminal")
	rocketIcon    = icon.Must("rocket")
	undoIcon      = icon.Must("undo")
	slidersIcon   = icon.Must("sliders")
	eraserIcon    = icon.Must("eraser")
	copyIcon      = icon.Must("copy")
	refreshIcon   = icon.Must("refresh")
	trashIcon     = icon.Must("trash")
	arrowLeftIcon = icon.Must("arrow-left")
)

// Button 描述服务器页上的一个「图标 + 文字」按钮。
type Button struct {
	Icon    *ui.SVG // 左侧图标，必填
	Action  string  // 快捷键动作 ID，空字符串表示没有快捷键
	Text    string  // 可见文字（不含快捷键）
	Label   string  // 无障碍名，空时用 Text
	Meaning string  // 气泡里的含义说明，空时用 Text
	Primary bool    // 是否主色按钮
}

// Host 是服务器页签视图依赖的宿主能力，由应用外壳（*App）实现。
type Host interface {
	// RemoteController 返回远端执行与部署的状态控制器。
	RemoteController() *remotestate.Controller
	// RemotePaneWidth 返回引用列表宽度的可写指针，拖拽结果由外壳持久化。
	RemotePaneWidth() *float32
	// RemoteShortcuts 注册运行 / 部署快捷键（没有选中引用时忽略）。
	RemoteShortcuts(c *ui.Context, p *domain.Project, s *remotestate.State)
	// ServerController 返回服务器模块的控制器（连接测试结果）。
	ServerController() *serverstate.Controller
	// ServerByID 返回服务器的只读视图。
	ServerByID(id string) (*domain.Server, bool)
	// ServerButton 构建「图标 + 文字」按钮（含快捷键与气泡）。
	ServerButton(c *ui.Context, b Button) ui.Element
	// ServerIconButton 构建纯图标按钮。
	ServerIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) ui.Element
	// ServerPrimaryIconButton 构建主色纯图标按钮（页内唯一的主操作）。
	ServerPrimaryIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) ui.Element
	// ServerOverflowMenu 构建「⋯」溢出菜单按钮。
	ServerOverflowMenu(c *ui.Context, label, tooltip string, build func(m *ui.Menu))
	// ServerConnectionBadge 构建连接状态徽章（与服务器库页同款）。
	ServerConnectionBadge(c *ui.Context, serverID string)
	// DeployRuns 返回某台服务器的部署历史（最新在前）。
	DeployRuns(projectID, serverID string) []domain.DeployRecord
	// DeployRunByID 返回一条部署历史；记录已被清理时 ok 为 false。
	DeployRunByID(projectID, serverID, id string) (domain.DeployRecord, bool)
	// DeployHistoryLimit 返回每台服务器保留的部署记录条数上限。
	DeployHistoryLimit() int
	// Persist 把内存里的项目改动写入磁盘。
	Persist() bool
	// CopyRemoteOutput 复制某台服务器的整段输出；没有输出时提示。
	CopyRemoteOutput(c *ui.Context, projectID, serverID string)
	// CopyDeployOutput 复制一条部署记录的输出；没有输出时提示。
	CopyDeployOutput(c *ui.Context, rec domain.DeployRecord)
	// Notify 提示一条普通消息。
	Notify(msg string)
	// NotifySuccess 以成功样式提示一条消息。
	NotifySuccess(msg string)
	// ShowServerLibrary 跳转到服务器库的新建页。
	ShowServerLibrary()
}

// Page 构建项目页的「服务器」页签：左侧引用列表，右侧命令区与实时输出。
// 与任务页一样自管滚动，外层不再套 Scroll。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现；
//   - p：当前项目。
func Page(c *ui.Context, h Host, p *domain.Project) {
	ctl := h.RemoteController()
	s := ctl.StateOf(p.ID)
	h.RemoteShortcuts(c, p, s)
	if s.Selected == "" && len(p.Servers) > 0 {
		s.Selected = p.Servers[0].ServerID // 首次进入选中第一个引用，右侧直接可用
	}
	if s.RunningCount() > 0 {
		c.After(time.Second) // 有命令在运行时每秒重绘一次，让耗时持续走动
	}
	ui.Row(c).Grow(1).MinHeight(0).Gap(design.ColumnGap).
		Padding(design.ContentPadTop, design.ContentPadX, design.ContentPadBot, design.ContentPadX).
		Children(func() {
			listPane(c, h, p, s)
			detailPane(c, h, p, s)
			deployPane(c, h, p, s)
		})
}

// listPane 构建左侧引用面板：标题与计数、引用列表、引用入口与底部说明。
func listPane(c *ui.Context, h Host, p *domain.Project, s *remotestate.State) {
	t := c.Theme()
	ctl := h.RemoteController()
	width := float32(220)
	if w := h.RemotePaneWidth(); w != nil && *w > 0 {
		width = *w
	}
	online := 0
	for _, ref := range p.Servers {
		if _, ok := h.ServerByID(ref.ServerID); ok {
			online++
		}
	}
	panel := ui.Column(c).Width(width).Shrink(1).MinWidth(180).FillHeight()
	widget.Panel(panel, t).Children(func() {
		ui.Column(c).Fill().MinHeight(0).Clip().Children(func() {
			widget.PanelHead(c, "服务器", fmt.Sprintf("%d 台 · %d 台可用", len(p.Servers), online), func() {
				if h.ServerIconButton(c, plusIcon, "", "引用服务器",
					"从全局服务器库里引用一台服务器").Clicked() {
					s.Adding = !s.Adding
				}
			})
			if s.Adding {
				ui.Row(c).FillWidth().Shrink(0).Padding(0, design.SpaceMD, design.SpaceSM, design.SpaceMD).
					Children(func() { candidates(c, h, p, s) })
			}
			refList(c, h, p, s)
			if ctl.HasDanglingRefs(p) {
				ui.Row(c).FillWidth().Shrink(0).Padding(0, design.SpaceMD, design.SpaceSM, design.SpaceMD).
					Children(func() {
						if h.ServerButton(c, Button{
							Icon: unlinkIcon, Text: "清理已移除的引用", Meaning: "移除指向已删除服务器的引用",
						}).Clicked() {
							ctl.CleanDanglingRefs(p.ID)
						}
					})
			}
			widget.PanelFoot(c, "串行批量部署 · 失败即停可配置", nil)
		})
	})
}

// refList 构建引用列表：状态标记 + 名称，点选查看，双击即运行。
func refList(c *ui.Context, h Host, p *domain.Project, s *remotestate.State) {
	t := c.Theme()
	ctl := h.RemoteController()
	s.ListRow = remoteRowIndex(p.Servers, s.Selected)
	s.List.Selected = &s.ListRow
	s.List.Key = func(i int) any { return p.Servers[i].ServerID }
	s.List.Label = func(i int) string { return refName(h, p.Servers[i]) }

	var list ui.Element
	widget.WithNeutralSelection(c, func() {
		list = ui.List(c, &s.List, len(p.Servers), func(i int) {
			ref := p.Servers[i]
			srv, ok := h.ServerByID(ref.ServerID)
			refRow(c, ref, srv, ok, s.Runs[ref.ServerID])
		})
	})
	list.Grow(1).Label("服务器列表")
	list.Children(func() {
		if len(p.Servers) == 0 {
			ui.Text(c, "还没有引用服务器，点「引用服务器」添加").FontSize(12).TextColor(t.TextMuted).Padding(10)
		}
	})
	if list.Changed() && s.ListRow >= 0 && s.ListRow < len(p.Servers) {
		s.FollowBatchSwitch(p.Servers[s.ListRow].ServerID) // 手动切服务器即停止批次跟随
		s.Selected = p.Servers[s.ListRow].ServerID
	}
	if list.Submitted() && s.ListRow >= 0 && s.ListRow < len(p.Servers) {
		ctl.RunRemote(p.ID, p.Servers[s.ListRow].ServerID)
	}
}

// refRow 构建引用列表的一行：状态标记与名称，第二行是状态说明；
// 服务器已删除时显示占位行。
func refRow(c *ui.Context, ref domain.ProjectServer, srv *domain.Server, found bool, run *exec.Run) {
	t := c.Theme()
	name := "已移除的服务器"
	marker, color := "!", t.Danger
	if found {
		marker, color = remoteStatusMarker(t, run)
		name = srv.Name
	}
	ui.Column(c).Gap(2).Padding(design.SpaceXXS, design.SpaceSM).Children(func() {
		ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(28).Height(28).Radius(design.RadiusSM).
				Background(design.GraphiteInset()).Border(1, t.Border).
				Center().Children(func() {
				ui.Icon(c, serverIcon).FontSize(design.FontSmall).TextColor(color)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Row(c).Gap(design.SpaceXS).AlignItems(ui.Center).Children(func() {
					ui.Text(c, name).FontSize(design.FontCaption).FontWeight(500).
						TextColor(design.GraphiteText2()).SingleLine().Ellipsis("…").Grow(1)
					if marker != "●" {
						ui.Text(c, marker).FontSize(design.FontMicro).TextColor(color).Shrink(0)
					}
				})
				host := "已移除"
				if found {
					host = srv.Host
					if host == "" {
						host = remoteTargetText(srv)
					}
				}
				meta := host
				if status := remoteRowStatus(found, run); status != "" {
					meta += " · " + status
				}
				ui.Text(c, meta).Font("monospace").FontSize(design.FontMicro).
					TextColor(design.GraphiteText3()).SingleLine().Ellipsis("…")
				if group := domain.NormalizeProjectGroup(ref.Group); group != "" {
					ui.Text(c, "分组："+group).FontSize(design.FontMicro).
						TextColor(design.GraphiteText3()).SingleLine().Ellipsis("…")
				}
			})
		})
	})
}

// remoteRowStatus 返回引用列表行的状态说明；已移除的服务器给出清理提示，
// 空闲（未运行）时为空——列表不必每行重复「未运行」。
//
// 参数：
//   - found：服务器是否仍存在；
//   - run：运行状态，nil 表示未运行过。
//
// 返回：列表行的状态说明；空闲时为空串。
func remoteRowStatus(found bool, run *exec.Run) string {
	if !found {
		return "引用已失效，可一键清理"
	}
	if isConnectFailure(run) {
		return "连接失败 · " + runview.ElapsedText(run.Elapsed())
	}
	return runview.ListStatusText(run)
}

// refName 返回引用列表里显示的名称；服务器已删除时返回占位名。
//
// 参数：
//   - h：宿主能力；
//   - ref：项目对服务器的引用。
//
// 返回：服务器名或占位名。
func refName(h Host, ref domain.ProjectServer) string {
	if srv, ok := h.ServerByID(ref.ServerID); ok {
		return srv.Name
	}
	return "已移除的服务器"
}

// remoteRowIndex 返回选中服务器在引用列表里的行号；不在列表里时返回 -1。
//
// 参数：
//   - refs：项目的服务器引用；
//   - serverID：当前选中的服务器 ID。
//
// 返回：列表行号或 -1。
func remoteRowIndex(refs []domain.ProjectServer, serverID string) int {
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

// candidates 构建可引用的服务器清单，点击即加入引用。
func candidates(c *ui.Context, h Host, p *domain.Project, s *remotestate.State) {
	t := c.Theme()
	ctl := h.RemoteController()
	cands := ctl.UnreferencedServers(p)
	widget.Card(ui.Column(c).Gap(4).Padding(8), t).Children(func() {
		if len(cands) == 0 {
			ui.Text(c, "全局库里没有更多可引用的服务器").FontSize(12).TextColor(t.TextMuted)
			if h.ServerButton(c, Button{
				Icon: plusIcon, Text: "去新建服务器", Meaning: "到服务器模块新建一台服务器",
			}).Clicked() {
				h.ShowServerLibrary()
			}
			return
		}
		ui.Text(c, "选择要引用的服务器").FontSize(12).TextColor(t.TextMuted)
		for _, srv := range cands {
			if h.ServerButton(c, Button{
				Icon: serverIcon, Text: srv.Name, Label: "引用 " + srv.Name,
				Meaning: "把 " + srv.Name + " 引用到本项目",
			}).Clicked() {
				ctl.AddRemoteRef(p.ID, srv.ID)
			}
		}
	})
}

// detailPane 构建中间的远端会话面板：信息条、视图切换、命令栏、终端与运行信息。
func detailPane(c *ui.Context, h Host, p *domain.Project, s *remotestate.State) {
	t := c.Theme()
	panel := ui.Column(c).Grow(1).MinWidth(340).FillHeight()
	widget.Panel(panel, t).Children(func() {
		ui.Column(c).Fill().MinHeight(0).Clip().Children(func() {
			ref, ok := remotestate.ProjectRefOf(p, s.Selected)
			if !ok {
				ui.Column(c).Grow(1).Center().Children(func() {
					ui.Icon(c, terminalIcon).FontSize(26).TextColor(design.GraphiteDisabled())
					if len(p.Servers) == 0 {
						ui.Text(c, "引用服务器后，这里执行远端命令与部署").
							FontSize(design.FontSmall).TextColor(design.GraphiteText3())
					} else {
						ui.Text(c, "点左侧选择服务器，查看输出；双击即运行").
							FontSize(design.FontSmall).TextColor(design.GraphiteText3())
					}
				})
				return
			}
			srv, found := h.ServerByID(ref.ServerID)
			if !found {
				ui.Column(c).Padding(design.PanelPadY, design.PanelPadX).
					Children(func() { removedRefPane(c, h, p.ID) })
				return
			}
			sessionHead(c, h, p, s, srv)
			ui.Row(c).FillWidth().Shrink(0).Height(40).Padding(0, design.PanelPadX).
				BorderWidth(0, 0, 1, 0).BorderColor(t.Border).AlignItems(ui.Center).
				Gap(design.SpaceMD).Children(func() {
				ui.Text(c, "输出").FontSize(design.FontCaption).FontWeight(600).
					TextColor(t.Text).Shrink(0)
				ui.Segmented(c, &s.OutView, "命令输出", "部署输出", "部署历史").Label("输出内容")
				ui.Text(c, remoteStatusText(s.Runs[srv.ID])).FontSize(design.FontMicro).
					TextColor(design.GraphiteText3()).Grow(1)
			})
			sessionActions(c, h, p, s, srv)
			if s.ShowDeploy {
				ui.Scroll(c).Grow(1).MinHeight(0).Padding(design.PanelPadY, design.PanelPadX).
					Children(func() {
						deployParams(c, h, p, s, srv)
						if s.Batch != nil || len(p.Servers) > 1 {
							deployBatchRow(c, h, p, s)
						}
					})
				return
			}
			switch s.OutView {
			case remotestate.OutViewDeployHistory:
				ui.Column(c).Grow(1).MinHeight(0).Clip().Padding(design.PanelPadY, design.PanelPadX).
					Children(func() { deployHistoryBlock(c, h, p, s, srv) })
			case remotestate.OutViewDeploy:
				ui.Column(c).Grow(1).MinHeight(0).Padding(design.PanelPadY, design.PanelPadX).
					Children(func() { deployOutputPanel(c, s.Deploys[srv.ID]) })
				runFoot(c, srv, s.Runs[srv.ID], "部署")
			default:
				remoteBar(c, h, p, s, srv)
				ui.Column(c).Grow(1).MinHeight(0).Padding(design.SpaceSM, design.PanelPadX, 0,
					design.PanelPadX).Children(func() {
					ui.Column(c).Grow(1).MinHeight(0).Radius(design.RadiusMD).Clip().
						Background(design.GraphiteInset()).Border(1, t.Border).
						Children(func() { runview.OutputPanelFlat(c, s.Runs[srv.ID], "命令输出") })
				})
				runFoot(c, srv, s.Runs[srv.ID], "远端命令")
			}
		})
	})
}

// sessionActions 构建会话面板的部署区：标题与状态一行，操作按钮一行。
func sessionActions(c *ui.Context, h Host, p *domain.Project, s *remotestate.State, srv *domain.Server) {
	t := c.Theme()
	ctl := h.RemoteController()
	run := s.Deploys[srv.ID]
	running := run != nil && run.Status == exec.StatusRunning
	ui.Row(c).FillWidth().Shrink(0).Padding(design.SpaceSM, design.PanelPadX, 0,
		design.PanelPadX).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "部署").FontSize(design.FontCaption).FontWeight(600).TextColor(t.Text).
			Shrink(0)
		ui.Text(c, DeployStatusText(run)).FontSize(design.FontMicro).
			TextColor(deployStatusColor(t, run)).SingleLine().Ellipsis("…").Grow(1)
	})
	ui.Row(c).FillWidth().Shrink(0).Padding(design.SpaceXS, design.PanelPadX, design.SpaceXS,
		design.PanelPadX).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
		if running {
			if h.ServerButton(c, Button{
				Icon: stopIcon, Action: remotestate.ActionDeploy, Text: "停止部署",
				Meaning: "停止正在进行的部署",
			}).Clicked() {
				ctl.StopDeploy(p.ID, srv.ID)
			}
		} else if h.ServerButton(c, Button{
			Icon: rocketIcon, Action: remotestate.ActionDeploy, Text: "一键部署", Primary: true,
			Meaning: "构建、上传、切换、发布并做健康检查",
		}).Clicked() {
			ctl.StartDeploy(p.ID, srv.ID)
		}
		if !running {
			if h.ServerIconButton(c, undoIcon, "", "回滚上一版",
				"把线上版本回滚到上一个版本").Clicked() {
				ctl.AskRollback(p.ID, srv.ID)
			}
		}
		toggle := "展开部署参数"
		if s.ShowDeploy {
			toggle = "收起部署参数"
		}
		if h.ServerIconButton(c, slidersIcon, "", "部署参数", toggle).
			Key("deploy-toggle").Clicked() {
			s.ShowDeploy = !s.ShowDeploy
		}
		ui.Spacer(c)
	})
}

// sessionHead 构建会话面板顶部：服务器名、目标与目录、连接徽章和操作按钮。
func sessionHead(c *ui.Context, h Host, p *domain.Project, s *remotestate.State, srv *domain.Server) {
	t := c.Theme()
	ui.Row(c).FillWidth().Shrink(0).Padding(design.PanelPadY, design.PanelPadX,
		design.SpaceSM, design.PanelPadX).Gap(design.SpaceSM).AlignItems(ui.Center).
		Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, srv.Name).FontSize(design.FontTitle).FontWeight(600).
					TextColor(t.Text).SingleLine().Ellipsis("…")
				target := remoteTargetText(srv)
				if dir := dirOrLogin(srv.Dir); dir != "" {
					target += " · " + dir
				}
				ui.Text(c, target).Font("monospace").FontSize(design.FontMicro).
					TextColor(design.GraphiteText3()).SingleLine().Ellipsis("…")
			})
			h.ServerConnectionBadge(c, srv.ID)
			if h.ServerIconButton(c, plugIcon, "", "测试连接", "测试与这台服务器的 SSH 连接").Clicked() {
				h.ServerController().TestConnection(srv.ID)
			}
			if h.ServerIconButton(c, terminalIcon, "", "在终端中打开", "为这台服务器打开系统终端").Clicked() {
				h.ServerController().OpenTerminal(srv.ID)
			}
			if s.Deploys[srv.ID] == nil || s.Deploys[srv.ID].Status != exec.StatusRunning {
				if h.ServerIconButton(c, rocketIcon, remotestate.ActionDeploy, "部署到服务器", "构建、上传、切换并做健康检查").Clicked() {
					h.RemoteController().StartDeploy(p.ID, srv.ID)
				}
			}
			h.ServerOverflowMenu(c, "更多远端操作", "更多远端操作", func(m *ui.Menu) {
				if m.Item("移除引用").Chosen() {
					h.RemoteController().AskRemoveRemoteRef(p, srv)
				}
			})
		})
}

// remoteBar 构建命令栏：$ 提示、命令输入、运行 / 停止、清空与复制。
func remoteBar(c *ui.Context, h Host, p *domain.Project, s *remotestate.State, srv *domain.Server) {
	t := c.Theme()
	ctl := h.RemoteController()
	run := s.Runs[srv.ID]
	running := run != nil && run.Status == exec.StatusRunning
	ready := s.Cmd != "" && srv.Host != ""
	ui.Row(c).FillWidth().Shrink(0).Padding(design.PanelPadY, design.PanelPadX, 0,
		design.PanelPadX).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "$").Font("monospace").FontSize(design.FontSmall).
			TextColor(design.GraphiteAccent()).Shrink(0)
		input := ui.TextInput(c, &s.Cmd).Placeholder("输入远端命令，回车运行").Label("远端命令").
			Font("monospace").FontSize(design.FontSmall).Grow(1).MinWidth(0)
		if input.Submitted() && ready {
			ctl.RunRemote(p.ID, srv.ID)
		}
		if running {
			if h.ServerIconButton(c, stopIcon, remotestate.ActionRun, "停止", "停止远端命令").Clicked() {
				ctl.StopRemote(p.ID, srv.ID)
			}
		} else if h.ServerIconButton(c, playIcon, remotestate.ActionRun, "运行", "在服务器上运行远端命令").
			Disabled(!ready).Clicked() {
			ctl.RunRemote(p.ID, srv.ID)
		}
		if h.ServerIconButton(c, eraserIcon, "", "清空", "清空远端命令输出").Clicked() {
			ctl.ClearRemoteOutput(p.ID, srv.ID)
		}
		if h.ServerIconButton(c, copyIcon, "", "复制", "复制远端命令输出到剪贴板").Clicked() {
			h.CopyRemoteOutput(c, p.ID, srv.ID)
		}
	})
	ui.Column(c).FillWidth().Shrink(0).Padding(design.SpaceSM, design.PanelPadX, 0,
		design.PanelPadX).Gap(design.SpaceXS).Children(func() {
		dirInput(c, h, p, srv)
		historyRow(c, s, srv.ID)
	})
	_ = t
}

// runFoot 构建会话面板底部的四列运行信息：连接、耗时、退出码与视图说明。
func runFoot(c *ui.Context, srv *domain.Server, run *exec.Run, kind string) {
	t := c.Theme()
	elapsed, code := "—", "—"
	if run != nil {
		elapsed = runview.ElapsedText(run.Elapsed())
		if run.Status == exec.StatusExited || run.Status == exec.StatusFailed {
			code = fmt.Sprintf("%d", run.Code)
		}
	}
	ui.Row(c).FillWidth().Shrink(0).Height(design.SidebarFootHeight).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border).
		Padding(design.SpaceSM, design.PanelPadX).Gap(design.SpaceMD).Children(func() {
		footCell(c, "连接", remoteTargetText(srv))
		footCell(c, "耗时", elapsed)
		footCell(c, "退出码", code)
		footCell(c, "视图", kind)
	})
}

// footCell 构建运行信息里的一列：小标签 + 等宽值。
func footCell(c *ui.Context, label, value string) {
	ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
		ui.Text(c, label).FontSize(design.FontMicro).TextColor(design.GraphiteText3())
		ui.Text(c, value).Font("monospace").FontSize(design.FontMicro).
			TextColor(design.GraphiteText2()).SingleLine().Ellipsis("…")
	})
}

// removedRefPane 构建服务器已被删除时的占位内容：说明并一键清理引用。
func removedRefPane(c *ui.Context, h Host, projectID string) {
	t := c.Theme()
	ui.Column(c).Gap(10).Children(func() {
		ui.Text(c, "这台服务器已被删除").FontSize(15).Bold()
		ui.Text(c, "引用已失效，清理后列表不再显示它").FontSize(12).TextColor(t.TextMuted)
		if h.ServerButton(c, Button{
			Icon: unlinkIcon, Text: "清理引用", Meaning: "移除这条已失效的服务器引用",
		}).Clicked() {
			h.RemoteController().CleanDanglingRefs(projectID)
		}
	})
}
