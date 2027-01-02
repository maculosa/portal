// 文件：settingsviewhost.go
// 功能：把 App 的设置域能力适配成视图包需要的宿主接口（settingspage.Host）。
//       视图包只依赖接口，因此 ui/pages/settings 不会反向引用外壳。
// 作者：Portal
// 日期：2026-11-15

package shell

import (
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/ui/design"
	settingspage "cc.banmao.portal/portal/internal/ui/pages/settings"
	vaultpage "cc.banmao.portal/portal/internal/ui/pages/vault"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// backgroundSwatches 是设置页内置预设色块的快照，包初始化时构建一次。
var backgroundSwatches = func() []settingspage.PresetSwatch {
	presets := design.BackdropPresets()
	out := make([]settingspage.PresetSwatch, 0, len(presets))
	for _, p := range presets {
		out = append(out, settingspage.PresetSwatch{
			ID:    p.ID,
			Label: p.Label,
			Light: [2]ui.Color{p.LightFrom, p.LightTo},
			Dark:  [2]ui.Color{p.DarkFrom, p.DarkTo},
		})
	}
	return out
}()

// 编译期断言：App 实现了设置视图的宿主接口。
var _ settingspage.Host = (*App)(nil)

// SettingsForm 返回设置窗口的会话状态。
//
// 返回：应用持有的表单状态。
func (a *App) SettingsForm() *settingsstate.FormState { return &a.formsCtl.FormState }

// backgroundCropStatus 返回当前剪裁会话快照；没有会话时返回 nil。
func (a *App) backgroundCropStatus() *settingspage.BackgroundCrop {
	if a.cropImage == nil {
		return nil
	}
	return &settingspage.BackgroundCrop{ID: a.cropID, Image: *a.cropImage, Aspect: a.cropAspect()}
}

// cropAspect 返回剪裁取景框应锁定的宽高比（主窗口宽 / 高）。
// 「完整显示」不会再裁图，返回 0 表示不锁定；主窗口还没画过时按默认尺寸估算。
func (a *App) cropAspect() float32 {
	bg := settingsstate.NormalizeBackground(a.store.Settings().Background)
	if bg.ImageFit == design.ImageFitContain {
		return 0
	}
	w, h := a.mainSize[0], a.mainSize[1]
	if w <= 0 || h <= 0 {
		w, h = 1200, 800
	}
	return w / h
}

// SettingsStatus 返回设置窗口的只读状态快照。
//
// 参数：
//   - section：当前显示的分类；只组装该分类用到的列表数据。
//
// 返回：本帧的状态快照。
func (a *App) SettingsStatus(section string) settingspage.Status {
	settings := a.store.Settings()
	st := settingspage.Status{
		TaskNotifyOn:        !settings.TaskNotifyOff,
		LinksInBrowser:      settings.LinksInBrowser,
		PanelLinksInBrowser: settings.PanelLinksInBrowser,
		AutoFillPassword:    settings.AutoFillPassword,
		ThemeLabel:          themeLabel(themeChoice(settings.Theme)),
		AccentColor:         settings.AccentColor,
		Background:          settingsstate.NormalizeBackground(settings.Background),
		Markdown:            settingsstate.NormalizeMarkdownStyle(settings.Markdown),
		MarkdownCustom:      settingsstate.MarkdownHasCustom(settingsstate.NormalizeMarkdownStyle(settings.Markdown)),
		BackgroundPresets:   backgroundSwatches,
		BackgroundMissing:   a.bgMissing,
		ShortcutRecording:   a.shortcutCtl.Recording() != "",
		UpdateCheckable:     a.svc.UpdateCheckable(),
	}
	switch section {
	case settingsstate.SectionPrefs:
		st.Apps = a.settingsApps()
	case settingsstate.SectionAppearance:
		st.BackgroundCrop = a.backgroundCropStatus()
		st.BackgroundHistory = a.backgroundHistoryItems()
		st.BackgroundImage = a.backgroundPreviewImage()
	case settingsstate.SectionOwners:
		st.Owners = a.store.Owners()
	case settingsstate.SectionBackup:
		st.ExportRows = a.settingsExportRows()
		st.Nutstore = a.settingsNutstore()
	case settingsstate.SectionKeys:
		st.ShortcutGroups = a.settingsShortcutGroups()
		st.HasCustomShortcuts = a.hasCustomShortcuts()
	case settingsstate.SectionLLM:
		st.LLM = a.settingsLLM()
	case settingsstate.SectionBookmark:
		st.Bookmark = a.settingsBookmark()
	case settingsstate.SectionAbout:
		st.Version = appVersion()
		st.DataPath = a.store.Path()
		st.ProjectCount = len(a.store.Projects())
		st.ServerCount = len(a.store.Servers())
		st.AccountCount = len(a.store.Accounts())
	}
	return st
}

// settingsApps 返回终端 / 编辑器下拉：候选与当前显示值都由外壳解析。
func (a *App) settingsApps() []settingspage.AppSetting {
	out := make([]settingspage.AppSetting, 0, 2)
	for _, kind := range []settingspage.AppKind{settingspage.AppTerminal, settingspage.AppEditor} {
		appKind := settingsAppKind(kind)
		settings := a.store.Settings()
		choices := a.appsCtl.List(settings, appKind)
		items := make([]settingspage.AppItem, 0, len(choices))
		for _, choice := range choices {
			items = append(items, settingspage.AppItem{ID: choice.ID, Name: choice.Name, Custom: choice.Custom != nil})
		}
		hidden := settings.HiddenTerminals
		if kind == settingspage.AppEditor {
			hidden = settings.HiddenEditors
		}
		out = append(out, settingspage.AppSetting{
			Kind: kind, Label: kindAppLabel(appKind),
			Options: append([]string{appAutoLabel}, appNames(choices)...),
			Value:   a.appSettingLabel(appKind), Hint: a.appSettingHint(appKind),
			Items: items, DefaultID: a.appSettingID(appKind), HasHidden: len(hidden) > 0,
		})
	}
	return out
}

// settingsExportRows 返回导出入口：行序与 exportKinds 一致。
func (a *App) settingsExportRows() []settingspage.ExportRow {
	kinds := a.exportKinds()
	out := make([]settingspage.ExportRow, 0, len(kinds))
	for _, kind := range kinds {
		out = append(out, settingspage.ExportRow{
			RowLabel:       kind.rowLabel,
			Title:          kind.title,
			CountUnit:      kind.countUnit,
			EmptyMsg:       kind.emptyMsg,
			Total:          kind.total,
			IncludeSecrets: kind.toggle,
		})
	}
	return out
}

// settingsNutstore 返回坚果云小节状态：PasswordDraft 指向控制器持有的实时草稿。
func (a *App) settingsNutstore() settingspage.Nutstore {
	backup := a.backupCtl.State()
	nutstore := settingspage.Nutstore{
		Account:         a.formsCtl.NutstoreAccount,
		PasswordDraft:   &backup.PasswordDraft,
		Running:         backup.Running,
		ListLoading:     backup.ListLoading,
		ListLoaded:      backup.ListLoaded,
		Restoring:       backup.Restoring,
		HasPassword:     a.backupCtl.HasNutstorePassword(),
		Ready:           a.backupCtl.NutstoreReady(),
		SecretAvailable: a.secrets.Available(),
		AutoBackup:      a.store.Settings().NutstoreAutoBackup,
		StatusText:      a.backupCtl.StatusText(),
	}
	for _, e := range backup.List {
		nutstore.List = append(nutstore.List, settingspage.BackupEntry{
			Name:     e.Document.Name,
			Meta:     backupFileMeta(e.Document),
			HasVault: e.Vault != nil,
		})
	}
	return nutstore
}

// settingsShortcutGroups 把控制器生成的快捷键快照转换成设置视图模型。
func (a *App) settingsShortcutGroups() []settingspage.ShortcutGroup {
	groups := a.shortcutCtl.SettingsGroups()
	out := make([]settingspage.ShortcutGroup, 0, len(groups))
	for _, group := range groups {
		viewGroup := settingspage.ShortcutGroup{Title: group.Title}
		for _, row := range group.Rows {
			viewGroup.Rows = append(viewGroup.Rows, settingspage.ShortcutRow{
				ID:          row.ID,
				Label:       row.Label,
				Description: row.Description,
				Keys:        row.Keys,
				Custom:      row.Custom,
				Recording:   row.Recording,
			})
		}
		out = append(out, viewGroup)
	}
	return out
}

// settingsAppKind 把视图层的应用类别映射回平台枚举。
//
// 参数：
//   - kind：视图层的应用类别。
//
// 返回：dock.AppTerminal 或 dock.AppEditor。
func settingsAppKind(kind settingspage.AppKind) dock.AppKind {
	if kind == settingspage.AppEditor {
		return dock.AppEditor
	}
	return dock.AppTerminal
}

// SettingsButton 构建设置视图上的「图标 + 文字」按钮。
//
// 参数：
//   - c：界面上下文；
//   - b：按钮描述。
//
// 返回：可链式判断点击的按钮。
func (a *App) SettingsButton(c *ui.Context, b settingspage.Button) ui.Element {
	return a.iconButton(c, buttonSpec{
		icon: b.Icon, action: b.Action, text: b.Text,
		label: b.Label, meaning: b.Meaning, primary: b.Primary,
	})
}

// SettingsIconButton 构建设置视图上的紧凑按钮。
//
// 参数与返回值同 SettingsButton。
func (a *App) SettingsIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) ui.Element {
	return a.iconOnlyButton(c, ic, action, label, meaning)
}

