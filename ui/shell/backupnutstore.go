// 文件：backupnutstore.go
// 功能：坚果云凭据、备份上传与保留策略。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
	"portal/internal/storage"
)

// nutstoreAuth 返回当前配置的坚果云凭据：账号来自设置，应用密码来自钥匙串。
// 任一缺失时返回 false。
func (a *App) nutstoreAuth() (platform.NutstoreAuth, bool) {
	account := strings.TrimSpace(a.store.Settings().NutstoreAccount)
	if account == "" {
		return platform.NutstoreAuth{}, false
	}
	pwd, err := a.secrets.Get(storage.NutstoreSecretRef)
	if err != nil || pwd == "" {
		return platform.NutstoreAuth{}, false
	}
	return platform.NutstoreAuth{Account: account, Password: pwd}, true
}

// hasNutstorePassword 报告钥匙串里有没有坚果云应用密码。
func (a *App) hasNutstorePassword() bool {
	pwd, err := a.secrets.Get(storage.NutstoreSecretRef)
	return err == nil && pwd != ""
}

// nutstoreReady 报告备份所需的两项是否就绪（账号 + 应用密码）。
// 密码库里存着应用密码；锁定态读不到，先按「就绪」处理，解锁后再实际校验。
func (a *App) nutstoreReady() bool {
	if strings.TrimSpace(a.store.Settings().NutstoreAccount) == "" {
		return false
	}
	if a.vaultLocked() {
		return true
	}
	return a.hasNutstorePassword()
}

// saveNutstoreAccount 把账号输入框的内容落盘（输入框绑定的是 a.nutstoreAccount）。
func (a *App) saveNutstoreAccount() {
	a.store.SetNutstoreAccount(strings.TrimSpace(a.nutstoreAccount))
	a.persist()
}

// setNutstoreAutoBackup 开关「每天自动备份」并落盘。
func (a *App) setNutstoreAutoBackup(on bool) {
	a.store.SetNutstoreAutoBackup(on)
	a.persist()
}

// saveNutstorePassword 把密码草稿写进密码库并清空草稿（与服务器密码同一套语义）。
// 锁定态先弹解锁，解锁后重走一遍保存。
func (a *App) saveNutstorePassword() {
	if a.backup.passwordDraft == "" {
		return
	}
	a.withUnlocked(vaultOriginSettings, "保存应用密码", func() {
		if err := a.secrets.Set(storage.NutstoreSecretRef, a.backup.passwordDraft); err != nil {
			a.notifySettingsError("保存应用密码失败：" + vaultErrText(err))
			return
		}
		a.backup.passwordDraft = ""
		a.notifySettingsSuccess("应用密码已保存")
	})
}

// clearNutstorePassword 清除应用密码（危险动作，调用方先确认）；锁定态先解锁。
func (a *App) clearNutstorePassword() {
	a.withUnlocked(vaultOriginSettings, "清除应用密码", func() {
		if err := a.secrets.Delete(storage.NutstoreSecretRef); err != nil {
			a.notifySettingsError("清除应用密码失败：" + vaultErrText(err))
			return
		}
		a.backup.passwordDraft = ""
		a.notifySettingsSuccess("已清除坚果云应用密码")
	})
}

// copyNutstorePassword 把应用密码复制到剪贴板；提示留在设置窗口。
func (a *App) copyNutstorePassword(_ *ui.Context) {
	a.copySecret(vaultOriginSettings, storage.NutstoreSecretRef, "坚果云应用密码")
}

