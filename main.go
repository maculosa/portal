package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"portal/ui/shell"
)

func main() {
	mygo.App.WhenReady(func() {
		dir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			log.Fatal(err)
		}
		app, err := shell.New(dir)
		if err != nil {
			log.Fatal(err)
		}
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "Portal",
			Width:     1200,
			Height:    800,
			MinWidth:  960,
			MinHeight: 640,
			// 记住窗口上次的位置与大小。
			StateKey: "main",
			// 窗口展示 MyGo 自绘的原生界面，不加载网页。
			Content: ui.View(app.View),
		})
		// 目录对话框需要父窗口，后台探测需要窗口回写。
		app.SetWindow(win)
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
