// 文件：shellnotify.go
// 功能：通知与提示条：主窗口与设置窗口的 toast 分发。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// showToast 把一条提示交给 MyGo 的 toast 队列：带按钮的停留更久，
// 警告与错误也比普通提示久；类型写进 Type，供 widget.GlassToastViewport 画色标。
// 参数：
//   - c：当前帧上下文；
//   - msg：提示正文；
//   - label / run：可选的动作按钮文案与回调（都非空才出现按钮）；
//   - kind：提示类型。
func showToast(c *ui.Context, msg, label string, run func(), kind toastKind) {
	timeout := time.Duration(0)
	switch {
	case label != "" && run != nil:
		timeout = toastActionTimeout
	case kind == toastWarning || kind == toastError:
		timeout = toastDwellTimeout
	}
	c.AddToast(ui.Toast{
		ID:       msg,
		Title:    msg,
		Type:     kind.typeName(),
		Timeout:  timeout,
		Action:   label,
		OnAction: run,
	})
}

// notify 记录一条普通提示，在下一帧以 toast 显示；菜单回调等没有 Context 的地方也能调用。
func (a *App) notify(msg string) {
	a.notifyKind(toastInfo, msg)
}

// notifySuccess 记录一条成功提示（保存、复制、删除等已完成）。
func (a *App) notifySuccess(msg string) {
	a.notifyKind(toastSuccess, msg)
}

// notifyWarn 记录一条警告提示（已完成但伴随风险，或只有部分生效）。
func (a *App) notifyWarn(msg string) {
	a.notifyKind(toastWarning, msg)
}

// notifyError 记录一条错误提示（操作失败，需要用户处理）。
func (a *App) notifyError(msg string) {
	a.notifyKind(toastError, msg)
}

// notifyKind 按类型记录一条不带按钮的提示。
func (a *App) notifyKind(kind toastKind, msg string) {
	a.pending, a.pendingKind = msg, kind
	a.pendingAction, a.pendingRun = "", nil
	a.invalidate()
}

// notifyAction 记录一条带行动按钮的提示（如「打开所在文件夹」）：
// 按钮在主线程执行 run 后关闭提示；显示时间比普通 toast 更长。
func (a *App) notifyAction(msg, label string, run func()) {
	a.pending, a.pendingKind = msg, toastSuccess
	a.pendingAction, a.pendingRun = label, run
	a.invalidate()
}

// notifyInSettings 记录一条在设置窗口里显示的提示：设置窗口与主窗口各自渲染，
// 共用一条提示会被先渲染的那个窗口抢走，所以设置里的动作走这条通道。
func (a *App) notifyInSettings(msg string) {
	a.notifyInSettingsKind(toastInfo, msg)
}

// notifySettingsSuccess 记录设置窗口里的成功提示。
func (a *App) notifySettingsSuccess(msg string) {
	a.notifyInSettingsKind(toastSuccess, msg)
}

// notifySettingsWarn 记录设置窗口里的警告提示。
func (a *App) notifySettingsWarn(msg string) {
	a.notifyInSettingsKind(toastWarning, msg)
}

// notifySettingsError 记录设置窗口里的错误提示。
func (a *App) notifySettingsError(msg string) {
	a.notifyInSettingsKind(toastError, msg)
}

// notifyInSettingsKind 按类型记录一条设置窗口里的提示。
func (a *App) notifyInSettingsKind(kind toastKind, msg string) {
	a.settingsPending, a.settingsPendingKind = msg, kind
	a.settingsPendingAction, a.settingsPendingRun = "", nil
	a.invalidate()
}

// notifySettingsAction 记录设置窗口里带行动按钮的提示（如导出后的「打开所在文件夹」）。
func (a *App) notifySettingsAction(msg, label string, run func()) {
	a.settingsPending, a.settingsPendingKind = msg, toastSuccess
	a.settingsPendingAction, a.settingsPendingRun = label, run
	a.invalidate()
}
