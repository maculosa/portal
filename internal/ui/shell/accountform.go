// 文件：accountform.go
// 功能：账号编辑表单：基本信息、凭据编辑与服务器选择（视图层，处理器在 account 子包）。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/storage"
	accpkg "cc.banmao.portal/portal/internal/ui/shell/account"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// accountEditForm 构建项目页签的编辑表单：共用字段 + 保存 / 取消。
// 删除账号只在「账号管理」页；这里从草稿去掉引用用详情里的「移除引用」。
func (a *App) accountEditForm(c *ui.Context, p *domain.Project, s *accpkg.State) {
	draft := s.Edit
	_, editing := a.store.AccountByID(draft.ID)
	title := "新建账号"
	if editing {
		title = "编辑账号"
	}
	ui.Column(c).Fill().Gap(12).Children(func() {
		ui.Text(c, title).FontSize(15).Bold()
		a.accountFormFields(c, draft, editing)
		ui.Row(c).Gap(8).Children(func() {
			// 动作行加固定 Key：邻帧布局/字号测量的微小变化不应让点击身份漂移。
			// 只有存在未保存改动时才出现「保存」；取消入口始终保留，方便退出编辑态。
			if a.accountCtl.DraftDirty(draft) && a.primaryIconOnlyButton(c, saveIcon, actAccountSave,
				"保存", "保存这个账号的改动").Key("account-save").Clicked() {
				a.accountCtl.Save(p.ID)
			}
			if a.iconOnlyButton(c, closeIcon, "", "取消", "放弃修改并退出编辑（Esc）").
				Key("account-cancel").Clicked() {
				a.accountCtl.CancelEdit(p.ID)
			}
		})
	})
}

// accountFormFields 构建账号表单字段：服务名、域名、服务器与凭据；两个入口共用。
// 字段按 12 列栅格排：服务名与域名成对（域名给更多列），服务器独占一行，凭据整行；
// editing 为真表示编辑已有账号（复制密码 / 清除可用，空行丢弃规则一致）。
func (a *App) accountFormFields(c *ui.Context, d *accpkg.Draft, editing bool) {
	widget.FormGrid(c,
		widget.FormField{Label: "服务名", Span: 5, Input: true, Build: func() {
			// 新建 / 编辑账号时表单刚出现，焦点落在服务名上便于直接输入。
			ui.TextInput(c, &d.Name).Placeholder("如「前台」「宝塔」").
				Label("账号服务名").FillWidth().AutoFocus()
		}},
		widget.FormField{Label: "域名", Span: 7, Input: true, Build: func() {
			ui.TextInput(c, &d.URL).Placeholder("如 https://admin.example.com").
				Label("账号域名").Font("monospace").FillWidth()
		}},
		widget.FormField{Label: "服务器", Span: 5, Input: true, Build: func() {
			a.accountServerSelect(c, d)
		}},
		widget.FormField{Label: "凭据", Span: 12, Input: true, Build: func() {
			a.accountCredentialsEditor(c, d, editing)
		}},
	)
}

// accountCredentialsEditor 构建「凭据」编辑器：每条凭据两行——「账号 + 密码 + ⋯」
// 与「备注」；底部是「＋ 添加凭据」。移除只改草稿，「保存」后生效。
func (a *App) accountCredentialsEditor(c *ui.Context, d *accpkg.Draft, editing bool) {
	multi := len(d.Credentials) > 1 // 多条凭据时显示序号，区分「备注行」与下一条的「账号行」
	remove := -1
	ui.Column(c).Gap(6).Children(func() {
		for i := range d.Credentials {
			cred := &d.Credentials[i]
			index := i // 闭包捕获当帧的序号，供提示名与无障碍名使用
			ui.Column(c).Key(cred.ID).Gap(4).Children(func() {
				if multi {
					ui.Text(c, fmt.Sprintf("凭据 %d", index+1)).FontSize(11).TextColor(c.Theme().TextMuted)
				}
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c, &cred.Account).Placeholder("账号").
						Label(fmt.Sprintf("凭据账号 %d", index+1)).Width(160)
					// 新建尚未落盘时引用留空：钥匙串项要等首次保存后才存在，复制 / 清除不可用。
					ref := ""
					if editing {
						ref = domain.Credential{ID: cred.ID, SecretRef: cred.SecretRef}.SecretRefName()
					}
					a.passwordRow(c, &cred.Password, ref, accpkg.CredentialWhat(d.Name, cred.Account, index))
					overflowMenu(c, fmt.Sprintf("更多凭据操作 %d", index+1), "更多凭据操作", func(m *ui.Menu) {
						if m.Item(fmt.Sprintf("移除凭据 %d", index+1)).Chosen() {
							remove = index // 遍历结束后再确认与删除，避免遍历中途改切片
						}
					})
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c, &cred.Notes).Placeholder("备注，如「仅后台使用」，可空").
						Label(fmt.Sprintf("凭据备注 %d", index+1)).Width(400)
				})
			})
		}
		ui.Row(c).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: plusIcon, text: "添加凭据", meaning: "为这个账号再加一组凭据",
			}).Clicked() {
				d.Credentials = append(d.Credentials, accpkg.CredentialDraft{ID: storage.NewID()})
			}
		})
	})
	if remove >= 0 {
		a.accountCtl.AskRemoveCredential(d, remove)
	}
}

// accountServerSelect 构建服务器下拉：从全局服务器库里选（首项「不指定」）。
func (a *App) accountServerSelect(c *ui.Context, d *accpkg.Draft) {
	t := c.Theme()
	labels, ids := a.accountCtl.ServerOptions()
	sel := ui.Select(c, &d.ServerLabel, labels).Label("账号服务器").FillWidth()
	if sel.Changed() {
		if i := slices.Index(labels, d.ServerLabel); i >= 0 {
			d.ServerID = ids[i]
		}
	}
	widget.FieldHint(c, "指向全局服务器库里的服务器")
	if d.ServerMissing {
		ui.Text(c, "原服务器已移除，已重置为「不指定」").FontSize(11).TextColor(t.Warning)
	}
}
