// 文件：keymap.go
// 功能：快捷键动作表与按键绑定解析。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/ui/accountstate"
	"cc.banmao.portal/portal/internal/ui/remotestate"
	"cc.banmao.portal/portal/internal/ui/serverstate"
	"cc.banmao.portal/portal/internal/ui/taskstate"
)

// 动作 ID：持久化键（domain.Settings.Shortcuts）与各注册点引用；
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

	actTaskNew   = taskstate.ActionNew   // 新建任务
	actTaskEdit  = taskstate.ActionEdit  // 编辑任务
	actTaskRun   = taskstate.ActionRun   // 运行 / 停止任务
	actTaskClear = taskstate.ActionClear // 清空任务输出

	actGitSearch  = "git.search"  // 搜索提交
	actGitRefresh = "git.refresh" // 刷新提交

	actDocToggle = "doc.toggle" // 编辑 / 预览切换
	actDocReload = "doc.reload" // 重新加载文档

	actServerRun    = remotestate.ActionRun    // 运行 / 停止远端命令
	actServerDeploy = remotestate.ActionDeploy // 一键部署 / 停止部署

	actServerNew      = serverstate.ActionNew      // 新建服务器（全局服务器模块）
	actServerSave     = serverstate.ActionSave     // 保存服务器
	actServerTerminal = serverstate.ActionTerminal // 在终端中打开（全局服务器模块）
	actServerTest     = serverstate.ActionTest     // 测试连接
	actServerPin      = serverstate.ActionPin      // 置顶 / 取消置顶
	actServerRemove   = serverstate.ActionRemove   // 删除服务器

	actAccountNew       = accountstate.ActionNew       // 新建账号
	actAccountEdit      = accountstate.ActionEdit      // 编辑账号
	actAccountDuplicate = accountstate.ActionDuplicate // 复制为新账号
	actAccountSave      = accountstate.ActionSave      // 保存账号
	actAccountPin       = accountstate.ActionPin       // 置顶 / 取消置顶
	actAccountOpenURL   = accountstate.ActionOpenURL   // 打开域名
	actAccountCopyURL   = accountstate.ActionCopyURL   // 复制域名
	actAccountRemove    = accountstate.ActionRemove    // 删除账号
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
	id          string // 动作标识（持久化键）
	group       string // 设置页里的分组，同时是冲突检测的范围
	label       string // 动作名（设置页与冲突提示）
	description string
	mods        ui.Modifiers // 默认修饰键
	key         ui.Key       // 默认主键
}

// navActionIDs 是页签切换的动作 ID，顺序与 tabNames 一致。
var navActionIDs = []string{actNavTab1, actNavTab2, actNavTab3, actNavTab4, actNavTab5, actNavTab6}

// tabShortcutKeys 是页签切换的默认键 ⌘1–⌘6；显式列出，不依赖枚举算术。
var tabShortcutKeys = []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6}

