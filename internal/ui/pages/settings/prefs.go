// 文件：internal/ui/pages/settings/prefs.go
// 功能：「个人偏好」分类的控件（默认应用、任务通知、打开链接），以及「密码库」的自动填充开关。
// 作者：Portal
// 日期：2026-11-16

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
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
	for _, app := range st.Apps {
		if h.SettingsForm().AppManager == string(app.Kind) {
			appManager(c, h, app)
		}
	}
}

func appManager(c *ui.Context, h Host, app AppSetting) {
	form := h.SettingsForm()
	ui.Column(c).Key("manage-" + string(app.Kind)).Gap(design.SpaceSM).FillWidth().Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "管理"+app.Label).Bold()
			ui.Spacer(c)
			if ui.Button(c, "收起").Label("收起应用管理").Clicked() {
				form.AppManager = ""
			}
		})
		for _, item := range app.Items {
			ui.Row(c).Key(item.ID).AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
				ui.Text(c, item.Name).Grow(1)
				if item.Custom {
					mutedHint(c, "自定义")
				}
				text := "设为默认"
				if app.DefaultID == item.ID {
					text = "默认"
				}
				if ui.Button(c, text).Label("设为默认 " + item.Name).Disabled(app.DefaultID == item.ID).Clicked() {
					h.SettingsDefaultApp(app.Kind, item.ID)
				}
				if ui.Button(c, "移除").Label("移除应用 " + item.Name).Clicked() {
					h.SettingsRemoveApp(app.Kind, item.ID)
				}
			})
		}
		if len(app.Items) == 0 {
			mutedHint(c, "列表为空，未指定应用时使用系统默认。")
		}
		if app.HasHidden && ui.Button(c, "恢复自动识别列表").Label("恢复自动识别列表").Clicked() {
			h.SettingsRestoreApps(app.Kind)
		}
		picking := form.AppPicking == string(app.Kind)
		text := "选择本机应用"
		if picking {
			text = "等待选择…"
		}
		if h.SettingsButton(c, Button{Icon: plusIcon, Text: text, Label: "添加" + app.Label, Primary: true}).
			Disabled(picking).Clicked() {
			h.SettingsAddApp(app.Kind)
		}
		mutedHint(c, "打开系统选择窗口挑选已安装的应用；名称与启动方式自动识别，无需填写路径或参数。")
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
		mutedHint(c, app.Hint)
		if ui.Button(c, "管理"+app.Label).Label("管理" + app.Label).Clicked() {
			form := h.SettingsForm()
			if form.AppManager != string(app.Kind) {
				form.AppManager = string(app.Kind)
			}
		}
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
	accountInApp := !st.LinksInBrowser
	if ui.Checkbox(c, &accountInApp, "账号链接在应用内打开").Label("账号链接在应用内打开").Changed() {
		h.SettingsSetLinksInBrowser(!accountInApp)
	}
	panelInApp := !st.PanelLinksInBrowser
	if ui.Checkbox(c, &panelInApp, "服务器面板链接在应用内打开").Label("服务器面板链接在应用内打开").Changed() {
		h.SettingsSetPanelLinksInBrowser(!panelInApp)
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
