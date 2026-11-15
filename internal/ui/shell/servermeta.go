// 文件：servermeta.go
// 功能：服务器侧栏仍需要的展示辅助：状态显示名与语义色、地址归一化。
//       服务器页的表单、徽章与标签建议已迁到 ui/pages/servers。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	serverpkg "cc.banmao.portal/portal/internal/ui/serverstate"
)

// serverStatusName 返回状态代码的显示名；空与未知代码回落「运行中」。
//
// 参数：
//   - code：存储里的状态代码。
//
// 返回：对应的显示名。
func serverStatusName(code string) string { return serverpkg.ServerStatusName(code) }

// serverStatusColor 返回状态显示名对应的语义色（侧栏列表卡片使用）。
//
// 参数：
//   - t：当前主题；
//   - name：状态显示名。
//
// 返回：对应语义色。
func serverStatusColor(t *ui.Theme, name string) ui.Color {
	switch serverpkg.ServerStatusCode(name) {
	case domain.ServerStatusMaintenance:
		return t.Warning
	case domain.ServerStatusStopped:
		return t.TextMuted
	case domain.ServerStatusRetired:
		return t.Danger
	default:
		return t.Success
	}
}

// normalizeAddr 归一化地址：去掉首尾空白，无 scheme 时补 http://。
//
// 参数：
//   - url：原始地址。
//
// 返回：归一化后的地址。
func normalizeAddr(url string) string { return serverpkg.NormalizeAddr(url) }