// SettingsIconOnlyButton 构建设置视图上的纯图标按钮。
//
// 参数与返回值同 SettingsIconButton。
func (a *App) SettingsIconOnlyButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) ui.Element {
	return a.iconOnlyButton(c, ic, action, label, meaning)
}

// SettingsOverflowMenu 构建设置视图上的「⋯」溢出菜单按钮。
//
// 参数：
//   - c：界面上下文；
//   - label：无障碍名；
//   - tooltip：悬浮提示；
//   - build：向菜单里添加条目。
func (a *App) SettingsOverflowMenu(c *ui.Context, label, tooltip string, build func(m *ui.Menu)) {
	overflowMenu(c, label, tooltip, build)
}

// SettingsApplyApp 处理默认应用下拉的选择。
//
// 参数：
//   - kind：应用类别；
//   - value：选中的显示名（含「自动」）。
func (a *App) SettingsApplyApp(kind settingspage.AppKind, value string) {
	a.applyAppSetting(settingsAppKind(kind), value)
}

// SettingsSetTaskNotify 开关「任务结束发系统通知」。
//
// 参数：
//   - on：true 表示开启通知。
func (a *App) SettingsSetTaskNotify(on bool) { a.setTaskNotify(on) }

// SettingsSetLinksInBrowser 设置「打开域名」是否交给系统默认浏览器。
//
// 参数：
//   - on：true 表示交给系统浏览器，false 表示应用内窗口。
func (a *App) SettingsSetLinksInBrowser(on bool) { a.setLinksInBrowser(on) }

