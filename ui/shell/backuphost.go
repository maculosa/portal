// 文件：backuphost.go
// 功能：把 App 的内部能力适配成备份模块需要的宿主接口（backup.Host）。
//       模块只依赖接口，迁移到子包后不会反向引用 shell。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"portal/internal/platform"
	"portal/internal/storage"
	backuppkg "portal/ui/shell/backup"
)

// 编译期断言：App 实现了备份模块的宿主接口。
var _ backuppkg.Host = (*App)(nil)

// Settings 返回当前设置快照。
//
// 返回：设置快照。
func (a *App) Settings() storage.Settings {
	return a.store.Settings()
}

// MarkBackupAttempt 记录一次备份尝试的时间与成败。
//
// 参数：
//   - at：尝试时间；
//   - ok：是否成功。
func (a *App) MarkBackupAttempt(at time.Time, ok bool) {
	a.store.MarkBackupAttempt(at, ok)
}

// BackupData 构建本地备份数据。
//
// 返回：备份结果（含元数据字节）与错误。
func (a *App) BackupData() (storage.BackupResult, error) {
	return a.store.Backup()
}

// RestoreStorage 用元数据覆盖本地数据；密码写回走钥匙串。
//
// 参数：
//   - meta：备份元数据字节。
//
// 返回：恢复条目统计与错误。
func (a *App) RestoreStorage(meta []byte) (storage.RestoreResult, error) {
	return a.store.Restore(meta, a.secrets.Set)
}

// Accounts 返回全部账号。
//
// 返回：账号列表。
func (a *App) Accounts() []storage.Account {
	return a.store.Accounts()
}

// Nutstore 返回坚果云 WebDAV 后端。
//
// 返回：应用持有的 NutstoreBackend。
func (a *App) Nutstore() platform.NutstoreBackend {
	return a.nutstore
}

// Secrets 返回钥匙串存储。
//
// 返回：应用持有的 SecretStore。
func (a *App) Secrets() platform.SecretStore {
	return a.secrets
}

// Vault 返回本地加密密码库。
//
// 返回：密码库指针；nil 表示未创建。
func (a *App) Vault() *platform.Vault {
	return a.vault
}

// WithSettingsVaultUnlocked 在解锁后执行 fn；锁定态先弹解锁层（挂在设置窗口）。
//
// 参数：
//   - what：解锁层里展示的动作说明；
//   - fn：解锁后要执行的函数。
func (a *App) WithSettingsVaultUnlocked(what string, fn func()) {
	a.withUnlocked(vaultOriginSettings, what, fn)
}

// VaultMaster 返回解锁期间记住的主密码。
//
// 返回：主密码文本；未解锁时为空。
func (a *App) VaultMaster() string {
	return string(a.vaultMaster)
}

// VaultFileName 返回本地密码库文件名。
//
// 返回：密码库文件名。
func (a *App) VaultFileName() string {
	return vaultFileName
}

// VaultBackupBytes 读取本地密码库文件的原始字节（已是密文）。
// 没有密码库时 ok 为假；读取失败返回错误（不把半份备份传上去）。
//
// 返回：字节、是否存在、错误。
func (a *App) VaultBackupBytes() ([]byte, bool, error) {
	data, err := os.ReadFile(filepath.Join(a.store.Dir(), vaultFileName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("读取密码库失败：%w", err)
	}
	return data, true, nil
}

// InstallRestoredVault 用备份里的密码库字节替换本地文件：
// 先另存当前库为 vault.portalvault.pre-restore.bak → 原子替换 → 重新接管。
// 本机已有密码库时用 master 解锁新库；本机还没有密码库时装为锁定态。
//
// 参数：
//   - data：备份里的密码库字节；
//   - master：备份时的主密码。
//
// 返回：替换或解锁失败时的错误。
func (a *App) InstallRestoredVault(data []byte, master string) error {
	path := filepath.Join(a.store.Dir(), vaultFileName)
	if cur, err := os.ReadFile(path); err == nil {
		if err := os.WriteFile(path+".pre-restore.bak", cur, 0o600); err != nil {
			return fmt.Errorf("另存当前密码库失败：%w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("读取当前密码库失败：%w", err)
	}
	if err := platform.ReplaceVaultFile(path, data); err != nil {
		return err
	}
	v, err := platform.OpenVault(path)
	if err != nil {
		return err
	}
	if a.vault != nil {
		if err := v.Unlock(master); err != nil {
			a.vault = v
			a.rebindVault(v)
			return err
		}
		a.rememberVaultMaster(master)
	}
	a.vault = v
	a.vaultBroken = nil
	a.rebindVault(v)
	return nil
}

// rebindVault 让密码路由指向恢复后的密码库（首次从钥匙串模式恢复时新建路由）。
//
// 参数：
//   - v：接管的密码库。
func (a *App) rebindVault(v *platform.Vault) {
	if a.secretRouter != nil {
		a.secretRouter.UseVault(v)
		return
	}
	a.secretRouter = platform.NewSecretRouter(a.keychain, v, nil)
	a.secrets = a.secretRouter
}

// VaultErrText 把密码库错误转成界面可读的提示。
//
// 参数：
//   - err：密码库错误。
//
// 返回：界面文案。
func (a *App) VaultErrText(err error) string {
	return vaultErrText(err)
}

// ResetSession 重置各模块的会话状态（恢复完成回首页前调用）。
func (a *App) ResetSession() {
	a.resetSession()
}

// NavigateStart 回到应用入口路由。
func (a *App) NavigateStart() {
	a.router.Replace(startPath(a.store))
}

// Notify 在主窗口弹一次性提示（自动备份失败时用）。
//
// 参数：
//   - msg：提示文案。
func (a *App) Notify(msg string) {
	a.notify(msg)
}

// NotifySettings 在设置窗口弹普通提示。
//
// 参数：
//   - msg：提示文案。
func (a *App) NotifySettings(msg string) {
	a.notifyInSettings(msg)
}

// NotifySettingsError 在设置窗口弹错误提示。
//
// 参数：
//   - msg：提示文案。
func (a *App) NotifySettingsError(msg string) {
	a.notifySettingsError(msg)
}

// NotifySettingsSuccess 在设置窗口弹成功提示。
//
// 参数：
//   - msg：提示文案。
func (a *App) NotifySettingsSuccess(msg string) {
	a.notifySettingsSuccess(msg)
}

// NotifySettingsResult 在设置窗口弹提示；warning 为真用警告样式，否则用成功样式。
//
// 参数：
//   - warning：是否警告样式；
//   - msg：提示文案。
func (a *App) NotifySettingsResult(warning bool, msg string) {
	if warning {
		a.notifyInSettingsKind(toastWarning, msg)
		return
	}
	a.notifyInSettingsKind(toastSuccess, msg)
}

// StartAutoBackup 启动自动备份的检查循环（应用启动时调用一次）。
func (a *App) StartAutoBackup() {
	a.backupCtl.StartAutoBackup()
}
