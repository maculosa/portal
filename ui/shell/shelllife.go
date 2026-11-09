// 文件：shelllife.go
// 功能：应用生命周期：窗口回调、会话重置、刷新与异步投递。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
)

// rebindDialogWindows 把系统对话框的父窗口指向 win：设置窗口打开时指向它
// （用户正在其中操作，对话框应挂在那里），关闭时指回主窗口。
// 注入的测试替身不是 *dialogPicker / *dialogSaver，因此不受影响。
func (a *App) rebindDialogWindows(win *mygo.Window) {
	if p, ok := a.picker.(*dialogPicker); ok {
		p.win = win
	}
	if s, ok := a.fileSaver.(*dialogSaver); ok {
		s.win = win
	}
}

// Flush 把内存中的变更落盘（退出前调用）；失败静默，避免阻断退出流程。
func (a *App) Flush() {
	a.stopVaultAutoLock() // 先停闲置检查，避免退出过程中再锁一次
	a.lockVault("")       // 锁定密码库并清掉本次复制的剪贴板内容
	a.flushNotes()
	a.stopAllTasks()          // 不留残留的 dev server
	a.stopTaskSchedulerLoop() // 先停定时检查，避免退出过程中再拉起任务
	a.stopAllRemotes()        // 不留残留的 ssh 连接
	a.stopAllDeploys()        // 中断进行中的部署
	a.stopAutoBackupLoop()    // 停掉自动备份的检查循环
	a.flushDocsNow()          // 未保存的文档草稿在退出前落盘
	a.store.SetGitBranchWidth(a.gitPaneW)
	a.store.SetTaskPaneWidth(a.taskPaneW)
	a.store.SetDocPaneWidth(a.docPaneW)
	a.store.SetRemotePaneWidth(a.remotePaneW)
	a.store.SetAccountPaneWidth(a.accountPaneW)
	a.store.SetSidebarWidth(a.sidebarW)
	_ = a.store.Save()
}

// resetSession 清空会话状态：从云端恢复后，内存里的草稿与缓存可能指向已不存在的数据。
// 正在运行的任务 / 远端命令 / 部署一并停掉——它们绑定的项目可能已经不在了。
func (a *App) resetSession() {
	a.stopAllTasks()
	a.stopAllRemotes()
	a.stopAllDeploys()

	a.serverDraft = nil
	a.serverTab = nil
	a.accountLib = accountLibState{}
	a.notes = notesDraft{}
	a.backup.list = nil
	a.backup.listLoaded = false
	a.backup.listLoading = false

	a.tagDraft, a.ownerDraft = "", ""
	a.query, a.serverQuery, a.accountQuery = "", "", ""
	a.windowTitle = "" // 让 setPageTitle 重新写一次窗口标题
	a.modulePaths = map[string]string{}
	a.collapsedGroups = map[string]bool{}
	a.gitStates = map[string]*gitState{}
	a.gitSeq = map[string]int{}
	a.taskStates = map[string]*tasksState{}
	a.docStates = map[string]*docsState{}
	a.remoteStates = map[string]*remoteState{}
	a.accountStates = map[string]*accountState{}
	a.probes = map[string]platform.Info{}
	a.probing = map[string]bool{}
	a.probeSeq = map[string]int{}
	a.remoteTests = map[string]*remoteTest{}
}

// invalidate 请求窗口重绘；窗口尚未创建时忽略。主窗口与设置窗口一起重绘，
// 因为应用状态（设置、归属、导出开关）被两者共用。
func (a *App) invalidate() {
	if a.win != nil {
		a.win.Invalidate()
	}
	if a.settingsWin != nil {
		a.settingsWin.Invalidate()
	}
	if a.onboardWin != nil {
		a.onboardWin.Invalidate()
	}
}

// dialogParent 返回系统对话框应挂的窗口：设置窗口打开时挂它，否则挂主窗口。
func (a *App) dialogParent() *mygo.Window {
	if a.settingsWin != nil {
		return a.settingsWin
	}
	return a.win
}

// asyncRun 在后台执行 work，并用 apply 在主线程处理结果（随后自动重绘）。
// 窗口尚未创建（单元测试）时同步执行，让测试能确定地观察结果。
func (a *App) asyncRun(work func() error, apply func(error)) {
	if a.win == nil {
		apply(work())
		return
	}
	go func() {
		err := work()
		a.win.Update(func() { apply(err) })
	}()
}

// postMain 把 fn 交给主线程执行并重绘（用于后台回调）；窗口尚未创建时直接执行。
func (a *App) postMain(fn func()) {
	if a.win == nil {
		fn()
		return
	}
	a.win.Update(fn)
}

// flushPending 把待显示提示作为 toast 显示（每帧最多一条）；带按钮的留更久。
func (a *App) flushPending(c *ui.Context) {
	if a.pending == "" {
		return
	}
	msg, label, run, kind := a.pending, a.pendingAction, a.pendingRun, a.pendingKind
	a.pending, a.pendingAction, a.pendingRun, a.pendingKind = "", "", nil, toastInfo
	showToast(c, msg, label, run, kind)
}

// flushSettingsPending 在设置窗口里显示待显示提示（每帧最多一条）；
// 与主窗口的提示各走一条通道，互不抢用。
func (a *App) flushSettingsPending(c *ui.Context) {
	if a.settingsPending == "" {
		return
	}
	msg, label, run, kind := a.settingsPending, a.settingsPendingAction, a.settingsPendingRun, a.settingsPendingKind
	a.settingsPending, a.settingsPendingAction, a.settingsPendingRun = "", "", nil
	a.settingsPendingKind = toastInfo
	showToast(c, msg, label, run, kind)
}
