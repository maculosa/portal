// 文件：remotehost.go
// 功能：把 App 的存储读写、执行运行时与界面回调适配成 remote.Host。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/gitx"
	"cc.banmao.portal/portal/internal/platform/remote"
	remotepkg "cc.banmao.portal/portal/internal/ui/shell/remote"
)

// 编译期断言：App 满足远端执行与部署控制器的宿主契约。
var _ remotepkg.Host = (*App)(nil)

// Sync 返回部署上传句柄。
func (a *App) Sync() remote.SyncEngine {
	return a.sync
}

// Git 返回只读 git 查询句柄。
func (a *App) Git() gitx.GitReader {
	return a.git
}

// DeployRunByID 按 ID 返回一条部署记录。
//
// 参数：
//   - projectID：项目 ID；
//   - serverID：服务器 ID；
//   - id：部署记录 ID。
//
// 返回：部署记录与是否存在。
func (a *App) DeployRunByID(projectID, serverID, id string) (domain.DeployRecord, bool) {
	return a.svc.DeployRunByID(projectID, serverID, id)
}

// DeleteDeployRun 删除一条部署记录。
//
// 参数：
//   - projectID：项目 ID；
//   - serverID：服务器 ID；
//   - id：部署记录 ID。
//
// 返回：是否删除成功。
func (a *App) DeleteDeployRun(projectID, serverID, id string) bool {
	return a.svc.DeleteDeployRun(projectID, serverID, id)
}

// AppendDeploy 追加一条部署记录。
//
// 参数：
//   - rec：要追加的记录。
func (a *App) AppendDeploy(rec domain.DeployRecord) {
	a.svc.AppendDeploy(rec)
}

// RemoveRefDeploys 删除项目对某台服务器的全部部署记录。
//
// 参数：
//   - projectID：项目 ID；
//   - serverID：服务器 ID。
//
// 返回：删除的条数。
func (a *App) RemoveRefDeploys(projectID, serverID string) int {
	return a.svc.RemoveRefDeploys(projectID, serverID)
}
