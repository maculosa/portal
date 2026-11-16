// 文件：internal/ui/pages/settings/prefs.go
// 功能：「个人偏好」分类的控件（默认应用、任务通知、打开链接），以及「密码库」的自动填充开关。
// 作者：Portal
// 日期：2026-11-16

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/widget"
)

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
		mutedHint(c, app.Hint)
	}}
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

// linkSettingBody 构建「个人偏好 · 打开链接」的开关：应用内打开，改了立即落盘。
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
}

// autoFillSettingBody 构建「密码库 · 自动填充」的开关：它决定密码能否被填进网页，
// 归在密码库而不是个人偏好里。改了立即落盘。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func autoFillSettingBody(c *ui.Context, h Host, st Status) {
	fill := st.AutoFillPassword
	if ui.Checkbox(c, &fill, "允许「打开并登录」自动填充账号密码").
		Label("允许「打开并登录」自动填充账号密码").Changed() {
		h.SettingsSetAutoFillPassword(fill)
	}
}
