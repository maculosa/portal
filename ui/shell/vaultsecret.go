// 文件：vaultsecret.go
// 功能：保险库主密码轮换与密码托管。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"errors"

	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
)

// vaultRekeyForm 构建改密表单：锁定时要求旧主密码，解锁时只需新密码。
func (a *App) vaultRekeyForm(c *ui.Context) {
	t := c.Theme()
	f := &a.vaultForm
	locked := a.vault.Locked()
	ui.Column(c).Gap(10).Children(func() {
		if locked {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "当前密码").Width(vaultLabelWidth).Shrink(0)
				ui.TextInput(c, &f.oldMaster).Password().
					Placeholder("输入当前主密码").Label("当前主密码").Width(220)
			})
		}
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "新密码").Width(vaultLabelWidth).Shrink(0)
			ui.TextInput(c, &f.newMaster).Password().
				Placeholder("至少 8 个字符").Label("新主密码").Width(220)
		})
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "确认新密码").Width(vaultLabelWidth).Shrink(0)
			ui.TextInput(c, &f.newConfirm).Password().
				Placeholder("再输入一次").Label("确认新主密码").Width(220)
		})
		ui.Row(c).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: keyIcon, text: "修改主密码", meaning: "用旧主密码换一个新的主密码",
			}).Disabled(f.busy).Clicked() {
				a.rekeyVault()
			}
			ui.Spacer(c)
		})
		ui.Text(c, "修改后，用旧主密码加密的云端备份仍需旧主密码才能打开。").
			FontSize(12).TextColor(t.TextMuted)
	})
}

// rekeyVault 修改主密码：锁定时先用旧主密码解锁；成功后同步钥匙串托管项，
// 同步失败则删除托管项并关闭开关，避免钥匙串里留着打不开新库的旧密码。
func (a *App) rekeyVault() {
	f := &a.vaultForm
	if a.vault == nil || f.busy {
		return
	}
	if len([]rune(f.newMaster)) < vaultMinMasterLen {
		a.notifySettingsError("新主密码至少 8 个字符")
		return
	}
	if f.newMaster != f.newConfirm {
		a.notifySettingsError("两次输入的新主密码不一致")
		return
	}
	locked := a.vault.Locked()
	if locked && f.oldMaster == "" {
		a.notifySettingsError("请输入当前主密码")
		return
	}

	v := a.vault
	old, next := f.oldMaster, f.newMaster
	k := a.keychain
	updateCustody := a.store.Settings().VaultKeychainCustody
	f.busy = true
	var custodyFailed bool
	a.asyncRun(func() error {
		if locked {
			if err := v.Unlock(old); err != nil {
				return err
			}
		}
		if err := v.Rekey(next); err != nil {
			return err
		}
		if updateCustody && k != nil && k.Available() {
			if err := k.Set(platform.VaultMasterRef, next); err != nil {
				_ = k.Delete(platform.VaultMasterRef)
				custodyFailed = true
			}
		}
		return nil
	}, func(err error) {
		f.busy = false
		if err != nil {
			if errors.Is(err, platform.ErrVaultAuth) {
				a.notifySettingsError("当前主密码不正确")
				return
			}
			a.notifySettingsError("修改主密码失败：" + vaultErrText(err))
			return
		}
		a.rememberVaultMaster(next)
		f.oldMaster, f.newMaster, f.newConfirm = "", "", ""
		if custodyFailed {
			a.store.SetVaultKeychainCustody(false)
			a.persist()
			a.notifySettingsWarn("主密码已修改，但更新钥匙串托管失败，已关闭托管。")
			return
		}
		a.notifySettingsWarn("主密码已修改；旧云端备份仍需旧主密码才能打开。")
	})
}

// vaultCustodyRow 构建「主密码交给系统钥匙串保管」复选框与说明。
func (a *App) vaultCustodyRow(c *ui.Context) {
	t := c.Theme()
	on := a.store.Settings().VaultKeychainCustody
	available := a.keychain != nil && a.keychain.Available()
	unlocked := a.vault != nil && !a.vault.Locked()

	box := ui.Checkbox(c, &on, "主密码交给系统钥匙串保管").
		Label("主密码交给系统钥匙串保管")
	if !unlocked || !available {
		box.Disabled(true)
	}
	if box.Changed() {
		a.setVaultCustody(on)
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
	ui.Text(c, hint).FontSize(12).TextColor(t.TextMuted)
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
		a.asyncRun(func() error { return k.Set(platform.VaultMasterRef, master) }, func(err error) {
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
	a.asyncRun(func() error { return k.Delete(platform.VaultMasterRef) }, func(err error) {
		if err != nil {
			a.notifySettingsWarn("已关闭钥匙串托管，但清理钥匙串失败：" + err.Error())
			return
		}
		a.notifySettingsSuccess("已关闭钥匙串托管。")
	})
}
