package shell

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// 动作 ID：持久化键（storage.Settings.Shortcuts）与各注册点引用；
// 改动会让用户已有的自定义项失效，因此保持稳定、只增不改。
const (
	actAppSettings = "app.settings" // 打开设置（图标栏之外的 ⌘,）
	actAppAccounts = "app.accounts" // 打开账号管理
	actAppPalette  = "app.palette"  // 打开命令面板（实体 + 动作的全局搜索）
	actAppSearch   = "app.search"   // 聚焦当前模块侧栏的过滤框

	actNavTab1 = "nav.tab1" // 切换到「概览」页签
	actNavTab2 = "nav.tab2" // 切换到「任务」页签
	actNavTab3 = "nav.tab3" // 切换到「Git」页签
	actNavTab4 = "nav.tab4" // 切换到「文档」页签
	actNavTab5 = "nav.tab5" // 切换到「服务器」页签
	actNavTab6 = "nav.tab6" // 切换到「账号」页签

	actProjectPin      = "project.pin"      // 置顶 / 取消置顶
	actProjectCopyPath = "project.copyPath" // 复制路径
	actProjectFinder   = "project.finder"   // 在访达中显示
	actProjectTerminal = "project.terminal" // 在终端中打开
	actProjectEditor   = "project.editor"   // 用编辑器打开
	actProjectRemove   = "project.remove"   // 从清单中移除

	actTaskNew   = "task.new"   // 新建任务
	actTaskEdit  = "task.edit"  // 编辑任务
	actTaskRun   = "task.run"   // 运行 / 停止任务
	actTaskClear = "task.clear" // 清空任务输出

	actGitSearch  = "git.search"  // 搜索提交
	actGitRefresh = "git.refresh" // 刷新提交

	actDocToggle = "doc.toggle" // 编辑 / 预览切换
	actDocReload = "doc.reload" // 重新加载文档

	actServerRun    = "server.run"    // 运行 / 停止远端命令
	actServerDeploy = "server.deploy" // 一键部署 / 停止部署

	actServerNew      = "server.new"      // 新建服务器（全局服务器模块）
	actServerSave     = "server.save"     // 保存服务器
	actServerTerminal = "server.terminal" // 在终端中打开（全局服务器模块）
	actServerTest     = "server.test"     // 测试连接
	actServerPin      = "server.pin"      // 置顶 / 取消置顶
	actServerRemove   = "server.remove"   // 删除服务器

	actAccountNew       = "account.new"       // 新建账号
	actAccountEdit      = "account.edit"      // 编辑账号
	actAccountDuplicate = "account.duplicate" // 复制为新账号
	actAccountSave      = "account.save"      // 保存账号
	actAccountPin       = "account.pin"       // 置顶 / 取消置顶
	actAccountOpenURL   = "account.openURL"   // 打开域名
	actAccountCopyURL   = "account.copyURL"   // 复制域名
	actAccountRemove    = "account.remove"    // 删除账号
)

// 分组：设置页按分组列小节，冲突检测也按分组做——
// 不同页可以共用同一键位（如 ⌘R 在任务 / Git / 文档 / 服务器页各一个），跨组不判冲突。
const (
	groupGlobal  = "全局"
	groupNav     = "导航"
	groupProject = "项目"
	groupTask    = "任务页"
	groupGit     = "Git 页"
	groupDoc     = "文档页"
	groupServer  = "服务器页"
	groupAccount = "账号"
)

// shortcutAction 是一个可自定义的快捷键动作。
type shortcutAction struct {
	id    string       // 动作标识（持久化键）
	group string       // 设置页里的分组，同时是冲突检测的范围
	label string       // 动作名（设置页与冲突提示）
	mods  ui.Modifiers // 默认修饰键
	key   ui.Key       // 默认主键
}

// navActionIDs 是页签切换的动作 ID，顺序与 tabNames 一致。
var navActionIDs = []string{actNavTab1, actNavTab2, actNavTab3, actNavTab4, actNavTab5, actNavTab6}

// tabShortcutKeys 是页签切换的默认键 ⌘1–⌘6；显式列出，不依赖枚举算术。
var tabShortcutKeys = []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6}

