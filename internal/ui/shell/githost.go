// 文件：githost.go
// 功能：把 App 的内部能力适配成 Git 状态模块需要的宿主接口（gitstate.Host）。
//       模块只依赖接口，迁移到子包后不会反向引用 shell。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/platform/gitx"
	"cc.banmao.portal/portal/internal/ui/gitstate"
)

// 编译期断言：App 实现了 Git 模块的宿主接口。
var _ gitstate.Host = (*App)(nil)

// AsyncRun 在后台执行 work，完成（或失败）后在主线程调用 apply。
//
// 参数：
//   - work：后台执行的工作，返回错误表示失败；
//   - apply：回到主线程后的回调，参数为 work 的错误。
func (a *App) AsyncRun(work func() error, apply func(error)) {
	a.asyncRun(work, apply)
}

// ProjectPath 返回项目在磁盘上的目录。
//
// 参数：
//   - id：项目 ID。
//
// 返回：项目目录路径；项目不存在时 ok 为 false。
func (a *App) ProjectPath(id string) (string, bool) {
	p, ok := a.store.ByID(id)
	if !ok {
		return "", false
	}
	return p.Path, true
}

// GitReader 返回只读的 git 查询句柄。
//
// 返回：应用持有的 GitReader。
func (a *App) GitReader() gitx.GitReader {
	return a.git
}

// NotifyError 以错误样式提示一条消息。
//
// 参数：
//   - msg：提示文案。
func (a *App) NotifyError(msg string) {
	a.notifyError(msg)
}
