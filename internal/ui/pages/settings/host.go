// 文件：internal/ui/pages/settings/host.go
// 功能：设置窗口视图依赖的宿主接口与视图图标。
//       视图只负责绘制，状态与动作由外壳通过接口注入。
// 作者：Portal
// 日期：2026-11-15

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/icon"
	vaultpage "cc.banmao.portal/portal/internal/ui/pages/vault"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// 设置视图用到的图标（随二进制发布的静态资源，包初始化时解析一次）。
// 动作图标一图一义：undo 只表示「恢复默认」，close 只表示取消 / 移除，
// eraser 表示清除当前值，trash 表示清空记录，download 表示从云端取回。
var (
	prefsIcon      = icon.Must("prefs")       // 通用
	slidersIcon    = icon.Must("sliders")     // 外观
	ownersIcon     = icon.Must("owners")      // 资产归属
	lockIcon       = icon.Must("lock")        // 密码库
	backupIcon     = icon.Must("backup")      // 备份与导出
	keyboardIcon   = icon.Must("keyboard")    // 快捷键
	aboutIcon      = icon.Must("about")       // 关于 Portal
	bookmarkIcon   = icon.Must("bookmark")    // 书签推荐
	shareIcon      = icon.Must("share")       // 书签与分享
	onboardIcon    = icon.Must("play")        // 首次引导
	externalIcon   = icon.Must("external")    // 首次引导：在新窗口打开
	folderOpenIcon = icon.Must("folder-open") // 在访达中显示 / 选择文件
	uploadIcon     = icon.Must("upload")      // 导出
	downloadIcon   = icon.Must("download")    // 从云端备份恢复
	saveIcon       = icon.Must("save")        // 保存密码 / 应用剪裁
	copyIcon       = icon.Must("copy")        // 复制密码
	archiveIcon    = icon.Must("archive")     // 立即备份
	historyIcon    = icon.Must("history")     // 查看云端备份
	undoIcon       = icon.Must("undo")        // 恢复默认
	closeIcon      = icon.Must("close")       // 取消 / 移除
	eraserIcon     = icon.Must("eraser")      // 清除背景图片
	trashIcon      = icon.Must("trash")       // 清空背景历史
	refreshIcon    = icon.Must("refresh")     // 检查更新
	plusIcon       = icon.Must("plus")        // 添加归属
)