// shortcutActions 返回全部可自定义动作，顺序即设置页里的展示顺序（分组由 §group 常量排序）。
func shortcutActions() []shortcutAction {
	acts := []shortcutAction{
		{actAppSettings, groupGlobal, "打开设置", ui.Cmd, ui.KeyComma},
		{actAppAccounts, groupGlobal, "打开账号管理", ui.Cmd | ui.Shift, ui.KeyA},
		{actAppPalette, groupGlobal, "打开命令面板", ui.Cmd, ui.KeyK},
		{actAppSearch, groupGlobal, "搜索当前列表", ui.Cmd, ui.KeyF},
	}
	for i, label := range tabLabels {
		acts = append(acts, shortcutAction{
			navActionIDs[i], groupNav, "切换到「" + label + "」页签", ui.Cmd, tabShortcutKeys[i],
		})
	}
	return append(acts,
		shortcutAction{actProjectPin, groupProject, "置顶 / 取消置顶", ui.Cmd, ui.KeyP},
		shortcutAction{actProjectCopyPath, groupProject, "复制路径", ui.Cmd | ui.Shift, ui.KeyC},
		shortcutAction{actProjectFinder, groupProject, "在访达中显示", ui.Cmd | ui.Shift, ui.KeyF},
		shortcutAction{actProjectTerminal, groupProject, "在终端中打开", ui.Cmd | ui.Shift, ui.KeyT},
		shortcutAction{actProjectEditor, groupProject, "用编辑器打开", ui.Cmd | ui.Shift, ui.KeyE},
		shortcutAction{actProjectRemove, groupProject, "从清单中移除", ui.Cmd, ui.KeyBackspace},

		shortcutAction{actTaskNew, groupTask, "新建任务", ui.Cmd, ui.KeyN},
		shortcutAction{actTaskEdit, groupTask, "编辑任务", ui.Cmd, ui.KeyE},
		shortcutAction{actTaskRun, groupTask, "运行 / 停止任务", ui.Cmd, ui.KeyR},
		shortcutAction{actTaskClear, groupTask, "清空任务输出", ui.Cmd | ui.Shift, ui.KeyK},

		shortcutAction{actGitSearch, groupGit, "搜索提交", ui.Cmd, ui.KeyF},
		shortcutAction{actGitRefresh, groupGit, "刷新提交", ui.Cmd, ui.KeyR},

		shortcutAction{actDocToggle, groupDoc, "编辑 / 预览切换", ui.Cmd, ui.KeyE},
		shortcutAction{actDocReload, groupDoc, "重新加载文档", ui.Cmd, ui.KeyR},

		shortcutAction{actServerRun, groupServer, "运行 / 停止远端命令", ui.Cmd, ui.KeyR},
		shortcutAction{actServerDeploy, groupServer, "一键部署 / 停止部署", ui.Cmd, ui.KeyD},
		shortcutAction{actServerNew, groupServer, "新建服务器", ui.Cmd, ui.KeyN},
		shortcutAction{actServerSave, groupServer, "保存服务器", ui.Cmd, ui.KeyS},
		shortcutAction{actServerTerminal, groupServer, "在终端中打开", ui.Cmd | ui.Shift, ui.KeyT},
		shortcutAction{actServerTest, groupServer, "测试连接", ui.Cmd | ui.Shift, ui.KeyR},
		shortcutAction{actServerPin, groupServer, "置顶 / 取消置顶", ui.Cmd, ui.KeyP},
		shortcutAction{actServerRemove, groupServer, "删除服务器", ui.Cmd, ui.KeyBackspace},

		shortcutAction{actAccountNew, groupAccount, "新建账号", ui.Cmd, ui.KeyN},
		shortcutAction{actAccountEdit, groupAccount, "编辑账号", ui.Cmd, ui.KeyE},
		shortcutAction{actAccountDuplicate, groupAccount, "复制为新账号", ui.Cmd, ui.KeyD},
		shortcutAction{actAccountSave, groupAccount, "保存账号", ui.Cmd, ui.KeyS},
		shortcutAction{actAccountPin, groupAccount, "置顶 / 取消置顶", ui.Cmd, ui.KeyP},
		shortcutAction{actAccountOpenURL, groupAccount, "打开域名", ui.Cmd | ui.Shift, ui.KeyO},
		shortcutAction{actAccountCopyURL, groupAccount, "复制域名", ui.Cmd | ui.Shift, ui.KeyC},
		shortcutAction{actAccountRemove, groupAccount, "删除账号", ui.Cmd, ui.KeyBackspace},
	)
}

