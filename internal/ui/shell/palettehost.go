// 文件：palettehost.go
// 功能：命令面板宿主适配：App 实现 palette.Host 的导航跳转与跨模块联动，
//       数据读取与通用能力复用既有 App 方法。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/ui/palettestate"
)

// 编译期断言：App 必须实现命令面板的宿主契约。
var _ palettestate.Host = (*App)(nil)

// CurrentProjectID 返回当前项目 ID；空串表示不在项目页。
//
// 返回：路由里的项目 ID。
func (a *App) CurrentProjectID() string { return a.currentProjectID() }

// OpenSettingsWindow 打开设置窗口（以独立窗口打开，不切模块）。
func (a *App) OpenSettingsWindow() { a.openSettingsWindow() }

// SwitchToProjects 切换到「项目」模块。
func (a *App) SwitchToProjects() { a.switchModule(moduleProjects) }

// SwitchToServers 切换到「服务器」模块。
func (a *App) SwitchToServers() { a.switchModule(moduleServers) }

// SwitchToAccounts 切换到「账号」模块。
func (a *App) SwitchToAccounts() { a.switchModule(moduleAccounts) }

// OpenProject 打开项目（记录最近打开时间并进入项目页）。
//
// 参数：
//   - id：项目 ID。
func (a *App) OpenProject(id string) { a.openProject(id) }

// OpenServer 跳到服务器详情页。
//
// 参数：
//   - id：服务器 ID。
func (a *App) OpenServer(id string) {
	a.router.Push(serverRoute(id))
	a.invalidate()
}

// OpenAccount 跳到账号详情页。
//
// 参数：
//   - id：账号 ID。
func (a *App) OpenAccount(id string) {
	a.router.Push(accountRoute(id))
	a.invalidate()
}

// OpenDoc 跳到项目的文档页并打开指定文件。
//
// 参数：
//   - projectID：项目 ID；
//   - rel：相对项目根的文件路径。
func (a *App) OpenDoc(projectID, rel string) {
	a.docCtl.EnsureLoaded(projectID)
	a.router.Push(projectRoute(projectID, tabNames[3]))
	a.docCtl.Open(projectID, rel)
	a.invalidate()
}

// OpenTaskTab 跳到项目的任务页签。
//
// 参数：
//   - projectID：项目 ID。
func (a *App) OpenTaskTab(projectID string) {
	a.router.Push(projectRoute(projectID, tabNames[1]))
	a.invalidate()
}

// OpenDeployTab 跳到项目的服务器页签（部署动作先跳转再确认）。
//
// 参数：
//   - projectID：项目 ID。
func (a *App) OpenDeployTab(projectID string) {
	a.router.Push(projectRoute(projectID, tabNames[4]))
	a.invalidate()
}

// NewTaskWithName 跳到当前项目的任务页并进入新建态。
//
// 参数：
//   - name：预填的任务名；空串表示不预填。
func (a *App) NewTaskWithName(name string) {
	pid := a.currentProjectID()
	if pid == "" {
		return
	}
	a.router.Push(projectRoute(pid, tabNames[1]))
	a.taskCtl.BeginCreate(pid)
	if name != "" {
		a.taskCtl.StateOf(pid).Edit.Name = name
	}
	a.invalidate()
}

// StartDeploy 启动「项目 → 指定服务器」的部署。
//
// 参数：
//   - projectID：项目 ID；
//   - serverID：目标服务器 ID。
func (a *App) StartDeploy(projectID, serverID string) {
	a.remoteCtl.StartDeploy(projectID, serverID)
}
