// 文件：settingsfields.go
// 功能：设置各分区的内容与通用设置字段。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// appSettingBody 构建「个人偏好 · 默认应用」的控件：终端与编辑器各占半行。
func (a *App) appSettingBody(c *ui.Context) {
	widget.FormGrid(c, a.appSettingField(c, dock.AppTerminal), a.appSettingField(c, dock.AppEditor))
}

// notifySettingBody 构建「个人偏好 · 任务通知」的开关：默认开启，改动即时落盘。
func (a *App) notifySettingBody(c *ui.Context) {
	on := !a.store.Settings().TaskNotifyOff
	if ui.Checkbox(c, &on, "任务结束时发送系统通知").Label("任务结束时发送系统通知").Changed() {
		a.setTaskNotify(on)
	}
}

// themeSettingBody 构建「通用设置 · 基础设置 · 主题」的下拉：
// 显示值每帧由已存设置推导，选择后立即应用并落盘。
func (a *App) themeSettingBody(c *ui.Context) {
	value := themeLabel(themeChoice(a.store.Settings().Theme))
	widget.FormGrid(c, widget.FormField{Label: "主题", Span: 6, Input: true, Build: func() {
		if ui.Select(c, &value, themeOptions).Label("主题").FillWidth().Changed() {
			a.setTheme(themeChoiceOfLabel(value))
		}
	}})
}

// ownerSettingBody 构建「资产归属」的控件。
func (a *App) ownerSettingBody(c *ui.Context) {
	a.ownerSettingRows(c)
}

// exportSettingBody 构建「备份与导出 · 导出到本地文件」的控件。
func (a *App) exportSettingBody(c *ui.Context) {
	kinds := a.exportKinds()
	ui.Column(c).Gap(12).Children(func() {
		for _, kind := range kinds {
			a.exportSettingRow(c, kind)
		}
	})
}

// nutstoreSettingBody 构建「备份与导出 · 坚果云备份」的控件。
func (a *App) nutstoreSettingBody(c *ui.Context) {
	a.nutstoreSettingRows(c)
}

// aboutSettingBody 构建「关于 Portal」的控件：名称与版本、一句话说明、
// 本机统计、数据文件位置与「在访达中显示」。
func (a *App) aboutSettingBody(c *ui.Context) {
	t := c.Theme()
	path := a.store.Path()
	vaultPath := filepath.Join(a.store.Dir(), vaultFileName)
	ui.Column(c).Gap(12).Children(func() {
		a.aboutUpdateRows(c)
		ui.Text(c, "本机的项目、服务器与账号资产管理工具；数据只存在本机，"+
			"需要时可用「备份与导出」带出去。").
			FontSize(12).TextColor(t.TextMuted)
		ui.Textf(c, "当前管理 %d 个项目 / %d 台服务器 / %d 个账号。",
			len(a.store.Projects()), len(a.store.Servers()), len(a.store.Accounts())).
			FontSize(12).TextColor(t.TextMuted)
		ui.Text(c, a.aboutVaultStateText()).FontSize(12).TextColor(t.TextMuted)
		// 路径是只读信息：label 在上、值在下，长路径有整行可省略显示。
		widget.FormGrid(c,
			widget.FormField{Label: "数据位置", Span: 12, Build: func() {
				ui.Text(c, path).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
			}},
			widget.FormField{Label: "密码库", Span: 12, Build: func() {
				ui.Text(c, vaultPath).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
			}},
		)
		// 用 Row + Spacer 让按钮保持自然宽度（列布局里按钮会拉满整宽）。
		ui.Row(c).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: folderOpenIcon, text: "在访达中显示", label: "在访达中显示数据目录",
				meaning: "在访达中打开 Portal 的数据目录",
			}).Clicked() {
				if err := a.opener.Open(dock.KindFinder, filepath.Dir(path)); err != nil {
					a.notifySettingsError("打开失败：" + err.Error())
				}
			}
			ui.Spacer(c)
		})
	})
}

// aboutVaultStateText 返回关于页密码库一行的状态说明。
func (a *App) aboutVaultStateText() string {
	switch {
	case a.vaultBroken != nil:
		return "已创建，但文件无法读取；请从「备份与导出」恢复，或删除后重新创建。"
	case a.vault == nil:
		return "未创建，密码仍存系统钥匙串。"
	case a.vault.Locked():
		return "已锁定，密码以密文保存。"
	default:
		return "已解锁，密码以密文保存。"
	}
}

