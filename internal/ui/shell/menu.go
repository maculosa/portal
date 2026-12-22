// 文件：menu.go
// 功能：应用菜单定义：文件菜单含「添加项目…」，视图菜单含「刷新项目信息」、
//       「开发者工具」与全屏；并给出「开发者工具」的平台加速键与平台能力判断。
// 作者：Portal
// 日期：2026-12-07

package shell

import (
	"runtime"

	"github.com/egoist/mygo"
)

// devToolsAccelerator 返回「开发者工具」菜单项在当前平台的加速键。
//
// 参数：
//   - goos：运行平台，取 runtime.GOOS 或测试传入值。
//
// 返回：macOS 为 "Alt+Cmd+I"（⌥⌘I），其它平台为 "Ctrl+Shift+I"。
// 不能用 "CmdOrCtrl+Shift+I"：它在 macOS 上是 ⇧⌘I，与浏览器的习惯不一致。
func devToolsAccelerator(goos string) string {
	if goos == "darwin" {
		return "Alt+Cmd+I"
	}
	return "Ctrl+Shift+I"
}

// webDevToolsOpensOnly 报告该平台的内置浏览器 DevTools 是否只能打开或前置。
//
// 参数：
//   - goos：运行平台，取 runtime.GOOS 或测试传入值。
//
// 返回：Windows 上 WebView2 的 CloseDevTools 是空实现、IsDevToolsOpened 粘滞，
// 无法由应用关闭检查器，返回 true；macOS 与 Linux 可开可关，返回 false。
func webDevToolsOpensOnly(goos string) bool {
	return goos == "windows"
}

// Menu 返回应用菜单：文件菜单含「添加项目…」，视图菜单含「刷新项目信息」、
// 「开发者工具」与全屏。
//
// 「开发者工具」用自定义 Click 而非 RoleToggleDevTools：后者标签与加速键由
// mygo 提供（英文），会打到主窗口的原生界面检查器，且 Windows 上切换失效。
// 该项始终可用，焦点不在内置浏览器窗口时静默无操作。
func (a *App) Menu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			{Label: "添加项目…", Accelerator: "CmdOrCtrl+O", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.AddProjectByPicker()
			}},
			mygo.Separator(),
			{Role: mygo.RoleClose},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: "视图", Submenu: []*mygo.MenuItem{
			{Label: "刷新项目信息", Accelerator: "CmdOrCtrl+R", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.RefreshProject()
			}},
			mygo.Separator(),
			{
				ID:          "view.devtools",
				Label:       "开发者工具",
				Accelerator: devToolsAccelerator(runtime.GOOS),
				Click: func(_ *mygo.MenuItem, win *mygo.Window) {
					a.toggleWebDevTools(win)
				},
			},
			mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen},
		}},
		{Role: mygo.RoleWindowMenu},
	})
}
