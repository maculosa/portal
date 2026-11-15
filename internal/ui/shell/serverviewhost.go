// 文件：serverviewhost.go
// 功能：把 App 的内部能力适配成项目「服务器」页签视图需要的宿主接口（serverpage.Host）。
//       视图包只依赖接口，因此 ui/pages/server 不会反向引用外壳。
// 作者：Portal
// 日期：2026-11-15

package shell

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/storage"
	serverpage "cc.banmao.portal/portal/internal/ui/pages/server"
	serverspage "cc.banmao.portal/portal/internal/ui/pages/servers"
	"cc.banmao.portal/portal/internal/ui/remotestate"
	"cc.banmao.portal/portal/internal/ui/serverstate"
)

// 编译期断言：App 实现了项目服务器页签视图的宿主接口。
var _ serverpage.Host = (*App)(nil)

// RemoteController 返回远端执行与部署的状态控制器。
//
// 返回：应用持有的远端控制器。
func (a *App) RemoteController() *remotestate.Controller {
	return a.remoteCtl
}

// RemotePaneWidth 返回引用列表宽度的可写指针，拖拽结果由退出时统一落盘。
//
// 返回：指向面板宽度状态的指针。
func (a *App) RemotePaneWidth() *float32 {
	return &a.layoutCtl.Remote
}

// RemoteShortcuts 注册服务器页签快捷键（运行 / 停止、部署 / 停止部署）。
//
// 参数：
//   - c：界面上下文；
//   - p：当前项目；
//   - s：服务器页签状态。
func (a *App) RemoteShortcuts(c *ui.Context, p *domain.Project, s *remotestate.State) {
	a.serverTabShortcuts(c, p, s)
}

// ServerController 返回服务器模块的控制器。
//
// 返回：应用持有的服务器控制器。
func (a *App) ServerController() *serverstate.Controller {
	return a.serverCtl
}

// ServerButton 构建服务器页签上的「图标 + 文字」按钮。
//
// 参数：
//   - c：界面上下文；
//   - b：按钮描述。
//
// 返回：可链式判断点击的按钮。
func (a *App) ServerButton(c *ui.Context, b serverpage.Button) *ui.Element {
	return a.iconButton(c, buttonSpec{
		icon: b.Icon, action: b.Action, text: b.Text,
		label: b.Label, meaning: b.Meaning, primary: b.Primary,
	})
}

// ServerIconButton 构建服务器页签上的纯图标按钮。
//
// 参数：
//   - c：界面上下文；
//   - ic：按钮图标；
//   - action：快捷键动作 ID，空字符串表示没有快捷键；
//   - label：无障碍名；
//   - meaning：气泡说明。
//
// 返回：可链式判断点击的按钮。
func (a *App) ServerIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) *ui.Element {
	return a.iconOnlyButton(c, ic, action, label, meaning)
}

// ServerPrimaryIconButton 构建服务器页签上的主色纯图标按钮。
//
// 参数：
//   - c：界面上下文；
//   - ic：按钮图标；
//   - action：快捷键动作 ID，空字符串表示没有快捷键；
//   - label：无障碍名；
//   - meaning：气泡说明。
//
// 返回：可链式判断点击的按钮。
func (a *App) ServerPrimaryIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) *ui.Element {
	return a.primaryIconOnlyButton(c, ic, action, label, meaning)
}

// ServerOverflowMenu 构建服务器页签上的「⋯」溢出菜单按钮。
//
// 参数：
//   - c：界面上下文；
//   - label：无障碍名；
//   - tooltip：悬浮提示；
//   - build：向菜单里添加条目。
func (a *App) ServerOverflowMenu(c *ui.Context, label, tooltip string, build func(m *ui.Menu)) {
	overflowMenu(c, label, tooltip, build)
}

// ServerConnectionBadge 构建连接状态徽章（复用服务器库页的实现）。
//
// 参数：
//   - c：界面上下文；
//   - serverID：服务器 ID。
func (a *App) ServerConnectionBadge(c *ui.Context, serverID string) {
	serverspage.ConnectionBadge(c, a.serverCtl, serverID)
}

// DeployRuns 返回某台服务器的部署历史（最新在前）。
//
// 参数：
//   - projectID：项目 ID；
//   - serverID：服务器 ID。
//
// 返回：该项目的部署记录。
func (a *App) DeployRuns(projectID, serverID string) []domain.DeployRecord {
	return a.store.DeployRuns(projectID, serverID)
}

// DeployHistoryLimit 返回每台服务器保留的部署记录条数上限。
//
// 返回：历史记录条数上限。
func (a *App) DeployHistoryLimit() int {
	return storage.DeployHistoryLimit
}

// CopyRemoteOutput 把某台服务器的整段输出复制到剪贴板；没有输出时提示。
//
// 参数：
//   - c：界面上下文；
//   - projectID：项目 ID；
//   - serverID：服务器 ID。
func (a *App) CopyRemoteOutput(c *ui.Context, projectID, serverID string) {
	run := a.remoteCtl.StateOf(projectID).Runs[serverID]
	text := ""
	if run != nil {
		text = run.Out.Text()
	}
	if text == "" {
		a.notify("没有可复制的输出")
		return
	}
	c.WriteClipboard(text)
	a.notifySuccess("已复制输出到剪贴板")
}

// CopyDeployOutput 把一条部署记录的输出复制到剪贴板；没有输出时提示。
//
// 参数：
//   - c：界面上下文；
//   - rec：部署记录。
func (a *App) CopyDeployOutput(c *ui.Context, rec domain.DeployRecord) {
	text := strings.Join(rec.Lines, "\n")
	if text == "" {
		a.notify("这条记录没有可复制的输出")
		return
	}
	c.WriteClipboard(text)
	a.notifySuccess("已复制部署输出到剪贴板")
}

// ShowServerLibrary 跳转到服务器库的新建页。
func (a *App) ShowServerLibrary() {
	a.router.Push(serverNewRoute)
}
