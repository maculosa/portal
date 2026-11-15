// 文件：settingsowner.go
// 功能：负责人列表的增删与占用统计；条目行的展示在 ui/pages/settings。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"fmt"
	"strings"
)

// addOwner 把输入草稿加进归属清单并落盘；空串、重名或占位文本时提示。
//
// 参数：
//   - name：输入的归属名。
func (a *App) addOwner(name string) {
	a.formsCtl.OwnerDraft = ""
	name = strings.TrimSpace(name)
	if name == ownerUnsetLabel {
		a.notifySettingsError("「" + ownerUnsetLabel + "」是下拉里的空值占位，不能作为归属名")
		return
	}
	if !a.store.AddOwner(name) {
		a.notifySettingsError("归属名不能为空或在清单中已存在：" + name)
		return
	}
	a.persist()
	a.notifySettingsSuccess("已添加归属：" + name)
}

// askRemoveOwner 从清单移除归属：仍被项目 / 服务器使用时先二次确认
// （已有数据保留原值，重新添加同名条目即可恢复可选）。
//
// 参数：
//   - name：要移除的归属名。
func (a *App) askRemoveOwner(name string) {
	projects, servers := a.store.OwnerUsage(name)
	if projects == 0 && servers == 0 {
		a.removeOwner(name)
		return
	}
	msg := "确定从清单移除「" + name + "」吗？"
	if projects > 0 || servers > 0 {
		msg += "已有 " + ownerUsageText(projects, servers) +
			"使用它；移除后它们的归属保留原值（不再出现在清单里），重新添加同名条目即可恢复选择。"
	}
	a.askConfirm("移除归属", msg, "移除", func() { a.removeOwner(name) })
}

// ownerUsageText 返回引用计数的说明，如「2 个项目 / 1 台服务器」。
//
// 参数：
//   - projects：引用该归属的项目数；
//   - servers：引用该归属的服务器数。
//
// 返回：用「 / 」连接的说明。
func ownerUsageText(projects, servers int) string {
	var parts []string
	if projects > 0 {
		parts = append(parts, fmt.Sprintf("%d 个项目", projects))
	}
	if servers > 0 {
		parts = append(parts, fmt.Sprintf("%d 台服务器", servers))
	}
	return strings.Join(parts, " / ")
}

// removeOwner 从清单移除归属并落盘。
//
// 参数：
//   - name：要移除的归属名。
func (a *App) removeOwner(name string) {
	if !a.store.RemoveOwner(name) {
		return
	}
	a.persist()
	a.notifySettingsSuccess("已移除归属：" + name)
}
