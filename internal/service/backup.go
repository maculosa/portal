// 文件：backup.go
// 功能：备份与恢复的用例编排——本地元数据备份 / 恢复、密码库文件的读取与
//       恢复接管（文件级操作），返回 error 不触碰 UI 状态。
// 作者：Portal
// 日期：2026-11-10

package service

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"cc.banmao.portal/portal/internal/platform/keychain"
	"cc.banmao.portal/portal/internal/storage"
)

// VaultFileName 是数据目录里的加密密码库文件名（service 与 UI 层共用同一来源）。
const VaultFileName = "vault.portalvault"

// MarkBackupAttempt 记录一次备份尝试的时间与成败。
//
// 参数：
//   - at：尝试时间；
//   - ok：是否成功。
func (c *Core) MarkBackupAttempt(at time.Time, ok bool) {
	c.store.MarkBackupAttempt(at, ok)
}

// BackupData 构建本地备份数据。
//
// 返回：备份结果（含元数据字节）与错误。
func (c *Core) BackupData() (storage.BackupResult, error) {
	return c.store.Backup()
}

// RestoreStorage 用元数据覆盖本地数据；含密码的备份经 write 写回密码存储。
//
// 参数：
//   - meta：备份元数据字节；
//   - write：密码写回函数（由调用方注入生效的密码存储）。
//
// 返回：恢复条目统计与错误。
func (c *Core) RestoreStorage(meta []byte, write storage.SecretWriter) (storage.RestoreResult, error) {
	return c.store.Restore(meta, write)
}

// VaultBackupBytes 读取本地密码库文件的原始字节（已是密文）。
// 没有密码库时 ok 为假；读取失败返回错误（不把半份备份传上去）。
//
// 返回：字节、是否存在、错误。
func (c *Core) VaultBackupBytes() ([]byte, bool, error) {
	data, err := os.ReadFile(filepath.Join(c.store.Dir(), VaultFileName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("读取密码库失败：%w", err)
	}
	return data, true, nil
}

// InstallVaultFile 用备份里的密码库字节替换本地文件：
// 先另存当前库为 vault.portalvault.pre-restore.bak → 原子替换 → 重新打开。
// 返回打开的新库，由调用方决定如何接管会话状态（解锁、路由切换等）。
//
// 参数：
//   - data：备份里的密码库字节。
//
// 返回：新打开的密码库；替换或打开失败时的错误。
func (c *Core) InstallVaultFile(data []byte) (*keychain.Vault, error) {
	path := filepath.Join(c.store.Dir(), VaultFileName)
	if cur, err := os.ReadFile(path); err == nil {
		if err := os.WriteFile(path+".pre-restore.bak", cur, 0o600); err != nil {
			return nil, fmt.Errorf("另存当前密码库失败：%w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("读取当前密码库失败：%w", err)
	}
	if err := keychain.ReplaceVaultFile(path, data); err != nil {
		return nil, err
	}
	return keychain.OpenVault(path)
}
