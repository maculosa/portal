// 文件：internal/ui/pages/settings/fields.go
// 功能：设置各分区的内容：默认应用、任务通知、主题、导出入口与关于页。
// 作者：Portal
// 日期：2026-11-15

package settings

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// themeOptions 是主题下拉的全部选项（包初始化时取一次）。
var themeOptions = settingsstate.ThemeOptions()

// appSettingBody 构建「个人偏好 · 默认应用」的控件：终端与编辑器各占半行。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func appSettingBody(c *ui.Context, h Host, st Status) {
	fields := make([]widget.FormField, 0, len(st.Apps))
	for _, app := range st.Apps {
		fields = append(fields, appSettingField(c, h, app))
	}
	widget.FormGrid(c, fields...)
}

// notifySettingBody 构建「个人偏好 · 任务通知」的开关：默认开启，改动即时落盘。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func notifySettingBody(c *ui.Context, h Host, st Status) {
	on := st.TaskNotifyOn
	if ui.Checkbox(c, &on, "任务结束时发送系统通知").Label("任务结束时发送系统通知").Changed() {
		h.SettingsSetTaskNotify(on)
	}
}

// linkSettingBody 构建「个人偏好 · 打开链接」的两个开关：应用内打开与自动填充。
// 两个开关都改了立即落盘，不需要重启。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func linkSettingBody(c *ui.Context, h Host, st Status) {
	inApp := !st.LinksInBrowser
	if ui.Checkbox(c, &inApp, "在应用内打开链接").Label("在应用内打开链接").Changed() {
		h.SettingsSetLinksInBrowser(!inApp)
	}
	fill := st.AutoFillPassword
	if ui.Checkbox(c, &fill, "允许「打开并登录」自动填充账号密码").
		Label("允许「打开并登录」自动填充账号密码").Changed() {
		h.SettingsSetAutoFillPassword(fill)
	}
}

// themeSettingBody 构建「通用设置 · 基础设置 · 主题」的下拉：
// 显示值每帧由已存设置推导，选择后立即应用并落盘。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func themeSettingBody(c *ui.Context, h Host, st Status) {
	value := st.ThemeLabel
	widget.FormGrid(c, widget.FormField{Label: "主题", Span: 6, Input: true, Build: func() {
		if ui.Select(c, &value, themeOptions).Label("主题").FillWidth().Changed() {
			h.SettingsSetTheme(value)
		}
	}})
}

// ownerSettingBody 构建「资产归属」的控件。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func ownerSettingBody(c *ui.Context, h Host, st Status) {
	ownerSettingRows(c, h, st)
}

// exportSettingBody 构建「备份与导出 · 导出到本地文件」的控件。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func exportSettingBody(c *ui.Context, h Host, st Status) {
	ui.Column(c).Gap(12).Children(func() {
		for i, row := range st.ExportRows {
			exportSettingRow(c, h, i, row)
		}
	})
}

// exportSettingRow 构建一项导出设置：标签（左）、包含密码开关与导出按钮（右）与条目数小字。
// 条目数为 0 时按钮禁用并改显示空库提示。IncludeSecrets 非空的行才有会话级「包含密码」开关。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - index：导出入口序号；
//   - row：该入口的展示快照。
func exportSettingRow(c *ui.Context, h Host, index int, row ExportRow) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, row.RowLabel).Width(settingsstate.RowLabelWidth).Shrink(0)
		includeSecrets := false
		if row.IncludeSecrets != nil {
			ui.Checkbox(c, row.IncludeSecrets, "包含密码").Label(row.Title + "包含密码")
			includeSecrets = *row.IncludeSecrets
		}
		if h.SettingsButton(c, Button{
			Icon: downloadIcon, Text: "导出", Label: row.Title, Meaning: row.Title,
		}).Disabled(row.Total == 0).Clicked() {
			h.SettingsExport(index, includeSecrets)
		}
		if row.Total == 0 {
			widget.FieldHint(c, row.EmptyMsg)
			return
		}
		ui.Text(c, fmt.Sprintf("共 %d %s", row.Total, row.CountUnit)).FontSize(12).TextColor(t.TextMuted)
	})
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
	ui.Column(c).Gap(12).Children(func() {
		UpdateRows(c, h, st)
		ui.Text(c, "本机的项目、服务器与账号资产管理工具；数据只存在本机，"+
			"需要时可用「备份与导出」带出去。").
			FontSize(12).TextColor(t.TextMuted)
		ui.Textf(c, "当前管理 %d 个项目 / %d 台服务器 / %d 个账号。",
			st.ProjectCount, st.ServerCount, st.AccountCount).
			FontSize(12).TextColor(t.TextMuted)
		ui.Text(c, st.VaultStateText).FontSize(12).TextColor(t.TextMuted)
		// 路径是只读信息：label 在上、值在下，长路径有整行可省略显示。
		widget.FormGrid(c,
			widget.FormField{Label: "数据位置", Span: 12, Build: func() {
				ui.Text(c, st.DataPath).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
			}},
			widget.FormField{Label: "密码库", Span: 12, Build: func() {
				ui.Text(c, st.VaultPath).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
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

// appSettingField 构建一项应用设置：label 在上、下拉在下，说明垫在控件下方。
// 下拉的显示值每帧由设置推导（设置是唯一来源），选择后立即落盘。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - app：该类应用的下拉快照。
//
// 返回：可直接放进 FormGrid 的字段。
func appSettingField(c *ui.Context, h Host, app AppSetting) widget.FormField {
	value := app.Value
	return widget.FormField{Label: app.Label, Span: 6, Input: true, Build: func() {
		sel := ui.Select(c, &value, app.Options).Label(app.Label + "应用").FillWidth()
		if sel.Changed() {
			h.SettingsApplyApp(app.Kind, value)
		}
		widget.FieldHint(c, app.Hint)
	}}
}
