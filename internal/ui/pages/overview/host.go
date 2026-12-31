// 文件：internal/ui/pages/overview/host.go
// 功能：项目概览视图依赖的宿主接口与视图图标。
//       视图只负责绘制，探测、保存、打开与备注同步由外壳注入。
// 作者：Portal
// 日期：2026-11-15

package overview

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/icon"
)

// 概览视图用到的图标（随二进制发布的静态资源，包初始化时解析一次）。
var (
	checkIcon      = icon.Must("check")       // 完成编辑
	editIcon       = icon.Must("edit")        // 编辑项目信息 / 返回备注编辑
	eyeIcon        = icon.Must("eye")         // 预览备注
	closeIcon      = icon.Must("close")       // 移除标签
	terminalIcon   = icon.Must("terminal")    // 在终端中打开
	playIcon       = icon.Must("play")        // 运行任务
	branchIcon     = icon.Must("branch")      // Git 分支
	serverIcon     = icon.Must("server")      // 部署目标
	rocketIcon     = icon.Must("rocket")      // 部署状态
	arrowRightIcon = icon.Must("arrow-right") // 查看全部
	fileTextIcon   = icon.Must("file-text")   // 文档入口
)

// Host 是项目概览视图依赖的宿主能力，由应用外壳（*App）实现。
type Host interface {
	// OverviewProbe 返回项目的探测快照。
	OverviewProbe(p *domain.Project) Probe
	// OverviewStartProbe 重新探测项目目录。
	OverviewStartProbe(p *domain.Project)

	// OverviewEditing 报告项目信息是否处于编辑态。
	OverviewEditing(p *domain.Project) bool
	// OverviewSetEditing 进入 / 退出项目信息编辑态。
	OverviewSetEditing(p *domain.Project, editing bool)
	// OverviewTagDraft 返回标签输入框的会话草稿。
	OverviewTagDraft() *string
	// OverviewOwners 返回归属清单。
	OverviewOwners() []string
	// OverviewOwnerOptions 返回归属下拉的选项（含空值占位与当前值兜底）。
	OverviewOwnerOptions(current string) []string
	// OverviewOwnerLabel 把归属值转成下拉显示值。
	OverviewOwnerLabel(owner string) string
	// OverviewOwnerValue 把下拉显示值转回归属值。
	OverviewOwnerValue(choice string) string

	// OverviewSave 记录项目内容已被修改并落盘。
	OverviewSave(p *domain.Project)
	// OverviewSetOwner 修改项目所属并落盘。
	OverviewSetOwner(p *domain.Project, owner string)
	// OverviewAddTag 添加标签并落盘。
	OverviewAddTag(p *domain.Project, tag string)
	// OverviewRemoveTag 移除指定下标的标签并落盘。
	OverviewRemoveTag(p *domain.Project, index int)

	// OverviewOpen 用外部程序打开路径。
	OverviewOpen(kind OpenKind, path string)
	// OverviewCopyPath 把项目路径复制到剪贴板并提示。
	OverviewCopyPath(c *ui.Context, p *domain.Project)

	// OverviewRuns 返回项目的全部运行记录（最新在前）。
	OverviewRuns(p *domain.Project) []Run
	// OverviewRunWindow 返回运行统计的时间窗口（14 或 30 天）。
	OverviewRunWindow(p *domain.Project) int
	// OverviewSetRunWindow 切换运行统计的时间窗口。
	OverviewSetRunWindow(p *domain.Project, days int)
	// OverviewRunTask 运行指定任务并切到任务页。
	OverviewRunTask(p *domain.Project, taskID string)
	// OverviewTaskRunning 报告指定任务是否正在运行。
	OverviewTaskRunning(p *domain.Project, taskID string) bool
	// OverviewOpenTasks 切到当前项目的任务页。
	OverviewOpenTasks(p *domain.Project)
	// OverviewOpenGit 切到当前项目的 Git 页。
	OverviewOpenGit(p *domain.Project)
	// OverviewOpenDocs 切到当前项目的文档页。
	OverviewOpenDocs(p *domain.Project)
	// OverviewOpenServers 切到当前项目的服务器页。
	OverviewOpenServers(p *domain.Project)
	// OverviewOpenServer 打开某台服务器的详情页。
	OverviewOpenServer(serverID string)

	// OverviewDeploy 返回项目最近一次部署的快照。
	OverviewDeploy(p *domain.Project) Deploy

	// OverviewOwnerCount 返回归属下的项目数。
	OverviewOwnerCount(owner string) int
	// OverviewGoLabel 返回当前运行时版本标签，如「Go 1.27」。
	OverviewGoLabel() string
	// OverviewHome 返回用户主目录，用于把路径缩短成 ~/…。
	OverviewHome() string

	// OverviewNotesText 返回项目备注的当前文本指针（读取前会与项目同步）。
	OverviewNotesText(p *domain.Project) *string
	// OverviewTrackNotes 接管备注编辑区（失焦或停止输入后自动保存）。
	OverviewTrackNotes(c *ui.Context, p *domain.Project, area ui.Element)
	// OverviewNotesPreview 报告备注卡片是否处于 Markdown 只读预览态。
	OverviewNotesPreview(p *domain.Project) bool
	// OverviewSetNotesPreview 切换备注卡片的编辑 / 预览态。
	OverviewSetNotesPreview(p *domain.Project, on bool)
	// OverviewNotesMarkdown 以只读方式渲染备注的 Markdown 预览（空备注显示占位提示）。
	OverviewNotesMarkdown(c *ui.Context, text string)

	// OverviewButton 构建「图标 + 文字」按钮。
	OverviewButton(c *ui.Context, b Button) ui.Element
	// OverviewIconOnlyButton 构建纯图标按钮。
	OverviewIconOnlyButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) ui.Element
}