// shortcutActionOf 返回指定动作；未知动作返回 false。
func shortcutActionOf(id string) (shortcutAction, bool) {
	for _, act := range shortcutActions() {
		if act.id == id {
			return act, true
		}
	}
	return shortcutAction{}, false
}

// keyName 是主键的两种写法：token 用于持久化文本，label 用于界面显示。
type keyName struct {
	token string
	label string
}

var (
	// keyNames 是可作为主键的键表；表外的键（修饰键本身、未知键）不可录制。
	keyNames = map[ui.Key]keyName{}
	// keyByToken 是持久化文本里主键 token 的反查表。
	keyByToken = map[string]ui.Key{}
)

// 字母键、数字键、功能键：显式列出键常量，不依赖枚举算术；token 与显示名按序号推出。
var (
	letterKeys = []ui.Key{
		ui.KeyA, ui.KeyB, ui.KeyC, ui.KeyD, ui.KeyE, ui.KeyF, ui.KeyG, ui.KeyH, ui.KeyI, ui.KeyJ,
		ui.KeyK, ui.KeyL, ui.KeyM, ui.KeyN, ui.KeyO, ui.KeyP, ui.KeyQ, ui.KeyR, ui.KeyS, ui.KeyT,
		ui.KeyU, ui.KeyV, ui.KeyW, ui.KeyX, ui.KeyY, ui.KeyZ,
	}
	digitKeys = []ui.Key{ui.Key0, ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9}
	fKeys     = []ui.Key{
		ui.KeyF1, ui.KeyF2, ui.KeyF3, ui.KeyF4, ui.KeyF5, ui.KeyF6,
		ui.KeyF7, ui.KeyF8, ui.KeyF9, ui.KeyF10, ui.KeyF11, ui.KeyF12,
	}
)

func init() {
	add := func(key ui.Key, token, label string) {
		keyNames[key] = keyName{token, label}
		keyByToken[token] = key
	}
	for i, key := range letterKeys {
		ch := string(rune('a' + i))
		add(key, ch, strings.ToUpper(ch))
	}
	for i, key := range digitKeys {
		add(key, strconv.Itoa(i), strconv.Itoa(i))
	}
	for i, key := range fKeys {
		add(key, "f"+strconv.Itoa(i+1), "F"+strconv.Itoa(i+1))
	}
	for _, p := range []struct {
		key          ui.Key
		token, label string
	}{
		{ui.KeyComma, "comma", ","},
		{ui.KeyPeriod, "period", "."},
		{ui.KeySlash, "slash", "/"},
		{ui.KeySemicolon, "semicolon", ";"},
		{ui.KeyQuote, "quote", "'"},
		{ui.KeyBracketLeft, "bracketleft", "["},
		{ui.KeyBracketRight, "bracketright", "]"},
		{ui.KeyBackslash, "backslash", "\\"},
		{ui.KeyBackquote, "backquote", "`"},
		{ui.KeyMinus, "minus", "-"},
		{ui.KeyEqual, "equal", "="},
		{ui.KeyEnter, "enter", "↩"},
		{ui.KeyEscape, "escape", "Esc"},
		{ui.KeySpace, "space", "空格"},
		{ui.KeyTab, "tab", "⇥"},
		{ui.KeyBackspace, "backspace", "⌫"},
		{ui.KeyDelete, "delete", "⌦"},
		{ui.KeyLeft, "left", "←"},
		{ui.KeyRight, "right", "→"},
		{ui.KeyUp, "up", "↑"},
		{ui.KeyDown, "down", "↓"},
		{ui.KeyHome, "home", "↖"},
		{ui.KeyEnd, "end", "↘"},
		{ui.KeyPageUp, "pageup", "⇞"},
		{ui.KeyPageDown, "pagedown", "⇟"},
	} {
		add(p.key, p.token, p.label)
	}
}

