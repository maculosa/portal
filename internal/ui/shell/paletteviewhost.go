// 文件：paletteviewhost.go
// 功能：把 App 的命令面板能力适配成视图包需要的宿主接口（palettepage.Host）。
//       视图包只依赖接口，因此 ui/pages/palette 不会反向引用外壳。
// 作者：Portal
// 日期：2026-11-15

package shell

import (
	"github.com/egoist/mygo/ui"

	palettepage "cc.banmao.portal/portal/internal/ui/pages/palette"
	"cc.banmao.portal/portal/internal/ui/palettestate"
)

// 编译期断言：App 实现了命令面板视图的宿主接口。
var _ palettepage.Host = (*App)(nil)

// commandPalette 构建命令面板：遮罩 + 顶部对齐的面板（输入框 / 结果 / 提示）。
//
// 参数：
//   - c：当前构建上下文。
func (a *App) commandPalette(c *ui.Context) { palettepage.View(c, a) }

// PaletteState 返回面板会话状态。
//
// 返回：状态指针（与控制器同生命周期）。
func (a *App) PaletteState() *palettestate.State { return a.paletteCtl.State() }

// PaletteCandidates 返回当前可搜索的全部候选。
//
// 返回：未排序的候选集合。
func (a *App) PaletteCandidates() []palettestate.Candidate { return a.paletteCtl.Candidates() }

// PaletteMoveCursor 在结果里上下移动选中项。
//
// 参数：
//   - delta：+1 向下，-1 向上；
//   - count：当前结果条数。
func (a *App) PaletteMoveCursor(delta, count int) { a.paletteCtl.MoveCursor(delta, count) }

// PaletteSelect 执行当前选中项。
//
// 参数：
//   - count：当前可选结果条数；
//   - keepOpen：为真时执行后保留面板。
func (a *App) PaletteSelect(count int, keepOpen bool) { a.paletteCtl.Select(count, keepOpen) }

// PaletteClose 关闭命令面板。
func (a *App) PaletteClose() { a.paletteCtl.Close() }

// PaletteRun 执行一条指定结果。
//
// 参数：
//   - hit：选中的结果；
//   - keepOpen：为真时执行后保留面板。
func (a *App) PaletteRun(hit palettestate.Hit, keepOpen bool) {
	a.paletteCtl.RunHit(hit, keepOpen)
}

// PaletteHasProject 报告当前是否在项目页。
//
// 返回：在项目页时为 true。
func (a *App) PaletteHasProject() bool { return a.currentProjectID() != "" }
