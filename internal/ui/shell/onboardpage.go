// 文件：onboardpage.go
// 功能：首次使用引导窗口的外壳适配：创建真实窗口并处理关闭后的持久化与主窗口协调。
//       步骤状态在 ui/onboardstate，窗口内容在 ui/pages/onboard。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/onboardstate"
)

// 引导窗口尺寸定义在 ui/onboardstate，这里保留短名供窗口创建使用。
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
	a.onboardCtl.Reset()
	a.onboardCtl.Bind(w)
	w.OnClosed(func() {
		a.onboardCtl.Unbind()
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
	if a.onboardCtl.IsLast() {
		a.finishOnboard()
		return
	}
	a.onboardCtl.Next()
	a.invalidate()
}

// onboardPrev 回退一步；首步保持不动且不请求重绘。
func (a *App) onboardPrev() {
	if a.onboardCtl.Step() == 0 {
		return
	}
	a.onboardCtl.Prev()
	a.invalidate()
}

// onboardSkip 跳过引导：标记完成并关闭窗口。
func (a *App) onboardSkip() {
	a.finishOnboard()
}

// finishOnboard 完成引导：关闭窗口（OnClosed 回调负责标记与显示主窗口）。
func (a *App) finishOnboard() {
	a.onboardCtl.Close()
}

// replayOnboard 在设置页触发：关闭设置窗口，重新弹出引导窗口。
func (a *App) replayOnboard() {
	a.closeSettingsWindow()
	a.showOnboardWindow()
}
