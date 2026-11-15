// 文件：ui/shell/notify.go
// 功能：任务运行结束后的 macOS 系统通知，以及「任务结束通知」开关的读写。
// 作者：Portal
// 日期：2026-11-07

package shell

import (
	"bytes"
	"fmt"
	osexec "os/exec"
	"strings"

	"cc.banmao.portal/portal/internal/ui/exec"
	"cc.banmao.portal/portal/internal/ui/pages/runview"
)

// notifyFunc 发送一条系统通知。
// title 是通知标题，body 是正文；返回发送失败的原因。
type notifyFunc func(title, body string) error

// systemNotify 用系统自带的 osascript 发一条通知。
// 任务名与输出走 argv 传入，避免拼进 AppleScript 源码造成转义问题。
//
// 参数：
//   - title：通知标题；
//   - body：通知正文。
//
// 返回发送失败的原因；调用方通常只忽略错误，不打断运行状态更新。
func systemNotify(title, body string) error {
	const script = "on run argv\ndisplay notification (item 1 of argv) with title (item 2 of argv)\nend run"
	var stderr bytes.Buffer
	cmd := osexec.Command("/usr/bin/osascript", "-e", script, body, title)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			return fmt.Errorf("发送系统通知失败：%w", err)
		}
		return fmt.Errorf("发送系统通知失败：%w（%s）", err, msg)
	}
	return nil
}

// setTaskNotify 开关「任务结束发系统通知」并落盘。
//
// 参数：
//   - on：true 表示开启通知。
func (a *App) setTaskNotify(on bool) {
	a.store.SetTaskNotify(on)
	a.persist()
}

// notifyTaskRun 在任务运行结束时发一条系统通知。
// 开关关闭、非任务运行（如服务器页的远端命令）或通知入口未配置时直接跳过；
// 正停留在该任务的输出页且窗口在前台时不打扰（用户已经能看到结果）。
// 发送失败只影响通知本身，不回写运行状态、也不弹错误。
//
// 参数：
//   - meta：本次运行的归属信息，taskID 为空表示不通知；
//   - run：刚结束的运行状态，提供退出码与耗时。
func (a *App) notifyTaskRun(meta exec.RecordMeta, run *exec.Run) {
	if meta.TaskID == "" || a.store.Settings().TaskNotifyOff || a.notifySystem == nil {
		return
	}
	if a.viewingTask(meta.ProjectID, meta.TaskID) {
		return
	}
	title := "任务完成：" + meta.TaskName
	switch run.Status {
	case exec.StatusStopped:
		title = "任务已停止：" + meta.TaskName
	case exec.StatusExited:
		if run.Code != 0 {
			title = "任务失败：" + meta.TaskName
		}
	}
	_ = a.notifySystem(title, runview.StatusText(run))
}

// viewingTask 判断用户此刻是否正盯着该任务的输出：窗口在前台、
// 当前路由是该项目的任务页，且列表选中的就是该任务。
//
// 参数：
//   - projectID：项目 ID；
//   - taskID：任务 ID。
//
// 返回 true 表示无需打扰。
func (a *App) viewingTask(projectID, taskID string) bool {
	if a.win == nil || !a.win.IsFocused() {
		return false
	}
	if a.router.Path() != projectRoute(projectID, "tasks") {
		return false
	}
	s := a.taskCtl.StateOf(projectID)
	return s.Selected == taskID
}
