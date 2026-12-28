// 文件：internal/ui/shell/projsettingsviewhost.go
// 功能：把 App 的内部能力适配成项目设置页（pages/projsettings 与 projsettingsstate）的宿主接口。
// 作者：Portal
// 日期：2026-12-28

package shell

import (
	"github.com/egoist/mygo/ui"

	projsettingspage "cc.banmao.portal/portal/internal/ui/pages/projsettings"
	"cc.banmao.portal/portal/internal/ui/projsettingsstate"
)

// 编译期断言：App 实现了项目设置视图与状态控制器的宿主接口。
var (
	_ projsettingspage.Host  = (*App)(nil)
	_ projsettingsstate.Host = (*App)(nil)
)

// ProjSettingsController 返回项目设置页签的会话状态控制器（惰性创建）。
//
// 返回：项目设置控制器指针。
func (a *App) ProjSettingsController() *projsettingsstate.Controller {
	if a.projSettingsCtl == nil {
		a.projSettingsCtl = projsettingsstate.NewController()
	}
	return a.projSettingsCtl
}

// RefreshDocExclusions 在项目的文档排除规则变化后失效正文索引并重新扫描该项目文档。
//
// 参数：
//   - projectID：项目 ID。
func (a *App) RefreshDocExclusions(projectID string) {
	a.docCtl.RefreshExclusions(projectID)
}

// ProjSettingsButton 构建「图标 + 文字」按钮。
//
// 参数：
//   - c：绘制上下文；
//   - b：按钮参数（图标、文字、无障碍名与含义）。
//
// 返回：可直接链式读取 Clicked 的按钮元素。
func (a *App) ProjSettingsButton(c *ui.Context, b projsettingspage.Button) ui.Element {
	return a.iconButton(c, buttonSpec{
		icon: b.Icon, text: b.Text, label: b.Label, meaning: b.Meaning, primary: b.Primary,
	})
}

// ProjSettingsIconOnlyButton 构建纯图标按钮（紧凑行内移除按钮）。
//
// 参数：
//   - c：绘制上下文；
//   - ic：图标；
//   - label：无障碍名；
//   - meaning：悬浮提示含义。
//
// 返回：按钮元素。
func (a *App) ProjSettingsIconOnlyButton(c *ui.Context, ic *ui.SVG, label, meaning string) ui.Element {
	return a.iconOnlyButton(c, ic, "", label, meaning)
}

// ProjSettingsOwners 返回全局设置里的归属候选清单。
//
// 返回：归属名称切片。
func (a *App) ProjSettingsOwners() []string {
	return a.store.Owners()
}

// ProjSettingsServerName 解析全局服务器显示名。
//
// 参数：
//   - serverID：全局服务器 ID。
//
// 返回：服务器显示名；服务器不存在时 ok 为 false。
func (a *App) ProjSettingsServerName(serverID string) (string, bool) {
	srv, ok := a.store.ServerByID(serverID)
	if !ok {
		return "", false
	}
	return srv.Name, true
}

// ProjSettingsAccountName 解析全局账号显示名。
//
// 参数：
//   - accountID：全局账号 ID。
//
// 返回：账号显示名；账号不存在时 ok 为 false。
func (a *App) ProjSettingsAccountName(accountID string) (string, bool) {
	acc, ok := a.store.AccountByID(accountID)
	if !ok {
		return "", false
	}
	return acc.Name, true
}

// ProjSettingsCopyPath 把项目本地路径写入剪贴板并提示成功。
//
// 参数：
//   - c：绘制上下文；
//   - path：项目本地绝对路径。
func (a *App) ProjSettingsCopyPath(c *ui.Context, path string) {
	c.WriteClipboard(path)
	a.notifySuccess("路径已复制到剪贴板")
}
