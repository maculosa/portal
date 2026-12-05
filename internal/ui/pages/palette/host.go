// 文件：internal/ui/pages/palette/host.go
// 功能：命令面板视图依赖的宿主接口；会话状态与执行分派由状态包控制器提供，
//       外壳只暴露控制器与项目上下文，视图不持有 App。
// 作者：Portal
// 日期：2026-11-15

package palette

import (
	"cc.banmao.portal/portal/internal/ui/palettestate"
)

// Host 是命令面板视图依赖的宿主能力，由应用外壳（*App）实现。
type Host interface {
	// PaletteController 返回面板状态与执行控制器。
	PaletteController() *palettestate.Controller
	// PaletteHasProject 报告当前是否在项目页（决定是否提供「新建任务」）。
	PaletteHasProject() bool
}