// appVersion 返回 mygo 打包注入的应用版本（与 Info.plist、mygo.json 的 version 一致）；
// 本地开发未注入时回落为 "dev"。
func appVersion() string {
	v := mygo.App.Version()
	if v == "" {
		return "dev"
	}
	return v
}

// exportSettingRow 构建一项导出设置：标签（左）、包含密码开关与导出按钮（右）与条目数小字。
// 条目数为 0 时按钮禁用并改显示空库提示。kind.toggle 非空的行才有会话级「包含密码」开关。
func (a *App) exportSettingRow(c *ui.Context, kind exportKind) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, kind.rowLabel).Width(settingsRowLabelWidth).Shrink(0)
		includeSecrets := false
		if kind.toggle != nil {
			ui.Checkbox(c, kind.toggle, "包含密码").Label(kind.title + "包含密码")
			includeSecrets = *kind.toggle
		}
		if a.iconButton(c, buttonSpec{
			icon: downloadIcon, text: "导出", label: kind.title, meaning: kind.title,
		}).Disabled(kind.total == 0).Clicked() {
			a.exportLibrary(kind, includeSecrets)
		}
		if kind.total == 0 {
			widget.FieldHint(c, kind.emptyMsg)
			return
		}
		ui.Text(c, fmt.Sprintf("共 %d %s", kind.total, kind.countUnit)).FontSize(12).TextColor(t.TextMuted)
	})
}

// appSettingField 构建一项应用设置：label 在上、下拉在下，说明垫在控件下方。
// 下拉的显示值每帧由设置推导（设置是唯一来源），选择后立即落盘。
func (a *App) appSettingField(c *ui.Context, kind dock.AppKind) widget.FormField {
	label := kindAppLabel(kind)
	options := append([]string{appAutoLabel}, appNames(a.appsCtl.List(kind))...)
	value := a.appSettingLabel(kind)

	return widget.FormField{Label: label, Span: 6, Input: true, Build: func() {
		sel := ui.Select(c, &value, options).Label(label + "应用").FillWidth()
		if sel.Changed() {
			a.applyAppSetting(kind, value)
		}
		widget.FieldHint(c, a.appSettingHint(kind))
	}}
}

// appSettingLabel 返回设置页下拉应显示的文本：
// 设置值为空或不在候选表内时显示「自动（当前生效名）」，让用户看到自动会选谁；
// 否则显示对应应用名。
func (a *App) appSettingLabel(kind dock.AppKind) string {
	id := a.appSettingID(kind)
	if id != "" {
		for _, choice := range a.appsCtl.List(kind) {
			if choice.ID == id {
				return choice.Name
			}
		}
	}
	// 空值或旧的非法值都等同自动（打开时按候选表第一项解析）
	return appAutoLabel + "（" + a.appsCtl.Current(a.store.Settings(), kind).Name + "）"
}

// appSettingHint 返回设置项下方的说明：应用用途。
func (a *App) appSettingHint(kind dock.AppKind) string {
	if kind == dock.AppEditor {
		return "用于打开文档与项目目录"
	}
	return "用于远端命令、ssh 会话与新终端窗口"
}

// applyAppSetting 处理设置页的选择：名字反查 ID 落盘；「自动」清空设置。
func (a *App) applyAppSetting(kind dock.AppKind, value string) {
	if value == appAutoLabel {
		if a.appSettingID(kind) != "" {
			a.saveAppSetting(kind, "")
			a.notifySettingsSuccess(kindAppLabel(kind) + "已切换为自动选择")
		}
		return
	}
	for _, choice := range a.appsCtl.List(kind) {
		if choice.Name != value {
			continue
		}
		// 与当前生效项一致时不写入：未设置时选到「自动生效的那一项」也属于此列。
		if a.appsCtl.Current(a.store.Settings(), kind).ID == choice.ID {
			return
		}
		a.saveAppSetting(kind, choice.ID)
		a.notifySettingsSuccess(kindAppLabel(kind) + "已切换：" + choice.Name)
		return
	}
}

// appSettingID 返回某类已保存的应用 ID（空表示自动）。
func (a *App) appSettingID(kind dock.AppKind) string {
	if kind == dock.AppEditor {
		return a.store.Settings().Editor
	}
	return a.store.Settings().Terminal
}

// saveAppSetting 保存某类的应用选择并落盘。
func (a *App) saveAppSetting(kind dock.AppKind, id string) {
	if kind == dock.AppEditor {
		a.store.SetEditorApp(id)
	} else {
		a.store.SetTerminalApp(id)
	}
	a.persist()
}
