// 文件：accountviewhost.go
// 功能：把 App 的内部能力适配成账号页视图需要的宿主接口（accounts.Host），
//       并承接 /accounts/{id} 的页面入口与标题计算。
//       视图包只依赖接口，因此 ui/pages/accounts 不会反向引用外壳。
// 作者：Portal
// 日期：2026-11-15

package shell

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/accountstate"
	accountspage "cc.banmao.portal/portal/internal/ui/pages/accounts"
)

// 编译期断言：App 实现了账号页视图的宿主接口。
var _ accountspage.Host = (*App)(nil)

// accountLibPage 构建「账号管理」模块的一页：新建表单、编辑表单或账号详情。
//
// 参数：
//   - c：界面上下文；
//   - r：当前路由；
//   - id：账号 ID；"new" 表示新建。
func (a *App) accountLibPage(c *ui.Context, r *ui.Route, id string) {
	a.setPageTitle(r, a.accountLibTitle(id))
	accountspage.LibraryPage(c, a, id)
}

// accountLibTitle 返回账号管理页的窗口标题。
//
// 参数：
//   - id：账号 ID；"new" 表示新建。
//
// 返回：用于窗口标题的文案。
func (a *App) accountLibTitle(id string) string {
	if id == "new" {
		return "新建账号"
	}
	if acc, ok := a.store.AccountByID(id); ok {
		return "账号管理 · " + acc.Name
	}
	return "账号不存在"
}

// AccountController 返回账号模块的控制器。
//
// 返回：应用持有的账号控制器。
func (a *App) AccountController() *accountstate.Controller {
	return a.accountCtl
}

// AccountPaneWidth 返回账号列表宽度的可写指针，拖拽结果由退出时统一落盘。
//
// 返回：指向面板宽度状态的指针。
func (a *App) AccountPaneWidth() *float32 {
	return &a.layoutCtl.Account
}

// ProjectShortcuts 注册项目账号页签的快捷键。
//
// 参数：
//   - c：界面上下文；
//   - p：当前项目；
//   - s：账号页签状态。
func (a *App) ProjectShortcuts(c *ui.Context, p *domain.Project, s *accountstate.State) {
	a.accountShortcuts(c, p, s)
}

// LibraryShortcuts 注册账号管理页的快捷键。
//
// 参数：
//   - c：界面上下文；
//   - id：账号 ID。
func (a *App) LibraryShortcuts(c *ui.Context, id string) {
	a.libShortcuts(c, id)
}

// AccountButton 构建账号页上的「图标 + 文字」按钮。
//
// 参数：
//   - c：界面上下文；
//   - b：按钮描述。
//
// 返回：可链式判断点击的按钮。
func (a *App) AccountButton(c *ui.Context, b accountspage.Button) *ui.Element {
	return a.iconButton(c, buttonSpec{
		icon: b.Icon, action: b.Action, text: b.Text,
		label: b.Label, meaning: b.Meaning, primary: b.Primary,
	})
}

// AccountIconButton 构建账号页上的纯图标按钮。
//
// 参数：
//   - c：界面上下文；
//   - ic：按钮图标；
//   - action：快捷键动作 ID，空字符串表示没有快捷键；
//   - label：无障碍名；
//   - meaning：气泡说明。
//
// 返回：可链式判断点击的按钮。
func (a *App) AccountIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) *ui.Element {
	return a.iconOnlyButton(c, ic, action, label, meaning)
}

// AccountPrimaryIconButton 构建账号页上的主色纯图标按钮。
//
// 参数：
//   - c：界面上下文；
//   - ic：按钮图标；
//   - action：快捷键动作 ID，空字符串表示没有快捷键；
//   - label：无障碍名；
//   - meaning：气泡说明。
//
// 返回：可链式判断点击的按钮。
func (a *App) AccountPrimaryIconButton(c *ui.Context, ic *ui.SVG, action, label,
	meaning string) *ui.Element {

	return a.primaryIconOnlyButton(c, ic, action, label, meaning)
}

// AccountOverflowMenu 构建账号页上的「⋯」溢出菜单按钮。
//
// 参数：
//   - c：界面上下文；
//   - label：无障碍名；
//   - tooltip：悬浮提示；
//   - build：向菜单里添加条目。
func (a *App) AccountOverflowMenu(c *ui.Context, label, tooltip string, build func(m *ui.Menu)) {
	overflowMenu(c, label, tooltip, build)
}

// AccountMenuShortcut 返回动作在菜单里展示的快捷键（修饰键 + 按键）。
//
// 参数：
//   - action：快捷键动作 ID。
//
// 返回：修饰键与按键。
func (a *App) AccountMenuShortcut(action string) (ui.Modifiers, ui.Key) {
	return a.menuShortcut(action)
}

// CopyAccountURL 把账号域名复制到剪贴板并提示。
//
// 参数：
//   - c：界面上下文；
//   - id：账号 ID。
func (a *App) CopyAccountURL(c *ui.Context, id string) {
	a.copyAccountURL(c, id)
}

// ShowLibrary 跳转到账号管理的落地页。
func (a *App) ShowLibrary() {
	a.router.Replace(a.defaultModulePath(moduleAccounts))
}
