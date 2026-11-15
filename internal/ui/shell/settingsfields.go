// 文件：settingsfields.go
// 功能：设置页「个人偏好 · 默认应用」的动作与外壳侧辅助；
//       下拉的展示结构在 ui/pages/settings。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/platform/dock"
)

// aboutVaultStateText 返回关于页密码库一行的状态说明。
//
// 返回：按密码库当前状态给出的说明文本。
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

// appSettingLabel 返回设置页下拉应显示的文本：
// 设置值为空或不在候选表内时显示「自动（当前生效名）」，让用户看到自动会选谁；
// 否则显示对应应用名。
//
// 参数：
//   - kind：应用类别（终端 / 编辑器）。
//
// 返回：下拉的当前显示值。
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
//
// 参数：
//   - kind：应用类别（终端 / 编辑器）。
//
// 返回：一句用途说明。
func (a *App) appSettingHint(kind dock.AppKind) string {
	if kind == dock.AppEditor {
		return "用于打开文档与项目目录"
	}
	return "用于远端命令、ssh 会话与新终端窗口"
}

// applyAppSetting 处理设置页的选择：名字反查 ID 落盘；「自动」清空设置。
//
// 参数：
//   - kind：应用类别（终端 / 编辑器）；
//   - value：用户选中的显示名。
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
//
// 参数：
//   - kind：应用类别（终端 / 编辑器）。
//
// 返回：设置里保存的应用 ID；空串表示自动。
func (a *App) appSettingID(kind dock.AppKind) string {
	if kind == dock.AppEditor {
		return a.store.Settings().Editor
	}
	return a.store.Settings().Terminal
}

// saveAppSetting 保存某类的应用选择并落盘。
//
// 参数：
//   - kind：应用类别（终端 / 编辑器）；
//   - id：应用 ID；空串表示自动。
func (a *App) saveAppSetting(kind dock.AppKind, id string) {
	if kind == dock.AppEditor {
		a.store.SetEditorApp(id)
	} else {
		a.store.SetTerminalApp(id)
	}
	a.persist()
}

// setLinksInBrowser 保存「打开域名」的打开方式并落盘。
//
// 参数：
//   - on：true 表示交给系统默认浏览器，false 表示在应用内网页窗口打开。
func (a *App) setLinksInBrowser(on bool) {
	a.store.SetLinksInBrowser(on)
	a.persist()
	if on {
		a.notifySettingsSuccess("「打开域名」将使用系统默认浏览器")
		return
	}
	a.notifySettingsSuccess("「打开域名」将在应用内窗口打开")
}

// setAutoFillPassword 保存「打开并登录」的自动填充开关并落盘。
//
// 参数：
//   - on：是否允许自动填充账号密码。
func (a *App) setAutoFillPassword(on bool) {
	a.store.SetAutoFillPassword(on)
	a.persist()
	if on {
		a.notifySettingsSuccess("已开启自动填充：账号详情里会出现「登录」")
		return
	}
	a.notifySettingsSuccess("已关闭自动填充")
}
