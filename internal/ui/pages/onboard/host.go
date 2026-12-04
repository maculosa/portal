// 文件：internal/ui/pages/onboard/host.go
// 功能：引导窗口视图依赖的宿主接口与视图图标。
//       视图只负责绘制，步骤推进、窗口关闭与主题应用由外壳注入。
// 作者：Portal
// 日期：2026-11-15

package onboard

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/icon"
)

// 引导视图用到的图标（随二进制发布的静态资源，包初始化时解析一次）。
var (
	folderIcon     = icon.Must("folder")      // 本地项目
	serverIcon     = icon.Must("server")      // 远端服务器
	personIcon     = icon.Must("person")      // 账号凭据
	backupIcon     = icon.Must("backup")      // 云端备份
	closeIcon      = icon.Must("close")       // 跳过
	arrowLeftIcon  = icon.Must("arrow-left")  // 上一步
	arrowRightIcon = icon.Must("arrow-right") // 下一步
	checkIcon      = icon.Must("check")       // 开始使用
	lockIcon       = icon.Must("lock")        // 数据保存说明
)

// Host 是引导视图依赖的宿主能力，由应用外壳（*App）实现。
type Host interface {
	// OnboardStep 返回当前步骤序号（0 起始）。
	OnboardStep() int
	// OnboardNext 前进一步。
	OnboardNext()
	// OnboardPrev 回退一步。
	OnboardPrev()
	// OnboardSkip 跳过引导。
	OnboardSkip()
	// OnboardFinish 完成引导。
	OnboardFinish()
	// OnboardButton 构建「图标 + 文字」按钮。
	OnboardButton(c *ui.Context, b Button) ui.Element
	// OnboardApplyGlassTheme 把本帧主题换成中性玻璃调色板。
	OnboardApplyGlassTheme(c *ui.Context)
}
