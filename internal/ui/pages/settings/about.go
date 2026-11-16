// 文件：internal/ui/pages/settings/about.go
// 功能：「关于 Portal」分类：版本行、检查更新、本机统计、数据位置与文件管理器入口。
// 作者：Portal
// 日期：2026-11-15

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// UpdateRows 构建「关于 Portal」的版本行与「检查更新」入口。
//
// 检查更新交给 mygo 内置更新（plugins/updater）：它自己的窗口负责发布说明、
// 下载进度、安装与重启，以及「跳过此版本 / 稍后提醒」，并在后台按间隔自动检查。
// 这里只放一个入口按钮；未接入更新（UpdateCheckable 为假，如测试或未启用插件的构建）
// 时按钮禁用并在下方说明原因，避免调用未启用的插件。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func UpdateRows(c *ui.Context, h Host, st Status) {
	t := c.Theme()
	ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "Portal").FontSize(design.FontTitle).Bold()
		ui.Text(c, "v"+st.Version).FontSize(design.FontSmall).TextColor(t.TextMuted)
		if h.SettingsButton(c, Button{
			Icon: refreshIcon, Text: "检查更新", Meaning: "检查是否有新版本",
		}).Disabled(!st.UpdateCheckable).Clicked() {
			h.SettingsCheckForUpdate()
		}
	})
	if !st.UpdateCheckable {
		mutedHint(c, "当前构建没有接入自动更新，「检查更新」不可用。")
	}
}

// aboutSettingBody 构建「关于 Portal」的控件：名称与版本、一句话说明、
// 本机统计、数据文件位置与「在文件管理器中显示」。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func aboutSettingBody(c *ui.Context, h Host, st Status) {
	t := c.Theme()
	ui.Column(c).Gap(design.SpaceMD).Children(func() {
		UpdateRows(c, h, st)
		ui.Text(c, "本机的项目、服务器与账号资产管理工具；数据只存在本机，"+
			"需要时可用「备份与导出」带出去。").
			FontSize(design.FontSmall).TextColor(t.TextMuted)
		ui.Textf(c, "当前管理 %d 个项目 / %d 台服务器 / %d 个账号。",
			st.ProjectCount, st.ServerCount, st.AccountCount).
			FontSize(design.FontSmall).TextColor(t.TextMuted)
		// 路径是只读信息：label 在上、值在下，长路径有整行可省略显示。
		// 密码库文件与数据文件在同一目录，状态见「密码库」分类，这里不再重复。
		widget.FormGrid(c,
			widget.FormField{Label: "数据位置", Span: 12, Build: func() {
				ui.Text(c, st.DataPath).FontSize(design.FontSmall).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
			}},
		)
		// 用 Row + Spacer 让按钮保持自然宽度（列布局里按钮会拉满整宽）。
		ui.Row(c).Children(func() {
			if h.SettingsButton(c, Button{
				Icon: folderOpenIcon, Text: dock.RevealInFileManagerLabel(),
				Label:   dock.RevealInFileManagerLabel() + "数据目录",
				Meaning: "在" + dock.FileManagerName() + "中打开 Portal 的数据目录",
			}).Clicked() {
				h.SettingsOpenDataDir()
			}
			ui.Spacer(c)
		})
	})
}
