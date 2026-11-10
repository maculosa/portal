// 文件：execrecord.go
// 功能：运行启动与运行历史记录写入。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"time"

	"cc.banmao.portal/portal/internal/domain"
	execpkg "cc.banmao.portal/portal/internal/platform/exec"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/shell/exec"
)

// startExecRun 记录一次运行的开始状态，并接线共用回调后交给 start 启动：
// 输出行进缓冲并按 exec.PaintInterval 节流重绘，结束时回主线程更新状态与退出码；
// meta 带有任务标识时，同时把本次运行写入任务历史。
//
// 参数：
//   - run：本次运行的状态对象（会先清空输出、写入「$ 命令」回显）；
//   - command：用于回显的命令原文；
//   - meta：历史归属；taskID 为空表示不写历史；
//   - finish：结束后的收尾方式（是否通知、额外回调）；
//   - start：具体执行器的启动函数（本地 shell 或远端 ssh），入参为两个共用回调。
//
// 返回启动错误；此时 run 已标记为「启动失败」，调用方只需提示用户。
func (a *App) startExecRun(run *exec.Run, command string, meta exec.RecordMeta, finish exec.Finish,
	start func(onLine func(line string), onExit func(code int, stopped bool)) (execpkg.Session, error)) error {

	run.Out.Reset()
	run.Out.Append("$ " + command)
	run.Status, run.Code, run.RunErr = exec.StatusRunning, 0, ""
	run.Started, run.Ended = time.Now(), time.Time{}
	run.List.FollowEnd = true // 新一次运行从末尾开始跟随输出
	run.ShowHidden = false    // 新一次运行的折叠状态重新开始

	started := run.Started
	var capture *exec.HistoryCapture
	if meta.TaskID != "" {
		capture = &exec.HistoryCapture{}
	}

	var lastPaint time.Time
	session, err := start(
		func(line string) {
			run.Out.Append(line)
			if capture != nil {
				capture.Append(line)
			}
			if time.Since(lastPaint) >= exec.PaintInterval {
				lastPaint = time.Now()
				a.invalidate() // 输出由缓冲的互斥保护，这里只请求重绘
			}
		},
		func(code int, stopped bool) {
			a.postMain(func() {
				run.Session = nil
				run.Code, run.Ended = code, time.Now()
				if stopped {
					run.Status = exec.StatusStopped
				} else {
					run.Status = exec.StatusExited
				}
				if capture != nil {
					lines, dropped := capture.Snapshot()
					a.recordTaskRun(meta, command, started, run.Ended, code, stopped, lines, dropped)
				}
				if finish.Notify {
					a.notifyTaskRun(meta, run)
				}
				if finish.Done != nil {
					finish.Done(code, stopped)
				}
			})
		})
	if err != nil {
		run.Status, run.RunErr = exec.StatusFailed, err.Error()
		return err
	}
	run.Session = session
	return nil
}

// recordTaskRun 把一次结束的运行写入任务历史并立即落盘。
// 任务或项目已被删除时直接跳过，避免留下无法再从界面进入的孤儿记录；
// 落盘失败时提示用户，但本次运行的界面状态不受影响。
func (a *App) recordTaskRun(meta exec.RecordMeta, command string, started, ended time.Time,
	code int, stopped bool, lines []string, dropped int) {
	p, ok := a.store.ByID(meta.ProjectID)
	if !ok {
		return
	}
	if _, ok := domain.ByID(p, meta.TaskID); !ok {
		return
	}
	status := domain.RunStatusExited
	if stopped {
		status = domain.RunStatusStopped
	}
	a.store.AppendRun(domain.RunRecord{
		ID:        storage.NewID(),
		ProjectID: meta.ProjectID,
		TaskID:    meta.TaskID,
		TaskName:  meta.TaskName,
		Command:   command,
		StartedAt: started,
		EndedAt:   ended,
		Status:    status,
		Code:      code,
		Attempt:   meta.Attempt,
		Lines:     lines,
		Dropped:   dropped,
	})
	a.saveHistory()
}
