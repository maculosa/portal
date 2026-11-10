// 文件：update.go
// 功能：检查更新入口的用例封装——由装配层注入实际的检查函数，
//       视图只问「是否可用 / 执行一次」，不感知注入细节。
// 作者：Portal
// 日期：2026-11-10

package service

// SetUpdateCheck 注入「检查更新」入口（由 main 传入 mygo 内置更新的 CheckForUpdates）。
// 未注入时视为未接入更新，界面入口禁用。
//
// 参数：
//   - fn：执行一次检查更新的函数；nil 表示未接入。
func (c *Core) SetUpdateCheck(fn func()) {
	c.updateCheck = fn
}

// UpdateCheckable 报告是否已接入检查更新（界面据此启用 / 禁用入口按钮）。
//
// 返回：已注入检查函数时为 true。
func (c *Core) UpdateCheckable() bool {
	return c.updateCheck != nil
}

// CheckForUpdate 执行一次检查更新；未接入时是空操作。
func (c *Core) CheckForUpdate() {
	if c.updateCheck != nil {
		c.updateCheck()
	}
}
