// 文件：vaultsecret.go
// 功能：密码库主密码轮换与钥匙串托管的动作；表单在 ui/pages/vault。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"errors"

	"cc.banmao.portal/portal/internal/platform/keychain"
)

// rekeyVault 修改主密码：锁定时先用旧主密码解锁；成功后同步钥匙串托管项，
// 同步失败则删除托管项并关闭开关，避免钥匙串里留着打不开新库的旧密码。
func (a *App) rekeyVault() {
	f := &a.vaultForm
	if a.vault == nil || f.Busy {
		return
	}
	if len([]rune(f.NewMaster)) < vaultMinMasterLen {
		a.notifySettingsError("新主密码至少 8 个字符")
		return
	}
	if f.NewMaster != f.NewConfirm {
		a.notifySettingsError("两次输入的新主密码不一致")
		return
	}
	locked := a.vault.Locked()
	if locked && f.OldMaster == "" {
		a.notifySettingsError("请输入当前主密码")
		return
	}

	v := a.vault
	old, next := f.OldMaster, f.NewMaster
	k := a.keychain
	updateCustody := a.store.Settings().VaultKeychainCustody
	f.Busy = true
	var custodyFailed bool
	a.asyncRun(func() error {
		var err error
		custodyFailed, err = a.svc.RekeyVault(v, old, next, locked, updateCustody, k)
		return err
	}, func(err error) {
		f.Busy = false
		if err != nil {
			if errors.Is(err, keychain.ErrVaultAuth) {
				a.notifySettingsError("当前主密码不正确")
				return
			}
			a.notifySettingsError("修改主密码失败：" + vaultErrText(err))
			return
		}
		a.rememberVaultMaster(next)
		f.OldMaster, f.NewMaster, f.NewConfirm = "", "", ""
		if custodyFailed {
			a.store.SetVaultKeychainCustody(false)
			a.persist()
			a.notifySettingsWarn("主密码已修改，但更新钥匙串托管失败，已关闭托管。")
			return
		}
		a.notifySettingsWarn("主密码已修改；旧云端备份仍需旧主密码才能打开。")
	})
}

// setVaultCustody 开启 / 关闭钥匙串托管并落盘。
// 开启要求已解锁且记住了主密码；关闭时即使清理失败也把开关置 false（不再自动解锁）。
func (a *App) setVaultCustody(on bool) {
	k := a.keychain
	if on {
		if a.vault == nil || a.vault.Locked() {
			a.notifySettingsError("先解锁密码库才能把主密码交给钥匙串保管")
			return
		}
		if k == nil || !k.Available() {
			a.notifySettingsError("当前平台不支持系统钥匙串")
			return
		}
		if len(a.vaultMaster) == 0 {
			a.notifySettingsError("请先重新解锁密码库，再开启钥匙串托管")
			return
		}
		master := string(a.vaultMaster)
		a.asyncRun(func() error { return k.Set(keychain.VaultMasterRef, master) }, func(err error) {
			if err != nil {
				a.notifySettingsError("写入钥匙串失败：" + err.Error())
				return
			}
			a.store.SetVaultKeychainCustody(true)
			a.persist()
			a.notifySettingsSuccess("已交给系统钥匙串保管：启动时将自动解锁。")
		})
		return
	}

	a.store.SetVaultKeychainCustody(false)
	a.persist()
	if k == nil || !k.Available() {
		a.notifySettingsSuccess("已关闭钥匙串托管。")
		return
	}
	a.asyncRun(func() error { return k.Delete(keychain.VaultMasterRef) }, func(err error) {
		if err != nil {
			a.notifySettingsWarn("已关闭钥匙串托管，但清理钥匙串失败：" + err.Error())
			return
		}
		a.notifySettingsSuccess("已关闭钥匙串托管。")
	})
}
