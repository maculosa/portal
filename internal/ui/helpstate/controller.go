// 文件：controller.go
// 功能：使用帮助页的会话状态与控制器；只保存搜索词和选中主题，不读写存储或平台能力。
// 作者：Portal
// 日期：2026-12-04

// Package helpstate 管理使用帮助模块的易失状态。
package helpstate

// State 是帮助页的会话状态，由控制器持有。
type State struct {
	Query    string // 搜索词，同时过滤主题、快捷键与故障排查
	Selected string // 当前选中的主题标题
}

// Controller 持有帮助页状态，生命周期与主窗口一致。
type Controller struct {
	state State // 当前搜索词与选中主题
}

// NewController 创建帮助模块控制器。
//
// 返回：零状态控制器。
func NewController() *Controller {
	return &Controller{}
}

// State 返回可读写的帮助状态指针。
//
// 返回：控制器内部状态；调用方仅应在 UI 主线程访问。
func (c *Controller) State() *State {
	return &c.state
}