// shortcutActions 返回全部可自定义动作，顺序即设置页里的展示顺序（分组由 §group 常量排序）。
func shortcutActions() []shortcutAction {
	acts := []shortcutAction{
		{actAppSettings, groupGlobal, "打开设置", "打开独立的设置窗口；已打开时将其带到前台。", ui.Cmd, ui.KeyComma},
		{actAppAccounts, groupGlobal, "打开账号管理", "切换到全局账号模块，回到上次浏览的账号页面。", ui.Cmd | ui.Shift, ui.KeyA},
		{actAppPalette, groupGlobal, "打开命令面板", "搜索项目、服务器、账号和应用动作，快速跳转或执行操作。", ui.Cmd, ui.KeyK},
		{actAppSearch, groupGlobal, "搜索当前列表", "聚焦当前模块侧栏的过滤框；Git 页使用「搜索提交」。", ui.Cmd, ui.KeyF},
	}
	for i, label := range tabLabels {
		acts = append(acts, shortcutAction{
			navActionIDs[i], groupNav, "切换到「" + label + "」页签",
			"在当前项目中打开「" + label + "」页签；仅在项目模块生效。", ui.Cmd, tabShortcutKeys[i],
		})
	}
	return append(acts,
		shortcutAction{actProjectPin, groupProject, "置顶 / 取消置顶", "切换当前项目的置顶状态，置顶项目优先显示在列表中。", ui.Cmd, ui.KeyP},
		shortcutAction{actProjectCopyPath, groupProject, "复制路径", "把当前项目的本地目录路径复制到剪贴板。", ui.Cmd | ui.Shift, ui.KeyC},
		shortcutAction{actProjectFinder, groupProject, dock.RevealInFileManagerLabel(), "在" + dock.FileManagerName() + "中显示当前项目的本地目录。", ui.Cmd | ui.Shift, ui.KeyF},
		shortcutAction{actProjectTerminal, groupProject, "在终端中打开", "使用设置中选择的终端打开当前项目目录。", ui.Cmd | ui.Shift, ui.KeyT},
		shortcutAction{actProjectEditor, groupProject, "用编辑器打开", "使用设置中选择的编辑器打开当前项目目录。", ui.Cmd | ui.Shift, ui.KeyE},
		shortcutAction{actProjectRemove, groupProject, "从清单中移除", "仅在概览页签生效；确认后移除项目记录，不删除本地文件。", ui.Cmd, ui.KeyBackspace},

		shortcutAction{actTaskNew, groupTask, "新建任务", "为当前项目创建任务；任务编辑期间不生效。", ui.Cmd, ui.KeyN},
		shortcutAction{actTaskEdit, groupTask, "编辑任务", "编辑选中任务的名称、命令等配置；任务编辑期间不生效。", ui.Cmd, ui.KeyE},
		shortcutAction{actTaskRun, groupTask, "运行 / 停止任务", "运行选中的任务，再按一次停止；任务编辑期间不生效。", ui.Cmd, ui.KeyR},
		shortcutAction{actTaskClear, groupTask, "清空任务输出", "清空选中任务的输出日志，不删除任务；任务编辑期间不生效。", ui.Cmd | ui.Shift, ui.KeyK},

		shortcutAction{actGitSearch, groupGit, "搜索提交", "聚焦 Git 页的提交搜索框，筛选当前项目的提交记录。", ui.Cmd, ui.KeyF},
		shortcutAction{actGitRefresh, groupGit, "刷新提交", "重新读取当前项目的 Git 提交记录与分支信息。", ui.Cmd, ui.KeyR},

		shortcutAction{actDocToggle, groupDoc, "编辑 / 预览切换", "切换当前文档的编辑和预览模式。", ui.Cmd, ui.KeyE},
		shortcutAction{actDocReload, groupDoc, "重新加载文档", "从磁盘重新读取文档；有未保存改动时先确认。", ui.Cmd, ui.KeyR},

		shortcutAction{actServerRun, groupServer, "运行 / 停止远端命令", "在项目服务器页运行选中服务器上的命令，再按一次停止。", ui.Cmd, ui.KeyR},
		shortcutAction{actServerDeploy, groupServer, "一键部署 / 停止部署", "在项目服务器页执行选中服务器的部署流程，再按一次停止。", ui.Cmd, ui.KeyD},
		shortcutAction{actServerNew, groupServer, "新建服务器", "在全局服务器模块中新建服务器连接配置。", ui.Cmd, ui.KeyN},
		shortcutAction{actServerSave, groupServer, "保存服务器", "保存全局服务器模块中正在编辑的服务器配置。", ui.Cmd, ui.KeyS},
		shortcutAction{actServerTerminal, groupServer, "在终端中打开", "在全局服务器模块中，使用所选终端连接当前服务器。", ui.Cmd | ui.Shift, ui.KeyT},
		shortcutAction{actServerTest, groupServer, "测试连接", "在全局服务器模块中测试当前服务器的 SSH 连接。", ui.Cmd | ui.Shift, ui.KeyR},
		shortcutAction{actServerPin, groupServer, "置顶 / 取消置顶", "切换全局服务器列表中当前服务器的置顶状态。", ui.Cmd, ui.KeyP},
		shortcutAction{actServerRemove, groupServer, "删除服务器", "在全局服务器模块中发起删除当前服务器的确认。", ui.Cmd, ui.KeyBackspace},

		shortcutAction{actAccountNew, groupAccount, "新建账号", "打开新建账号表单，填写域名、用户名等信息。", ui.Cmd, ui.KeyN},
		shortcutAction{actAccountEdit, groupAccount, "编辑账号", "打开当前账号的编辑表单，修改账号信息。", ui.Cmd, ui.KeyE},
		shortcutAction{actAccountDuplicate, groupAccount, "复制为新账号", "以当前账号为模板创建新账号，原账号保持不变。", ui.Cmd, ui.KeyD},
		shortcutAction{actAccountSave, groupAccount, "保存账号", "保存正在编辑的账号信息。", ui.Cmd, ui.KeyS},
		shortcutAction{actAccountPin, groupAccount, "置顶 / 取消置顶", "切换当前账号的置顶状态，置顶账号优先显示在列表中。", ui.Cmd, ui.KeyP},
		shortcutAction{actAccountOpenURL, groupAccount, "打开域名", "打开当前账号的域名，打开方式由设置中的浏览器选项决定。", ui.Cmd | ui.Shift, ui.KeyO},
		shortcutAction{actAccountCopyURL, groupAccount, "复制域名", "把当前账号的域名地址复制到剪贴板。", ui.Cmd | ui.Shift, ui.KeyC},
		shortcutAction{actAccountRemove, groupAccount, "删除账号", "发起删除当前账号的确认，确认后移除账号记录。", ui.Cmd, ui.KeyBackspace},
	)
}

