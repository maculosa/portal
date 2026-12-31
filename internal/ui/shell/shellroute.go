// 文件：shellroute.go
// 功能：路由与页签：路径解析、当前选中项与页标题。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/storage"
)

// accountRoute 返回账号管理页里某个账号的路由路径。
func accountRoute(id string) string { return pathAccounts + "/" + id }

// startPath 返回启动时的路由：完成过首次引导的用户直接进工作台今日页；
// 未完成引导时保持原行为（最近项目页或欢迎页），首帧由引导窗口接管。
func startPath(s *storage.Store) string {
	if s.Settings().Onboarded {
		return pathToday
	}
	return projectsLanding(s)
}

// projectsLanding 返回项目模块的落地页：最近打开的项目概览，没有项目时回欢迎页。
//
// 参数：
//   - s：数据存储。
func projectsLanding(s *storage.Store) string {
	projects := s.Projects()
	var best *domain.Project
	for i := range projects {
		if best == nil || projects[i].LastOpenedAt.After(best.LastOpenedAt) {
			best = &projects[i]
		}
	}
	if best == nil {
		return pathWelcome
	}
	return projectRoute(best.ID, tabNames[0])
}

// projectRoute 返回项目某个页签的路由路径。
func projectRoute(id, tab string) string {
	return "/p/" + id + "/" + tab
}

// currentProjectID 返回当前路由所在的项目 ID；不在项目页时返回空串。
func (a *App) currentProjectID() string {
	path := a.router.Path()
	if !strings.HasPrefix(path, "/p/") {
		return ""
	}
	id, _, _ := strings.Cut(strings.TrimPrefix(path, "/p/"), "/")
	return id
}

// currentTab 返回当前路由的页签路由名；不在项目页时返回空串。
func (a *App) currentTab() string {
	rest, ok := strings.CutPrefix(a.router.Path(), "/p/")
	if !ok {
		return ""
	}
	_, tab, _ := strings.Cut(rest, "/")
	return tab
}

// currentServerID 返回当前路由所在服务器的 ID（新建时为 "new"）；不在服务器页时返回空串。
func (a *App) currentServerID() string {
	rest, ok := strings.CutPrefix(a.router.Path(), "/s/")
	if !ok || rest == "" || strings.Contains(rest, "/") {
		return ""
	}
	return rest
}

// currentAccountID 返回当前路由所在账号的 ID；不在账号详情页（新建、其它模块）时返回空串。
func (a *App) currentAccountID() string {
	rest, ok := strings.CutPrefix(a.router.Path(), pathAccounts+"/")
	if !ok || rest == "" || rest == "new" || strings.Contains(rest, "/") {
		return ""
	}
	return rest
}

// tabIndex 返回页签路由名对应的序号，未知名称回落为概览（0）。
func tabIndex(tab string) int {
	for i, name := range tabNames {
		if name == tab {
			return i
		}
	}
	return 0
}

// tabName 返回页签序号对应的路由名，越界回落为概览。
func tabName(i int) string {
	if i < 0 || i >= len(tabNames) {
		return tabNames[0]
	}
	return tabNames[i]
}

// tabLabel 返回页签路由名对应的显示名。
func tabLabel(tab string) string { return tabLabels[tabIndex(tab)] }

// setPageTitle 设置当前页面的路由标题，并把它同步到窗口标题栏；
// 相同标题不重复设置，避免每帧调用原生窗口接口。
func (a *App) setPageTitle(r *ui.Route, title string) {
	r.Title(title)
	if a.windowTitle == title {
		return
	}
	a.windowTitle = title
	if a.win != nil {
		a.win.SetTitle(title)
	}
}
