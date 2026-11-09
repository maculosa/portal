// 文件：backuprestore.go
// 功能：备份恢复：确认文案、差异摘要与恢复流程。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"portal/internal/platform"
	"portal/internal/storage"
)

// restoreBackup 从云端某一份备份恢复：锁定态先解锁，下载并预检备份，
// 再二次确认（会覆盖本地数据）。
//
// 确认前先把备份本身下载下来做预检，是为了在弹窗里给出「本地 → 备份」的
// 条目差异摘要：恢复是唯一会整体覆盖本地数据的操作，用户需要先看清会消失
// 与新增哪些项目 / 服务器 / 账号。下载到的内容随后直接交给 runRestore，
// 不会重复下载。
func (a *App) restoreBackup(name string) {
	if a.backup.restoring {
		return
	}
	a.withUnlocked(vaultOriginSettings, "恢复备份", func() {
		auth, ok := a.nutstoreAuth()
		if !ok {
			a.notifySettingsError("先在设置里填好坚果云账号与应用密码")
			return
		}
		entry, _ := a.backupEntry(name)
		a.backup.restoring = true
		a.invalidate()
		var meta []byte
		var info storage.BackupInfo
		a.asyncRun(func() error {
			var err error
			meta, err = a.nutstore.Download(auth, nutstoreDir, name)
			if err != nil {
				return err
			}
			info, err = storage.InspectBackup(meta)
			return err
		}, func(err error) {
			a.backup.restoring = false
			a.invalidate()
			if err != nil {
				a.notifySettingsError("读取备份失败：" + a.nutstoreErrText(err))
				return
			}
			diff := storage.CompareBackup(info, a.store.Projects(), a.store.Servers(), a.store.Accounts())
			msg := restoreConfirmText(name, info, diff, entry.Vault != nil)
			vaultFile := entry.Vault
			a.askConfirm("从坚果云恢复", msg, "恢复", func() {
				a.runRestore(auth, name, meta, vaultFile)
			})
		})
	})
}

// restoreConfirmText 构造恢复前的确认文案：本地与备份的条目数对比、
// 恢复后会消失与新增的条目名，以及覆盖前的兜底与密码库说明。
//
// 参数：name 是备份文件名；info 是预检结果；diff 是本地与备份的差异；
// withVault 表示云端还有同日的加密密码库，会一并恢复。
func restoreConfirmText(name string, info storage.BackupInfo, diff storage.BackupDiff, withVault bool) string {
	var b strings.Builder
	b.WriteString("确定用「" + name + "」覆盖本地数据吗？\n\n")
	fmt.Fprintf(&b, "当前本地：%d 个项目 / %d 台服务器 / %d 个账号\n",
		diff.LocalProjects, diff.LocalServers, diff.LocalAccounts)
	fmt.Fprintf(&b, "该备份：  %d 个项目 / %d 台服务器 / %d 个账号\n",
		diff.BackupProjects, diff.BackupServers, diff.BackupAccounts)
	if lines := restoreDiffLines(diff); len(lines) > 0 {
		b.WriteString("\n")
		b.WriteString(strings.Join(lines, "\n"))
		b.WriteString("\n")
	}
	b.WriteString("\n当前数据会先另存为 portal.json.pre-restore.bak，" +
		"备份里没有的项目 / 服务器 / 账号会从清单里消失。")
	if withVault {
		b.WriteString("云端还有同日的加密密码库，会一并恢复；当前密码库会先另存为 " +
			vaultFileName + ".pre-restore.bak。")
	}
	if info.HasPlaintextSecrets {
		b.WriteString("若这是含明文密码的旧版备份，其中的密码会写回本机密码存储。")
	}
	return b.String()
}

// restoreDiffLines 把差异压成若干行：先列恢复后会消失的，再列会新增的，
// 空类别不输出；两侧完全一致时给一句说明。每类最多列 diffNameLimit 个名称。
func restoreDiffLines(diff storage.BackupDiff) []string {
	var lines []string
	lost := diffLinesOf("项目", diff.LostProjects)
	lost = append(lost, diffLinesOf("服务器", diff.LostServers)...)
	lost = append(lost, diffLinesOf("账号", diff.LostAccounts)...)
	if len(lost) > 0 {
		lines = append(lines, "恢复后将消失（备份里没有）：")
		lines = append(lines, lost...)
	}
	gained := diffLinesOf("项目", diff.GainedProjects)
	gained = append(gained, diffLinesOf("服务器", diff.GainedServers)...)
	gained = append(gained, diffLinesOf("账号", diff.GainedAccounts)...)
	if len(gained) > 0 {
		lines = append(lines, "恢复后将新增（备份里有）：")
		lines = append(lines, gained...)
	}
	if diff.IsClean() {
		lines = append(lines, "两侧条目一致，恢复只会更新条目内容。")
	}
	return lines
}

