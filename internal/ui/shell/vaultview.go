// 文件：vaultview.go
// 功能：密码库的设置页动作：迁移探测、创建、自动锁定、锁定与删除。
//       页面结构在 ui/pages/vault，本文件只保留外壳侧的状态流转与持久化。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"fmt"
	"strconv"
	"strings"

	"cc.banmao.portal/portal/internal/platform/keychain"
	"cc.banmao.portal/portal/internal/service"
	"cc.banmao.portal/portal/internal/ui/vaultstate"
)

// refreshVaultMigratable 惰性统计钥匙串里可迁移的密码条数（未创建密码库时）。
// 探测只做一次并缓存；创建 / 删除密码库后重置缓存。结果回到主线程写入。
func (a *App) refreshVaultMigratable() {
	f := &a.vaultForm
	if a.vault != nil || a.vaultBroken != nil || f.MigratableOK || f.MigratableRun {
		return
	}
	k := a.keychain
	if k == nil || !k.Available() {
		f.MigratableOK = true
		return
	}
	refs := a.store.SecretRefs()
	f.MigratableRun = true
	f.MigratableSeq++
	seq := f.MigratableSeq
	count := 0
	a.asyncRun(func() error {
		for _, ref := range refs {
			if k.Has(ref) {
				count++
			}
		}
		return nil
	}, func(error) {
		if seq != a.vaultForm.MigratableSeq {
			return // 期间创建 / 删除了密码库，结果已过期
		}
		a.vaultForm.MigratableRun = false
		a.vaultForm.MigratableOK = true
		a.vaultForm.Migratable = count
		if count > 0 {
			a.invalidate()
		}
	})
}

// lockVaultNow 是设置页「立即锁定」的动作：锁定后把提示留在设置窗口。
func (a *App) lockVaultNow() {
	a.lockVault("")
	a.notifySettingsSuccess("密码库已锁定")
}

// createVault 创建密码库并迁移钥匙串里的密码：
// 逐项读取钥匙串（不存在跳过，其他错误计数）→ 原子写盘 → 切换路由 →
// 逐项删除已迁移的钥匙串项（失败只提示）。写盘失败时钥匙串原样保留。
func (a *App) createVault() {
	f := &a.vaultForm
	if f.Busy {
		return
	}
	master := f.CreateMaster
	if len([]rune(master)) < vaultMinMasterLen {
		a.notifySettingsError("主密码至少 8 个字符")
		return
	}
	if master != f.CreateConfirm {
		a.notifySettingsError("两次输入的主密码不一致")
		return
	}

	refs := a.store.SecretRefs()
	k := a.keychain
	params := a.vaultParams
	f.Busy = true

	var res service.VaultCreateResult
	a.asyncRun(func() error {
		r, err := a.svc.CreateVaultWithMigration(master, params, k, refs)
		res = r
		return err
	}, func(err error) {
		f.Busy = false
		if err != nil {
			a.notifySettingsError("创建密码库失败：" + err.Error())
			return
		}
		a.installVault(res.Vault)
		a.rememberVaultMaster(master)
		f.CreateMaster, f.CreateConfirm = "", ""
		f.Migrated = res.Migrated
		f.Migratable, f.MigratableOK, f.MigratableRun = 0, true, false
		f.MigratableSeq++ // 丢弃创建前的探测结果
		msg := fmt.Sprintf("密码库已创建，已迁移 %d 项。", res.Migrated)
		if res.ReadFailed > 0 {
			msg += fmt.Sprintf(" %d 项密码读取失败，仍保留在钥匙串。", res.ReadFailed)
		}
		if res.CleanupFailed > 0 {
			msg += fmt.Sprintf(" %d 项未能从钥匙串清理（不影响使用）。", res.CleanupFailed)
		}
		// 主体已完成；有密码留在钥匙串或没清理干净时降级为警告，提醒用户仍有残留。
		kind := toastSuccess
		if res.ReadFailed > 0 || res.CleanupFailed > 0 {
			kind = toastWarning
		}
		a.notifyInSettingsKind(kind, msg)
	})
}

// installVault 让应用改用密码库：创建 / 恢复后调用。
func (a *App) installVault(v *keychain.Vault) {
	a.vault = v
	a.vaultBroken = nil
	if a.secretRouter == nil {
		a.secretRouter = keychain.NewSecretRouter(a.keychain, v, nil)
	} else {
		a.secretRouter.UseVault(v)
	}
	a.secrets = a.secretRouter
}

// saveVaultAutoLock 解析下拉文案（如「15 分钟」）并落盘。
func (a *App) saveVaultAutoLock(value string) {
	minutes, err := strconv.Atoi(strings.TrimSuffix(value, " 分钟"))
	if err != nil || minutes <= 0 {
		return
	}
	a.store.SetVaultAutoLockMinutes(minutes)
	a.persist()
	a.notifyInSettings(fmt.Sprintf("闲置超过 %d 分钟后将自动锁定密码库", minutes))
}

// askDeleteVault 删除密码库前二次确认（默认按钮落在「取消」）。
func (a *App) askDeleteVault() {
	a.askConfirm("删除密码库",
		"确定删除密码库吗？所有密码将永久丢失，且无法恢复；项目、服务器等元数据保留。",
		"删除", func() { a.deleteVault() })
}

// deleteVault 删除密码库文件与托管项，回到钥匙串模式；元数据不动。
func (a *App) deleteVault() {
	k := a.keychain
	var cleanupErr error
	a.asyncRun(func() error {
		var err error
		cleanupErr, err = a.svc.DeleteVaultFile(k)
		return err
	}, func(err error) {
		if err != nil {
			a.notifySettingsError("删除密码库失败：" + err.Error())
			return
		}
		a.vault = nil
		a.vaultBroken = nil
		a.clearVaultMaster()
		if a.secretRouter != nil {
			a.secretRouter.UseVault(nil)
			a.secrets = a.secretRouter
		} else {
			a.secrets = a.keychain
		}
		a.store.SetVaultKeychainCustody(false)
		a.persist()
		a.vaultForm = vaultstate.FormState{}
		a.vaultUI = vaultstate.UIState{}
		msg := "密码库已删除，已回到系统钥匙串模式。"
		if cleanupErr != nil {
			msg += "（清理钥匙串托管项失败：" + cleanupErr.Error() + "）"
		}
		a.notifySettingsSuccess(msg)
	})
}