// 修饰键与它们在持久化文本、界面显示里的写法（顺序固定，避免同义键位写出两种文本）。
var modifierForms = []struct {
	bit   ui.Modifiers
	token string
	label string
}{
	{ui.Cmd, "cmd", "⌘"},
	{ui.Alt, "alt", "⌥"},
	{ui.Ctrl, "ctrl", "⌃"},
	{ui.Shift, "shift", "⇧"},
}

// acceptableMods 是允许出现在自定义键位里的修饰键掩码（其余位如 CapsLock 一律忽略）。
// ui.Cmd 在 macOS 上是 Super，是运行期确定的值，所以这里用变量。
var acceptableMods = ui.Cmd | ui.Alt | ui.Ctrl | ui.Shift

// formatBinding 把键位编码成持久化文本：修饰键按 cmd、alt、ctrl、shift 的固定顺序
// 用 "+" 连接，再接主键 token（如 "cmd+shift+c"）。
// 主键不在键表里时返回空串（该键不可持久化）。
func formatBinding(mods ui.Modifiers, key ui.Key) string {
	name, ok := keyNames[key]
	if !ok {
		return ""
	}
	parts := make([]string, 0, len(modifierForms)+1)
	for _, m := range modifierForms {
		if mods&m.bit != 0 {
			parts = append(parts, m.token)
		}
	}
	parts = append(parts, name.token)
	return strings.Join(parts, "+")
}

// parseBinding 解析持久化文本；识别失败时返回 false，调用方回落到默认键位。
// 合法要求：至少一个修饰键、修饰键不重复、主键在键表里。
func parseBinding(s string) (ui.Modifiers, ui.Key, bool) {
	parts := strings.Split(s, "+")
	if len(parts) < 2 {
		return 0, 0, false
	}
	var mods ui.Modifiers
	for _, part := range parts[:len(parts)-1] {
		ok := false
		for _, m := range modifierForms {
			if m.token != part {
				continue
			}
			if mods&m.bit != 0 {
				return 0, 0, false // 同一个修饰键写了两遍
			}
			mods |= m.bit
			ok = true
			break
		}
		if !ok {
			return 0, 0, false
		}
	}
	key, ok := keyByToken[parts[len(parts)-1]]
	if !ok {
		return 0, 0, false
	}
	return mods, key, true
}

// bindingLabel 返回界面显示文本：修饰键前缀（⌘⌥⌃⇧ 固定顺序）+ 主键显示名。
func bindingLabel(mods ui.Modifiers, key ui.Key) string {
	var b strings.Builder
	for _, m := range modifierForms {
		if mods&m.bit != 0 {
			b.WriteString(m.label)
		}
	}
	if n, ok := keyNames[key]; ok {
		b.WriteString(n.label)
	} else {
		b.WriteString("?")
	}
	return b.String()
}

// 不允许自定义到的系统键位（macOS 惯例：退出、关窗、隐藏、最小化）。
var reservedBindings = map[string]string{
	"cmd+q": "「退出应用」",
	"cmd+w": "「关闭窗口」",
	"cmd+h": "「隐藏应用」",
	"cmd+m": "「最小化窗口」",
}

// keyBinding 是一个生效键位。
type keyBinding struct {
	mods ui.Modifiers
	key  ui.Key
}

// keymap 返回生效键位表：注册表默认值叠加 store 里的自定义项（无法解析的自定义项回落默认）。
// 结果缓存在 App 上（自定义改动后由 invalidateKeymap 失效），避免每帧重算。
func (a *App) keymap() map[string]keyBinding {
	if a.keymapCache != nil {
		return a.keymapCache
	}
	acts := shortcutActions()
	m := make(map[string]keyBinding, len(acts))
	for _, act := range acts {
		b := keyBinding{mods: act.mods, key: act.key}
		if s := a.store.ShortcutOf(act.id); s != "" {
			if mods, key, ok := parseBinding(s); ok {
				b = keyBinding{mods: mods & acceptableMods, key: key}
			}
		}
		m[act.id] = b
	}
	a.keymapCache = m
	return m
}

// invalidateKeymap 丢弃生效键位缓存，让下一次 keymap() 重算（自定义改动后调用）。
func (a *App) invalidateKeymap() { a.keymapCache = nil }

