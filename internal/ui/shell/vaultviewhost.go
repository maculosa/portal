// 文件：vaultviewhost.go
// 功能：把 App 的密码库能力适配成视图包需要的宿主接口（vault.Host），
//       并保留设置页小节与解锁弹层的入口方法。
//       视图包只依赖接口，因此 ui/pages/vault 不会反向引用外壳。
// 作者：Portal
// 日期：2026-11-15

package shell

import (
	"github.com/egoist/mygo/ui"

	vaultpage "cc.banmao.portal/portal/internal/ui/pages/vault"
	"cc.banmao.portal/portal/internal/ui/vaultstate"
)

// 编译期断言：App 实现了密码库视图的宿主接口。
var _ vaultpage.Host = (*App)(nil)

// vaultUnlockModal 在发起动作的窗口渲染解锁弹层。
//
// 参数：
//   - c：界面上下文；
//   - origin：弹层挂载的窗口（main / settings）。
func (a *App) vaultUnlockModal(c *ui.Context, origin string) {
	vaultpage.UnlockModal(c, a, origin)
}

// VaultUI 返回解锁弹层的会话状态。
//
// 返回：应用持有的弹层状态。
func (a *App) VaultUI() *vaultstate.UIState { return &a.vaultUI }

// VaultForm 返回设置页表单的会话状态。
//
// 返回：应用持有的表单状态。
func (a *App) VaultForm() *vaultstate.FormState { return &a.vaultForm }

// VaultStatus 返回密码库状态的只读快照。
//
// 返回：状态快照。
func (a *App) VaultStatus() vaultpage.Status {
	st := vaultpage.Status{
		Broken:           a.vaultBroken != nil,
		Created:          a.vault != nil,
		AutoLockMinutes:  a.vaultAutoLockMinutes(),
		CustodyOn:        a.store.Settings().VaultKeychainCustody,
		CustodyAvailable: a.keychain != nil && a.keychain.Available(),
		Migratable:       a.vaultForm.Migratable,
		Migrated:         a.vaultForm.Migrated,
	}
	if a.vault != nil {
		st.Locked = a.vault.Locked()
		st.LastUse = a.vault.LastUse()
	}
	return st
}

// VaultButton 构建密码库视图上的「图标 + 文字」按钮。
//
// 参数：
//   - c：界面上下文；
//   - b：按钮描述。
//
// 返回：可链式判断点击的按钮。
func (a *App) VaultButton(c *ui.Context, b vaultpage.Button) *ui.Element {
	return a.iconButton(c, buttonSpec{
		icon: b.Icon, action: b.Action, text: b.Text,
		label: b.Label, meaning: b.Meaning, primary: b.Primary,
	})
}

// VaultOverflowMenu 构建密码库视图上的「⋯」溢出菜单按钮。
//
// 参数：
//   - c：界面上下文；
//   - label：无障碍名；
//   - tooltip：悬浮提示；
//   - build：向菜单里添加条目。
func (a *App) VaultOverflowMenu(c *ui.Context, label, tooltip string, build func(m *ui.Menu)) {
	overflowMenu(c, label, tooltip, build)
}

// VaultRefreshMigratable 惰性探测钥匙串里可迁移的条数。
func (a *App) VaultRefreshMigratable() { a.refreshVaultMigratable() }

// VaultRequestUnlock 在锁定态打开解锁弹层；未锁定或未创建时立即执行 todo。
//
// 参数：
//   - origin：弹层挂载的窗口；
//   - what：待办说明。
func (a *App) VaultRequestUnlock(origin, what string) { a.withUnlocked(origin, what, nil) }

// VaultLockNow 立即锁定密码库。
func (a *App) VaultLockNow() { a.lockVaultNow() }

// VaultCreate 用表单里的主密码创建密码库。
func (a *App) VaultCreate() { a.createVault() }

// VaultRekey 修改主密码。
func (a *App) VaultRekey() { a.rekeyVault() }

// VaultSetCustody 开启 / 关闭钥匙串托管。
//
// 参数：
//   - on：是否开启托管。
func (a *App) VaultSetCustody(on bool) { a.setVaultCustody(on) }

// VaultSaveAutoLock 保存闲置自动锁定时长。
//
// 参数：
//   - value：下拉文案，如「15 分钟」。
func (a *App) VaultSaveAutoLock(value string) { a.saveVaultAutoLock(value) }

// VaultAskDelete 删除密码库前二次确认。
func (a *App) VaultAskDelete() { a.askDeleteVault() }

// VaultSubmitUnlock 提交解锁弹层里的主密码。
func (a *App) VaultSubmitUnlock() { a.submitVaultUnlock() }

// VaultCancelUnlock 关闭解锁弹层并丢弃待办。
func (a *App) VaultCancelUnlock() { a.cancelVaultUnlock() }

// VaultUnlockFromKeychain 用钥匙串里托管的主密码解锁。
func (a *App) VaultUnlockFromKeychain() { a.unlockVaultFromKeychain() }

// VaultKeychainMasterAvailable 报告能否用钥匙串一键解锁。
//
// 返回：钥匙串里有托管主密码时为 true。
func (a *App) VaultKeychainMasterAvailable() bool { return a.vaultKeychainMasterAvailable() }
