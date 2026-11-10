// 文件：accountlibedit.go
// 功能：账号管理页的编辑表单（视图层，编辑与删除处理器在 account 子包）。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"github.com/egoist/mygo/ui"
)

// accountLibForm 构建全局页的编辑/新建表单：共用字段 + 保存 / 取消。
// 删除账号收进页头 ⋯，编辑态不再出现删除，避免同一动作在两处。
func (a *App) accountLibForm(c *ui.Context, editing bool, id string) {
	draft := a.accountCtl.Lib().Draft
	if draft == nil {
		return
	}
	title := "新建账号"
	if editing {
		title = "编辑账号"
	}
	ui.Column(c).Gap(12).Children(func() {
		ui.Text(c, title).FontSize(15).Bold()
		ui.Divider(c)
		a.accountFormFields(c, draft, editing)
		ui.Row(c).Gap(8).Children(func() {
			// 动作行加固定 Key：条件按钮（保存）与邻帧布局变化不应让点击身份漂移。
			// 与项目页签一致：只有存在未保存改动时才出现「保存」，取消始终可点。
			if a.accountCtl.DraftDirty(draft) && a.primaryIconOnlyButton(c, saveIcon, actAccountSave,
				"保存", "保存这个账号的改动").Key("lib-save").Clicked() {
				a.accountCtl.SaveLib(id)
			}
			if a.iconOnlyButton(c, closeIcon, "", "取消", "放弃修改并退出编辑（Esc）").
				Key("lib-cancel").Clicked() {
				a.accountCtl.CancelLibEdit(id)
			}
		})
	})
}
