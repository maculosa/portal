// 文件：assets/assets.go
// 功能：集中声明随二进制发布的静态资源，并在编译期嵌入。
// 说明：Go 的 go:embed 只能嵌入当前包目录及其子目录，因此把图标与引导插图
//
//	统一收在本包，由它导出只读文件系统，界面层按需读取。
//	应用图标等打包期资源仍按 mygo 约定放在 resources/，不在此列。
//
// 作者：Portal 开发组
// 日期：2026-11-09
package assets

import "embed"

// Icons 是界面图标资源（24×24 SVG），目录内文件名即图标名。
//
//go:embed icons/*.svg
var Icons embed.FS

// Onboard 是首次启动引导窗口的插图资源。
//
//go:embed onboard/*.png
var Onboard embed.FS

// Fonts 是书签海报渲染使用的中文字体及许可声明。
//
// 当前内嵌 Fusion Pixel（OFL 1.1），仅用于离线绘制分享海报；
// OFL.txt 随资源一同发布以满足许可的随附要求。
//
//go:embed fonts/*.ttf fonts/OFL.txt
var Fonts embed.FS
