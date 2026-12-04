// 文件：serversviewhost.go
// 功能：把 App 的内部能力适配成服务器库页视图需要的宿主接口（serverspage.Host），
//       并承接 /s/{id} 的页面入口与标题计算。
//       视图包只依赖接口，因此 ui/pages/servers 不会反向引用外壳。
// 作者：Portal
// 日期：2026-11-15

package shell

import (
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/dock"
	serverspage "cc.banmao.portal/portal/internal/ui/pages/servers"
	"cc.banmao.portal/portal/internal/ui/serverstate"
)

// 编译期断言：App 实现了服务器库页视图的宿主接口。
var _ serverspage.Host = (*App)(nil)

// serverPage 构建全局服务器页（/s/{id} 与 /s/new，详情 / 管理面板两个页签）。
//
// 参数：
//   - c：界面上下文；
//   - r：当前路由；
//   - id：服务器 ID；"new" 表示新建。
func (a *App) serverPage(c *ui.Context, r *ui.Route, id string) {
	if a.serverCtl.DraftFor(id) == nil {
		a.setPageTitle(r, "服务器不存在")
		serverspage.Missing(c, a)
		return
	}
	a.setPageTitle(r, a.serverPageTitle(id))
	serverspage.Page(c, a, id)
}

// serverPageTitle 返回服务器页的窗口标题：新建或服务器名，管理面板页签追加说明。
//
// 参数：
//   - id：服务器 ID；"new" 表示新建。
//
// 返回：用于窗口标题的文案。
func (a *App) serverPageTitle(id string) string {
	title := "新建服务器"
	if id != "new" {
		if srv, ok := a.store.ServerByID(id); ok {
			title = srv.Name
		}
	}
	if a.serverCtl.TabFor(id) == serverstate.TabPanels {
		title += " · 管理面板"
	}
	return title
}

// ServerShortcuts 处理全局服务器模块的键盘快捷键：
// 新建、保存、Esc 取消（三种场景都可用），以及仅在已有服务器详情页生效的
// 在终端中打开、测试连接、置顶 / 取消置顶、删除。
// 与右键菜单一一对应；每帧无条件注册、只对动作设条件（既有教训）。
//
// 参数：
//   - c：界面上下文；
//   - id：服务器 ID；
//   - creating：是否处于新建页。
func (a *App) ServerShortcuts(c *ui.Context, id string, creating bool) {
	newSrv := a.shortcut(c, actServerNew)
	save := a.shortcut(c, actServerSave)
	cancel := c.Shortcut(0, ui.KeyEscape)
	terminal := a.shortcut(c, actServerTerminal)
	testConn := a.shortcut(c, actServerTest)
	pin := a.shortcut(c, actServerPin)
	del := a.shortcut(c, actServerRemove)

	switch {
	case newSrv && id != "new":
		a.router.Push(serverNewRoute)
	case save:
		if d := a.serverCtl.DraftFor(id); d != nil {
			a.serverCtl.Save(d)
		}
	case cancel:
		a.serverCtl.Cancel(creating)
	case !creating && terminal:
		a.serverCtl.OpenTerminal(id)
	case !creating && testConn:
		a.serverCtl.TestConnection(id)
	case !creating && pin:
		a.serverCtl.TogglePin(id)
	case !creating && del:
		a.serverCtl.AskRemove(id)
	}
}

// LibraryButton 构建服务器库页上的「图标 + 文字」按钮。
//
// 参数：
//   - c：界面上下文；
//   - b：按钮描述。
//
// 返回：可链式判断点击的按钮。
func (a *App) LibraryButton(c *ui.Context, b serverspage.Button) ui.Element {
	return a.iconButton(c, buttonSpec{
		icon: b.Icon, action: b.Action, text: b.Text,
		label: b.Label, meaning: b.Meaning, primary: b.Primary,
	})
}

// LibraryIconButton 构建服务器库页上的纯图标按钮。
//
// 参数：
//   - c：界面上下文；
//   - ic：按钮图标；
//   - action：快捷键动作 ID，空字符串表示没有快捷键；
//   - label：无障碍名；
//   - meaning：气泡说明。
//
// 返回：可链式判断点击的按钮。
func (a *App) LibraryIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) ui.Element {
	return a.iconOnlyButton(c, ic, action, label, meaning)
}

