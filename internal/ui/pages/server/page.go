// 文件：page.go
// 功能：项目「服务器」页签的展示层结构：左侧引用列表，右侧命令区、部署区与输出。
//       只描述「长什么样」并读取传入的状态，不持有会话状态、不读写存储；
//       宿主能力（按钮、菜单、剪贴板、路由）通过 Host 接口注入。
// 作者：Portal
// 日期：2026-11-15

package server

import (
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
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
	ServerButton(c *ui.Context, b Button) *ui.Element
	// ServerIconButton 构建纯图标按钮。
	ServerIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) *ui.Element
	// ServerPrimaryIconButton 构建主色纯图标按钮（页内唯一的主操作）。
	ServerPrimaryIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) *ui.Element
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
	ui.Split(c, h.RemotePaneWidth(),
		func() { listPane(c, h, p, s) },
		func() { detailPane(c, h, p, s) },
	).Fill()
}

// listPane 构建左侧面板：引用列表与「＋ 引用服务器」入口。
func listPane(c *ui.Context, h Host, p *domain.Project, s *remotestate.State) {
	t := c.Theme()
	ctl := h.RemoteController()
	ui.Column(c).Fill().Gap(8).Padding(4, 10).Children(func() {
		ui.Text(c, "本项目引用的服务器").FontSize(12).TextColor(t.TextMuted)
		refList(c, h, p, s)
		ui.Row(c).Gap(8).Children(func() {
			if h.ServerButton(c, Button{
				Icon: plusIcon, Text: "引用服务器", Meaning: "从全局服务器库里引用一台服务器",
			}).Clicked() {
				s.Adding = !s.Adding
			}
			if ctl.HasDanglingRefs(p) && h.ServerButton(c, Button{
				Icon: unlinkIcon, Text: "清理已移除的引用", Meaning: "移除指向已删除服务器的引用",
			}).Clicked() {
				ctl.CleanDanglingRefs(p.ID)
			}
		})
		if s.Adding {
			candidates(c, h, p, s)
		}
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

	var list *ui.Element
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

// detailPane 构建右侧面板：顶部信息条、远端命令与部署两个小节、输出区；
// 没有选中引用时给出引导，服务器已删除时提供清理入口。
func detailPane(c *ui.Context, h Host, p *domain.Project, s *remotestate.State) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(10).Padding(4, 10).Children(func() {
		ref, ok := remotestate.ProjectRefOf(p, s.Selected)
		if !ok {
			// 一条引用都没有时，引导指向「引用服务器」入口而不是空列表。
			if len(p.Servers) == 0 {
				ui.Text(c, "引用服务器后，这里执行远端命令与部署").FontSize(12).TextColor(t.TextMuted)
			} else {
				ui.Text(c, "点左侧选择服务器，查看输出；双击即运行").FontSize(12).TextColor(t.TextMuted)
			}
			return
		}
		srv, found := h.ServerByID(ref.ServerID)
		if !found {
			removedRefPane(c, h, p.ID)
			return
		}
		toolbar(c, h, p, srv)
		ui.Divider(c)
		commandBlock(c, h, p, s, srv)
		ui.Divider(c)
		deployBlock(c, h, p, s, srv)
		ui.Divider(c)
		outputBlock(c, h, p, s, srv)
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
