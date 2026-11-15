// 文件：overview.go
// 功能：项目概览页的外部打开动作；页面结构在 ui/pages/overview。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"strings"

	"cc.banmao.portal/portal/internal/platform/dock"
)

// openIn 在外部程序中打开路径；失败时提示原因。
// 链接类地址只放行 http/https：面板与账号地址可能来自导入或备份恢复的数据，
// 不能让 file://、smb:// 之类的协议直接交给系统处理程序。
//
// 参数：
//   - kind：打开方式（访达 / 终端 / 编辑器 / URL）；
//   - path：要打开的目标。
func (a *App) openIn(kind dock.OpenKind, path string) {
	if kind == dock.KindURL && !isWebURL(path) {
		a.notifyError("只能打开 http/https 链接")
		return
	}
	if err := a.opener.Open(kind, path); err != nil {
		a.notifyError("打开失败：" + err.Error())
	}
}

// isWebURL 判断地址是否是可放行的网页链接（忽略大小写与首尾空白）。
//
// 参数：
//   - url：待判断的地址。
//
// 返回：http/https 链接时为 true。
func isWebURL(url string) bool {
	lower := strings.ToLower(strings.TrimSpace(url))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}