// diffLinesOf 返回某一类条目的差异行（label 为类别名）；没有差异时返回 nil。
func diffLinesOf(label string, names []string) []string {
	if len(names) == 0 {
		return nil
	}
	return []string{"  " + label + "：" + namesSummary(names, diffNameLimit)}
}

// namesSummary 把名称列表压成一行：最多 limit 个，其余以「等 N 项」收尾。
func namesSummary(names []string, limit int) string {
	if len(names) <= limit {
		return strings.Join(names, "、")
	}
	return strings.Join(names[:limit], "、") + fmt.Sprintf(" 等 %d 项", len(names))
}

// runRestore 用已下载的元数据（含同日密码库）在主线程替换本地数据，
// 随后重置会话状态并导航。meta 由 restoreBackup 在确认前下载并预检，
// 因此这里不再重复下载元数据。
// 替换数据放在主线程：它是整库写入，不能与界面读取并发；写入期间的短暂停顿可接受
// （恢复是罕见的主动操作，期间卡片显示「恢复中…」）。
// 密码库先预检主密码：不匹配时元数据与本地密码库都不动。
func (a *App) runRestore(auth platform.NutstoreAuth, name string, meta []byte, vaultFile *platform.RemoteFile) {
	a.backup.restoring = true
	a.invalidate()
	master := string(a.vaultMaster)
	var vaultData []byte
	var info storage.BackupInfo
	a.asyncRun(func() error {
		var err error
		info, err = storage.InspectBackup(meta)
		if err != nil {
			return err
		}
		if vaultFile == nil {
			return nil
		}
		vaultData, err = a.nutstore.Download(auth, nutstoreDir, vaultFile.Name)
		if err != nil {
			return err
		}
		// 本机已有密码库时，备份必须能用当前主密码解开才能继续；
		// 本机还没有密码库时只能先装上，等用户用备份时的主密码解锁。
		if a.vault != nil {
			return platform.VerifyVault(vaultData, master)
		}
		return nil
	}, func(err error) {
		a.backup.restoring = false
		if err != nil {
			if errors.Is(err, platform.ErrVaultAuth) {
				a.notifySettingsError("恢复失败：备份的密码库使用了不同的主密码，未恢复任何数据")
				return
			}
			a.notifySettingsError("恢复失败：" + a.nutstoreErrText(err))
			return
		}
		res, err := a.store.Restore(meta, a.secrets.Set)
		if err != nil {
			a.notifySettingsError("恢复失败：" + a.nutstoreErrText(err))
			return
		}
		note := ""
		switch {
		case vaultFile != nil && len(vaultData) > 0:
			if err := a.installRestoredVault(vaultData, master); err != nil {
				a.notifySettingsError("元数据已恢复，但密码库替换失败：" + vaultErrText(err))
				note = ""
			} else if a.vault != nil && a.vault.Locked() {
				note = "；加密密码库已恢复，请用备份时的主密码解锁"
			} else {
				note = "；加密密码库已一并恢复"
			}
		case a.vault != nil:
			note = "；这份备份不含密码库，本机密码保持现状"
		}
		a.resetSession()
		a.router.Replace(startPath(a.store))
		msg := fmt.Sprintf("已从「%s」恢复 %d 个项目 / %d 台服务器 / %d 个账号",
			name, res.Projects, res.Servers, res.Accounts)
		if info.HasPlaintextSecrets {
			msg += fmt.Sprintf("；旧备份中的 %d 个明文密码已写入密码存储，建议删除云端旧备份", res.SecretCount)
		}
		if res.FailedSecrets > 0 {
			msg += fmt.Sprintf("；%d 个密码未能写回，可在对应页面重新保存", res.FailedSecrets)
		}
		msg += note
		// 恢复已完成；有密码没写回或旧备份含明文密码时降级为警告。
		kind := toastSuccess
		if res.FailedSecrets > 0 || info.HasPlaintextSecrets {
			kind = toastWarning
		}
		a.notifyInSettingsKind(kind, msg)
		a.invalidate()
	})
}

// installRestoredVault 用备份里的密码库字节替换本地文件：
// 先另存当前库为 vault.portalvault.pre-restore.bak → 原子替换 → 重新接管。
// 本机已有密码库时用 master 解锁新库；本机还没有密码库时装为锁定态。
func (a *App) installRestoredVault(data []byte, master string) error {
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
func (a *App) rebindVault(v *platform.Vault) {
	if a.secretRouter != nil {
		a.secretRouter.UseVault(v)
		return
	}
	a.secretRouter = platform.NewSecretRouter(a.keychain, v, nil)
	a.secrets = a.secretRouter
}
