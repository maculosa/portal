// 文件：taskviewhost.go
// 功能：把 App 的内部能力适配成任务页视图需要的宿主接口（taskspage.Host）。
//       视图包只依赖接口，因此 ui/pages/tasks 不会反向引用外壳。
// 作者：Portal
// 日期：2026-11-15

package shell

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/storage"
	taskspage "cc.banmao.portal/portal/internal/ui/pages/tasks"
	"cc.banmao.portal/portal/internal/ui/taskstate"
)

// 任务页的运行参数与上限（实现位于 ui/taskstate 包）。
const (
	taskMaxConcurrent    = taskstate.MaxConcurrent
	taskMaxRetry         = domain.MaxRetry
	taskMaxRetryDelay    = domain.MaxRetryDelay
	defaultTaskPaneWidth = taskstate.DefaultPaneWidth
)

// taskPaneWidth 返回设置里保存的任务列表宽度，未设置时用默认值。
//
// 参数：
//   - s：数据存储，读取用户设置。
//
// 返回：任务列表宽度（DIP）。
func taskPaneWidth(s *storage.Store) float32 {
	if w := s.Settings().TaskPaneWidth; w > 0 {
		return w
	}
	return defaultTaskPaneWidth
}

// 编译期断言：App 实现了任务页视图的宿主接口。
var _ taskspage.Host = (*App)(nil)

// TaskController 返回任务页的状态控制器。
//
// 返回：应用持有的任务控制器。
func (a *App) TaskController() *taskstate.Controller {
	return a.taskCtl
}

// TaskPaneWidth 返回任务列表宽度的可写指针，拖拽结果由退出时统一落盘。
//
// 返回：指向面板宽度状态的指针。
func (a *App) TaskPaneWidth() *float32 {
	return &a.layoutCtl.Task
}

// TaskShortcuts 注册任务页快捷键。
//
// 参数：
//   - c：界面上下文；
//   - p：当前项目；
//   - s：任务页状态。
func (a *App) TaskShortcuts(c *ui.Context, p *domain.Project, s *taskstate.State) {
	a.taskShortcuts(c, p, s)
}

// TaskButton 构建「图标 + 文字」按钮。
//
// 参数：
//   - c：界面上下文；
//   - b：按钮描述。
//
// 返回：可链式判断点击的按钮。
func (a *App) TaskButton(c *ui.Context, b taskspage.Button) *ui.Element {
	return a.iconButton(c, buttonSpec{
		icon: b.Icon, action: b.Action, text: b.Text,
		label: b.Label, meaning: b.Meaning, primary: b.Primary,
	})
}

// TaskIconButton 构建纯图标按钮。
//
// 参数：
//   - c：界面上下文；
//   - ic：按钮图标；
//   - action：快捷键动作 ID，空字符串表示没有快捷键；
//   - label：无障碍名；
//   - meaning：气泡说明。
//
// 返回：可链式判断点击的按钮。
func (a *App) TaskIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) *ui.Element {
	return a.iconOnlyButton(c, ic, action, label, meaning)
}

// TaskPrimaryIconButton 构建主色纯图标按钮。
//
// 参数：
//   - c：界面上下文；
//   - ic：按钮图标；
//   - action：快捷键动作 ID，空字符串表示没有快捷键；
//   - label：无障碍名；
//   - meaning：气泡说明。
//
// 返回：可链式判断点击的按钮。
func (a *App) TaskPrimaryIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) *ui.Element {
	return a.primaryIconOnlyButton(c, ic, action, label, meaning)
}

// TaskOverflowMenu 构建「⋯」溢出菜单按钮。
//
// 参数：
//   - c：界面上下文；
//   - label：无障碍名；
//   - tooltip：悬浮提示；
//   - build：向菜单里添加条目。
func (a *App) TaskOverflowMenu(c *ui.Context, label, tooltip string, build func(m *ui.Menu)) {
	overflowMenu(c, label, tooltip, build)
}

// TaskRuns 返回某任务的运行历史（最新在前）。
//
// 参数：
//   - projectID、taskID：任务归属。
//
// 返回：该任务的运行记录。
func (a *App) TaskRuns(projectID, taskID string) []domain.RunRecord {
	return a.store.TaskRuns(projectID, taskID)
}

// TaskRunByID 返回一条运行历史。
//
// 参数：
//   - projectID、taskID：任务归属；
//   - runID：运行记录 ID。
//
// 返回：记录本身与是否存在。
func (a *App) TaskRunByID(projectID, taskID, runID string) (domain.RunRecord, bool) {
	return a.store.RunByID(projectID, taskID, runID)
}

// TaskHistoryLimit 返回每个任务保留的运行记录条数上限。
//
// 返回：历史记录条数上限。
func (a *App) TaskHistoryLimit() int {
	return storage.TaskHistoryLimit
}
