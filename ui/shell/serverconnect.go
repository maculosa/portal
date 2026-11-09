// 文件：serverconnect.go
// 功能：连接测试、终端打开与运行停止。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"fmt"
	"time"
)

// testConnection 在远端跑固定命令并记录往返耗时；结果只存在内存里。
// 同一台服务器重复触发被忽略；超时或退出码非 0 都记为失败原因。
func (a *App) testConnection(serverID string) {
	srv, ok := a.store.ServerByID(serverID)
	if !ok {
		return
	}
	if t := a.remoteTests[serverID]; t != nil && t.running {
		return
	}
	target := remoteTargetOf(srv, "")
	a.remoteTests[serverID] = &remoteTest{running: true}

	var (
		elapsed time.Duration
		fail    string
	)
	a.asyncRun(func() error {
		started := time.Now()
		done := make(chan string, 1) // 失败说明；空串表示成功
		session, err := a.remote.Start(target, remoteTestCommand,
			func(string) {}, // 输出不展示，只看往返与退出码
			func(code int, stopped bool) {
				if code == 0 {
					done <- ""
					return
				}
				done <- fmt.Sprintf("退出码 %d", code)
			})
		if err != nil {
			return err
		}
		select {
		case fail = <-done:
		case <-time.After(remoteTestTimeout):
			session.Stop()
			fail = "超时未响应"
		}
		elapsed = time.Since(started)
		return nil
	}, func(err error) {
		if err != nil {
			fail = err.Error()
		}
		a.remoteTests[serverID] = &remoteTest{at: time.Now(), elapsed: elapsed, err: fail}
		if fail == "" {
			a.notifySuccess("连接正常 · " + elapsedText(elapsed))
			return
		}
		a.notifyError("连接失败：" + fail + "。确认 ssh 免密可用，或用「在终端中打开」输密码")
	})
}

// openServerTerminal 在终端新窗口里打开到该服务器的 ssh 会话（可输密码、可交互）。
func (a *App) openServerTerminal(serverID string) {
	srv, ok := a.store.ServerByID(serverID)
	if !ok {
		return
	}
	if err := a.sshTerminal.OpenSSH(remoteTargetOf(srv, "")); err != nil {
		a.notifyError("打开终端失败：" + err.Error())
	}
}

// stopRemotes 断开指定项目里正在执行的远端命令。
func (a *App) stopRemotes(projectID string) {
	s := a.remoteStates[projectID]
	if s == nil {
		return
	}
	for _, run := range s.runs {
		if run.Session != nil {
			run.Session.Stop()
		}
	}
}

// stopAllRemotes 断开所有项目里正在执行的远端命令（退出应用前调用）。
func (a *App) stopAllRemotes() {
	for id := range a.remoteStates {
		a.stopRemotes(id)
	}
}

// isDangerousCommand 报告命令是否命中危险模式。
func isDangerousCommand(command string) bool {
	for _, re := range dangerousPatterns {
		if re.MatchString(command) {
			return true
		}
	}
	return false
}
