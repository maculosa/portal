// 文件：accountdetail.go
// 功能：账号详情的关联信息、凭据清单与服务器引用行（视图层，处理器在 account 子包）。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"strings"

	"github.com/egoist/mygo/ui"

	accpkg "cc.banmao.portal/portal/internal/ui/shell/account"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// accountDetailPane 构建右侧面板：编辑态显示表单，否则显示账号详情；
// 没有选中账号时给出引导。
func (a *App) accountDetailPane(c *ui.Context, p *domain.Project, s *accpkg.State) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(10).Padding(4, 10).Children(func() {
		if s.Edit != nil {
			a.accountEditForm(c, p, s)
			return
		}
		acc, ref, ok := a.accountCtl.ProjectAccount(p, s.Selected)
		if !ok {
			if ref, hasRef := accpkg.ProjectAccountRef(p, s.Selected); hasRef {
				// 账号已被删除（手改文件等）：给出移除失效引用的入口（收在行尾 ⋯ 里）。
				ui.Text(c, "这个引用指向的账号已不存在").FontSize(13).TextColor(t.Danger)
				ui.Text(c, "移除引用即可清掉这条失效条目，账号本身在「账号管理」里维护").FontSize(11).TextColor(t.TextMuted)
				ui.Row(c).Children(func() {
					overflowMenu(c, "更多失效引用操作", "更多失效引用操作", func(m *ui.Menu) {
						if m.Item("移除引用").Chosen() {
							a.accountCtl.RemoveRef(p.ID, ref.AccountID, "已移除的账号")
						}
					})
					ui.Spacer(c)
				})
				return
			}
			if len(p.Accounts) == 0 {
				// 列表侧已经给了创建入口，这里只交代「引用之后能看到什么」。
				ui.Text(c, "引用账号后，这里显示服务、域名与凭据").FontSize(12).TextColor(t.TextMuted)
				return
			}
			ui.Text(c, "点左侧选择账号，查看详情").FontSize(12).TextColor(t.TextMuted)
			return
		}
		a.projectAccountDetail(c, p, acc, ref)
	})
}

// projectAccountDetail 构建项目里的账号详情：名称、定义式清单（含本项目的子目录）、
// 凭据清单与动作行；动作是「打开域名」「编辑」，移除引用收进行尾 ⋯，
// 删除账号只在账号管理页。
func (a *App) projectAccountDetail(c *ui.Context, p *domain.Project, acc domain.Account, ref domain.ProjectAccount) {
	ui.Column(c).Gap(10).Children(func() {
		ui.Text(c, acc.Name).FontSize(15).Bold().SingleLine()
		ui.Column(c).Gap(6).Children(func() {
			accountField(c, "域名", acc.URL, "未填域名")
			a.accountServerRow(c, acc)
			a.accountRefDirRow(c, p.ID, acc.ID)
		})
		a.accountCredentialsBlock(c, acc)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: externalIcon, text: "打开域名", meaning: "在浏览器中打开账号对应的域名",
			}).Disabled(strings.TrimSpace(acc.URL) == "").Clicked() {
				a.accountCtl.OpenURL(acc.ID)
			}
			if a.iconButton(c, buttonSpec{
				icon: editIcon, action: actAccountEdit, text: "编辑", meaning: "编辑这个账号",
			}).Clicked() {
				a.accountCtl.BeginEdit(p.ID, acc.ID)
			}
			ui.Spacer(c)
			overflowMenu(c, "更多账号操作", "更多账号操作", func(m *ui.Menu) {
				if m.Item("移除引用").Chosen() {
					a.accountCtl.AskRemoveRef(p.ID, acc, ref)
				}
			})
		})
	})
}

// accountRefDirRow 构建「子目录」行：直接绑定项目引用上的字段，改动即落盘
// （与服务器页的「项目远端目录」同一做法）。
func (a *App) accountRefDirRow(c *ui.Context, projectID, accountID string) {
	ref, ok := a.store.AccountRef(projectID, accountID)
	if !ok {
		accountField(c, "子目录", "", "项目根")
		return
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "子目录").FontSize(12).TextColor(c.Theme().TextMuted).Width(accountLabelWidth).Shrink(0)
		input := ui.TextInput(c, &ref.Dir).Placeholder("如 apps/admin").
			Label("账号子目录").Font("monospace").Width(300)
		if input.Changed() {
			a.persist()
		}
		widget.FieldHint(c, "相对项目根，留空为项目根")
	})
}