func (a *App) SettingsSetPanelLinksInBrowser(on bool) {
	a.store.SetPanelLinksInBrowser(on)
	a.persist()
	if on {
		a.notifySettingsSuccess("「打开面板」将使用系统默认浏览器")
	} else {
		a.notifySettingsSuccess("「打开面板」将在应用内窗口打开")
	}
}

// SettingsSetAutoFillPassword 开关「打开并登录」自动填充。
//
// 参数：
//   - on：是否允许自动填充。
func (a *App) SettingsSetAutoFillPassword(on bool) { a.setAutoFillPassword(on) }

// SettingsSetTheme 应用并保存主题下拉的选择。
//
// 参数：
//   - label：下拉里选中的显示名。
func (a *App) SettingsSetTheme(label string) {
	a.setTheme(settingsstate.ThemeChoiceOfLabel(label))
}

func (a *App) SettingsSetAccentColor(value string) {
	if value != "" {
		color, ok := design.ParseColor(value)
		if !ok {
			return
		}
		value = design.FormatHex(color)
	}
	a.store.SetAccentColor(value)
	a.persist()
	a.invalidate()
}

// SettingsResetAppearance 恢复默认外观：主题跟随系统，窗口背景回到内置极光，
// Markdown 预览恢复 Graphite 默认风格。背景历史保留，用户仍可从「最近使用」回选之前的背景。
func (a *App) SettingsResetAppearance() {
	a.clearBackgroundCrop()
	if a.themeApply != nil {
		a.themeApply("")
	}
	a.store.SetTheme("")
	a.store.SetAccentColor("")
	a.formsCtl.Accent = settingsstate.ColorDraft{}
	a.formsCtl.Background = settingsstate.BackgroundDraft{}
	a.formsCtl.MarkdownLink = settingsstate.ColorDraft{}
	a.store.SetMarkdownStyle(domain.MarkdownStyle{})
	bg := settingsstate.NormalizeBackground(domain.Background{})
	a.store.SetBackground(bg)
	syncBackdropMaterial(bg.Mode)
	a.resetBackgroundCache()
	a.syncWindowOpacity(settingsstate.BackgroundOpacity(bg))
	a.persistBackground()
	a.invalidate()
	a.notifySettingsSuccess("已恢复默认外观")
}

