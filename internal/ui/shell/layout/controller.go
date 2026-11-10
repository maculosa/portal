// 文件：controller.go
// 功能：面板宽度的会话状态：各页列表 / 侧栏可拖拽调整的宽度，退出时写回设置。
// 作者：Portal
// 日期：2026-11-10

package layout

import "cc.banmao.portal/portal/internal/storage"

// Widths 是各面板的宽度（DIP）。
type Widths struct {
	GitBranch float32 // Git 页分支面板宽度
	Task      float32 // 任务页列表宽度
	Doc       float32 // 文档页文件列表宽度
	Remote    float32 // 服务器页引用列表宽度
	Account   float32 // 账号页列表宽度
	Sidebar   float32 // 模块侧栏宽度
}

// Controller 持有面板宽度。页面每帧读取，拖拽时直接改写，退出时统一落盘。
type Controller struct {
	Widths
}

// NewController 创建控制器。
//
// 参数：
//   - w：启动时从设置恢复的各面板宽度。
//
// 返回：初始化完成的控制器。
func NewController(w Widths) *Controller {
	return &Controller{Widths: w}
}

// Flush 把当前宽度写回设置（由 App.Flush 在退出前调用）。
//
// 参数：
//   - store：数据存储，负责把宽度写入设置。
func (c *Controller) Flush(store *storage.Store) {
	store.SetGitBranchWidth(c.GitBranch)
	store.SetTaskPaneWidth(c.Task)
	store.SetDocPaneWidth(c.Doc)
	store.SetRemotePaneWidth(c.Remote)
	store.SetAccountPaneWidth(c.Account)
	store.SetSidebarWidth(c.Sidebar)
}
