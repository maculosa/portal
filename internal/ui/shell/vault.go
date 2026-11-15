package shell

import (
	"errors"
	"fmt"
	"time"

	"cc.banmao.portal/portal/internal/platform/keychain"
	"cc.banmao.portal/portal/internal/ui/vaultstate"
)

// 密码库的常量与状态类型定义在 ui/vaultstate；这里保留短名，既有调用点不变。
const (
	vaultFileName       = vaultstate.FileName
	vaultIdleCheck      = vaultstate.IdleCheck
	vaultOriginMain     = vaultstate.OriginMain
	vaultOriginSettings = vaultstate.OriginSettings
	vaultMinMasterLen   = vaultstate.MinMasterLen
	vaultLabelWidth     = vaultstate.LabelWidth
)

// vaultErrText 把密码库错误映射为界面文案；不拼接任何密码内容。
func vaultErrText(err error) string { return vaultstate.ErrText(err) }

// vaultLocked 报告密码库是否已创建且处于锁定态。
func (a *App) vaultLocked() bool {
	return a.vault != nil && a.vault.Locked()
}

// withUnlocked 是敏感操作的统一门禁：未创建密码库时按旧行为直接执行（钥匙串），
// 已解锁时直接执行；锁定态先弹出解锁弹层，成功后执行一次 run。
func (a *App) withUnlocked(origin, what string, run func()) {
	if !a.vaultLocked() {
		run()
		return
	}
	a.vaultUI = vaultstate.UIState{
		UnlockOpen: true,
		Origin:     origin,
		What:       what,
		Pending:    run,
	}
	a.invalidate()
}

// secretCopyable 报告某项密码的复制 / 清除动作是否应显示：
// 密码功能可用，且（未创建密码库 / 锁定态 / 条目存在）。锁定态先可点，解锁后再判断。
func (a *App) secretCopyable(ref string) bool {
	if ref == "" || !a.secrets.Available() {
		return false
	}
	if a.vault == nil {
		return a.secrets.Has(ref) // 钥匙串模式：沿用旧行为，只有已保存才显示按钮
	}
	return a.vault.Locked() || a.secrets.Has(ref)
}

// rememberVaultMaster 在解锁期间记住主密码：开启托管、轮换后同步钥匙串都要用它。
// 旧值先清零再覆盖。
func (a *App) rememberVaultMaster(master string) {
	a.clearVaultMaster()
	a.vaultMaster = []byte(master)
}

// clearVaultMaster 清零并丢弃内存里的主密码。
func (a *App) clearVaultMaster() {
	clear(a.vaultMaster)
	a.vaultMaster = nil
}

// openVaultAtStartup 打开数据目录里的密码库并接好钥匙串 / 密码库路由：
// 文件不存在时沿用钥匙串；存在但损坏或不可读时进入 broken 路由，绝不回退钥匙串。
func (a *App) openVaultAtStartup() {
	v, err := a.svc.OpenVault()
	switch {
	case err == nil:
		a.vault = v
	case errors.Is(err, keychain.ErrVaultNotExist):
		return // 未创建密码库：旧行为（直接用钥匙串）
	default:
		a.vaultBroken = err
	}
	a.secretRouter = keychain.NewSecretRouter(a.keychain, a.vault, a.vaultBroken)
	a.secrets = a.secretRouter
	if a.vault != nil {
		a.autoUnlockFromKeychain()
	}
}

// autoUnlockFromKeychain 在开启「主密码交给钥匙串保管」时，用钥匙串里的主密码
// 后台解锁；失败只提示手动解锁，不改变锁定态。
func (a *App) autoUnlockFromKeychain() {
	if !a.store.Settings().VaultKeychainCustody {
		return
	}
	k := a.keychain
	if k == nil || !k.Available() || !k.Has(keychain.VaultMasterRef) {
		return
	}
	var master string
	a.asyncRun(func() error {
		got, err := k.Get(keychain.VaultMasterRef)
		if err != nil {
			return err
		}
		master = got
		return a.vault.Unlock(master)
	}, func(err error) {
		if err != nil {
			a.notifyError("密码库自动解锁失败，请在设置 → 密码库中手动解锁")
			return
		}
		a.rememberVaultMaster(master)
		a.invalidate()
	})
}

// StartVaultAutoLock 启动闲置检查循环；重复调用无副作用。
// 未创建密码库时循环照常运行，创建后无需重启。
func (a *App) StartVaultAutoLock() {
	if a.vaultStop != nil {
		return
	}
	stop := make(chan struct{})
	a.vaultStop = stop
	go func() {
		ticker := time.NewTicker(vaultIdleCheck)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case now := <-ticker.C:
				a.postMain(func() { a.checkVaultIdle(now) })
			}
		}
	}()
}

// stopVaultAutoLock 停止闲置检查循环；未启动时是空操作。
func (a *App) stopVaultAutoLock() {
	if a.vaultStop == nil {
		return
	}
	close(a.vaultStop)
	a.vaultStop = nil
}

// vaultAutoLockMinutes 返回生效的自动锁定时长（分钟）：设置为 0 时用默认 5 分钟。
func (a *App) vaultAutoLockMinutes() int {
	return a.svc.AutoLockMinutes()
}

// checkVaultIdle 在 now 时刻检查闲置时长；锁定态或未创建密码库时无事可做。
func (a *App) checkVaultIdle(now time.Time) {
	v := a.vault
	if v == nil || v.Locked() {
		return
	}
	last := v.LastUse()
	if last.IsZero() {
		return
	}
	minutes := a.vaultAutoLockMinutes()
	if now.Sub(last) < time.Duration(minutes)*time.Minute {
		return
	}
	a.lockVault(fmt.Sprintf("闲置超过 %d 分钟", minutes))
}

// lockVault 锁定密码库并做清理：清掉本次复制的剪贴板内容、关闭解锁弹层、丢弃草稿。
// reason 非空时给出提示（如闲置锁定）。
func (a *App) lockVault(reason string) {
	if a.vault != nil {
		a.vault.Lock()
	}
	a.clearVaultMaster()
	a.vaultForm.CreateMaster, a.vaultForm.CreateConfirm = "", ""
	a.vaultForm.OldMaster, a.vaultForm.NewMaster, a.vaultForm.NewConfirm = "", "", ""
	if a.clip != nil {
		a.clip.clearNow()
	}
	a.vaultUI = vaultstate.UIState{}
	if reason != "" {
		a.notify("密码库已锁定（" + reason + "）")
	}
}
