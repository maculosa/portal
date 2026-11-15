// 文件：gitviewhost.go
// 功能：把 App 的内部能力适配成 Git 页视图需要的宿主接口（gitpage.Host）。
//       视图包只依赖接口，因此 ui/pages/git 不会反向引用外壳。
// 作者：Portal
// 日期：2026-11-15

package shell

import (
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/gitstate"
	gitpage "cc.banmao.portal/portal/internal/ui/pages/git"
)

// defaultGitBranchWidth 是分支面板的默认宽度（DIP），可拖拽调整并记住。
const defaultGitBranchWidth = 280

// gitPaneWidth 返回设置里保存的分支面板宽度，未设置时用默认值。
//
// 参数：
//   - s：数据存储，读取设置里的面板宽度。
//
// 返回：分支面板的初始宽度。
func gitPaneWidth(s *storage.Store) float32 {
	if w := s.Settings().GitBranchWidth; w > 0 {
		return w
	}
	return defaultGitBranchWidth
}

// 编译期断言：App 实现了 Git 页视图的宿主接口。
var _ gitpage.Host = (*App)(nil)

// GitController 返回 Git 页的状态控制器。
//
// 返回：应用持有的 Git 控制器。
func (a *App) GitController() *gitstate.Controller {
	return a.gitCtl
}

// GitPaneWidth 返回分支面板宽度的可写指针，拖拽结果由退出时统一落盘。
//
// 返回：指向面板宽度状态的指针。
func (a *App) GitPaneWidth() *float32 {
	return &a.layoutCtl.GitBranch
}

// GitShortcuts 注册 Git 页快捷键。
//
// 参数：
//   - c：界面上下文；
//   - projectID：项目 ID；
//   - s：Git 页状态；
//   - search：搜索框元素，尚未构建时为空。
func (a *App) GitShortcuts(c *ui.Context, projectID string, s *gitstate.State, search *ui.Element) {
	a.gitShortcuts(c, projectID, s, search)
}

// GitRefreshButton 构建工具行上的「刷新」按钮。
//
// 参数：
//   - c：界面上下文。
//
// 返回：可链式判断点击的按钮。
func (a *App) GitRefreshButton(c *ui.Context) *ui.Element {
	return a.iconOnlyButton(c, refreshIcon, actGitRefresh, "刷新", "重新读取 Git 状态与提交")
}

// GitCopyHashButton 构建详情里的「复制哈希」按钮。
//
// 参数：
//   - c：界面上下文。
//
// 返回：可链式判断点击的按钮。
func (a *App) GitCopyHashButton(c *ui.Context) *ui.Element {
	return a.iconButton(c, buttonSpec{
		icon: copyIcon, text: "复制哈希", meaning: "复制这条提交的完整哈希",
	})
}

// GitRelativeTime 把时间格式化为相对时间文案。
//
// 参数：
//   - t：提交或分支的时间。
//
// 返回：如「3 分钟前」的文案。
func (a *App) GitRelativeTime(t time.Time) string {
	return relativeTime(t)
}

// GitAbsoluteTime 把时间格式化为绝对时间文案。
//
// 参数：
//   - t：提交时间。
//
// 返回：如「2026-11-15 10:30:00」的文案。
func (a *App) GitAbsoluteTime(t time.Time) string {
	return absoluteTime(t)
}