// runBackup 执行一次备份：后台构建元数据并上传 →（有密码库时）上传加密库 →
// 清理多余的云端备份 → 回主线程记录结果。
// auto 为真表示这是自动备份：成功不提示（只更新状态），失败提示在主窗口
// （用户多半不在看设置窗口）；手动备份的提示都留在设置窗口里。
func (a *App) runBackup(auto bool) {
	if a.backup.running {
		return
	}
	auth, ok := a.nutstoreAuth()
	if !ok {
		if !auto {
			a.notifySettingsError("先在设置里填好坚果云账号与应用密码")
		}
		return
	}
	notify := a.notifyInSettings
	if auto {
		notify = a.notify
	}

	a.backup.running = true
	a.invalidate()
	now := time.Now()
	name := backupFileName(now)
	vaultName := vaultBackupName(now)
	var res storage.BackupResult
	vaultIncluded := false
	a.asyncRun(func() error {
		// 构建备份与上传都在后台，避免卡住界面。
		var err error
		res, err = a.store.Backup()
		if err != nil {
			return err
		}
		if err := a.nutstore.Upload(auth, nutstoreDir, name, res.Data); err != nil {
			return err
		}
		// 密码库文件本身已是密文：原样上传，云端不需要也不能解开。
		data, ok, err := a.vaultBackupBytes()
		if err != nil {
			return err
		}
		if ok {
			if err := a.nutstore.Upload(auth, nutstoreDir, vaultName, data); err != nil {
				return err
			}
			vaultIncluded = true
		}
		// 清理更早的备份：失败不影响这次备份本身（下次备份还会再清一次）。
		_ = a.pruneBackups(auth)
		return nil
	}, func(err error) {
		a.backup.running = false
		a.store.MarkBackupAttempt(time.Now(), err == nil)
		a.persist()
		if err != nil {
			notify("备份失败：" + a.nutstoreErrText(err))
			return
		}
		if auto {
			return // 自动备份成功保持安静，只更新状态
		}
		msg := fmt.Sprintf("已备份 %d 个项目 / %d 台服务器 / %d 个账号",
			res.Projects, res.Servers, res.Accounts)
		msg += " → " + name
		if vaultIncluded {
			msg += "（含加密密码库）"
		}
		notify(msg)
		if a.backup.listLoaded {
			a.loadBackupList() // 列表开着时刷新，让新备份出现
		}
	})
}

// vaultBackupBytes 读取本地密码库文件的原始字节（已是密文）。
// 没有密码库时 ok 为假；读取失败返回错误（不把半份备份传上去）。
func (a *App) vaultBackupBytes() ([]byte, bool, error) {
	data, err := os.ReadFile(filepath.Join(a.store.Dir(), vaultFileName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("读取密码库失败：%w", err)
	}
	return data, true, nil
}

// pruneBackups 删除多余的云端备份：元数据与密码库两类各自按名称倒序保留最近 7 份。
// 只在后台协程里调用（全程是网络请求）。
func (a *App) pruneBackups(auth platform.NutstoreAuth) error {
	files, err := a.nutstore.List(auth, nutstoreDir)
	if err != nil {
		return err
	}
	kinds := []struct{ prefix, suffix string }{
		{backupFilePrefix, backupFileSuffix},
		{vaultFilePrefix, vaultFileSuffix},
	}
	var firstErr error
	for _, kind := range kinds {
		names := filesOfKind(files, kind.prefix, kind.suffix)
		if len(names) <= backupKeep {
			continue
		}
		for _, f := range names[backupKeep:] {
			if err := a.nutstore.Delete(auth, nutstoreDir, f.Name); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

// nutstoreErrText 把底层错误转成界面可读的提示。
func (a *App) nutstoreErrText(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, platform.ErrNutstoreAuth):
		return "坚果云账号或应用密码不正确（应用密码在坚果云「账户信息 → 安全选项 → 第三方应用管理」里生成）"
	case errors.Is(err, platform.ErrNutstoreNotFound):
		return "云端文件不存在"
	case errors.Is(err, storage.ErrNotBackupFile):
		return "这不是 Portal 的坚果云备份文件"
	case errors.Is(err, storage.ErrBackupTooNew):
		return "备份来自更新版本的 Portal，请升级后再恢复"
	}
	var timeout interface{ Timeout() bool }
	if errors.As(err, &timeout) && timeout.Timeout() {
		return "网络请求超时，稍后再试"
	}
	return err.Error()
}