// accountCredentialsBlock 构建详情里的凭据清单：每行账号、（可选）灰色备注与
// 「复制账号 / 复制密码」；没有任何凭据时显示灰字占位。
func (a *App) accountCredentialsBlock(c *ui.Context, acc domain.Account) {
	t := c.Theme()
	ui.Column(c).Gap(6).Children(func() {
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, "凭据").FontSize(12).TextColor(t.TextMuted)
			ui.Text(c, "密码保存在 macOS 钥匙串").FontSize(11).TextColor(t.TextMuted)
		})
		if len(acc.Credentials) == 0 {
			ui.Text(c, "未填账号").FontSize(13).TextColor(t.TextMuted)
			return
		}
		for i, cred := range acc.Credentials {
			name := accpkg.CredentialName(cred.Account, i)
			value, missing := accpkg.AccountValue(cred.Account, "未填账号")
			ui.Row(c).Key(cred.ID).Gap(8).AlignItems(ui.Center).Children(func() {
				text := ui.Text(c, value).Font("monospace").FontSize(13).Width(160).SingleLine()
				if missing {
					text.TextColor(t.TextMuted)
				}
				if notes := strings.TrimSpace(cred.Notes); notes != "" {
					ui.Text(c, notes).FontSize(12).TextColor(t.TextMuted).SingleLine().Width(accountNotesWidth)
				} else {
					ui.Text(c, "").Width(accountNotesWidth) // 占位：无备注的行按钮仍与其它行对齐
				}
				if a.iconButton(c, buttonSpec{
					icon: copyIcon, text: "复制账号", label: "复制账号 " + name,
					meaning: "把 " + name + " 的账号复制到剪贴板",
				}).Disabled(strings.TrimSpace(cred.Account) == "").Clicked() {
					c.WriteClipboard(cred.Account)
					a.notifySuccess("「" + acc.Name + "」" + name + "的账号已复制到剪贴板")
				}
				// 复制密码：锁定态也可点（点击后解锁），解锁后只在密码存在时可用。
				ref := cred.SecretRefName()
				if a.iconButton(c, buttonSpec{
					icon: copyIcon, text: "复制密码", label: "复制密码 " + name,
					meaning: "把 " + name + " 的密码复制到剪贴板",
				}).Disabled(!a.secretCopyable(ref)).Clicked() {
					a.copySecret(vaultOriginMain, ref, accpkg.CredentialWhat(acc.Name, cred.Account, i))
				}
			})
		}
	})
}

// accountServerRow 构建详情里的服务器行：未指定为灰字占位，已移除为危险色，
// 其余显示「名称 · 目标文本」。
func (a *App) accountServerRow(c *ui.Context, acc domain.Account) {
	if acc.ServerID == "" {
		accountField(c, "服务器", "", "未指定")
		return
	}
	srv, ok := a.store.ServerByID(acc.ServerID)
	if !ok {
		accountFieldColor(c, "服务器", "已移除的服务器", c.Theme().Danger)
		return
	}
	accountField(c, "服务器", srv.Name+" · "+remoteTargetText(srv), "")
}

// accountField 构建详情清单里的一行：标签 + 值；空值显示灰字占位（placeholder 为空则原样显示）。
func accountField(c *ui.Context, label, value, placeholder string) {
	t := c.Theme()
	color := t.Text
	if strings.TrimSpace(value) == "" {
		value, color = placeholder, t.TextMuted
	}
	accountFieldColor(c, label, value, color)
}

// accountFieldColor 构建详情清单里的一行：标签 + 指定颜色的值。
func accountFieldColor(c *ui.Context, label, value string, color ui.Color) {
	t := c.Theme()
	ui.Row(c).Gap(10).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(t.TextMuted).Width(accountLabelWidth).Shrink(0)
		ui.Text(c, value).FontSize(13).TextColor(color).SingleLine()
	})
}
