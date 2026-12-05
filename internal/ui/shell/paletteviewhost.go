// 文件：paletteviewhost.go
// 功能：把 App 的命令面板能力适配成视图包需要的宿主接口（palettepage.Host）。
//       状态、搜索与执行由 palettestate.Controller 直接提供，App 只保留项目上下文。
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

// PaletteController 返回命令面板的状态与执行控制器。
//
// 返回：App 持有的命令面板控制器。
func (a *App) PaletteController() *palettestate.Controller { return a.paletteCtl }

// PaletteHasProject 报告当前是否在项目页。
//
// 返回：在项目页时为 true。
func (a *App) PaletteHasProject() bool { return a.currentProjectID() != "" }
