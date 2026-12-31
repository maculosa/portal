// 文件：internal/ui/shell/shortcut/actions.go
// 功能：全部可自定义快捷键的动作 ID、分组、默认键位和设置页展示顺序。
// 作者：Portal
// 日期：2026-12-05

package shortcut

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/ui/accountstate"
	"cc.banmao.portal/portal/internal/ui/remotestate"
	"cc.banmao.portal/portal/internal/ui/serverstate"
	"cc.banmao.portal/portal/internal/ui/taskstate"
)

// 动作 ID：持久化键与各注册点引用；改动会让已有自定义项失效，因此保持稳定、只增不改。
const (
	ActAppSettings = "app.settings" // 打开设置
	ActAppAccounts = "app.accounts" // 打开账号管理
	ActAppPalette  = "app.palette"  // 打开命令面板
	ActAppSearch   = "app.search"   // 聚焦当前模块侧栏过滤框

	ActNavTab1 = "nav.tab1" // 切换到概览页签
	ActNavTab2 = "nav.tab2" // 切换到任务页签
	ActNavTab3 = "nav.tab3" // 切换到 Git 页签
	ActNavTab4 = "nav.tab4" // 切换到文档页签
	ActNavTab5 = "nav.tab5" // 切换到服务器页签
	ActNavTab6 = "nav.tab6" // 切换到账号页签
	ActNavTab7 = "nav.tab7" // 切换到设置页签

	ActProjectPin      = "project.pin"      // 置顶或取消置顶
	ActProjectCopyPath = "project.copyPath" // 复制项目路径
	ActProjectFinder   = "project.finder"   // 在文件管理器中显示
	ActProjectTerminal = "project.terminal" // 在终端中打开
	ActProjectEditor   = "project.editor"   // 在编辑器中打开
	ActProjectRemove   = "project.remove"   // 从清单移除项目

	ActTaskNew   = taskstate.ActionNew   // 新建任务
	ActTaskEdit  = taskstate.ActionEdit  // 编辑任务
	ActTaskRun   = taskstate.ActionRun   // 运行或停止任务
	ActTaskClear = taskstate.ActionClear // 清空任务输出

	ActGitSearch  = "git.search"  // 搜索提交
	ActGitRefresh = "git.refresh" // 刷新提交

	ActDocToggle = "doc.toggle" // 编辑与预览切换
	ActDocReload = "doc.reload" // 重新加载文档

	ActServerRun      = remotestate.ActionRun      // 运行或停止远端命令
	ActServerDeploy   = remotestate.ActionDeploy   // 部署或停止部署
	ActServerNew      = serverstate.ActionNew      // 新建服务器
	ActServerSave     = serverstate.ActionSave     // 保存服务器
	ActServerTerminal = serverstate.ActionTerminal // 在终端中打开服务器
	ActServerTest     = serverstate.ActionTest     // 测试服务器连接
	ActServerPin      = serverstate.ActionPin      // 置顶或取消置顶服务器
	ActServerRemove   = serverstate.ActionRemove   // 删除服务器

	ActAccountNew       = accountstate.ActionNew       // 新建账号
	ActAccountEdit      = accountstate.ActionEdit      // 编辑账号
	ActAccountDuplicate = accountstate.ActionDuplicate // 复制为新账号
	ActAccountSave      = accountstate.ActionSave      // 保存账号
	ActAccountPin       = accountstate.ActionPin       // 置顶或取消置顶账号
	ActAccountOpenURL   = accountstate.ActionOpenURL   // 打开账号域名
	ActAccountCopyURL   = accountstate.ActionCopyURL   // 复制账号域名
	ActAccountRemove    = accountstate.ActionRemove    // 删除账号

	// 工作台（个人工作台四页与条目操作）。
	ActWbToday   = "wb.today"   // 打开今日
	ActWbInbox   = "wb.inbox"   // 打开收件箱
	ActWbNotes   = "wb.notes"   // 打开笔记
	ActWbReview  = "wb.review"  // 打开回顾
	ActWbCapture = "wb.capture" // 捕捉到收件箱
	ActWbDone    = "wb.done"    // 完成 / 取消完成选中项
	ActWbArchive = "wb.archive" // 归档选中项
	ActWbToNote  = "wb.toNote"  // 转为笔记
	// ActWbNoteToggle 切换笔记编辑 / Markdown 预览：与文档页同一按键 ⌘E，
	// 两组不在同一页面共存，各自只在本页生效。
	ActWbNoteToggle = "wb.noteToggle"
)

// 分组：设置页按分组列小节，冲突检测也只在同组内进行。
const (
	GroupGlobal    = "全局"
	GroupWorkbench = "工作台"
	GroupNav       = "导航"
	GroupProject   = "项目"
	GroupTask      = "任务页"
	GroupGit       = "Git 页"
	GroupDoc       = "文档页"
	GroupServer    = "服务器页"
	GroupAccount   = "账号"
)