// SettingsConfirmResetAppearance 二次确认后恢复默认外观：页头的「恢复默认外观」
// 与「主题 / 主色调 / 背景 / Markdown」的自定义一次清掉；背景历史保留。
func (a *App) SettingsConfirmResetAppearance() {
	a.askConfirm("恢复默认外观",
		"主题恢复为跟随系统，主色调、窗口背景与 Markdown 预览恢复默认；「最近使用」的记录会保留。",
		"恢复默认", func() { a.SettingsResetAppearance() })
}

// applyMarkdownStyle 应用 Markdown 预览显示设置：归一后写入存储、落盘并让预览选项
// 在下一帧按新设置重建（noteMDOptions 比较设置快照后自动失效）。
//
// 参数：
//   - style：新的显示设置（未归一亦可）。
func (a *App) applyMarkdownStyle(style domain.MarkdownStyle) {
	next := settingsstate.NormalizeMarkdownStyle(style)
	if next == a.store.Settings().Markdown {
		return
	}
	a.store.SetMarkdownStyle(next)
	a.persist()
	a.invalidate()
}

// SettingsSetMarkdownPreset 应用并保存 Markdown 预览风格预设。
//
// 参数：
//   - label：预设下拉里选中的显示名。
func (a *App) SettingsSetMarkdownPreset(label string) {
	style := a.store.Settings().Markdown
	style.Preset = settingsstate.MarkdownPresetID(label)
	// 已有的逐项覆盖保留；与新预设默认值相等的覆盖由归一化自动清掉。
	a.applyMarkdownStyle(style)
}

// SettingsSetMarkdownLinkColor 应用并保存 Markdown 预览链接色；空串恢复预设默认。
//
// 参数：
//   - value：颜色文本（#RRGGBB / rgb(...) 等）或空串。
func (a *App) SettingsSetMarkdownLinkColor(value string) {
	if value != "" {
		color, ok := design.ParseColor(value)
		if !ok {
			return
		}
		value = design.FormatHex(color)
	}
	style := a.store.Settings().Markdown
	style.LinkColor = value
	a.applyMarkdownStyle(style)
}

// SettingsSetMarkdownFontSize 应用并保存 Markdown 预览正文字号（DIP）；
// 传 0 表示恢复预设默认。
//
// 参数：
//   - size：正文字号，越界夹到 11~18。
func (a *App) SettingsSetMarkdownFontSize(size float32) {
	style := a.store.Settings().Markdown
	style.FontSize = size
	a.applyMarkdownStyle(style)
}

