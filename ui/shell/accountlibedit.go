// 文件：accountlibedit.go
// 功能：账号管理页的编辑表单与删除。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"
)

// accountLibForm 构建全局页的编辑/新建表单：共用字段 + 保存 / 取消。
// 删除账号收进页头 ⋯，编辑态不再出现删除，避免同一动作在两处。
func (a *App) accountLibForm(c *ui.Context, editing bool, id string) {
	draft := a.accountLib.draft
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
			if a.accountDraftDirty(draft) && a.primaryIconOnlyButton(c, saveIcon, actAccountSave,
				"保存", "保存这个账号的改动").Key("lib-save").Clicked() {
				a.saveLibAccount(id)
			}
			if a.iconOnlyButton(c, closeIcon, "", "取消", "放弃修改并退出编辑（Esc）").
				Key("lib-cancel").Clicked() {
				a.cancelLibEdit(id)
			}
		})
	})
}

// beginEditLibAccount 进入全局页的编辑态（草稿是副本，取消即丢弃）。
func (a *App) beginEditLibAccount(accountID string) {
	acc, ok := a.store.AccountByID(accountID)
	if !ok {
		return
	}
	a.accountLib.draft = a.draftOfAccount(*acc)
	a.accountLib.refAdding = false
}

// cancelLibEdit 退出编辑态，丢弃草稿；在新建页取消时回到第一个账号
// （没有任何账号时留在空表单上，等价于清空重填）。
func (a *App) cancelLibEdit(id string) {
	a.accountLib.draft = nil
	a.accountLib.refAdding = false
	if id == "new" {
		if accounts := a.store.Accounts(); len(accounts) > 0 {
			a.router.Replace(accountRoute(accounts[0].ID))
		}
	}
}

// saveLibAccount 保存全局页的编辑草稿；新建保存后切到该账号的详情页。
func (a *App) saveLibAccount(id string) {
	if a.accountLib.draft == nil {
		return
	}
	if a.vaultLocked() && accountDraftHasPassword(*a.accountLib.draft) {
		a.withUnlocked(vaultOriginMain, "保存账号密码", func() { a.saveLibAccount(id) })
		return
	}
	acc, ok := a.saveAccountDraft(*a.accountLib.draft, "")
	if !ok {
		return
	}
	a.accountLib.draft, a.accountLib.refAdding = nil, false
	if id == "new" {
		a.router.Replace(accountRoute(acc.ID))
	}
}

// askDeleteLibAccount 二次确认后删除账号；文案说明被引用的项目数与钥匙串清理。
func (a *App) askDeleteLibAccount(accountID string) {
	acc, ok := a.store.AccountByID(accountID)
	if !ok {
		return
	}
	message := "确定删除账号「" + acc.Name + "」吗？"
	if n := a.store.AccountRefCount(accountID); n > 0 {
		message += fmt.Sprintf("它被 %d 个项目引用，这些引用会一并移除。", n)
	}
	if n := len(acc.Credentials); n > 0 {
		message += fmt.Sprintf("它的 %d 条凭据密码会一并从钥匙串删除。", n)
	}
	a.askConfirm("删除账号", message, "删除", func() {
		a.deleteLibAccount(accountID)
	})
}

// deleteLibAccount 从全局库删除账号（所有项目里的引用由 store 一并清理），
// 同步清理凭据的钥匙串项；正在查看这个账号时回到账号模块的落地页。
func (a *App) deleteLibAccount(accountID string) {
	acc, ok := a.store.AccountByID(accountID)
	if !ok {
		return
	}
	name, creds := acc.Name, slices.Clone(acc.Credentials)
	if !a.store.RemoveAccount(accountID) {
		return
	}
	if a.accountLib.draft != nil && a.accountLib.draft.ID == accountID {
		a.accountLib.draft = nil
	}
	a.persist()
	refs := make([]string, 0, len(creds))
	for _, cred := range creds {
		refs = append(refs, cred.SecretRefName())
	}
	a.deleteSecrets(refs)
	a.notifySuccess("已删除账号：" + name)
	if a.currentAccountID() == accountID {
		a.router.Replace(a.defaultModulePath(moduleAccounts))
	}
}
