// 文件：servers.go
// 功能：远端执行的展示辅助：状态标记与连接失败提示。
//       运行状态与处理器在 ui/shell/remote。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/shell/exec"
	remotepkg "cc.banmao.portal/portal/internal/ui/shell/remote"
)

// 远端执行的参数上限（视图与测试沿用短名）。
const (
	remoteHistoryLimit  = remotepkg.HistoryLimit
	remoteMaxConcurrent = remotepkg.MaxConcurrent
)

// remoteStatusMarker 返回远端执行的状态标记：ssh 连接失败（退出码 255）用 !。
func remoteStatusMarker(t *ui.Theme, run *exec.Run) (string, ui.Color) {
	if isConnectFailure(run) {
		return "!", t.Danger
	}
	return statusMarker(t, run)
}

// remoteStatusText 返回远端执行的状态说明：连接失败单独标注，其余同共用文案。
func remoteStatusText(run *exec.Run) string {
	if isConnectFailure(run) {
		return "连接失败 · " + elapsedText(run.Elapsed())
	}
	return statusText(run)
}

// isConnectFailure 报告一次运行是否为 ssh 自身的连接失败。
func isConnectFailure(run *exec.Run) bool {
	return run != nil && run.Status == exec.StatusExited && run.Code == 255
}

// copyRemoteOutput 把某台服务器的整段输出复制到剪贴板；没有输出时提示。
func (a *App) copyRemoteOutput(c *ui.Context, projectID, serverID string) {
	run := a.remoteCtl.StateOf(projectID).Runs[serverID]
	text := ""
	if run != nil {
		text = run.Out.Text()
	}
	if text == "" {
		a.notify("没有可复制的输出")
		return
	}
	c.WriteClipboard(text)
	a.notifySuccess("已复制输出到剪贴板")
}
