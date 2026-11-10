package shell

import (
	"errors"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/keychain"
)

// vaultUnlockModal 在发起动作的窗口渲染解锁弹层：标题、待办说明、密码输入、
// 错误行与「取消 / 用钥匙串解锁 / 解锁」三个动作。回车提交，Esc 或点击外部取消。
func (a *App) vaultUnlockModal(c *ui.Context, origin string) {
	u := &a.vaultUI
	if !u.unlockOpen || u.origin != origin {
		return
	}
	t := c.Theme()
	open := true
	var submit, cancel, keychain bool
	ui.Modal(c, &open, func() {
		ui.Text(c, "解锁密码库").FontSize(16).Bold()
		if u.what != "" {
			ui.Text(c, "解锁后才能"+u.what+"。").FontSize(12).TextColor(t.TextMuted)
		}
		input := ui.TextInput(c, &u.draft).Password().
			Placeholder("输入主密码").Label("解锁密码").Width(300).AutoFocus()
		if input.Submitted() {
			submit = true
		}
		switch {
		case u.err != "":
			ui.Text(c, u.err).FontSize(12).TextColor(t.Danger)
		case u.busy:
			ui.Text(c, "正在解锁…").FontSize(12).TextColor(t.TextMuted)
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: closeIcon, text: "取消", meaning: "关闭解锁窗口",
			}).Clicked() {
				cancel = true
			}
			if a.vaultKeychainMasterAvailable() {
				if a.iconButton(c, buttonSpec{
					icon: keyIcon, text: "用钥匙串解锁", meaning: "用系统钥匙串里保存的主密码解锁",
				}).Disabled(u.busy).Clicked() {
					keychain = true
				}
			}
			if a.iconButton(c, buttonSpec{
				icon: lockOpenIcon, text: "解锁", meaning: "用输入的主密码解锁密码库", primary: true,
			}).Disabled(u.busy).Clicked() {
				submit = true
			}
		})
	})
	switch {
	case cancel || !open:
		a.cancelVaultUnlock()
	case keychain:
		a.unlockVaultFromKeychain()
	case submit:
		a.submitVaultUnlock()
	}
}

// vaultUnlockOpenFor 报告解锁弹层是否正挂在 origin 窗口上。
func (a *App) vaultUnlockOpenFor(origin string) bool {
	return a.vaultUI.unlockOpen && a.vaultUI.origin == origin
}

// vaultKeychainMasterAvailable 报告是否能用钥匙串里托管的主密码一键解锁。
func (a *App) vaultKeychainMasterAvailable() bool {
	k := a.keychain
	return k != nil && k.Available() && k.Has(keychain.VaultMasterRef)
}

// submitVaultUnlock 在后台用输入的主密码解锁；成功后关闭弹层并执行一次待办。
func (a *App) submitVaultUnlock() {
	v := a.vault
	if v == nil || a.vaultUI.busy {
		return
	}
	master := a.vaultUI.draft
	if master == "" {
		a.vaultUI.err = "请输入主密码"
		return
	}
	a.vaultUI.busy = true
	a.vaultUI.err = ""
	a.asyncRun(func() error { return v.Unlock(master) }, func(err error) {
		if err != nil {
			a.vaultUI.busy = false
			a.vaultUI.err = vaultErrText(err)
			a.vaultUI.draft = "" // 清空输入，允许重试
			a.invalidate()
			return
		}
		a.completeVaultUnlock(master)
	})
}

// unlockVaultFromKeychain 用钥匙串里托管的主密码解锁（托管开关之外也允许：
// 有主密码项就说明用户曾把主密码交给钥匙串）。
func (a *App) unlockVaultFromKeychain() {
	v := a.vault
	k := a.keychain
	if v == nil || a.vaultUI.busy || k == nil || !k.Available() {
		return
	}
	a.vaultUI.busy = true
	a.vaultUI.err = ""
	var master string
	a.asyncRun(func() error {
		got, err := k.Get(keychain.VaultMasterRef)
		if err != nil {
			return err
		}
		master = got
		return v.Unlock(master)
	}, func(err error) {
		if err != nil {
			a.vaultUI.busy = false
			if errors.Is(err, keychain.ErrNoSecret) {
				a.vaultUI.err = "钥匙串里没有主密码，请输入解锁"
			} else {
				a.vaultUI.err = vaultErrText(err)
			}
			a.vaultUI.draft = ""
			a.invalidate()
			return
		}
		a.completeVaultUnlock(master)
	})
}

// completeVaultUnlock 是解锁成功的统一收尾：记住主密码、关闭弹层、
// 在发起窗口提示，并按原样执行一次待办（复制 / 保存 / 导出 / 备份等）。
func (a *App) completeVaultUnlock(master string) {
	a.rememberVaultMaster(master)
	origin := a.vaultUI.origin
	pending := a.vaultUI.pending
	a.vaultUI = vaultUIState{}
	a.vaultForm.oldMaster = "" // 改密草稿里的旧密码不再需要
	if origin == vaultOriginSettings {
		a.notifySettingsSuccess("密码库已解锁")
	} else {
		a.notifySuccess("密码库已解锁")
	}
	a.invalidate()
	if pending != nil {
		pending()
	}
}

// cancelVaultUnlock 取消解锁：丢弃草稿、错误与待办，不改变锁定态。
func (a *App) cancelVaultUnlock() {
	if !a.vaultUI.unlockOpen {
		return
	}
	a.vaultUI = vaultUIState{}
	a.invalidate()
}