// SettingsSetMarkdownLineHeight 应用并保存 Markdown 预览正文行高倍数；
// 传 0 表示恢复预设默认。
//
// 参数：
//   - lineHeight：行高倍数，越界夹到 1.3~2.0。
func (a *App) SettingsSetMarkdownLineHeight(lineHeight float32) {
	style := a.store.Settings().Markdown
	style.LineHeight = lineHeight
	a.applyMarkdownStyle(style)
}

// SettingsSetMarkdownCodeTheme 应用并保存代码块语法高亮配色。
//
// 参数：
//   - label：下拉里选中的显示名。
func (a *App) SettingsSetMarkdownCodeTheme(label string) {
	style := a.store.Settings().Markdown
	style.CodeTheme = settingsstate.MarkdownCodeThemeOfLabel(label)
	a.applyMarkdownStyle(style)
}

// SettingsResetMarkdown 恢复 Markdown 预览的默认风格与全部覆盖项。
func (a *App) SettingsResetMarkdown() {
	a.formsCtl.MarkdownLink = settingsstate.ColorDraft{}
	a.store.SetMarkdownStyle(domain.MarkdownStyle{})
	a.persist()
	a.invalidate()
	a.notifySettingsSuccess("已恢复默认 Markdown 风格")
}

// SettingsApplyBackground 应用窗口背景设置；连续改动的落盘由外壳防抖。
//
// 参数：
//   - bg：新的背景设置。
func (a *App) SettingsApplyBackground(bg domain.Background) { a.applyBackground(bg) }

// SettingsPickBackgroundImage 弹出系统对话框选择背景图片。
func (a *App) SettingsPickBackgroundImage() { a.pickBackgroundImage() }

// SettingsClearBackgroundImage 清除已保存的背景图片。
func (a *App) SettingsClearBackgroundImage() { a.clearBackgroundImage() }

// SettingsDropBackgroundImage 把拖入的本地文件用作背景图片。
//
// 参数：
//   - path：拖入文件的本地路径。
func (a *App) SettingsDropBackgroundImage(path string) { a.dropBackgroundImage(path) }

// SettingsApplyBackgroundCrop 按归一化取景框剪裁并应用背景图片。
func (a *App) SettingsApplyBackgroundCrop(x, y, w, h float32) {
	a.applyBackgroundCrop(x, y, w, h)
}

// SettingsCancelBackgroundCrop 放弃当前剪裁。
func (a *App) SettingsCancelBackgroundCrop() { a.cancelBackgroundCrop() }

// SettingsApplyBackgroundHistory 应用最近使用里的第 index 条背景。
//
// 参数：
//   - index：历史列表下标。
func (a *App) SettingsApplyBackgroundHistory(index int) { a.applyBackgroundHistory(index) }

// SettingsClearBackgroundHistory 清空最近使用记录：先二次确认，确认后清空并
// 删除不再被引用的背景图片文件（当前背景不受影响）。
func (a *App) SettingsClearBackgroundHistory() {
	a.askConfirm("清空背景历史",
		"「最近使用」里的记录会全部清除，不再被引用的背景图片文件也会删除；当前背景不受影响。此操作无法撤销。",
		"清空", func() { a.clearBackgroundHistory() })
}

// backgroundHistoryItems 构建设置页展示的历史项，含预设解析与图片缩略图。
//
// 返回：与存储历史同序的展示项列表。
func (a *App) backgroundHistoryItems() []settingspage.BackgroundHistoryItem {
	history := settingsstate.NormalizeBackgroundHistory(a.store.Settings().BackgroundHistory)
	items := make([]settingspage.BackgroundHistoryItem, 0, len(history))
	for _, entry := range history {
		item := settingspage.BackgroundHistoryItem{Background: entry, Label: settingsstate.BackgroundModeLabel(entry.Mode)}
		switch entry.Mode {
		case design.BackdropIllustration:
			item.Preset, _ = design.IllustrationPresetByID(entry.Preset)
			item.Label = item.Preset.Label
		case design.BackdropPreset:
			if preset, ok := design.BackdropPresetByID(entry.Preset); ok {
				item.Preset = preset
				item.Label = preset.Label
			} else {
				item.Label = "预设"
			}
		case design.BackdropSolid:
			item.Label = "纯色"
		case design.BackdropGradient:
			item.Label = "渐变"
		case design.BackdropImage:
			item.Label = "图片"
			if name := settingsstate.BackgroundImageName(entry); name != "" {
				item.Image, item.Missing = a.historyImage(name)
			} else {
				item.Missing = true
			}
		}
		items = append(items, item)
	}
	return items
}

