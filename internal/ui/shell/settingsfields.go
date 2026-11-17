// 文件：settingsfields.go
// 功能：设置页「个人偏好 · 默认应用」的动作与外壳侧辅助；
//       下拉的展示结构在 ui/pages/settings。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"slices"
	"strings"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/storage"
	settingspage "cc.banmao.portal/portal/internal/ui/pages/settings"
)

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
		for _, choice := range a.appsCtl.List(a.store.Settings(), kind) {
			if choice.ID == id {
				return choice.Name
			}
		}
	}
	// 空值或旧的非法值都等同自动（打开时按候选表第一项解析）
	name := a.appsCtl.Current(a.store.Settings(), kind).Name
	if name == "" {
		name = "系统默认"
	}
	return appAutoLabel + "（" + name + "）"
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
	for _, choice := range a.appsCtl.List(a.store.Settings(), kind) {
		if choice.Name != value {
			continue
		}
		if a.appSettingID(kind) == choice.ID {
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

// SettingsAddApp 打开系统应用选择对话框，选中后自动识别名称与启动方式并加入列表。
// 对话框会阻塞到用户作答，因此走 asyncRun；取消时静默返回。
func (a *App) SettingsAddApp(kind settingspage.AppKind) {
	if a.formsCtl.AppPicking != "" {
		return
	}
	appKind := settingsAppKind(kind)
	a.formsCtl.AppPicking = string(kind)
	var entry domain.ExternalApp
	a.asyncRun(func() error {
		path, err := a.appPicker.PickApp(appKind)
		if err != nil || path == "" {
			return err
		}
		entry, err = dock.AppFromPath(appKind, path)
		return err
	}, func(err error) {
		a.formsCtl.AppPicking = ""
		if err != nil {
			a.notifySettingsError(err.Error())
			return
		}
		if entry.Name == "" {
			return // 用户取消
		}
		a.addPickedApp(appKind, entry)
	})
}

// addPickedApp 把选择器识别出的应用加入列表：
// 同名已检测应用被隐藏时恢复它而不是重复添加；同名自定义应用路径相同则提示已存在。
func (a *App) addPickedApp(appKind dock.AppKind, entry domain.ExternalApp) {
	settings := a.store.Settings()
	all := settings
	all.HiddenTerminals, all.HiddenEditors = nil, nil
	for _, choice := range a.appsCtl.List(all, appKind) {
		if !strings.EqualFold(choice.Name, entry.Name) {
			continue
		}
		if choice.Custom != nil {
			if choice.Custom.Path == entry.Path {
				a.notifySettingsSuccess("该应用已在列表中：" + choice.Name)
				return
			}
			a.notifySettingsError("已有同名应用，请换一个名称")
			return
		}
		// 匹配到自动检测的应用：从隐藏列表恢复，不新增重复项。
		hidden := settings.HiddenTerminals
		if appKind == dock.AppEditor {
			hidden = settings.HiddenEditors
		}
		hidden = slices.DeleteFunc(slices.Clone(hidden), func(id string) bool { return id == choice.ID })
		if appKind == dock.AppEditor {
			a.store.SetHiddenEditors(hidden)
		} else {
			a.store.SetHiddenTerminals(hidden)
		}
		a.persist()
		a.notifySettingsSuccess("已恢复应用：" + choice.Name)
		return
	}
	if entry.ID == "" {
		entry.ID = "custom:" + storage.NewID()
	}
	if appKind == dock.AppEditor {
		a.store.SetCustomEditors(append(slices.Clone(settings.CustomEditors), entry))
	} else {
		a.store.SetCustomTerminals(append(slices.Clone(settings.CustomTerminals), entry))
	}
	a.persist()
	a.notifySettingsSuccess("已添加" + kindAppLabel(appKind) + "：" + entry.Name)
}

func (a *App) SettingsDefaultApp(kind settingspage.AppKind, id string) {
	appKind := settingsAppKind(kind)
	if id == "" {
		a.applyAppSetting(appKind, appAutoLabel)
		return
	}
	for _, choice := range a.appsCtl.List(a.store.Settings(), appKind) {
		if choice.ID == id {
			a.saveAppSetting(appKind, id)
			a.notifySettingsSuccess("默认" + kindAppLabel(appKind) + "已设置为：" + choice.Name)
			return
		}
	}
}

func (a *App) SettingsRemoveApp(kind settingspage.AppKind, id string) {
	appKind := settingsAppKind(kind)
	settings := a.store.Settings()
	for _, choice := range a.appsCtl.List(settings, appKind) {
		if choice.ID != id {
			continue
		}
		custom, hidden := settings.CustomTerminals, settings.HiddenTerminals
		if kind == settingspage.AppEditor {
			custom, hidden = settings.CustomEditors, settings.HiddenEditors
		}
		if choice.Custom != nil {
			custom = slices.DeleteFunc(slices.Clone(custom), func(app domain.ExternalApp) bool { return app.ID == id })
		} else {
			hidden = append(slices.Clone(hidden), id)
		}
		if kind == settingspage.AppEditor {
			a.store.SetCustomEditors(custom)
			a.store.SetHiddenEditors(hidden)
			if settings.Editor == id {
				a.store.SetEditorApp("")
			}
		} else {
			a.store.SetCustomTerminals(custom)
			a.store.SetHiddenTerminals(hidden)
			if settings.Terminal == id {
				a.store.SetTerminalApp("")
			}
		}
		a.persist()
		a.notifySettingsSuccess("已从列表移除：" + choice.Name)
		return
	}
}

func (a *App) SettingsRestoreApps(kind settingspage.AppKind) {
	if kind == settingspage.AppEditor {
		a.store.SetHiddenEditors(nil)
	} else {
		a.store.SetHiddenTerminals(nil)
	}
	a.persist()
	a.notifySettingsSuccess("已恢复自动识别的应用列表")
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
