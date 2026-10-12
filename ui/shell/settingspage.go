package shell

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"portal/core"
)

// appAutoLabel 是设置页里「自动」选项的显示文本：按识别顺序取第一项。
const appAutoLabel = "自动"

// settingsPage 构建设置页：外部应用（终端与编辑器）与导出。
func (a *App) settingsPage(c *ui.Context, r *ui.Route) {
	t := c.Theme()
	a.setPageTitle(r, "设置")
	ui.Scroll(c).Grow(1).Padding(20, 28, 24).Gap(16).Children(func() {
		ui.Text(c, "设置").FontSize(22).Bold()
		ui.Column(c).Gap(12).Padding(16).Radius(8).Border(1, t.Border).Children(func() {
			ui.Text(c, "外部应用").Bold()
			ui.Text(c, "「在终端中打开」与「在编辑器中打开」使用的应用；候选来自本机自动识别，默认按优先级自动选择。").
				FontSize(12).TextColor(t.TextMuted)
			a.appSettingRow(c, core.AppTerminal)
			a.appSettingRow(c, core.AppEditor)
		})
		ui.Column(c).Gap(12).Padding(16).Radius(8).Border(1, t.Border).Children(func() {
			ui.Text(c, "导出").Bold()
			ui.Text(c, "把服务器与账号数据导出为 JSON 文件，保存位置在系统「另存为」对话框中选。"+
				"密码只在系统钥匙串里，默认不导出；勾选「包含密码」会以明文写入文件，导出前会再确认。").
				FontSize(12).TextColor(t.TextMuted)
			kinds := a.exportKinds()
			a.exportSettingRow(c, kinds[0], &a.exportServersSecrets)
			a.exportSettingRow(c, kinds[1], &a.exportAccountsSecrets)
		})
	})
}

// exportSettingRow 构建一项导出设置：标签、包含密码开关、导出按钮与条目数小字；
// 条目数为 0 时按钮禁用并改显示空库提示。secrets 是这一行的会话级开关。
func (a *App) exportSettingRow(c *ui.Context, kind exportKind, secrets *bool) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, kind.rowLabel).Width(64).Shrink(0)
		ui.Checkbox(c, secrets, "包含密码").Label(kind.title + "包含密码")
		if ui.Button(c, "导出…").Label(kind.title).Disabled(kind.total == 0).Clicked() {
			a.exportLibrary(kind, *secrets)
		}
		if kind.total == 0 {
			fieldHint(c, kind.emptyMsg)
			return
		}
		ui.Text(c, fmt.Sprintf("共 %d %s", kind.total, kind.countUnit)).FontSize(12).TextColor(t.TextMuted)
	})
}

// appSettingRow 构建一项应用设置：标签、下拉（含「自动」）与当前生效说明。
// 下拉的显示值每帧由设置推导（设置是唯一来源），选择后立即落盘。
func (a *App) appSettingRow(c *ui.Context, kind core.AppKind) {
	label := kindAppLabel(kind)
	options := append([]string{appAutoLabel}, appNames(a.appList(kind))...)
	value := a.appSettingLabel(kind)

	ui.Column(c).Gap(6).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).Width(64).Shrink(0)
			sel := ui.Select(c, &value, options).Label(label + "应用").Width(200)
			if sel.Changed() {
				a.applyAppSetting(kind, value)
			}
		})
		fieldHint(c, a.appSettingHint(kind))
	})
}

// appSettingLabel 返回设置页下拉应显示的文本：
// 设置值为空或不在候选表内时显示「自动（当前生效名）」，让用户看到自动会选谁；
// 否则显示对应应用名。
func (a *App) appSettingLabel(kind core.AppKind) string {
	id := a.appSettingID(kind)
	if id != "" {
		for _, choice := range a.appList(kind) {
			if choice.ID == id {
				return choice.Name
			}
		}
	}
	// 空值或旧的非法值都等同自动（打开时按候选表第一项解析）
	return appAutoLabel + "（" + a.currentAppChoice(kind).Name + "）"
}

// appSettingHint 返回设置项下方的说明：应用用途。
func (a *App) appSettingHint(kind core.AppKind) string {
	if kind == core.AppEditor {
		return "用于打开文档与项目目录"
	}
	return "用于远端命令、ssh 会话与新终端窗口"
}

// applyAppSetting 处理设置页的选择：名字反查 ID 落盘；「自动」清空设置。
func (a *App) applyAppSetting(kind core.AppKind, value string) {
	if value == appAutoLabel {
		if a.appSettingID(kind) != "" {
			a.saveAppSetting(kind, "")
			a.notify(kindAppLabel(kind) + "已切换为自动选择")
		}
		return
	}
	for _, choice := range a.appList(kind) {
		if choice.Name != value {
			continue
		}
		// 与当前生效项一致时不写入：未设置时选到「自动生效的那一项」也属于此列。
		if a.currentAppChoice(kind).ID == choice.ID {
			return
		}
		a.saveAppSetting(kind, choice.ID)
		a.notify(kindAppLabel(kind) + "已切换：" + choice.Name)
		return
	}
}

// appSettingID 返回某类已保存的应用 ID（空表示自动）。
func (a *App) appSettingID(kind core.AppKind) string {
	if kind == core.AppEditor {
		return a.store.Settings().Editor
	}
	return a.store.Settings().Terminal
}

// saveAppSetting 保存某类的应用选择并落盘。
func (a *App) saveAppSetting(kind core.AppKind, id string) {
	if kind == core.AppEditor {
		a.store.SetEditorApp(id)
	} else {
		a.store.SetTerminalApp(id)
	}
	a.persist()
}
