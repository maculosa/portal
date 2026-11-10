// 文件：vault.go
// 功能：密码库的数据面用例——定位 / 打开密码库文件、创建并迁移钥匙串密码、
//       轮换主密码、删除文件；会话状态（解锁弹层、路由接管）留在 UI 层。
// 作者：Portal
// 日期：2026-11-10

package service

import (
	"errors"
	"os"
	"path/filepath"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/keychain"
)

// defaultAutoLockMinutes 是未设置时的默认自动锁定分钟数。
const defaultAutoLockMinutes = 5

// VaultCreateResult 是创建密码库的迁移统计（钥匙串 → 密码库）。
//
// 成员变量：
//   - Vault：新创建的密码库；
//   - Migrated：成功迁移的条目数；
//   - ReadFailed：迁移时读取钥匙串失败的条数（密码仍留在钥匙串）；
//   - CleanupFailed：迁移后清理钥匙串失败的条数（不影响使用）。
type VaultCreateResult struct {
	Vault         *keychain.Vault
	Migrated      int
	ReadFailed    int
	CleanupFailed int
}

// VaultPath 返回数据目录里的密码库文件路径。
//
// 返回：密码库文件绝对路径。
func (c *Core) VaultPath() string {
	return filepath.Join(c.store.Dir(), VaultFileName)
}

// OpenVault 打开数据目录里的密码库（文件不存在时返回 keychain.ErrVaultNotExist）。
//
// 返回：密码库指针与错误。
func (c *Core) OpenVault() (*keychain.Vault, error) {
	return keychain.OpenVault(c.VaultPath())
}

// AutoLockMinutes 返回生效的自动锁定时长（分钟）；设置为 0 时用默认值。
//
// 返回：自动锁定分钟数。
func (c *Core) AutoLockMinutes() int {
	minutes := c.store.Settings().VaultAutoLockMinutes
	if minutes <= 0 {
		return defaultAutoLockMinutes
	}
	return minutes
}

// CreateVaultWithMigration 创建密码库并迁移钥匙串里的密码（同步 worker，供后台协程调用）：
// 逐项读取钥匙串（不存在跳过，其他错误计数）→ 原子写盘 → 逐项删除已迁移的钥匙串项。
// 写盘失败时钥匙串原样保留；返回前清空明文副本。
//
// 参数：
//   - master：新主密码；
//   - params：创建用的 Argon2id 参数；
//   - keychain：钥匙串存储（nil 或不可用时跳过迁移）；
//   - refs：待迁移的钥匙串引用名清单。
//
// 返回：迁移统计与错误。
func (c *Core) CreateVaultWithMigration(master string, params domain.KDFParams,
	kc keychain.SecretStore, refs []string) (VaultCreateResult, error) {

	var res VaultCreateResult
	entries := map[string]string{}
	defer func() {
		for ref := range entries {
			entries[ref] = "" // 迁移完立即丢弃明文副本
		}
	}()

	if kc != nil && kc.Available() {
		for _, ref := range refs {
			pwd, err := kc.Get(ref)
			switch {
			case errors.Is(err, keychain.ErrNoSecret):
				continue
			case err != nil:
				res.ReadFailed++
				continue
			}
			entries[ref] = pwd
		}
	}
	v, err := keychain.CreateVault(c.VaultPath(), master, entries, params)
	if err != nil {
		return res, err
	}
	res.Vault = v
	res.Migrated = len(entries)

	if kc != nil && kc.Available() {
		for ref := range entries {
			if err := kc.Delete(ref); err != nil {
				res.CleanupFailed++
			}
		}
	}
	return res, nil
}

// RekeyVault 修改主密码（同步 worker，供后台协程调用）：
// locked 为真时先用 old 解锁，再换密；开启托管时同步钥匙串里的主密码，
// 同步失败则删除托管项（避免钥匙串留着打不开新库的旧密码）。
//
// 参数：
//   - v：当前密码库；
//   - old、next：旧 / 新主密码；
//   - locked：调用时密码库是否处于锁定态；
//   - custody：是否需要同步钥匙串托管；
//   - keychain：钥匙串存储。
//
// 返回：托管同步是否失败、错误。
func (c *Core) RekeyVault(v *keychain.Vault, old, next string, locked, custody bool,
	kc keychain.SecretStore) (custodyFailed bool, err error) {

	if locked {
		if err := v.Unlock(old); err != nil {
			return false, err
		}
	}
	if err := v.Rekey(next); err != nil {
		return false, err
	}
	if custody && kc != nil && kc.Available() {
		if err := kc.Set(keychain.VaultMasterRef, next); err != nil {
			_ = kc.Delete(keychain.VaultMasterRef)
			return true, nil
		}
	}
	return false, nil
}

// DeleteVaultFile 删除密码库文件，并尽力清理钥匙串里的托管主密码。
//
// 参数：
//   - keychain：钥匙串存储（nil 或不可用时跳过清理）。
//
// 返回：
//   - cleanupErr：托管项清理失败的原因（不影响删除结果，可为 nil）；
//   - err：文件删除失败时的错误。
func (c *Core) DeleteVaultFile(kc keychain.SecretStore) (cleanupErr, err error) {
	if err := os.Remove(c.VaultPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if kc != nil && kc.Available() {
		cleanupErr = kc.Delete(keychain.VaultMasterRef) // 尽力清理托管项
	}
	return cleanupErr, nil
}