// SettingsBackdrop 返回设置窗口本帧使用的背景参数。
// 设置窗口是不透明的独立窗口、没有系统玻璃材质，Liquid Glass 模式下
// 无法露出窗口材质，因此回退成极光背景，避免出现一整片空白底。
//
// 返回：窗口背景参数。
func (a *App) SettingsBackdrop() widget.Backdrop {
	out := a.backdrop()
	if out.Mode == design.BackdropGlass {
		out.Mode = design.BackdropAurora
	}
	return out
}

// SettingsAddOwner 把输入草稿加进归属清单。
//
// 参数：
//   - name：输入的归属名。
func (a *App) SettingsAddOwner(name string) { a.addOwner(name) }

// SettingsAskRemoveOwner 从清单移除归属（必要时二次确认）。
//
// 参数：
//   - name：要移除的归属名。
func (a *App) SettingsAskRemoveOwner(name string) { a.askRemoveOwner(name) }

// SettingsExport 执行第 index 个导出入口。
//
// 参数：
//   - index：exportKinds 的行序；
//   - includeSecrets：是否包含明文密码。
func (a *App) SettingsExport(index int, includeSecrets bool) {
	kinds := a.exportKinds()
	if index < 0 || index >= len(kinds) {
		return
	}
	a.exportLibrary(kinds[index], includeSecrets)
}

// SettingsSaveNutstoreAccount 保存坚果云账号。
func (a *App) SettingsSaveNutstoreAccount() { a.saveNutstoreAccount() }

// SettingsSetNutstoreAutoBackup 切换每日自动备份开关。
//
// 参数：
//   - on：是否开启。
func (a *App) SettingsSetNutstoreAutoBackup(on bool) { a.setNutstoreAutoBackup(on) }

// SettingsCopyNutstorePassword 复制已存的应用密码。
func (a *App) SettingsCopyNutstorePassword() { a.copyNutstorePassword() }

// SettingsNutstoreSavePassword 保存应用密码到钥匙串。
func (a *App) SettingsNutstoreSavePassword() { a.backupCtl.SavePassword() }

// SettingsNutstoreClearPassword 清除应用密码（先二次确认）。
func (a *App) SettingsNutstoreClearPassword() {
	a.askConfirm("清除密码", "确定清除坚果云应用密码吗？清除后需重新保存才能恢复。", "清除", func() {
		a.backupCtl.ClearPassword()
	})
}

// SettingsNutstoreBackupNow 立即备份到坚果云。
func (a *App) SettingsNutstoreBackupNow() { a.backupCtl.BackupNow() }

// SettingsNutstoreLoadList 读取云端备份列表。
func (a *App) SettingsNutstoreLoadList() { a.backupCtl.LoadList() }

// SettingsNutstoreRestore 用指定备份覆盖本地数据。
//
// 参数：
//   - name：云端元数据文件名。
func (a *App) SettingsNutstoreRestore(name string) { a.backupCtl.Restore(name) }

// SettingsStartShortcutRecord 进入某个动作的快捷键录制。
//
// 参数：
//   - id：动作 ID。
func (a *App) SettingsStartShortcutRecord(id string) { a.shortcutCtl.StartRecord(id) }

// SettingsStopShortcutRecord 结束录制。
func (a *App) SettingsStopShortcutRecord() { a.shortcutCtl.StopRecord() }

// SettingsCaptureShortcut 处理录制中的一次输入，返回是否吃掉事件。
//
// 参数：
//   - ev：输入事件。
//
// 返回：true 表示事件已被录制逻辑消费。
func (a *App) SettingsCaptureShortcut(ev ui.InputEvent) bool { return a.captureShortcut(ev) }

