// 文件：settingsowner.go
// 功能：负责人列表的增删与占用统计。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
)

// ownerSettingRows 构建归属清单：条目 chip（× 移除）、输入框回车添加。
// 移除仍被引用的条目先二次确认；已有数据不清洗（保留原值）。
func (a *App) ownerSettingRows(c *ui.Context) {
	t := c.Theme()
	owners := a.store.Owners()
	if len(owners) == 0 {
		ui.Text(c, "清单为空，先在下方添加").FontSize(12).TextColor(t.TextMuted)
	}
	remove := -1
	ui.Row(c).Gap(6).Children(func() {
		for i, name := range owners {
			ui.Row(c).Key(name).Gap(6).AlignItems(ui.Center).Padding(3, 10).Radius(999).Background(t.Surface).Children(func() {
				ui.Text(c, name).FontSize(12)
				// × 是自绘图标按钮：内边距与圆角让焦点环有可识别的形状，也放大点击区域。
				if a.iconOnlyButton(c, closeIcon, "", "移除归属 "+name, "移除归属 "+name).
					Padding(design.SpaceXXS, design.SpaceXS).MinWidth(18).MinHeight(18).
					Radius(design.RadiusSM).Clicked() {
					remove = i
				}
			})
		}
	})
	if remove >= 0 {
		a.askRemoveOwner(owners[remove])
	}
	if input := ui.TextInput(c, &a.formsCtl.OwnerDraft).Placeholder("输入归属名后回车添加").Label("添加归属").Width(220); input.Submitted() {
		a.addOwner(a.formsCtl.OwnerDraft)
	}
}

// addOwner 把输入草稿加进归属清单并落盘；空串、重名或占位文本时提示。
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
func (a *App) removeOwner(name string) {
	if !a.store.RemoveOwner(name) {
		return
	}
	a.persist()
	a.notifySettingsSuccess("已移除归属：" + name)
}
