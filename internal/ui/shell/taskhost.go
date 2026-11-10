// 文件：taskhost.go
// 功能：把 App 的内部能力适配成任务模块需要的宿主接口（tasks.Host）。
//       模块只依赖接口，迁移到子包后不会反向引用 shell。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	execpkg "cc.banmao.portal/portal/internal/platform/exec"
	"cc.banmao.portal/portal/internal/ui/shell/exec"
	taskpkg "cc.banmao.portal/portal/internal/ui/shell/tasks"
)

// 编译期断言：App 实现了任务模块的宿主接口。
var _ taskpkg.Host = (*App)(nil)

// PostMain 把 fn 交给主线程执行并重绘。
//
// 参数：
//   - fn：主线程要执行的函数。
func (a *App) PostMain(fn func()) {
	a.postMain(fn)
}

// StartTaskScheduler 启动定时任务的检查循环（应用启动时调用一次）；
// 具体循环与到期判定位于 tasks 子包的 Controller。
func (a *App) StartTaskScheduler() { a.taskCtl.StartScheduler() }

// Invalidate 请求窗口重绘。
func (a *App) Invalidate() {
	a.invalidate()
}

// ProjectByID 返回项目的只读视图。
//
// 参数：
//   - id：项目 ID。
//
// 返回：项目指针与是否存在。
func (a *App) ProjectByID(id string) (*domain.Project, bool) {
	return a.store.ByID(id)
}

// UpdateProject 就地修改项目。
//
// 参数：
//   - id：项目 ID；
//   - fn：修改函数。
//
// 返回：项目存在并已修改时为 true。
func (a *App) UpdateProject(id string, fn func(*domain.Project)) bool {
	return a.store.Update(id, fn)
}

// Persist 把数据写入磁盘，失败时提示用户并返回 false。
//
// 返回：写入是否成功。
func (a *App) Persist() bool {
	return a.persist()
}

// SaveHistory 把任务运行历史写入磁盘，失败时提示用户。
func (a *App) SaveHistory() {
	a.saveHistory()
}

// Runner 返回任务进程启停句柄。
//
// 返回：应用持有的 Runner。
func (a *App) Runner() execpkg.Runner {
	return a.runner
}

// StartRun 记录一次运行的开始状态，并接线共用回调后交给 start 启动。
//
// 参数：
//   - run：本次运行的状态对象；
//   - command：用于回显的命令原文；
//   - meta：历史归属；
//   - finish：结束后的收尾方式；
//   - start：具体执行器的启动函数。
//
// 返回启动错误。
func (a *App) StartRun(run *exec.Run, command string, meta exec.RecordMeta, finish exec.Finish,
	start func(onLine func(string), onExit func(int, bool)) (execpkg.Session, error)) error {

	return a.startExecRun(run, command, meta, finish, start)
}

// RemoveTaskRuns 删除某任务的全部运行记录。
//
// 参数：
//   - projectID：项目 ID；
//   - taskID：任务 ID。
//
// 返回：删除的条数。
func (a *App) RemoveTaskRuns(projectID, taskID string) int {
	return a.svc.RemoveTaskRuns(projectID, taskID)
}

// DeleteRun 删除一条运行记录。
//
// 参数：
//   - projectID、taskID：任务归属；
//   - runID：运行记录 ID。
//
// 返回：是否删除成功。
func (a *App) DeleteRun(projectID, taskID, runID string) bool {
	return a.svc.DeleteRun(projectID, taskID, runID)
}
