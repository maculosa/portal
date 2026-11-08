package shell

import (
	"github.com/egoist/mygo/ui"
)

// aboutUpdateRows 构建「关于 Portal」的版本行与「检查更新」入口。
//
// 检查更新交给 mygo 内置更新（plugins/updater）：它自己的窗口负责发布说明、
// 下载进度、安装与重启，以及「跳过此版本 / 稍后提醒」，并在后台按间隔自动检查。
// 这里只放一个入口按钮；未接入更新（updateCheck 为 nil，如测试或未启用插件的构建）
// 时按钮禁用，避免调用未启用的插件。
func (a *App) aboutUpdateRows(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "Portal").FontSize(14).Bold()
		ui.Text(c, "v"+appVersion()).FontSize(12).TextColor(t.TextMuted)
		if a.iconButton(c, buttonSpec{
			icon: refreshIcon, text: "检查更新", meaning: "检查是否有新版本",
		}).Disabled(a.updateCheck == nil).Clicked() && a.updateCheck != nil {
			a.updateCheck()
		}
	})
}