// Action 是一个可自定义的快捷键动作。
type Action struct {
	ID          string       // 动作标识（持久化键）
	Group       string       // 设置页分组与冲突检测范围
	Label       string       // 动作名称
	Description string       // 动作功能说明
	Mods        ui.Modifiers // 默认修饰键
	Key         ui.Key       // 默认主键
}

// NavActionIDs 是页签切换动作 ID，顺序与主导航页签一致。
var NavActionIDs = []string{ActNavTab1, ActNavTab2, ActNavTab3, ActNavTab4, ActNavTab5, ActNavTab6, ActNavTab7}

// tabLabels 是生成导航动作名称时使用的页签名称。
var tabLabels = []string{"概览", "任务", "Git", "文档", "服务器", "账号", "设置"}

// tabShortcutKeys 是页签切换的默认键 ⌘1–⌘7；显式列出，不依赖枚举算术。
var tabShortcutKeys = []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7}

// Actions 返回全部可自定义动作，顺序即设置页展示顺序。
//
// 返回：每次调用重新构造的动作表，调用方可安全读取。
func Actions() []Action {
	acts := []Action{
		{ActAppSettings, GroupGlobal, "打开设置", "打开独立的设置窗口；已打开时将其带到前台。", ui.Cmd, ui.KeyComma},
		{ActAppAccounts, GroupGlobal, "打开账号管理", "切换到全局账号模块，回到上次浏览的账号页面。", ui.Cmd | ui.Shift, ui.KeyA},
		{ActAppPalette, GroupGlobal, "打开命令面板", "搜索项目、服务器、账号和应用动作，快速跳转或执行操作。", ui.Cmd, ui.KeyK},
		{ActAppSearch, GroupGlobal, "搜索当前列表", "聚焦当前模块侧栏的过滤框；Git 页使用「搜索提交」。", ui.Cmd, ui.KeyF},
	}
	for i, label := range tabLabels {
		acts = append(acts, Action{
			NavActionIDs[i], GroupNav, "切换到「" + label + "」页签",
			"在当前项目中打开「" + label + "」页签；仅在项目模块生效。", ui.Cmd, tabShortcutKeys[i],
		})
	}
	return append(acts,
		Action{ActProjectPin, GroupProject, "置顶 / 取消置顶", "切换当前项目的置顶状态，置顶项目优先显示在列表中。", ui.Cmd, ui.KeyP},
		Action{ActProjectCopyPath, GroupProject, "复制路径", "把当前项目的本地目录路径复制到剪贴板。", ui.Cmd | ui.Shift, ui.KeyC},
		Action{ActProjectFinder, GroupProject, dock.RevealInFileManagerLabel(), "在" + dock.FileManagerName() + "中显示当前项目的本地目录。", ui.Cmd | ui.Shift, ui.KeyF},
		Action{ActProjectTerminal, GroupProject, "在终端中打开", "使用设置中选择的终端打开当前项目目录。", ui.Cmd | ui.Shift, ui.KeyT},
		Action{ActProjectEditor, GroupProject, "用编辑器打开", "使用设置中选择的编辑器打开当前项目目录。", ui.Cmd | ui.Shift, ui.KeyE},
		Action{ActProjectRemove, GroupProject, "从清单中移除", "仅在概览页签生效；确认后移除项目记录，不删除本地文件。", ui.Cmd, ui.KeyBackspace},

		Action{ActTaskNew, GroupTask, "新建任务", "为当前项目创建任务；任务编辑期间不生效。", ui.Cmd, ui.KeyN},
		Action{ActTaskEdit, GroupTask, "编辑任务", "编辑选中任务的名称、命令等配置；任务编辑期间不生效。", ui.Cmd, ui.KeyE},
		Action{ActTaskRun, GroupTask, "运行 / 停止任务", "运行选中的任务，再按一次停止；任务编辑期间不生效。", ui.Cmd, ui.KeyR},
		Action{ActTaskClear, GroupTask, "清空任务输出", "清空选中任务的输出日志，不删除任务；任务编辑期间不生效。", ui.Cmd | ui.Shift, ui.KeyK},

		Action{ActGitSearch, GroupGit, "搜索提交", "聚焦 Git 页的提交搜索框，筛选当前项目的提交记录。", ui.Cmd, ui.KeyF},
		Action{ActGitRefresh, GroupGit, "刷新提交", "重新读取当前项目的 Git 提交记录与分支信息。", ui.Cmd, ui.KeyR},

		Action{ActDocToggle, GroupDoc, "编辑 / 预览切换", "切换当前文档的编辑和预览模式。", ui.Cmd, ui.KeyE},
		Action{ActDocReload, GroupDoc, "重新加载文档", "从磁盘重新读取文档；有未保存改动时先确认。", ui.Cmd, ui.KeyR},

		Action{ActServerRun, GroupServer, "运行 / 停止远端命令", "在项目服务器页运行选中服务器上的命令，再按一次停止。", ui.Cmd, ui.KeyR},
		Action{ActServerDeploy, GroupServer, "一键部署 / 停止部署", "在项目服务器页执行选中服务器的部署流程，再按一次停止。", ui.Cmd, ui.KeyD},
		Action{ActServerNew, GroupServer, "新建服务器", "在全局服务器模块中新建服务器连接配置。", ui.Cmd, ui.KeyN},
		Action{ActServerSave, GroupServer, "保存服务器", "保存全局服务器模块中正在编辑的服务器配置。", ui.Cmd, ui.KeyS},
		Action{ActServerTerminal, GroupServer, "在终端中打开", "在全局服务器模块中，使用所选终端连接当前服务器。", ui.Cmd | ui.Shift, ui.KeyT},
		Action{ActServerTest, GroupServer, "测试连接", "在全局服务器模块中测试当前服务器的 SSH 连接。", ui.Cmd | ui.Shift, ui.KeyR},
		Action{ActServerPin, GroupServer, "置顶 / 取消置顶", "切换全局服务器列表中当前服务器的置顶状态。", ui.Cmd, ui.KeyP},
		Action{ActServerRemove, GroupServer, "删除服务器", "在全局服务器模块中发起删除当前服务器的确认。", ui.Cmd, ui.KeyBackspace},

		Action{ActAccountNew, GroupAccount, "新建账号", "打开新建账号表单，填写域名、用户名等信息。", ui.Cmd, ui.KeyN},
		Action{ActAccountEdit, GroupAccount, "编辑账号", "打开当前账号的编辑表单，修改账号信息。", ui.Cmd, ui.KeyE},
		Action{ActAccountDuplicate, GroupAccount, "复制为新账号", "以当前账号为模板创建新账号，原账号保持不变。", ui.Cmd, ui.KeyD},
		Action{ActAccountSave, GroupAccount, "保存账号", "保存正在编辑的账号信息。", ui.Cmd, ui.KeyS},
		Action{ActAccountPin, GroupAccount, "置顶 / 取消置顶", "切换当前账号的置顶状态，置顶账号优先显示在列表中。", ui.Cmd, ui.KeyP},
		Action{ActAccountOpenURL, GroupAccount, "打开域名", "打开当前账号的域名，打开方式由设置中的浏览器选项决定。", ui.Cmd | ui.Shift, ui.KeyO},
		Action{ActAccountCopyURL, GroupAccount, "复制域名", "把当前账号的域名地址复制到剪贴板。", ui.Cmd | ui.Shift, ui.KeyC},
		Action{ActAccountRemove, GroupAccount, "删除账号", "发起删除当前账号的确认，确认后移除账号记录。", ui.Cmd, ui.KeyBackspace},

		Action{ActWbToday, GroupWorkbench, "打开今日", "切换到工作台的今日页；仅在非项目页生效。", ui.Cmd, ui.Key1},
		Action{ActWbInbox, GroupWorkbench, "打开收件箱", "切换到工作台的收件箱页；仅在非项目页生效。", ui.Cmd, ui.Key2},
		Action{ActWbNotes, GroupWorkbench, "打开笔记", "切换到工作台的笔记页；仅在非项目页生效。", ui.Cmd, ui.Key3},
		Action{ActWbReview, GroupWorkbench, "打开回顾", "切换到工作台的回顾页；仅在非项目页生效。", ui.Cmd, ui.Key4},
		Action{ActWbCapture, GroupWorkbench, "捕捉到收件箱", "把光标放到今日页的捕捉框，回车存入收件箱；项目任务页除外。", ui.Cmd, ui.KeyN},
		Action{ActWbDone, GroupWorkbench, "完成 / 取消完成", "切换今日页或收件箱里选中条目的完成状态。", ui.Cmd, ui.KeyEnter},
		Action{ActWbArchive, GroupWorkbench, "归档选中项", "把收件箱里选中的条目归档，或把今日页选中的条目移出。", ui.Cmd, ui.KeyBackspace},
		Action{ActWbToNote, GroupWorkbench, "转为笔记", "把收件箱里选中的条目转为一条笔记。", ui.Cmd | ui.Shift, ui.KeyM},
		Action{ActWbNoteToggle, GroupWorkbench, "笔记编辑 / 预览切换", "切换当前笔记的编辑和 Markdown 预览模式（也用于概览页的备注）；仅在笔记页与概览页生效。", ui.Cmd, ui.KeyE},
	)
}

// GroupOrder 返回设置页分组的展示顺序。
//
// 返回：分组名列表。
func GroupOrder() []string {
	return []string{GroupGlobal, GroupWorkbench, GroupNav, GroupProject, GroupTask, GroupGit, GroupDoc, GroupServer, GroupAccount}
}

// ActionOf 返回指定动作。
//
// 参数：
//   - id：动作 ID。
//
// 返回：动作定义；未知动作时 ok 为 false。
func ActionOf(id string) (act Action, ok bool) {
	for _, act = range Actions() {
		if act.ID == id {
			return act, true
		}
	}
	return Action{}, false
}
