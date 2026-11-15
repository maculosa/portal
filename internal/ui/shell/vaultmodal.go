// 文件：vaultmodal.go
// 功能：密码库解锁动作：提交 / 钥匙串解锁 / 完成与取消；弹层视图在 ui/pages/vault。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"errors"

	"cc.banmao.portal/portal/internal/platform/keychain"
	"cc.banmao.portal/portal/internal/ui/vaultstate"
)

// vaultUnlockOpenFor 报告解锁弹层是否正挂在 origin 窗口上。
func (a *App) vaultUnlockOpenFor(origin string) bool {
	return a.vaultUI.UnlockOpen && a.vaultUI.Origin == origin
}

// vaultKeychainMasterAvailable 报告是否能用钥匙串里托管的主密码一键解锁。
func (a *App) vaultKeychainMasterAvailable() bool {
	k := a.keychain
	return k != nil && k.Available() && k.Has(keychain.VaultMasterRef)
}

// submitVaultUnlock 在后台用输入的主密码解锁；成功后关闭弹层并执行一次待办。
func (a *App) submitVaultUnlock() {
	v := a.vault
	if v == nil || a.vaultUI.Busy {
		return
	}
	master := a.vaultUI.Draft
	if master == "" {
		a.vaultUI.Err = "请输入主密码"
		return
	}
	a.vaultUI.Busy = true
	a.vaultUI.Err = ""
	a.asyncRun(func() error { return v.Unlock(master) }, func(err error) {
		if err != nil {
			a.vaultUI.Busy = false
			a.vaultUI.Err = vaultErrText(err)
			a.vaultUI.Draft = "" // 清空输入，允许重试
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
	if v == nil || a.vaultUI.Busy || k == nil || !k.Available() {
		return
	}
	a.vaultUI.Busy = true
	a.vaultUI.Err = ""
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
			a.vaultUI.Busy = false
			if errors.Is(err, keychain.ErrNoSecret) {
				a.vaultUI.Err = "钥匙串里没有主密码，请输入解锁"
			} else {
				a.vaultUI.Err = vaultErrText(err)
			}
			a.vaultUI.Draft = ""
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
	origin := a.vaultUI.Origin
	pending := a.vaultUI.Pending
	a.vaultUI = vaultstate.UIState{}
	a.vaultForm.OldMaster = "" // 改密草稿里的旧密码不再需要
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
	if !a.vaultUI.UnlockOpen {
		return
	}
	a.vaultUI = vaultstate.UIState{}
	a.invalidate()
}
