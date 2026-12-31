// 文件：internal/ui/pages/overview/types.go
// 功能：项目概览视图的描述类型：按钮、探测快照与快捷打开入口。
// 作者：Portal
// 日期：2026-11-15

package overview

import (
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/dock"
)

// Button 描述概览页上的一个「图标 + 文字」按钮。
type Button struct {
	Icon    *ui.SVG // 左侧图标，必填
	Action  string  // 快捷键动作 ID，空字符串表示没有快捷键
	Text    string  // 可见文字（不含快捷键）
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

// RunState 是一次运行的结果类别，由外壳把退出码与停止状态归一后传入。
type RunState string

const (
	RunSuccess RunState = "success" // 正常退出且退出码为 0
	RunFailed  RunState = "failed"  // 正常退出但退出码非 0
	RunStopped RunState = "stopped" // 被用户主动停止
)

// Run 是概览页「最近任务」与运行统计需要的一条运行快照。
type Run struct {
	TaskID    string        // 任务 ID，用于再次运行
	Name      string        // 运行时的任务名快照
	Command   string        // 运行时的命令快照
	State     RunState      // 结果类别
	StartedAt time.Time     // 开始时刻
	EndedAt   time.Time     // 结束时刻
	Duration  time.Duration // 运行时长（结束 - 开始）
}

// DeployState 是一次部署的结束状态。
type DeployState string

const (
	DeploySucceeded DeployState = "succeeded" // 全部阶段成功
	DeployFailed    DeployState = "failed"    // 某个阶段失败
	DeployStopped   DeployState = "stopped"   // 被用户主动停止
)

// Deploy 是概览页「部署状态」需要的一次部署快照。
type Deploy struct {
	Found       bool          // 是否有部署记录
	ServerID    string        // 目标服务器 ID，用于打开服务器页
	ServerName  string        // 部署时的服务器名快照
	Host        string        // 服务器地址
	Env         string        // 环境 / 归属信息，空时界面显示破折号
	Release     string        // 发布版本号
	Commit      string        // 部署时的短提交哈希
	State       DeployState   // 结束状态
	Stages      []string      // 已执行阶段的标识（build / sync / switch / health 等）
	FailedStage string        // 失败阶段标识
	Build       bool          // 是否配置了本地构建
	Health      string        // 健康检查命令，空表示未配置
	StartedAt   time.Time     // 开始时刻
	EndedAt     time.Time     // 结束时刻
	Duration    time.Duration // 总耗时
}
