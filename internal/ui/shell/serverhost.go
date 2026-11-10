// 文件：serverhost.go
// 功能：把 App 的内部能力适配成服务器模块需要的宿主接口（server.Host）。
//       模块只依赖接口，迁移到子包后不会反向引用 shell。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/remote"
	serverpkg "cc.banmao.portal/portal/internal/ui/shell/server"
)

// 编译期断言：App 实现了服务器模块的宿主接口。
var _ serverpkg.Host = (*App)(nil)

// ServerByID 返回服务器的只读视图。
//
// 参数：
//   - id：服务器 ID。
//
// 返回：服务器指针与是否存在。
func (a *App) ServerByID(id string) (*domain.Server, bool) {
	return a.store.ServerByID(id)
}

// Servers 返回全部服务器。
//
// 返回：服务器列表。
func (a *App) Servers() []domain.Server {
	return a.store.Servers()
}

// Projects 返回全部项目。
//
// 返回：项目列表。
func (a *App) Projects() []domain.Project {
	return a.store.Projects()
}

// AddServer 新增服务器并返回落库后的记录。
//
// 参数：
//   - srv：待新增的服务器。
//
// 返回：带 ID 的服务器记录。
func (a *App) AddServer(srv domain.Server) domain.Server {
	return *a.store.AddServer(srv)
}

// UpdateServer 就地修改服务器。
//
// 参数：
//   - id：服务器 ID；
//   - fn：修改函数。
func (a *App) UpdateServer(id string, fn func(*domain.Server)) {
	a.store.UpdateServer(id, fn)
}

// RemoveServer 删除服务器。
//
// 参数：
//   - id：服务器 ID。
//
// 返回：是否删除成功。
func (a *App) RemoveServer(id string) bool {
	return a.store.RemoveServer(id)
}

// PinServer 置顶服务器。
//
// 参数：
//   - id：服务器 ID。
//
// 返回：是否置顶成功。
func (a *App) PinServer(id string) bool {
	return a.store.PinServer(id)
}

// UnpinServer 取消置顶。
//
// 参数：
//   - id：服务器 ID。
//
// 返回：是否取消成功。
func (a *App) UnpinServer(id string) bool {
	return a.store.UnpinServer(id)
}

// RemoveServerDeploys 删除某服务器的全部部署记录。
//
// 参数：
//   - id：服务器 ID。
//
// 返回：删除的条数。
func (a *App) RemoveServerDeploys(id string) int {
	return a.store.RemoveServerDeploys(id)
}

// SaveDeployHistory 把部署历史写入磁盘。
func (a *App) SaveDeployHistory() {
	a.saveDeployHistory()
}

// Remote 返回远端命令执行句柄。
//
// 返回：应用持有的 RemoteRunner。
func (a *App) Remote() remote.RemoteRunner {
	return a.remote
}

// Terminal 返回系统终端句柄。
//
// 返回：应用持有的 SSHTerminal。
func (a *App) Terminal() remote.SSHTerminal {
	return a.sshTerminal
}

// VaultLocked 报告密码库是否处于锁定态。
//
// 返回：锁定态为 true。
func (a *App) VaultLocked() bool {
	return a.vaultLocked()
}

// WithVaultUnlocked 在解锁后执行 fn；锁定态先弹解锁层（挂在主窗口）。
//
// 参数：
//   - what：解锁层里展示的动作说明；
//   - fn：解锁后要执行的函数。
func (a *App) WithVaultUnlocked(what string, fn func()) {
	a.withUnlocked(vaultOriginMain, what, fn)
}

// DeleteSecrets 删除钥匙串里的若干引用（失败只提示）。
//
// 参数：
//   - refs：钥匙串引用名列表。
func (a *App) DeleteSecrets(refs []string) {
	a.deleteSecrets(refs)
}

// SaveSecrets 把草稿里的密码写入钥匙串，并清理被删面板的条目。
//
// 参数：
//   - d：服务器草稿；
//   - serverID：服务器 ID；
//   - removedPanels：已被移除的面板 ID 列表。
func (a *App) SaveSecrets(d *serverpkg.Draft, serverID string, removedPanels []string) {
	writes := make([]secretWrite, 0, len(d.Panels)+1)
	if d.SSHPassword != "" {
		writes = append(writes, secretWrite{
			ref: domain.SSHSecretRef(serverID), password: d.SSHPassword, what: sshSecretWhat,
			clear: func() { d.SSHPassword = "" },
		})
	}
	for i := range d.Panels {
		p := &d.Panels[i]
		if p.Password == "" {
			continue
		}
		writes = append(writes, secretWrite{
			ref: domain.PanelSecretRef(serverID, p.ID), password: p.Password,
			what:  serverpkg.PanelName(*p) + "的密码",
			clear: func() { p.Password = "" },
		})
	}
	if len(removedPanels) > 0 {
		refs := make([]string, 0, len(removedPanels))
		for _, id := range removedPanels {
			refs = append(refs, domain.PanelSecretRef(serverID, id))
		}
		a.deleteSecrets(refs)
	}
	a.saveSecrets(d, writes)
}

// ShowServer 跳转到指定服务器的页面。
//
// 参数：
//   - id：服务器 ID。
func (a *App) ShowServer(id string) {
	a.router.Replace(serverRoute(id))
}

// ShowWelcome 回到欢迎页。
func (a *App) ShowWelcome() {
	a.router.Replace(pathWelcome)
}

// CanGoBack 报告路由是否可以回退。
//
// 返回：可以回退时为 true。
func (a *App) CanGoBack() bool {
	return a.router.CanGoBack()
}

// Back 回退一页。
func (a *App) Back() {
	a.router.Back()
}
