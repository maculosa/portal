// 文件：execrecord.go
// 功能：运行启动与运行历史记录写入。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"time"

	"portal/internal/platform"
	"portal/internal/storage"
)

// startExecRun 记录一次运行的开始状态，并接线共用回调后交给 start 启动：
// 输出行进缓冲并按 outputPaintInterval 节流重绘，结束时回主线程更新状态与退出码；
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
func (a *App) startExecRun(run *execRun, command string, meta runRecordMeta, finish execFinish,
	start func(onLine func(line string), onExit func(code int, stopped bool)) (platform.Session, error)) error {

	run.out.reset()
	run.out.append("$ " + command)
	run.status, run.code, run.runErr = statusRunning, 0, ""
	run.started, run.ended = time.Now(), time.Time{}
	run.list.FollowEnd = true // 新一次运行从末尾开始跟随输出
	run.showHidden = false    // 新一次运行的折叠状态重新开始

	started := run.started
	var capture *historyCapture
	if meta.taskID != "" {
		capture = &historyCapture{}
	}

	var lastPaint time.Time
	session, err := start(
		func(line string) {
			run.out.append(line)
			if capture != nil {
				capture.append(line)
			}
			if time.Since(lastPaint) >= outputPaintInterval {
				lastPaint = time.Now()
				a.invalidate() // 输出由缓冲的互斥保护，这里只请求重绘
			}
		},
		func(code int, stopped bool) {
			a.postMain(func() {
				run.session = nil
				run.code, run.ended = code, time.Now()
				if stopped {
					run.status = statusStopped
				} else {
					run.status = statusExited
				}
				if capture != nil {
					lines, dropped := capture.snapshot()
					a.recordTaskRun(meta, command, started, run.ended, code, stopped, lines, dropped)
				}
				if finish.notify {
					a.notifyTaskRun(meta, run)
				}
				if finish.done != nil {
					finish.done(code, stopped)
				}
			})
		})
	if err != nil {
		run.status, run.runErr = statusFailed, err.Error()
		return err
	}
	run.session = session
	return nil
}

// recordTaskRun 把一次结束的运行写入任务历史并立即落盘。
// 任务或项目已被删除时直接跳过，避免留下无法再从界面进入的孤儿记录；
// 落盘失败时提示用户，但本次运行的界面状态不受影响。
func (a *App) recordTaskRun(meta runRecordMeta, command string, started, ended time.Time,
	code int, stopped bool, lines []string, dropped int) {
	p, ok := a.store.ByID(meta.projectID)
	if !ok {
		return
	}
	if _, ok := taskByID(p, meta.taskID); !ok {
		return
	}
	status := storage.RunStatusExited
	if stopped {
		status = storage.RunStatusStopped
	}
	a.store.AppendRun(storage.RunRecord{
		ID:        storage.NewID(),
		ProjectID: meta.projectID,
		TaskID:    meta.taskID,
		TaskName:  meta.taskName,
		Command:   command,
		StartedAt: started,
		EndedAt:   ended,
		Status:    status,
		Code:      code,
		Attempt:   meta.attempt,
		Lines:     lines,
		Dropped:   dropped,
	})
	a.saveHistory()
}
