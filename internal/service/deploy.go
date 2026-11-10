// 文件：deploy.go
// 功能：部署记录的读写用例——追加、查询、删除与按引用清理，
//       只改内存，落盘由调用方 SaveDeployHistory 触发。
// 作者：Portal
// 日期：2026-11-10

package service

import "cc.banmao.portal/portal/internal/domain"

// AppendDeploy 追加一条部署记录。
//
// 参数：
//   - rec：要追加的记录。
func (c *Core) AppendDeploy(rec domain.DeployRecord) {
	c.store.AppendDeploy(rec)
}

// DeployRunByID 按 ID 返回一条部署记录。
//
// 参数：
//   - projectID：项目 ID；
//   - serverID：服务器 ID；
//   - id：部署记录 ID。
//
// 返回：部署记录与是否存在。
func (c *Core) DeployRunByID(projectID, serverID, id string) (domain.DeployRecord, bool) {
	return c.store.DeployRunByID(projectID, serverID, id)
}

// DeleteDeployRun 删除一条部署记录。
//
// 参数：
//   - projectID：项目 ID；
//   - serverID：服务器 ID；
//   - id：部署记录 ID。
//
// 返回：是否删除成功。
func (c *Core) DeleteDeployRun(projectID, serverID, id string) bool {
	return c.store.DeleteDeployRun(projectID, serverID, id)
}

// RemoveRefDeploys 删除项目对某台服务器的全部部署记录。
//
// 参数：
//   - projectID：项目 ID；
//   - serverID：服务器 ID。
//
// 返回：删除的条数。
func (c *Core) RemoveRefDeploys(projectID, serverID string) int {
	return c.store.RemoveRefDeploys(projectID, serverID)
}
