// 文件：modal.go
// 功能：密码库解锁弹层：标题、待办说明、密码输入、错误行与三个动作。
// 作者：Portal
// 日期：2026-11-15

package vault

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
)

// UnlockModal 在发起动作的窗口渲染解锁弹层：标题、待办说明、密码输入、
// 错误行与「取消 / 用钥匙串解锁 / 解锁」三个动作。回车提交，Esc 或点击外部取消。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现；
//   - origin：弹层应挂在哪个窗口（main / settings）。
func UnlockModal(c *ui.Context, h Host, origin string) {
	u := h.VaultUI()
	if !u.UnlockOpen || u.Origin != origin {
		return
	}
	t := c.Theme()
	open := true
	var submit, cancel, keychain bool
	ui.Modal(c, &open, func() {
		ui.Text(c, "解锁密码库").FontSize(design.FontHeading).Bold()
		if u.What != "" {
			ui.Text(c, "解锁后才能"+u.What+"。").FontSize(design.FontSmall).TextColor(t.TextMuted)
		}
		input := ui.TextInput(c, &u.Draft).Password().
			Placeholder("输入主密码").Label("解锁密码").Width(300).AutoFocus()
		if input.Submitted() {
			submit = true
		}
		switch {
		case u.Err != "":
			ui.Text(c, u.Err).FontSize(design.FontSmall).TextColor(t.Danger)
		case u.Busy:
			ui.Text(c, "正在解锁…").FontSize(design.FontSmall).TextColor(t.TextMuted)
		}
		ui.Row(c).Gap(design.SpaceSM).Justify(ui.End).Children(func() {
			if h.VaultButton(c, Button{
				Icon: closeIcon, Text: "取消", Meaning: "关闭解锁窗口",
			}).Clicked() {
				cancel = true
			}
			if h.VaultKeychainMasterAvailable() {
				if h.VaultButton(c, Button{
					Icon: keyIcon, Text: "用钥匙串解锁", Meaning: "用系统钥匙串里保存的主密码解锁",
				}).Disabled(u.Busy).Clicked() {
					keychain = true
				}
			}
			if h.VaultButton(c, Button{
				Icon: lockOpenIcon, Text: "解锁", Meaning: "用输入的主密码解锁密码库", Primary: true,
			}).Disabled(u.Busy).Clicked() {
				submit = true
			}
		})
	})
	switch {
	case cancel || !open:
		h.VaultCancelUnlock()
	case keychain:
		h.VaultUnlockFromKeychain()
	case submit:
		h.VaultSubmitUnlock()
	}
}