// shortcutGroupOrder 返回设置页里分组的展示顺序。
//
// 返回：分组名列表，顺序即设置页小节的顺序。
func shortcutGroupOrder() []string {
	return []string{
		groupGlobal, groupNav, groupProject, groupTask, groupGit, groupDoc, groupServer, groupAccount,
	}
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

// modifierForm 描述一个修饰键在持久化文本与界面显示里的写法。
type modifierForm struct {
	bit   ui.Modifiers
	token string
	label string
}

// modifierForms 是修饰键与它们在持久化文本、界面显示里的写法（顺序固定，避免同义键位写出两种文本）。
// 非 macOS 上 ui.Cmd 与 ui.Ctrl 是同一个键，只保留 cmd 一项，避免同一键位被写两遍。
var modifierForms = buildModifierForms()

// buildModifierForms 按平台构造修饰键表：
// macOS 用 ⌘⌥⌃⇧ 符号，其他平台用 Ctrl/Alt/Shift 文本。
func buildModifierForms() []modifierForm {
	forms := []modifierForm{
		{ui.Cmd, "cmd", modifierLabel("⌘", "Ctrl+")},
		{ui.Alt, "alt", modifierLabel("⌥", "Alt+")},
	}
	if ui.Cmd != ui.Ctrl {
		forms = append(forms, modifierForm{ui.Ctrl, "ctrl", modifierLabel("⌃", "Ctrl+")})
	}
	return append(forms, modifierForm{ui.Shift, "shift", modifierLabel("⇧", "Shift+")})
}

// modifierLabel 按平台选择修饰键的界面写法。
func modifierLabel(mac, other string) string {
	if runtime.GOOS == "darwin" {
		return mac
	}
	return other
}

// modifierNamesHint 返回录制提示里可用的修饰键名称。
func modifierNamesHint() string {
	if runtime.GOOS == "darwin" {
		return "⌘、⌥ 或 ⌃"
	}
	return "Ctrl 或 Alt"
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

// bindingLabel 返回界面显示文本：修饰键前缀（按固定顺序）+ 主键显示名。
// macOS 显示为 ⌘⇧C，其他平台显示为 Ctrl+Shift+C。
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
