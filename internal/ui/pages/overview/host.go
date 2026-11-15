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
	refreshIcon    = icon.Must("refresh")     // 重新探测
	checkIcon      = icon.Must("check")       // 完成编辑
	editIcon       = icon.Must("edit")        // 编辑项目信息
	closeIcon      = icon.Must("close")       // 移除标签
	folderOpenIcon = icon.Must("folder-open") // 在访达中显示
	terminalIcon   = icon.Must("terminal")    // 在终端中打开
	externalIcon   = icon.Must("external")    // 外部打开兜底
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

	// OverviewNotesText 返回项目备注的当前文本指针（读取前会与项目同步）。
	OverviewNotesText(p *domain.Project) *string
	// OverviewTrackNotes 接管备注编辑区（失焦或停止输入后自动保存）。
	OverviewTrackNotes(c *ui.Context, p *domain.Project, area *ui.Element)

	// OverviewButton 构建「图标 + 文字」按钮。
	OverviewButton(c *ui.Context, b Button) *ui.Element
	// OverviewIconOnlyButton 构建纯图标按钮。
	OverviewIconOnlyButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) *ui.Element
}
