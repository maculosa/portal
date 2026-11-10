// 文件：task.go
// 功能：任务域的落盘与运行历史用例——主数据持久化、任务运行历史的
//       保存与记录清理，返回 error 不触碰 UI。
// 作者：Portal
// 日期：2026-11-10

package service

// Persist 把主数据（portal.json）写入磁盘。
//
// 返回：写入错误。
func (c *Core) Persist() error {
	return c.store.Save()
}

// SaveHistory 把任务运行历史写入磁盘。
//
// 返回：写入错误。
func (c *Core) SaveHistory() error {
	return c.store.SaveHistory()
}

// SaveDeployHistory 把部署历史写入磁盘。
//
// 返回：写入错误。
func (c *Core) SaveDeployHistory() error {
	return c.store.SaveDeployHistory()
}

// RemoveTaskRuns 删除某任务的全部运行记录。
//
// 参数：
//   - projectID：项目 ID；
//   - taskID：任务 ID。
//
// 返回：删除的条数。
func (c *Core) RemoveTaskRuns(projectID, taskID string) int {
	return c.store.RemoveTaskRuns(projectID, taskID)
}

// DeleteRun 删除一条运行记录。
//
// 参数：
//   - projectID、taskID：任务归属；
//   - runID：运行记录 ID。
//
// 返回：是否删除成功。
func (c *Core) DeleteRun(projectID, taskID, runID string) bool {
	return c.store.DeleteRun(projectID, taskID, runID)
}
