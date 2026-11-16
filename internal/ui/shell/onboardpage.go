// 文件：onboardpage.go
// 功能：首次使用引导窗口的外壳部分：常量别名、步骤推进与窗口生命周期。
//       窗口内容（插图 / 文案 / 导航）在 ui/pages/onboard。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/onboardstate"
)

// 引导域的常量定义在 ui/onboardstate；这里保留短名，既有调用点不变。
const (
	onboardWinWidth  = onboardstate.WindowWidth
	onboardWinHeight = onboardstate.WindowHeight
)

// showOnboardWindow 创建并显示首次使用引导窗口。
func (a *App) showOnboardWindow() {
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:             "",
		Width:             onboardWinWidth,
		Height:            onboardWinHeight,
		MinWidth:          onboardWinWidth,
		MinHeight:         onboardWinHeight,
		TitleBarStyle:     mygo.TitleBarHidden,
		AutoHideMenuBar:   true,
		DisableResize:     true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		Content:           ui.View(a.onboardView),
	})
	a.onboardWin = w
	a.onboardStep = 0
	w.OnClosed(func() {
		a.onboardWin = nil
		a.store.SetOnboarded()
		_ = a.store.Save()
		if a.win != nil {
			a.win.Show()
			a.win.Focus()
		}
	})
}

// onboardNext 前进一步；最后一步点击时完成引导。
func (a *App) onboardNext() {
	if onboardstate.IsLast(a.onboardStep) {
		a.finishOnboard()
		return
	}
	a.onboardStep = onboardstate.Next(a.onboardStep)
	a.invalidate()
}

// onboardPrev 回退一步。
func (a *App) onboardPrev() {
	if a.onboardStep > 0 {
		a.onboardStep = onboardstate.Prev(a.onboardStep)
		a.invalidate()
	}
}

// onboardSkip 跳过引导：标记完成并关闭窗口。
func (a *App) onboardSkip() {
	a.finishOnboard()
}

// finishOnboard 完成引导：关闭窗口（OnClosed 回调负责标记与显示主窗口）。
func (a *App) finishOnboard() {
	if a.onboardWin != nil {
		a.onboardWin.Close()
	}
}

// replayOnboard 在设置页触发：关闭设置窗口，重新弹出引导窗口。
func (a *App) replayOnboard() {
	a.closeSettingsWindow()
	a.onboardStep = 0
	a.showOnboardWindow()
}
