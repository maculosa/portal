// 文件：internal/ui/pages/projsettings/host.go
// 功能：项目「设置」页签视图依赖的 Host 接口、按钮参数与图标资源。
// 作者：Portal
// 日期：2026-12-28

package projsettings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/icon"
	"cc.banmao.portal/portal/internal/ui/projsettingsstate"
)

// 视图图标：沿用 Graphite 静态图标集，在包初始化时解析一次。
var (
	prefsIcon  = icon.Must("prefs")
	listIcon   = icon.Must("list-checks")
	serverIcon = icon.Must("server")
	personIcon = icon.Must("person")
	folderIcon = icon.Must("folder-open")
	plusIcon   = icon.Must("plus")
	closeIcon  = icon.Must("close")
	saveIcon   = icon.Must("save")
	resetIcon  = icon.Must("reset")
	editIcon   = icon.Must("edit")
	trashIcon  = icon.Must("trash")
	copyIcon   = icon.Must("copy")
	checkIcon  = icon.Must("check")
	eyeOffIcon = icon.Must("eye-off")
)

// Button 描述「图标 + 文字」按钮参数。
type Button struct {
	Icon    *ui.SVG // 左侧图标
	Text    string  // 可见文字
	Label   string  // 无障碍名，留空时用 Text
	Meaning string  // 悬浮提示，留空时用 Text
	Primary bool    // 是否主色按钮
}

// Host 是项目设置视图依赖的宿主能力，由应用外壳 *App 实现。
type Host interface {
	projsettingsstate.Host

	// ProjSettingsController 返回项目设置会话控制器。
	ProjSettingsController() *projsettingsstate.Controller
	// ProjSettingsButton 构建「图标 + 文字」按钮。
	ProjSettingsButton(c *ui.Context, b Button) ui.Element
	// ProjSettingsIconOnlyButton 构建纯图标按钮（label 为无障碍名）。
	ProjSettingsIconOnlyButton(c *ui.Context, ic *ui.SVG, label, meaning string) ui.Element
	// ProjSettingsOwners 返回全局设置里的归属候选清单。
	ProjSettingsOwners() []string
	// ProjSettingsServerName 解析全局服务器显示名；服务器不存在时 ok 为 false。
	ProjSettingsServerName(serverID string) (name string, ok bool)
	// ProjSettingsAccountName 解析全局账号显示名；账号不存在时 ok 为 false。
	ProjSettingsAccountName(accountID string) (name string, ok bool)
	// ProjSettingsCopyPath 把项目路径写入剪贴板并提示。
	ProjSettingsCopyPath(c *ui.Context, path string)
}
