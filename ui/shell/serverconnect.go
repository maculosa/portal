// 文件：serverconnect.go
// 功能：远端命令的运行停止与危险命令判定。
//       连接测试与终端打开已迁到 ui/shell/server 的控制器。
// 作者：Portal
// 日期：2026-11-09

package shell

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
