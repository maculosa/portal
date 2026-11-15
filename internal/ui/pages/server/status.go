// 文件：status.go
// 功能：远端命令的状态展示：状态标记、状态文案与 ssh 连接失败判定。
//       运行状态由 ui/exec 提供，部署状态由 ui/remotestate 提供。
// 作者：Portal
// 日期：2026-11-15

package server

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/exec"
	"cc.banmao.portal/portal/internal/ui/pages/runview"
)

// remoteStatusMarker 返回远端执行的状态标记：ssh 连接失败（退出码 255）用 !。
//
// 参数：
//   - t：当前主题；
//   - run：运行状态，nil 表示未运行过。
//
// 返回：状态标记字形与对应颜色。
func remoteStatusMarker(t *ui.Theme, run *exec.Run) (string, ui.Color) {
	if isConnectFailure(run) {
		return "!", t.Danger
	}
	return runview.StatusMarker(t, run)
}

// remoteStatusText 返回远端执行的状态说明：连接失败单独标注，其余同共用文案。
//
// 参数：
//   - run：运行状态，nil 表示未运行过。
//
// 返回：可直接展示的状态文案。
func remoteStatusText(run *exec.Run) string {
	if isConnectFailure(run) {
		return "连接失败 · " + runview.ElapsedText(run.Elapsed())
	}
	return runview.StatusText(run)
}

// isConnectFailure 报告一次运行是否为 ssh 自身的连接失败。
//
// 参数：
//   - run：运行状态，可为 nil。
//
// 返回：退出码为 255 时为 true。
func isConnectFailure(run *exec.Run) bool {
	return run != nil && run.Status == exec.StatusExited && run.Code == 255
}
