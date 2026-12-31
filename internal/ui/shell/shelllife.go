// 文件：shelllife.go
// 功能：应用生命周期：窗口回调、会话重置、刷新与异步投递。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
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
	if p, ok := a.imagePicker.(*dialogImagePicker); ok {
		p.win = win
	}
	if p, ok := a.appPicker.(*dialogAppPicker); ok {
		p.win = win
	}
}

// Flush 把内存中的变更落盘（退出前调用）；失败静默，避免阻断退出流程。
func (a *App) Flush() {
	a.stopVaultAutoLock() // 先停闲置检查，避免退出过程中再锁一次
	a.lockVault("")       // 锁定密码库并清掉本次复制的剪贴板内容
	a.notesCtl.Flush()
	a.taskCtl.StopAll()              // 不留残留的 dev server
	a.taskCtl.StopScheduler()        // 先停定时检查，避免退出过程中再拉起任务
	a.remoteCtl.StopAllRemotes()     // 不留残留的 ssh 连接
	a.remoteCtl.StopAllDeploys()     // 中断进行中的部署
	a.backupCtl.StopAutoBackupLoop() // 停掉自动备份的检查循环
	a.stopShareServer()              // 停掉书签限时分享的本地 HTTP 服务
	if a.bookmarkCtl != nil {        // 清掉隐藏书签的门禁状态与内存明文
		a.bookmarkCtl.LockGate()
	}
	a.docCtl.FlushAll()          // 未保存的文档草稿在退出前落盘
	a.layoutCtl.Flush(a.store)   // 面板宽度写回设置
	if a.bgPersistTimer != nil { // 背景设置的防抖计时器不再在退出后触发
		a.bgPersistTimer.Stop()
		a.bgPersistTimer = nil
	}
	if a.nutstorePersistTimer != nil { // 账号已写入内存，下面的 Save 会一并落盘
		a.nutstorePersistTimer.Stop()
		a.nutstorePersistTimer = nil
	}
	// 隐藏书签的敏感字段在落盘前一律封存，保证磁盘上永远不会留下明文。
	if a.store != nil {
		a.store.SealAllHiddenBookmarks()
	}
	_ = a.store.Save()
	// 保存完成后才释放排他锁，避免 CLI 在最后一次写盘前重新加载。
	_ = a.store.ReleaseLock()
}

// resetSession 清空会话状态：从云端恢复后，内存里的草稿与缓存可能指向已不存在的数据。
// 正在运行的任务 / 远端命令 / 部署一并停掉——它们绑定的项目可能已经不在了。
func (a *App) resetSession() {
	a.taskCtl.StopAll()
	a.remoteCtl.StopAllRemotes()
	a.remoteCtl.StopAllDeploys()
	a.stopShareServer()

	a.serverCtl.Reset()
	if a.bookmarkCtl != nil {
		a.bookmarkCtl.Reset()
	}
	if a.store != nil {
		a.store.SealAllHiddenBookmarks()
	}
	a.syncSettingsDrafts()
	a.notesCtl.Reset()
	a.backupCtl.ClearList()

	a.formsCtl.Reset()
	a.navCtl.Reset()
	a.windowTitle = "" // 让 setPageTitle 重新写一次窗口标题
	a.gitCtl.Reset()
	a.taskCtl.Reset()
	a.docCtl.Reset()
	a.remoteCtl.Reset()
	a.accountCtl.Reset()
	a.probeCtl.Reset()
	a.shortcutCtl.Reset()
	// 恢复备份后背景设置可能已变，图片缓存必须重新按文件校验。
	a.resetBackgroundCache()
	a.bgColorStreak = domain.Background{}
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
	a.onboardCtl.Invalidate()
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
