// 文件：internal/ui/pages/palette/host.go
// 功能：命令面板视图依赖的宿主接口；会话状态与执行分派由状态包控制器提供，
//       外壳通过接口转发，视图不持有状态。
// 作者：Portal
// 日期：2026-11-15

package palette

import (
	"cc.banmao.portal/portal/internal/ui/palettestate"
)

// Host 是命令面板视图依赖的宿主能力，由应用外壳（*App）实现。
type Host interface {
	// PaletteState 返回面板会话状态（查询、光标、焦点、滚动揭示）。
	PaletteState() *palettestate.State
	// PaletteCandidates 返回当前可搜索的全部候选。
	PaletteCandidates() []palettestate.Candidate
	// PaletteMoveCursor 在结果里上下移动选中项。
	PaletteMoveCursor(delta, count int)
	// PaletteSelect 执行当前选中项。
	PaletteSelect(count int, keepOpen bool)
	// PaletteClose 关闭面板。
	PaletteClose()
	// PaletteRun 执行一条指定结果。
	PaletteRun(hit palettestate.Hit, keepOpen bool)
	// PaletteHasProject 报告当前是否在项目页（决定是否提供「新建任务」）。
	PaletteHasProject() bool
}