// SettingsResetShortcut 把单个动作恢复默认键位。
//
// 参数：
//   - id：动作 ID。
func (a *App) SettingsResetShortcut(id string) { a.resetShortcut(id) }

// SettingsResetAllShortcuts 把所有自定义快捷键恢复默认。
func (a *App) SettingsResetAllShortcuts() {
	a.resetAllShortcuts()
	a.notifySettingsSuccess("已恢复默认快捷键")
}

// SettingsSetLLMEnabled 开关「启用大模型生成每日推荐」。
//
// 参数：
//   - on：是否启用。
func (a *App) SettingsSetLLMEnabled(on bool) { a.setLLMEnabled(on) }

// SettingsSetLLMProvider 应用模型厂商下拉的选择。
//
// 参数：
//   - label：下拉里选中的显示名（预设名或「自定义（手动填写）」）。
func (a *App) SettingsSetLLMProvider(label string) { a.setLLMProvider(label) }

// SettingsSaveLLMSettings 保存大模型服务地址与模型名。
func (a *App) SettingsSaveLLMSettings() { a.saveLLMSettings() }

// SettingsSaveLLMKey 把 API Key 草稿写入密码存储。
func (a *App) SettingsSaveLLMKey() { a.saveLLMKey() }

// SettingsClearLLMKey 清除已保存的大模型 API Key。
func (a *App) SettingsClearLLMKey() { a.clearLLMKey() }

// SettingsSaveBookmarkSettings 保存书签与分享的默认配置。
func (a *App) SettingsSaveBookmarkSettings() { a.saveBookmarkSettings() }

// SettingsSetBookmarkLayout 应用并保存书签列表的展示方式。
//
// 参数：
//   - label：下拉里选中的显示名（卡片视图 / 列显示）。
func (a *App) SettingsSetBookmarkLayout(label string) {
	layout := settingsstate.BookmarkLayoutChoiceOfLabel(label)
	next := a.store.Settings().Bookmarks
	next.Layout = settingsstate.BookmarkLayoutSetting(layout)
	if next.Layout == a.store.Settings().Bookmarks.Layout {
		return
	}
	a.store.SetBookmarkSettings(next)
	a.persist()
	a.notifySettingsSuccess("书签展示方式已切换：" + label)
	a.invalidate()
}

// SettingsOpenDataDir 在访达中显示数据目录。
func (a *App) SettingsOpenDataDir() {
	if err := a.opener.Open(dock.KindFinder, filepath.Dir(a.store.Path())); err != nil {
		a.notifySettingsError("打开失败：" + err.Error())
	}
}

// SettingsCheckForUpdate 触发一次更新检查。
func (a *App) SettingsCheckForUpdate() { a.svc.CheckForUpdate() }

// VaultHost 返回密码库视图的宿主。
//
// 返回：App 自身（实现 vaultpage.Host）。
func (a *App) VaultHost() vaultpage.Host { return a }

// SettingsClose 关闭设置窗口。
func (a *App) SettingsClose() { a.closeSettingsWindow() }

// SettingsVaultUnlockOpen 报告设置窗口里的解锁弹层是否打开。
//
// 返回：弹层挂在设置窗口且打开时为 true。
func (a *App) SettingsVaultUnlockOpen() bool { return a.vaultUnlockOpenFor(vaultOriginSettings) }

// SettingsOpenOnboard 关闭设置并重新打开首次引导。
func (a *App) SettingsOpenOnboard() {
	a.postMain(func() {
		a.store.SetOnboarded()
		_ = a.store.Save()
		a.replayOnboard()
	})
}

// SettingsApplyGlassTheme 把本帧主题换成中性玻璃调色板。
//
// 参数：
//   - c：界面上下文。
func (a *App) SettingsApplyGlassTheme(c *ui.Context) { a.applyAppearanceTheme(c) }

// SettingsFlushPending 显示设置窗口自己的待显示提示。
//
// 参数：
//   - c：界面上下文。
func (a *App) SettingsFlushPending(c *ui.Context) { a.flushSettingsPending(c) }
