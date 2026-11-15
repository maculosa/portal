// 文件：internal/ui/pages/overview/types.go
// 功能：项目概览视图的描述类型：按钮、探测快照与快捷打开入口。
// 作者：Portal
// 日期：2026-11-15

package overview

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/dock"
)

// Button 描述概览页上的一个「图标 + 文字」按钮。
type Button struct {
	Icon    *ui.SVG // 左侧图标，必填
	Text    string  // 可见文字
	Label   string  // 无障碍名，空时用 Text
	Meaning string  // 气泡里的含义说明，空时用 Text
	Primary bool    // 是否主色按钮
}

// Info 是项目目录的探测结果快照（Git 与技术栈）。
type Info struct {
	IsGit  bool     // 是否是 Git 仓库
	Branch string   // 当前分支
	Dirty  bool     // 是否有未提交变更
	Stacks []string // 识别出的技术栈
}

// Probe 是一次探测的完整快照。
type Probe struct {
	Found      bool   // 是否已有探测结果
	Probing    bool   // 是否正在探测
	PathExists bool   // 目录是否存在
	Err        string // 探测错误
	Info       Info   // 探测成功时的信息
}

// OpenKind 是「用某个外部程序打开」的方式。
type OpenKind string

const (
	OpenFinder   OpenKind = "finder"   // 在文件管理器中显示
	OpenTerminal OpenKind = "terminal" // 在终端中打开
	OpenEditor   OpenKind = "editor"   // 用编辑器打开
)

// OpenAction 是一个快捷打开入口。
type OpenAction struct {
	Kind  OpenKind
	Label string
}

// OpenActions 是快捷打开的三个入口，按显示顺序排列；页头 ⋯ 菜单也复用这份顺序与文案。
var OpenActions = []OpenAction{
	{OpenFinder, dock.RevealInFileManagerLabel()},
	{OpenTerminal, "在终端中打开"},
	{OpenEditor, "用编辑器打开"},
}
