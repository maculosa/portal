// 文件：probehost.go
// 功能：把 App 的内部能力适配成项目探测模块需要的宿主接口（probe.Host）。
//       模块只依赖接口，避免子包反向引用 shell。
// 作者：Portal
// 日期：2026-11-10

package shell

import (
	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/ui/shell/probe"
)

// 编译期断言：App 实现了项目探测模块的宿主接口。
var _ probe.Host = (*App)(nil)

// Prober 返回项目探测句柄。
//
// 返回：应用持有的 Prober。
func (a *App) Prober() dock.Prober {
	return a.prober
}
