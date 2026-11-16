// 文件：settingspage.go
// 功能：设置窗口的外壳部分：常量别名、视图入口与窗口生命周期。
//       窗口内容（分类 / 导航 / 小节）在 ui/pages/settings，本文件只做组装与生命周期。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	settingspage "cc.banmao.portal/portal/internal/ui/pages/settings"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
)

// 设置域的常量定义在 ui/settingsstate；这里保留短名，既有调用点不变。
const (
	appAutoLabel         = settingsstate.AppAutoLabel
	settingsNavWidth     = settingsstate.NavWidth
	settingsWindowWidth  = settingsstate.WindowWidth
	settingsWindowHeight = settingsstate.WindowHeight
)

// settingsView 构建设置窗口：顶部窗口条 + 左侧分类列表 + 右侧该分类的内容。
//
// 参数：
//   - c：界面上下文。
func (a *App) settingsView(c *ui.Context) { settingspage.View(c, a) }

// showSettingsWindow 创建并显示设置窗口（生产实现）。窗口是单例：打开期间再点入口
// 只把它带到前台（见 openSettingsWindow）；关闭后引用由 OnClosed 清空。
// 独立窗口、不挂 Parent：Cocoa 附着子窗口会随主窗口一起被拖动（用户直觉上设置窗
// 不该跟着动）；被主窗口盖住时再点入口 / 快捷键会 Show+Focus 带回前台。
// 主窗口关闭时的关窗联动见 MainWindowClosed。
func (a *App) showSettingsWindow() {
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:     "",
		Width:     settingsWindowWidth,
		Height:    settingsWindowHeight,
		MinWidth:  settingsstate.MinWindowWidth,
		MinHeight: settingsstate.MinWindowHeight,
		// 与主窗口一样隐藏标题栏：顶部由 TitleBarStrip 自绘窗口条，
		// 红绿灯落在左侧分类列表那一段内。
		TitleBarStyle: mygo.TitleBarHidden,
		// Windows / Linux 上不让菜单栏常驻，避免压住自绘窗口条。
		AutoHideMenuBar: true,
		// 记住窗口上次的位置与大小（与主窗口一样按 StateKey 恢复）。
		DisableResize:     true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		StateKey:          "settings",
		Content:           ui.View(a.settingsView),
	})
	a.settingsWin = w
	a.settingsOpen = true
	// 设置窗口里的确认与「另存为」对话框应挂在这个窗口上。
	a.rebindDialogWindows(w)
	w.OnClosed(func() {
		a.settingsWin = nil
		a.settingsOpen = false
		a.endBackgroundColorStreak()
		a.rebindDialogWindows(a.win)
		a.invalidate() // 熄灭图标栏「设置」的高亮
	})
	a.invalidate()
}

// openSettingsWindow 打开设置窗口：已打开时把它带到前台，不重复创建。
// 入口在界面构建（点按）里触发，因此把窗口创建推迟到本帧之后的主线程轮次，
// 不在渲染回调里创建原生窗口（测试里 postMain 同步执行，入口断言不受影响）。
func (a *App) openSettingsWindow() {
	if a.settingsWin != nil && !a.settingsWin.IsDestroyed() {
		a.settingsWin.Show()
		a.settingsWin.Focus()
		return
	}
	a.postMain(a.openSettings)
}

// closeSettingsWindow 关闭设置窗口；没有原生窗口（测试注入打开）时只清状态。
func (a *App) closeSettingsWindow() {
	a.settingsOpen = false
	a.shortcutCtl.StopRecord() // 关窗即结束录制（录制态会抑制全部快捷键）
	if a.vaultUnlockOpenFor(vaultOriginSettings) {
		a.cancelVaultUnlock() // 关窗即丢弃设置窗口里的解锁待办
	}
	if a.settingsWin != nil {
		a.settingsWin.Close() // OnClosed 里清引用并重绘主窗口
		return
	}
	a.endBackgroundColorStreak()
	a.invalidate()
}

// MainWindowClosed 是主窗口的关闭回调（main 里 win.OnClosed 挂接）：设置窗口改成
// 独立窗口后不再作为 Cocoa 子窗口随主窗口关闭，这里手动联动——否则关完主窗口
// 应用只剩一个设置窗口悬着（macOS 关完全部窗口也不退出）。
func (a *App) MainWindowClosed() {
	a.lockVault("") // 关主窗口即锁定密码库并清剪贴板
	a.closeSettingsWindow()
}