// Host 是设置视图依赖的宿主能力，由应用外壳（*App）实现。
type Host interface {
	// SettingsForm 返回设置窗口的会话状态（可直接改写草稿与选中分类）。
	SettingsForm() *settingsstate.FormState
	// SettingsStatus 返回设置窗口的只读状态快照；section 是当前显示的分类，
	// 只有该分类用到的列表数据会被组装。
	SettingsStatus(section string) Status

	// SettingsButton 构建「图标 + 文字」按钮。
	SettingsButton(c *ui.Context, b Button) ui.Element
	// SettingsIconButton 构建「图标 + 文字」按钮（紧凑形态）。
	SettingsIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) ui.Element
	// SettingsIconOnlyButton 构建纯图标按钮。
	SettingsIconOnlyButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) ui.Element
	// SettingsOverflowMenu 构建「⋯」溢出菜单按钮。
	SettingsOverflowMenu(c *ui.Context, label, tooltip string, build func(m *ui.Menu))

	// SettingsApplyApp 处理默认应用下拉的选择。
	SettingsApplyApp(kind AppKind, value string)
	SettingsAddApp(kind AppKind)
	SettingsRemoveApp(kind AppKind, id string)
	SettingsDefaultApp(kind AppKind, id string)
	SettingsRestoreApps(kind AppKind)
	// SettingsSetTaskNotify 开关「任务结束发系统通知」。
	SettingsSetTaskNotify(on bool)
	// SettingsSetLinksInBrowser 设置「打开域名」是否交给系统默认浏览器。
	SettingsSetLinksInBrowser(on bool)
	SettingsSetPanelLinksInBrowser(on bool)
	// SettingsSetAutoFillPassword 开关「打开并登录」自动填充账号密码。
	SettingsSetAutoFillPassword(on bool)
	// SettingsSetTheme 应用并保存主题下拉的选择（显示名）。
	SettingsSetTheme(label string)
	SettingsSetAccentColor(value string)
	// SettingsResetAppearance 恢复默认外观：主题跟随系统，窗口背景回到内置极光，Markdown 预览恢复默认风格。
	SettingsResetAppearance()
	// SettingsConfirmResetAppearance 二次确认后恢复默认外观（页头的「恢复默认外观」走这里）。
	SettingsConfirmResetAppearance()
	// SettingsSetMarkdownPreset 应用并保存 Markdown 预览风格预设（显示名）。
	SettingsSetMarkdownPreset(label string)
	// SettingsSetMarkdownLinkColor 应用并保存 Markdown 预览链接色（#RRGGBB；空串恢复预设默认）。
	SettingsSetMarkdownLinkColor(value string)
	// SettingsSetMarkdownFontSize 应用并保存 Markdown 预览正文字号（DIP）。
	SettingsSetMarkdownFontSize(size float32)
	// SettingsSetMarkdownLineHeight 应用并保存 Markdown 预览正文行高倍数。
	SettingsSetMarkdownLineHeight(lineHeight float32)
	// SettingsSetMarkdownCodeTheme 应用并保存代码块语法高亮配色（显示名）。
	SettingsSetMarkdownCodeTheme(label string)
	// SettingsResetMarkdown 恢复 Markdown 预览的默认风格与全部覆盖项。
	SettingsResetMarkdown()
	// SettingsApplyBackground 应用窗口背景设置；落盘由外壳防抖处理。
	SettingsApplyBackground(bg domain.Background)
	// SettingsPickBackgroundImage 弹出系统对话框选择背景图片。
	SettingsPickBackgroundImage()
	// SettingsClearBackgroundImage 清除已保存的背景图片。
	SettingsClearBackgroundImage()
	// SettingsDropBackgroundImage 把拖入的本地文件用作背景图片。
	SettingsDropBackgroundImage(path string)
	// SettingsApplyBackgroundCrop 按归一化取景框剪裁并应用背景图片。
	SettingsApplyBackgroundCrop(x, y, w, h float32)
	// SettingsCancelBackgroundCrop 放弃当前剪裁。
	SettingsCancelBackgroundCrop()
	// SettingsApplyBackgroundHistory 应用最近使用里的第 index 条背景。
	SettingsApplyBackgroundHistory(index int)
	// SettingsClearBackgroundHistory 清空最近使用记录（先二次确认）。
	SettingsClearBackgroundHistory()
	// SettingsBackdrop 返回设置窗口本帧使用的背景参数。
	SettingsBackdrop() widget.Backdrop
	// SettingsAddOwner 把输入草稿加进归属清单。
	SettingsAddOwner(name string)
	// SettingsAskRemoveOwner 从清单移除归属（必要时二次确认）。
	SettingsAskRemoveOwner(name string)
	// SettingsExport 执行第 index 个导出入口。
	SettingsExport(index int, includeSecrets bool)

	// SettingsSaveNutstoreAccount 保存坚果云账号。
	SettingsSaveNutstoreAccount()
	// SettingsSetNutstoreAutoBackup 切换每日自动备份开关。
	SettingsSetNutstoreAutoBackup(on bool)
	// SettingsCopyNutstorePassword 复制已存的应用密码。
	SettingsCopyNutstorePassword()
	// SettingsNutstoreSavePassword 保存应用密码到钥匙串。
	SettingsNutstoreSavePassword()
	// SettingsNutstoreClearPassword 清除应用密码（先二次确认）。
	SettingsNutstoreClearPassword()
	// SettingsNutstoreBackupNow 立即备份到坚果云。
	SettingsNutstoreBackupNow()
	// SettingsNutstoreLoadList 读取云端备份列表。
	SettingsNutstoreLoadList()
	// SettingsNutstoreRestore 用指定备份覆盖本地数据。
	SettingsNutstoreRestore(name string)

	// SettingsStartShortcutRecord 进入某个动作的快捷键录制。
	SettingsStartShortcutRecord(id string)
	// SettingsStopShortcutRecord 结束录制。
	SettingsStopShortcutRecord()
	// SettingsCaptureShortcut 处理录制中的一次输入，返回是否吃掉事件。
	SettingsCaptureShortcut(ev ui.InputEvent) bool
	// SettingsResetShortcut 把单个动作恢复默认键位。
	SettingsResetShortcut(id string)
	// SettingsResetAllShortcuts 把所有自定义快捷键恢复默认。
	SettingsResetAllShortcuts()

	// SettingsSetLLMEnabled 开关「启用大模型生成每日推荐」。
	SettingsSetLLMEnabled(on bool)
	// SettingsSetLLMProvider 应用模型厂商下拉的选择（显示名）：选预设自动填入地址与推荐模型，
	// 选「自定义（手动填写）」只改厂商标记、保留已填的地址与模型名。
	SettingsSetLLMProvider(label string)
	// SettingsSaveLLMSettings 保存大模型地址与模型名草稿。
	SettingsSaveLLMSettings()
	// SettingsSaveLLMKey 把 API Key 草稿写入密码存储（锁定态先弹解锁层）。
	SettingsSaveLLMKey()
	// SettingsClearLLMKey 清除已保存的大模型 API Key（先二次确认）。
	SettingsClearLLMKey()
	// SettingsSaveBookmarkSettings 保存书签与分享的默认配置草稿。
	SettingsSaveBookmarkSettings()
	// SettingsSetBookmarkLayout 应用并保存书签列表的展示方式（显示名）。
	SettingsSetBookmarkLayout(label string)

	// SettingsOpenDataDir 在访达中显示数据目录。
	SettingsOpenDataDir()
	// SettingsCheckForUpdate 触发一次更新检查。
	SettingsCheckForUpdate()

	// VaultHost 返回密码库视图的宿主（设置页的「密码库」分类）。
	VaultHost() vaultpage.Host
	// SettingsClose 关闭设置窗口。
	SettingsClose()
	// SettingsVaultUnlockOpen 报告设置窗口里的解锁弹层是否打开。
	SettingsVaultUnlockOpen() bool
	// SettingsOpenOnboard 关闭设置并重新打开首次引导。
	SettingsOpenOnboard()
	// SettingsApplyGlassTheme 把本帧主题换成中性玻璃调色板。
	SettingsApplyGlassTheme(c *ui.Context)
	// SettingsFlushPending 显示设置窗口自己的待显示提示。
	SettingsFlushPending(c *ui.Context)
}
