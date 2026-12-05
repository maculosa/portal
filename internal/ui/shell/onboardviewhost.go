// 文件：onboardviewhost.go
// 功能：把 App 的引导域能力适配成视图包需要的宿主接口（onboardpage.Host）。
//       视图包只依赖接口，因此 ui/pages/onboard 不会反向引用外壳。
// 作者：Portal
// 日期：2026-11-15

package shell

import (
	"github.com/egoist/mygo/ui"

	onboardpage "cc.banmao.portal/portal/internal/ui/pages/onboard"
)

// 编译期断言：App 实现了引导视图的宿主接口。
var _ onboardpage.Host = (*App)(nil)

// onboardView 构建首次使用引导窗口的根视图。
//
// 参数：
//   - c：界面上下文。
func (a *App) onboardView(c *ui.Context) { onboardpage.View(c, a) }

// OnboardStep 返回当前引导步骤。
//
// 返回：步骤序号（0 起始）。
func (a *App) OnboardStep() int { return a.onboardCtl.Step() }

// OnboardNext 前进一步。
func (a *App) OnboardNext() { a.onboardNext() }

// OnboardPrev 回退一步。
func (a *App) OnboardPrev() { a.onboardPrev() }

// OnboardSkip 跳过引导。
func (a *App) OnboardSkip() { a.onboardSkip() }

// OnboardFinish 完成引导。
func (a *App) OnboardFinish() { a.finishOnboard() }

// OnboardButton 构建引导视图上的「图标 + 文字」按钮。
//
// 参数：
//   - c：界面上下文；
//   - b：按钮描述。
//
// 返回：可链式判断点击的按钮。
func (a *App) OnboardButton(c *ui.Context, b onboardpage.Button) ui.Element {
	return a.iconButton(c, buttonSpec{
		icon: b.Icon, text: b.Text, label: b.Label, meaning: b.Meaning, primary: b.Primary,
	})
}

// OnboardApplyGlassTheme 把本帧主题换成中性玻璃调色板。
//
// 参数：
//   - c：界面上下文。
func (a *App) OnboardApplyGlassTheme(c *ui.Context) { a.applyAppearanceTheme(c) }