// binding 返回某动作当前生效的键位；未知动作返回 false。
func (a *App) binding(id string) (ui.Modifiers, ui.Key, bool) {
	b, ok := a.keymap()[id]
	if !ok {
		return 0, 0, false
	}
	return b.mods, b.key, true
}

// menuShortcut 返回右键菜单项要显示的键位（未知动作时为零值 = 不显示键位）。
func (a *App) menuShortcut(id string) (ui.Modifiers, ui.Key) {
	mods, key, _ := a.binding(id)
	return mods, key
}

// shortcut 是快捷键注册点的唯一入口：按该动作当前生效的键位注册。
// 录制期间一律返回 false——录到一个已有键位时，不能让旧动作先被触发。
func (a *App) shortcut(c *ui.Context, id string) bool {
	if a.shortcutRecord != "" {
		return false
	}
	b, ok := a.keymap()[id]
	if !ok {
		return false
	}
	return c.Shortcut(b.mods, b.key)
}

// withKey 在文案尾部补上当前键位（如「运行 ⌘R」），用于按钮文案；
// 动作未知时原样返回。恢复默认后与改动前写死的文案一致。
func (a *App) withKey(id, text string) string {
	b, ok := a.keymap()[id]
	if !ok {
		return text
	}
	return text + " " + bindingLabel(b.mods, b.key)
}

// keyHint 生成「<键位> <说明>」的提示（页签行右侧用）。
func (a *App) keyHint(id, text string) string {
	b, ok := a.keymap()[id]
	if !ok {
		return text
	}
	return bindingLabel(b.mods, b.key) + " " + text
}

// hint 返回页签行右侧的快捷键提示；该页没有提示时返回空串。
// 有按钮承载的键已直接标在按钮文案里，这里只显示没有按钮可挂的键。
func (a *App) hint(tab string) string {
	switch tab {
	case tabNames[2]:
		return a.keyHint(actGitSearch, "搜索")
	case tabNames[docTabIndex]:
		return a.keyHint(actDocToggle, "编辑 / 预览")
	}
	return ""
}

// recordShortcut 把一次录制的按键落到某动作：校验通过时写入并返回空串，
// 否则返回不能采用的原因（调用方保持录制态并提示）。
//
// 校验：主键在键表里、修饰键含 ⌘/⌥/⌃ 之一、不与系统键位冲突、同组内不与其它的冲突。
// 与默认键位一致时视为恢复默认（清掉自定义项）。
func (a *App) recordShortcut(id string, mods ui.Modifiers, key ui.Key) string {
	act, ok := shortcutActionOf(id)
	if !ok {
		return "未知的快捷键动作"
	}
	if _, ok := keyNames[key]; !ok {
		return "这个键不能作为快捷键"
	}
	mods &= acceptableMods
	if mods&(ui.Cmd|ui.Alt|ui.Ctrl) == 0 {
		return "请用 ⌘、⌥ 或 ⌃ 加一个键"
	}
	if why, reserved := reservedBindings[formatBinding(mods, key)]; reserved {
		return "与系统快捷键冲突：" + why
	}
	for _, other := range shortcutActions() {
		if other.id == id || other.group != act.group {
			continue
		}
		b := a.keymap()[other.id]
		if b.mods == mods && b.key == key {
			return "与「" + other.label + "」冲突"
		}
	}
	if mods == act.mods && key == act.key {
		a.store.SetShortcut(id, "") // 与默认一致：不留覆盖项
	} else {
		a.store.SetShortcut(id, formatBinding(mods, key))
	}
	a.invalidateKeymap()
	return ""
}

// customShortcut 返回该动作是否被自定义过（用于显示「重置」按钮与顶部「全部恢复默认」）。
func (a *App) customShortcut(id string) bool { return a.store.ShortcutOf(id) != "" }

// hasCustomShortcuts 返回是否存在任何自定义键位。
func (a *App) hasCustomShortcuts() bool {
	for _, act := range shortcutActions() {
		if a.store.ShortcutOf(act.id) != "" {
			return true
		}
	}
	return false
}

// resetAllShortcuts 清空全部自定义键位（恢复默认）。
func (a *App) resetAllShortcuts() {
	for _, act := range shortcutActions() {
		a.store.SetShortcut(act.id, "")
	}
	a.invalidateKeymap()
}
