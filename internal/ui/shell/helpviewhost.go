// 文件：helpviewhost.go
// 功能：帮助模块的外壳适配：页面装配、版本信息、搜索框、图标按钮与外部动作。
//       会话状态在 helpstate，页面与侧栏视图在 pages/help。
// 作者：Portal
// 日期：2026-11-25

package shell

import (
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/ui/helpstate"
	"cc.banmao.portal/portal/internal/ui/pages/help"
)

// 编译期断言：App 同时实现帮助页主体与侧栏的宿主接口。
var (
	_ help.Host        = (*App)(nil)
	_ help.SidebarHost = (*App)(nil)
)

// helpPage 渲染使用帮助页：帮助是独立模块，不显示项目页签。
//
// 参数：
//   - c：当前帧上下文；
//   - r：当前路由。
func (a *App) helpPage(c *ui.Context, r *ui.Route) {
	a.setPageTitle(r, "使用帮助")
	help.Page(c, a)
}

// HelpInfo 返回帮助页展示的版本与数据目录信息。
//
// 返回：填充好的 Info；版本来自打包注入的 mygo 版本。
func (a *App) HelpInfo() help.Info {
	dataDir := ""
	if a.store != nil {
		dataDir = shortenProjectPath(filepath.Dir(a.store.Path()))
	}
	return help.Info{
		Version:       "v" + appVersion(),
		DataVersion:   domain.Version,
		BackupVersion: 4,
		DataDir:       dataDir,
		LastChecked:   "今天 " + time.Now().Format("15:04"),
	}
}

// HelpState 返回帮助页的会话状态（搜索词与选中主题）。
//
// 返回：应用持有的帮助控制器状态指针。
func (a *App) HelpState() *helpstate.State { return a.helpCtl.State() }

// HelpSearchField 构建帮助侧栏搜索框，并复用主窗口的 ⌘F 焦点处理。
//
// 参数：
//   - c：当前帧上下文；
//   - value：帮助搜索词绑定。
//
// 返回：搜索框所在行。
func (a *App) HelpSearchField(c *ui.Context, value *string) ui.Element {
	return a.sidebarSearchField(c, value, "搜索帮助", "⌘F")
}

// HelpDocsButton 构建帮助侧栏顶部的「打开文档」图标按钮。
//
// 参数：
//   - c：当前帧上下文。
//
// 返回：带无障碍标签与快捷键气泡的按钮。
func (a *App) HelpDocsButton(c *ui.Context) ui.Element {
	return a.iconOnlyButton(c, externalIcon, "", "打开文档", "打开本地 Code Wiki")
}

// HelpOpenDocs 打开本地 Code Wiki：优先用编辑器打开仓库里的 docs/code-wiki.md，
// 找不到时退回到访达里的数据目录并给出提示。
func (a *App) HelpOpenDocs() {
	for _, base := range []string{".", filepath.Dir(os.Args[0])} {
		path := filepath.Join(base, "docs", "code-wiki.md")
		if _, err := os.Stat(path); err == nil {
			a.openIn(dock.KindEditor, path)
			return
		}
	}
	a.notify("本地 Code Wiki 随仓库发布：docs/code-wiki.md")
}

// HelpReportIssue 打开问题反馈页面。
func (a *App) HelpReportIssue() {
	a.openIn(dock.KindURL, "https://gitcode.com/banmao/portal/issues")
}

// HelpCheckUpdate 触发一次更新检查。
func (a *App) HelpCheckUpdate() { a.svc.CheckForUpdate() }

// helpSidebar 构建帮助模块侧栏。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) helpSidebar(c *ui.Context) { help.Sidebar(c, a) }
