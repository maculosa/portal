// 文件：contracts.go
// 功能：模块迁移用的依赖契约。页面模块日后拆出 ui/shell 时，只允许通过这里的
//       六组能力访问 App：存储、通知、导航、快捷键、控件与平台服务，
//       避免模块直接摸 App 的内部状态。本文件暂留 shell 包内做编译期校验；
//       模块真正迁出时整体搬到 ui/shell/contract，并把 buttonSpec 等类型导出。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/platform/docs"
	execpkg "cc.banmao.portal/portal/internal/platform/exec"
	"cc.banmao.portal/portal/internal/platform/gitx"
	"cc.banmao.portal/portal/internal/platform/keychain"
	"cc.banmao.portal/portal/internal/platform/remote"
	"cc.banmao.portal/portal/internal/platform/webdav"
	"cc.banmao.portal/portal/internal/storage"
)

// storeHost 是模块对业务数据的访问能力：读取清单、修改后落盘。
type storeHost interface {
	data() *storage.Store // 业务数据（项目、服务器、账号、设置）
	persist() bool        // 把当前数据写回磁盘，返回是否成功
}

// notifierHost 是模块的提示能力：主窗口与设置窗口各一组，避免提示跑到另一个窗口。
type notifierHost interface {
	notifySuccess(msg string)                           // 主窗口：成功提示
	notifyWarn(msg string)                              // 主窗口：警告提示
	notifyError(msg string)                             // 主窗口：错误提示
	notifySettingsSuccess(msg string)                   // 设置窗口：成功提示
	notifySettingsWarn(msg string)                      // 设置窗口：警告提示
	notifySettingsError(msg string)                     // 设置窗口：错误提示
	notifySettingsAction(msg, label string, run func()) // 设置窗口：带一个动作按钮的提示
}

// navigatorHost 是模块的导航能力：跳转路由、维护页面标题。
type navigatorHost interface {
	nav() *ui.Router                        // 路由器：路径即页面状态
	setPageTitle(r *ui.Route, title string) // 设置窗口标题栏里的页面名
}

// shortcutsHost 是模块的快捷键能力：查询绑定、把快捷键拼进按钮文案。
type shortcutsHost interface {
	binding(id string) (ui.Modifiers, ui.Key, bool) // 查询动作当前生效的键位
	withKey(id, text string) string                 // 在按钮文字后追加快捷键标签
	buttonTip(action, meaning string) string        // 生成「含义 · 快捷键」气泡文案
}

// controlsHost 是模块的通用控件能力：按钮工厂、确认对话框与后台任务。
type controlsHost interface {
	iconButton(c *ui.Context, s buttonSpec) *ui.Element                                         // 图标 + 文字按钮
	iconOnlyButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) *ui.Element        // 纯图标按钮
	primaryIconOnlyButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) *ui.Element // 主色纯图标按钮
	askConfirm(title, message, okLabel string, onOK func())                                     // 危险操作二次确认
	asyncRun(work func() error, apply func(error))                                              // 后台执行
}

// services 是模块可以使用的平台服务：全部是只读句柄，模块不负责创建或关闭它们。
type services struct {
	Picker      dock.Picker            // 选择本地文件夹
	Opener      dock.Opener            // 在外部程序中打开
	Prober      dock.Prober            // 项目探测
	Git         gitx.GitReader         // 只读 git 查询
	Runner      execpkg.Runner         // 任务进程启停
	Docs        docs.DocReader         // 项目文档扫描与读写
	Remote      remote.RemoteRunner    // 远端命令执行
	SSHTerminal remote.SSHTerminal     // 在终端中打开 ssh 会话
	Secrets     keychain.SecretStore   // 密码存储（钥匙串或密码库）
	Sync        remote.SyncEngine      // 部署上传（rsync）
	Nutstore    webdav.NutstoreBackend // 坚果云备份（WebDAV）
}

// servicesHost 返回模块可用的平台服务集合。
type servicesHost interface {
	services() services
}

// moduleHost 是页面模块可以依赖的全部能力。模块只面向这组接口编写，
// 不直接引用 App 的字段，迁移到子包时才不会形成 shell 与模块的双向依赖。
type moduleHost interface {
	storeHost
	notifierHost
	navigatorHost
	shortcutsHost
	controlsHost
	servicesHost
}

// 编译期断言：App 实现了全部契约。任何一组能力的方法签名被改动，这里会先报错，
// 提醒同时更新模块侧的使用方式。
var (
	_ storeHost     = (*App)(nil)
	_ notifierHost  = (*App)(nil)
	_ navigatorHost = (*App)(nil)
	_ shortcutsHost = (*App)(nil)
	_ controlsHost  = (*App)(nil)
	_ servicesHost  = (*App)(nil)
	_ moduleHost    = (*App)(nil)
)

// data 返回业务数据，供模块读取与修改项目、服务器、账号与设置。
//
// 返回：应用持有的存储实例。
func (a *App) data() *storage.Store {
	return a.store
}

// nav 返回路由器，模块用它跳转页面或读取当前路径。
//
// 返回：应用持有的路由实例。
func (a *App) nav() *ui.Router {
	return a.router
}

// services 返回模块可用的平台服务只读句柄集合。
//
// 返回：按用途分组的一组服务。
func (a *App) services() services {
	return services{
		Picker:      a.picker,
		Opener:      a.opener,
		Prober:      a.prober,
		Git:         a.git,
		Runner:      a.runner,
		Docs:        a.docs,
		Remote:      a.remote,
		SSHTerminal: a.sshTerminal,
		Secrets:     a.secrets,
		Sync:        a.sync,
		Nutstore:    a.nutstore,
	}
}
