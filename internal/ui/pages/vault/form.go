// 文件：form.go
// 功能：密码库的创建表单、改密表单与钥匙串托管开关。
// 作者：Portal
// 日期：2026-11-15

package vault

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/vaultstate"
)

// createForm 构建创建表单：主密码、确认、创建按钮。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现。
func createForm(c *ui.Context, h Host) {
	t := c.Theme()
	f := h.VaultForm()
	ui.Column(c).Gap(design.SpaceMD).Children(func() {
		ui.Row(c).Gap(design.SpaceMD).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "主密码").Width(vaultstate.LabelWidth).Shrink(0)
			ui.TextInput(c, &f.CreateMaster).Password().
				Placeholder("至少 8 个字符").Label("密码库主密码").Width(220)
		})
		ui.Row(c).Gap(design.SpaceMD).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "确认密码").Width(vaultstate.LabelWidth).Shrink(0)
			ui.TextInput(c, &f.CreateConfirm).Password().
				Placeholder("再输入一次").Label("确认主密码").Width(220)
		})
		ui.Row(c).Children(func() {
			label := "创建密码库"
			if f.Busy {
				label = "正在创建…"
			}
			if h.VaultButton(c, Button{
				Icon: keyIcon, Text: label, Label: "创建密码库", Meaning: "用输入的主密码创建密码库",
			}).Disabled(f.Busy).Clicked() {
				h.VaultCreate()
			}
			ui.Spacer(c)
		})
		ui.Text(c, "主密码只在本机使用，忘记后无法找回；建议至少 12 个字符。").
			FontSize(design.FontSmall).TextColor(t.TextMuted)
	})
}

// rekeyForm 构建改密表单：锁定时要求旧主密码，解锁时只需新密码。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现。
func rekeyForm(c *ui.Context, h Host) {
	t := c.Theme()
	f := h.VaultForm()
	locked := h.VaultStatus().Locked
	ui.Column(c).Gap(design.SpaceMD).Children(func() {
		if locked {
			ui.Row(c).Gap(design.SpaceMD).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "当前密码").Width(vaultstate.LabelWidth).Shrink(0)
				ui.TextInput(c, &f.OldMaster).Password().
					Placeholder("输入当前主密码").Label("当前主密码").Width(220)
			})
		}
		ui.Row(c).Gap(design.SpaceMD).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "新密码").Width(vaultstate.LabelWidth).Shrink(0)
			ui.TextInput(c, &f.NewMaster).Password().
				Placeholder("至少 8 个字符").Label("新主密码").Width(220)
		})
		ui.Row(c).Gap(design.SpaceMD).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "确认新密码").Width(vaultstate.LabelWidth).Shrink(0)
			ui.TextInput(c, &f.NewConfirm).Password().
				Placeholder("再输入一次").Label("确认新主密码").Width(220)
		})
		ui.Row(c).Children(func() {
			if h.VaultButton(c, Button{
				Icon: keyIcon, Text: "修改主密码", Meaning: "用旧主密码换一个新的主密码",
			}).Disabled(f.Busy).Clicked() {
				h.VaultRekey()
			}
			ui.Spacer(c)
		})
		ui.Text(c, "修改后，用旧主密码加密的云端备份仍需旧主密码才能打开。").
			FontSize(design.FontSmall).TextColor(t.TextMuted)
	})
}

// custodyRow 构建「主密码交给系统钥匙串保管」复选框与说明。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现。
func custodyRow(c *ui.Context, h Host) {
	t := c.Theme()
	st := h.VaultStatus()
	on := st.CustodyOn
	unlocked := st.Created && !st.Locked
	available := st.CustodyAvailable

	box := ui.Checkbox(c, &on, "主密码交给系统钥匙串保管").
		Label("主密码交给系统钥匙串保管")
	if !unlocked || !available {
		box.Disabled(true)
	}
	if box.Changed() {
		h.VaultSetCustody(on)
	}

	var hint string
	switch {
	case !unlocked:
		hint = "解锁后才能把主密码交给系统钥匙串保管。"
	case !available:
		hint = "当前平台不支持系统钥匙串。"
	case on:
		hint = "已开启：启动时自动从钥匙串解锁，安全性取决于系统登录与钥匙串。"
	default:
		hint = "开启后启动时自动解锁，本机无需输入主密码。"
	}
	ui.Text(c, hint).FontSize(design.FontSmall).TextColor(t.TextMuted)
}
