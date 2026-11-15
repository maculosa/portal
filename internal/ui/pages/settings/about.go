// 文件：internal/ui/pages/settings/about.go
// 功能：「关于 Portal」顶部的版本行与「检查更新」入口。
// 作者：Portal
// 日期：2026-11-15

package settings

import (
	"github.com/egoist/mygo/ui"
)

// UpdateRows 构建「关于 Portal」的版本行与「检查更新」入口。
//
// 检查更新交给 mygo 内置更新（plugins/updater）：它自己的窗口负责发布说明、
// 下载进度、安装与重启，以及「跳过此版本 / 稍后提醒」，并在后台按间隔自动检查。
// 这里只放一个入口按钮；未接入更新（UpdateCheckable 为假，如测试或未启用插件的构建）
// 时按钮禁用，避免调用未启用的插件。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func UpdateRows(c *ui.Context, h Host, st Status) {
	t := c.Theme()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "Portal").FontSize(14).Bold()
		ui.Text(c, "v"+st.Version).FontSize(12).TextColor(t.TextMuted)
		if h.SettingsButton(c, Button{
			Icon: refreshIcon, Text: "检查更新", Meaning: "检查是否有新版本",
		}).Disabled(!st.UpdateCheckable).Clicked() {
			h.SettingsCheckForUpdate()
		}
	})
}
