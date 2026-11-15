// 文件：detail.go
// 功能：账号详情的公共展示：定义式字段、服务器行与凭据清单。
// 作者：Portal
// 日期：2026-11-15

package accounts

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/keychain"
	"cc.banmao.portal/portal/internal/ui/accountstate"
	"cc.banmao.portal/portal/internal/ui/serverstate"
)

// accountLabelWidth 是详情清单里标签列的宽度（DIP）。
const accountLabelWidth = 64

// accountNotesWidth 是详情里凭据备注列的宽度（DIP）：固定宽度让各行的动作按钮纵向对齐，
// 又要让整行（账号 + 备注 + 两个复制按钮）在窄的详情面板里放得下。
const accountNotesWidth = 180

// field 构建详情清单里的一行：标签 + 值；空值显示灰字占位（placeholder 为空则原样显示）。
func field(c *ui.Context, label, value, placeholder string) {
	t := c.Theme()
	color := t.Text
	if strings.TrimSpace(value) == "" {
		value, color = placeholder, t.TextMuted
	}
	fieldColor(c, label, value, color)
}

// fieldColor 构建详情清单里的一行：标签 + 指定颜色的值。
func fieldColor(c *ui.Context, label, value string, color ui.Color) {
	t := c.Theme()
	ui.Row(c).Gap(10).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(t.TextMuted).Width(accountLabelWidth).Shrink(0)
		ui.Text(c, value).FontSize(13).TextColor(color).SingleLine()
	})
}

// serverRow 构建详情里的服务器行：未指定为灰字占位，已移除为危险色，
// 其余显示「名称 · 目标文本」。
func serverRow(c *ui.Context, h Host, acc domain.Account) {
	if acc.ServerID == "" {
		field(c, "服务器", "", "未指定")
		return
	}
	srv, ok := h.ServerByID(acc.ServerID)
	if !ok {
		fieldColor(c, "服务器", "已移除的服务器", c.Theme().Danger)
		return
	}
	field(c, "服务器", srv.Name+" · "+serverstate.TargetText(srv), "")
}

// credentialsBlock 构建详情里的凭据清单：每行账号、（可选）灰色备注与
// 「复制账号 / 复制密码」；没有任何凭据时显示灰字占位。
func credentialsBlock(c *ui.Context, h Host, acc domain.Account) {
	t := c.Theme()
	ui.Column(c).Gap(6).Children(func() {
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, "凭据").FontSize(12).TextColor(t.TextMuted)
			ui.Text(c, "密码保存在"+keychain.StoreName()).FontSize(11).TextColor(t.TextMuted)
		})
		if len(acc.Credentials) == 0 {
			ui.Text(c, "未填账号").FontSize(13).TextColor(t.TextMuted)
			return
		}
		for i, cred := range acc.Credentials {
			name := accountstate.CredentialName(cred.Account, i)
			value, missing := accountstate.AccountValue(cred.Account, "未填账号")
			ui.Row(c).Key(cred.ID).Gap(8).AlignItems(ui.Center).Children(func() {
				text := ui.Text(c, value).Font("monospace").FontSize(13).Width(160).SingleLine()
				if missing {
					text.TextColor(t.TextMuted)
				}
				if notes := strings.TrimSpace(cred.Notes); notes != "" {
					ui.Text(c, notes).FontSize(12).TextColor(t.TextMuted).SingleLine().
						Width(accountNotesWidth)
				} else {
					ui.Text(c, "").Width(accountNotesWidth) // 占位：无备注的行按钮仍与其它行对齐
				}
				if h.AccountButton(c, Button{
					Icon: copyIcon, Text: "复制账号", Label: "复制账号 " + name,
					Meaning: "把 " + name + " 的账号复制到剪贴板",
				}).Disabled(strings.TrimSpace(cred.Account) == "").Clicked() {
					c.WriteClipboard(cred.Account)
					h.NotifySuccess("「" + acc.Name + "」" + name + "的账号已复制到剪贴板")
				}
				// 复制密码：锁定态也可点（点击后解锁），解锁后只在密码存在时可用。
				ref := cred.SecretRefName()
				if h.AccountButton(c, Button{
					Icon: copyIcon, Text: "复制密码", Label: "复制密码 " + name,
					Meaning: "把 " + name + " 的密码复制到剪贴板",
				}).Disabled(!h.SecretCopyable(ref)).Clicked() {
					h.CopySecret(ref, accountstate.CredentialWhat(acc.Name, cred.Account, i))
				}
				// 打开并登录：只在设置开启自动填充时出现；没有账号也没有密码时禁用。
				if h.AutoFillAllowed() {
					if h.AccountButton(c, Button{
						Icon: externalIcon, Text: "登录", Label: "打开并登录 " + name,
						Meaning: "在应用内打开域名，并填入这条凭据的账号与密码（不自动提交）",
					}).Disabled(strings.TrimSpace(cred.Account) == "" && !h.SecretCopyable(ref)).Clicked() {
						h.OpenAccountLogin(acc.ID, cred.ID)
					}
				}
			})
		}
	})
}
