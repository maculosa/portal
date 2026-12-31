// 文件：keymap.go
// 功能：shell 内使用的快捷键动作 ID 别名，以及子包键位编解码能力的薄包装。
//       动作注册表、默认键位、解析与录制规则位于 ui/shell/shortcut。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/shell/shortcut"
)

// 动作 ID：实际值统一定义在 shortcut 包，shell 保留短名以减少各注册点的改动。
const (
	actAppSettings = shortcut.ActAppSettings
	actAppAccounts = shortcut.ActAppAccounts
	actAppPalette  = shortcut.ActAppPalette
	actAppSearch   = shortcut.ActAppSearch

	actNavTab1 = shortcut.ActNavTab1
	actNavTab2 = shortcut.ActNavTab2
	actNavTab3 = shortcut.ActNavTab3
	actNavTab4 = shortcut.ActNavTab4
	actNavTab5 = shortcut.ActNavTab5
	actNavTab6 = shortcut.ActNavTab6
	actNavTab7 = shortcut.ActNavTab7

	actProjectPin      = shortcut.ActProjectPin
	actProjectCopyPath = shortcut.ActProjectCopyPath
	actProjectFinder   = shortcut.ActProjectFinder
	actProjectTerminal = shortcut.ActProjectTerminal
	actProjectEditor   = shortcut.ActProjectEditor
	actProjectRemove   = shortcut.ActProjectRemove

	actTaskNew   = shortcut.ActTaskNew
	actTaskEdit  = shortcut.ActTaskEdit
	actTaskRun   = shortcut.ActTaskRun
	actTaskClear = shortcut.ActTaskClear

	actGitSearch  = shortcut.ActGitSearch
	actGitRefresh = shortcut.ActGitRefresh

	actDocToggle = shortcut.ActDocToggle
	actDocReload = shortcut.ActDocReload

	actServerRun    = shortcut.ActServerRun
	actServerDeploy = shortcut.ActServerDeploy

	actServerNew      = shortcut.ActServerNew
	actServerSave     = shortcut.ActServerSave
	actServerTerminal = shortcut.ActServerTerminal
	actServerTest     = shortcut.ActServerTest
	actServerPin      = shortcut.ActServerPin
	actServerRemove   = shortcut.ActServerRemove

	actAccountNew       = shortcut.ActAccountNew
	actAccountEdit      = shortcut.ActAccountEdit
	actAccountDuplicate = shortcut.ActAccountDuplicate
	actAccountSave      = shortcut.ActAccountSave
	actAccountPin       = shortcut.ActAccountPin
	actAccountOpenURL   = shortcut.ActAccountOpenURL
	actAccountCopyURL   = shortcut.ActAccountCopyURL
	actAccountRemove    = shortcut.ActAccountRemove

	actWbToday      = shortcut.ActWbToday
	actWbInbox      = shortcut.ActWbInbox
	actWbNotes      = shortcut.ActWbNotes
	actWbReview     = shortcut.ActWbReview
	actWbCapture    = shortcut.ActWbCapture
	actWbDone       = shortcut.ActWbDone
	actWbArchive    = shortcut.ActWbArchive
	actWbToNote     = shortcut.ActWbToNote
	actWbNoteToggle = shortcut.ActWbNoteToggle
)

// 设置页分组的 shell 短名。
const (
	groupGlobal    = shortcut.GroupGlobal
	groupWorkbench = shortcut.GroupWorkbench
	groupNav       = shortcut.GroupNav
	groupProject   = shortcut.GroupProject
	groupTask      = shortcut.GroupTask
	groupGit       = shortcut.GroupGit
	groupDoc       = shortcut.GroupDoc
	groupServer    = shortcut.GroupServer
	groupAccount   = shortcut.GroupAccount
)

// shortcutAction 直接复用子包动作定义，避免 shell 再维护一份字段模型。
type shortcutAction = shortcut.Action

// navActionIDs 是页签切换的动作 ID，顺序与 tabNames 一致。
var navActionIDs = shortcut.NavActionIDs

// shortcutActions 返回全部可自定义动作，顺序即设置页展示顺序。
func shortcutActions() []shortcutAction { return shortcut.Actions() }

// shortcutActionOf 返回指定动作；未知动作返回 false。
func shortcutActionOf(id string) (shortcutAction, bool) { return shortcut.ActionOf(id) }

// bindingLabel 返回界面显示文本：修饰键前缀 + 主键显示名。
func bindingLabel(mods ui.Modifiers, key ui.Key) string {
	return shortcut.BindingLabel(mods, key)
}
