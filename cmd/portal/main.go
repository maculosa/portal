package main

import (
	"log"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/plugins/updater/native"
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/shell"
)

// liquidGlassVibrancy 返回当前系统上最接近 Liquid Glass 的窗口材质。
//
// macOS 26 起才有 NSGlassEffectView，用 VibrancyGlass 拿到真正的玻璃；
// 更早的系统上 mygo 会把它映射成 popover 材质——深色且近乎不透明，
// 界面看起来像一块死黑的普通窗口。这些系统改用 sidebar 材质，桌面会
// 模糊透过窗口，至少保留玻璃该有的通透感。
//
// 返回：窗口材质。
func liquidGlassVibrancy() mygo.Vibrancy {
	if darwinMajorVersion() >= 26 {
		return mygo.VibrancyGlass
	}
	return mygo.VibrancySidebar
}

// darwinMajorVersion 读取 macOS 的主版本号（如 15.7.5 → 15）。
// 非 macOS 或读取失败时返回 0，调用方按「没有 Liquid Glass」处理。
//
// 返回：主版本号；不可知时为 0。
func darwinMajorVersion() int {
	if runtime.GOOS != "darwin" {
		return 0
	}
	v, err := syscall.Sysctl("kern.osproductversion")
	if err != nil {
		return 0
	}
	major, _, _ := strings.Cut(v, ".")
	n, err := strconv.Atoi(major)
	if err != nil {
		return 0
	}
	return n
}

func main() {
	// mygo 内置更新：更新窗口用原生 UI（本项目不显示网页，用 native 版而非网页版）。
	// 它负责后台自动检查、发布说明、下载进度、安装与重启；构建须按 mygo「自动更新」
	// 配置（mygo keygen 生成密钥、mygo.json 配 updates、CHANGELOG.md 提供发布说明、
	// 用私钥构建），未配置的构建会提示无法自更新。
	mygo.Use(native.Plugin)
	mygo.App.WhenReady(func() {
		dir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			log.Fatal(err)
		}
		app, err := shell.New(dir)
		if err != nil {
			log.Fatal(err)
		}
		// 设置页「关于 Portal」的「检查更新」按钮走内置更新的入口。
		app.SetUpdateCheck(updater.CheckForUpdates)
		// 启动即沿用上次选择的外观（亮色 / 暗色 / 跟随系统）；须在创建窗口前应用。
		app.ApplyStoredTheme()
		// 首次启动时先弹引导窗口，主窗口暂不显示；引导结束后 OnClosed 回调负责显示主窗口。
		needOnboard := app.NeedsOnboarding()
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "Portal",
			Width:     1200,
			Height:    800,
			MinWidth:  960,
			MinHeight: 640,
			// 记住窗口上次的位置与大小。
			StateKey: "main",
			// 去掉系统标题栏：红绿灯浮在内容之上，顶部由界面自绘一条可拖拽的窗口条
			// （见 shell.App.View 的 titleBarStrip）。
			TitleBarStyle: mygo.TitleBarHidden,
			// 透明窗口：背景不透明度调低时让桌面透出，而不是只显示主题底色。
			Transparent: true,
			// 窗口材质：macOS 26 起是 Liquid Glass，更早的系统没有
			// NSGlassEffectView，mygo 会把 VibrancyGlass 降级成近乎不透明的
			// popover 材质（看起来像一块死黑的普通窗口），因此改用 sidebar
			// 材质让桌面模糊透出。具体选择见 liquidGlassVibrancy。
			Vibrancy: liquidGlassVibrancy(),
			// 给系统玻璃一层很淡的染色：浅色略提亮、深色略压暗，正文区域不过曝。
			// 仅 macOS 26 的 Liquid Glass 接受染色，其他材质会忽略。
			VibrancyTint: "light-dark(rgba(255,255,255,0.06), rgba(0,0,0,0.18))",
			// Windows / Linux 的菜单栏默认常驻窗口顶部，会压住自绘窗口条；
			// 改为按 Alt 或 F10 显示，保持与 macOS 一致的界面。
			AutoHideMenuBar: true,
			// 窗口展示 MyGo 自绘的原生界面，不加载网页。
			Content: ui.View(app.View),
			// 首次启动时主窗口先隐藏，等引导窗口关闭后再显示。
			Hidden: needOnboard,
		})
		// 目录对话框需要父窗口，后台探测需要窗口回写。
		app.SetWindow(win)
		// 设置窗口是独立窗口：主窗口关闭时手动把关窗联动补上。
		win.OnClosed(app.MainWindowClosed)
		// 坚果云「每天自动备份」的检查循环（未开启时每次检查都会跳过）。
		app.StartAutoBackup()
		// 密码库闲置自动锁定的检查循环（未创建密码库时每次检查都会跳过）。
		app.StartVaultAutoLock()
		// 任务定时运行的检查循环（未配置定时计划的任务每次检查都会跳过）。
		app.StartTaskScheduler()
		// 把 Finder 里的文件夹拖进窗口即添加为项目。
		win.OnFileDrop(app.OnFileDrop)
		mygo.App.SetMenu(app.Menu())
		// 退出前把内存中的变更落盘。
		mygo.App.OnQuit(app.Flush)
		if needOnboard {
			app.ShowOnboardWindow()
		} else {
			win.OnReadyToShow(func() { win.Show() })
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
