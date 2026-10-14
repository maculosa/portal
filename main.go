package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/plugins/updater/native"
	"github.com/egoist/mygo/ui"

	"portal/ui/shell"
)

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
			// 窗口展示 MyGo 自绘的原生界面，不加载网页。
			Content: ui.View(app.View),
		})
		// 目录对话框需要父窗口，后台探测需要窗口回写。
		app.SetWindow(win)
		// 坚果云「每天自动备份」的检查循环（未开启时每次检查都会跳过）。
		app.StartAutoBackup()
		// 把 Finder 里的文件夹拖进窗口即添加为项目。
		win.OnFileDrop(app.OnFileDrop)
		mygo.App.SetMenu(app.Menu())
		// 退出前把内存中的变更落盘。
		mygo.App.OnQuit(app.Flush)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