// LibraryPrimaryIconButton 构建服务器库页上的主色纯图标按钮。
//
// 参数：
//   - c：界面上下文；
//   - ic：按钮图标；
//   - action：快捷键动作 ID，空字符串表示没有快捷键；
//   - label：无障碍名；
//   - meaning：气泡说明。
//
// 返回：可链式判断点击的按钮。
func (a *App) LibraryPrimaryIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) ui.Element {
	return a.primaryIconOnlyButton(c, ic, action, label, meaning)
}

// LibraryOverflowMenu 构建服务器库页上的「⋯」溢出菜单按钮。
//
// 参数：
//   - c：界面上下文；
//   - label：无障碍名；
//   - tooltip：悬浮提示；
//   - build：向菜单里添加条目。
func (a *App) LibraryOverflowMenu(c *ui.Context, label, tooltip string, build func(m *ui.Menu)) {
	overflowMenu(c, label, tooltip, build)
}

// MenuShortcut 返回动作在菜单里展示的快捷键（修饰键 + 按键）。
//
// 参数：
//   - action：快捷键动作 ID。
//
// 返回：修饰键与按键。
func (a *App) MenuShortcut(action string) (ui.Modifiers, ui.Key) {
	return a.menuShortcut(action)
}

// ServerTagSuggestions 返回全部服务器已用过的标签（去重、保持出现顺序），供标签输入建议。
//
// 返回：标签建议列表。
func (a *App) ServerTagSuggestions() []string {
	var out []string
	for _, srv := range a.store.Servers() {
		for _, tag := range srv.Tags {
			if !slices.Contains(out, tag) {
				out = append(out, tag)
			}
		}
	}
	return out
}

// OwnerOptions 返回归属下拉的选项（含空值占位与当前值）。
//
// 参数：
//   - current：当前归属值。
//
// 返回：下拉选项。
func (a *App) OwnerOptions(current string) []string {
	return ownerOptions(a.store.Owners(), current)
}

// SecretAvailable 报告系统钥匙串是否可用。
//
// 返回：可用时为 true。
func (a *App) SecretAvailable() bool {
	return a.secrets.Available()
}

// SecretCopyable 报告某个钥匙串引用是否存在且可复制。
//
// 参数：
//   - ref：钥匙串引用名。
//
// 返回：可复制时为 true。
func (a *App) SecretCopyable(ref string) bool {
	return a.secretCopyable(ref)
}

// OpenPanel 打开服务器面板：按设置交给系统浏览器，或在应用内网页窗口打开。
//
// 参数：
//   - serverID：服务器 ID；"new" 表示尚未保存的新建服务器；
//   - panelID：面板 ID；
//   - title：窗口标题；
//   - rawURL：面板地址。
func (a *App) OpenPanel(serverID, panelID, title, rawURL string) {
	a.openPanelPage(serverID, panelID, title, rawURL, nil)
}

// OpenPanelLogin 在应用内打开服务器面板，并填入账号与密码。
// 密码库锁定态先解锁；读取密码失败时仍打开页面（能填账号就只填账号）。
//
// 参数：
//   - serverID：服务器 ID；"new" 表示尚未保存的新建服务器；
//   - panelID：面板 ID；
//   - title：窗口标题；
//   - rawURL：面板地址；
//   - account：面板账号，可空。
func (a *App) OpenPanelLogin(serverID, panelID, title, rawURL, account string) {
	host, ok := webHost(rawURL)
	if !ok {
		a.notifyError("面板地址不是有效的 http/https 链接")
		return
	}
	key := panelWebKey(serverID, panelID)
	a.withUnlocked(vaultOriginMain, "打开并登录", func() {
		// 新建服务器还没落盘，密码不可能在钥匙串里：直接只填账号。
		if serverID == "new" {
			a.openWebWindow(key, title, rawURL, &webFill{username: account, host: host})
			return
		}
		ref := domain.PanelSecretRef(serverID, panelID)
		var password string
		a.asyncRun(func() error {
			var err error
			password, err = a.secrets.Get(ref)
			return err
		}, func(err error) {
			if err != nil {
				if strings.TrimSpace(account) == "" {
					a.notifyError("这个面板没有可填的账号或密码，将只打开页面")
					a.openWebWindow(key, title, rawURL, nil)
					return
				}
				a.notifyWarn("读取密码失败（" + vaultErrText(err) + "），将只填入账号")
				a.openWebWindow(key, title, rawURL, &webFill{username: account, host: host})
				return
			}
			a.openWebWindow(key, title, rawURL, &webFill{
				username: account, password: password, host: host,
			})
		})
	})
}

// openPanelPage 校验面板地址并按设置打开：系统浏览器或应用内窗口。
//
// 参数：
//   - serverID：服务器 ID；
//   - panelID：面板 ID；
//   - title：窗口标题；
//   - rawURL：面板地址；
//   - fill：登录填充任务；nil 表示只打开页面。
func (a *App) openPanelPage(serverID, panelID, title, rawURL string, fill *webFill) {
	rawURL = strings.TrimSpace(rawURL)
	if !isWebURL(normalizeAddr(rawURL)) {
		a.notifyError("面板地址不是有效的 http/https 链接")
		return
	}
	if fill == nil && a.store.Settings().PanelLinksInBrowser {
		a.openIn(dock.KindURL, normalizeAddr(rawURL))
		return
	}
	a.openWebWindow(panelWebKey(serverID, panelID), title, rawURL, fill)
}

// panelWebKey 返回面板应用内窗口的复用键：不同服务器 / 面板各自一个窗口。
//
// 参数：
//   - serverID：服务器 ID；
//   - panelID：面板 ID。
//
// 返回：窗口复用键。
func panelWebKey(serverID, panelID string) string {
	return "panel:" + serverID + ":" + panelID
}

// PasswordRow 构建一行密码编辑（输入框 + 复制 + ⋯ 清除）。
//
// 参数：
//   - c：界面上下文；
//   - draft：密码草稿的可写指针；
//   - ref：钥匙串引用名，空串表示尚未落盘；
//   - what：提示用的名字。
func (a *App) PasswordRow(c *ui.Context, draft *string, ref, what string) {
	a.passwordRow(c, draft, ref, what)
}

// CopySecret 复制一个钥匙串条目（锁定态先解锁）。
//
// 参数：
//   - ref：钥匙串引用名；
//   - what：提示用的名字。
func (a *App) CopySecret(ref, what string) {
	a.copySecret(vaultOriginMain, ref, what)
}

// ShowNewServer 跳转到新建服务器页。
func (a *App) ShowNewServer() {
	a.router.Replace(serverNewRoute)
}

// LibraryStats 汇总服务器库顶部的四个指标：总数、在线、本月部署与平均耗时。
//
// 返回：指标快照。
// LibraryOpenURL 用系统浏览器打开管理面板地址（只放行 http/https）。
//
// 参数：
//   - url：面板地址。
func (a *App) LibraryOpenURL(url string) {
	a.openIn(dock.KindURL, url)
}

// ServerRecentDeploys 返回某台服务器最近的部署记录（跨项目，最新在前，最多 3 条）。
//
// 参数：
//   - serverID：服务器 ID。
//
// 返回：
//   - 最近的部署记录切片；没有记录时返回 nil。
func (a *App) ServerRecentDeploys(serverID string) []domain.DeployRecord {
	var out []domain.DeployRecord
	for _, p := range a.store.Projects() {
		for _, ref := range p.Servers {
			if ref.ServerID != serverID {
				continue
			}
			out = append(out, a.store.DeployRuns(p.ID, serverID)...)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartedAt.After(out[j].StartedAt) })
	if len(out) > 3 {
		out = out[:3]
	}
	return out
}

func (a *App) LibraryStats() serverspage.LibraryStats {
	var st serverspage.LibraryStats
	st.Servers = len(a.store.Servers())
	for _, srv := range a.store.Servers() {
		if test := a.serverCtl.TestOf(srv.ID); test != nil && !test.Running && test.Err == "" {
			st.Online++
		}
	}
	now := time.Now()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	var total time.Duration
	for _, p := range a.store.Projects() {
		for _, ref := range p.Servers {
			for _, rec := range a.store.DeployRuns(p.ID, ref.ServerID) {
				if rec.StartedAt.Before(monthStart) || rec.EndedAt.IsZero() {
					continue
				}
				st.Deploys++
				total += rec.EndedAt.Sub(rec.StartedAt)
			}
		}
	}
	if st.Deploys > 0 {
		st.Average = total / time.Duration(st.Deploys)
	}
	return st
}
