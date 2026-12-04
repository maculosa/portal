// 文件：controller.go
// 功能：坚果云备份模块的宿主契约与控制器：备份、云端列表、恢复与应用密码管理。
// 作者：Portal
// 日期：2026-11-09

package backup

import (
	"cc.banmao.portal/portal/internal/domain"
	"errors"
	"fmt"
	"strings"
	"time"

	"cc.banmao.portal/portal/internal/platform/keychain"
	"cc.banmao.portal/portal/internal/platform/webdav"
	"cc.banmao.portal/portal/internal/storage"
)

// Host 是备份模块对宿主（shell 层 App）的能力契约。
// 模块只依赖接口，不反向引用 shell。
type Host interface {
	// AsyncRun 在后台执行 work，完成后调用 apply（apply 在主线程语义上执行）。
	AsyncRun(work func() error, apply func(error))
	// PostMain 把 fn 投递到主线程执行。
	PostMain(fn func())
	// Invalidate 触发界面重绘。
	Invalidate()
	// Persist 尽力把内存数据写盘。
	Persist() bool
	// Settings 返回当前设置快照。
	Settings() domain.Settings
	// MarkBackupAttempt 记录一次备份尝试的时间与成败。
	MarkBackupAttempt(at time.Time, ok bool)
	// BackupData 构建本地备份数据。
	BackupData() (storage.BackupResult, error)
	// RestoreStorage 用元数据覆盖本地数据（密码写回走宿主的密钥存储）。
	RestoreStorage(meta []byte) (storage.RestoreResult, error)
	// Projects / Servers / Accounts 返回本地条目（恢复前做差异对比）。
	Projects() []domain.Project
	Servers() []domain.Server
	Accounts() []domain.Account
	// Nutstore 返回坚果云 WebDAV 后端。
	Nutstore() webdav.NutstoreBackend
	// Secrets 返回钥匙串存储。
	Secrets() keychain.SecretStore
	// VaultLocked 报告密码库是否锁定。
	VaultLocked() bool
	// Vault 返回本地加密密码库；nil 表示未创建。
	Vault() *keychain.Vault
	// WithSettingsVaultUnlocked 解锁后执行 fn；锁定态先弹解锁层（挂在设置窗口）。
	WithSettingsVaultUnlocked(what string, fn func())
	// VaultMaster 返回解锁期间记住的主密码。
	VaultMaster() string
	// VaultFileName 返回本地密码库文件名。
	VaultFileName() string
	// VaultBackupBytes 读取本地密码库文件的密文字节；没有密码库时 ok 为假。
	VaultBackupBytes() ([]byte, bool, error)
	// InstallRestoredVault 用备份里的密码库字节替换本地密码库。
	InstallRestoredVault(data []byte, master string) error
	// VaultErrText 把密码库错误转成界面可读的提示。
	VaultErrText(err error) string
	// ResetSession 重置各模块的会话状态。
	ResetSession()
	// NavigateStart 回到应用入口路由。
	NavigateStart()
	// Notify 在主窗口弹一次性提示（自动备份失败时用）。
	Notify(msg string)
	// NotifySettings 在设置窗口弹普通提示。
	NotifySettings(msg string)
	// NotifySettingsError 在设置窗口弹错误提示。
	NotifySettingsError(msg string)
	// NotifySettingsSuccess 在设置窗口弹成功提示。
	NotifySettingsSuccess(msg string)
	// NotifySettingsResult 在设置窗口弹提示；warning 为真用警告样式，否则用成功样式。
	NotifySettingsResult(warning bool, msg string)
	// AskConfirm 弹二次确认（确认后执行 onOK）。
	AskConfirm(title, message, okLabel string, onOK func())
}

// Controller 持有备份模块的会话状态并处理全部备份 / 恢复流程。
// 成员：host 宿主能力；state 会话状态（视图与测试通过 State() 读写）。
type Controller struct {
	host  Host
	state State
}

// NewController 组装备份控制器。
//
// 参数：
//   - h：宿主能力实现。
//
// 返回：备份控制器。
func NewController(h Host) *Controller {
	return &Controller{host: h}
}

// State 返回会话状态指针（视图与测试直接读写）。
//
// 返回：状态指针。
func (c *Controller) State() *State {
	return &c.state
}

// ClearList 只清空云端清单（会话重置时调用；运行中标记与密码草稿保持原样）。
func (c *Controller) ClearList() {
	c.state.List = nil
	c.state.ListLoaded = false
	c.state.ListLoading = false
}

// nutstoreAuth 返回当前配置的坚果云凭据：账号来自设置，应用密码来自钥匙串。
// 任一缺失时返回 false。
func (c *Controller) nutstoreAuth() (webdav.NutstoreAuth, bool) {
	account := strings.TrimSpace(c.host.Settings().NutstoreAccount)
	if account == "" {
		return webdav.NutstoreAuth{}, false
	}
	pwd, err := c.host.Secrets().Get(domain.NutstoreSecretRef)
	if err != nil || pwd == "" {
		return webdav.NutstoreAuth{}, false
	}
	return webdav.NutstoreAuth{Account: account, Password: pwd}, true
}

// HasNutstorePassword 报告钥匙串里有没有坚果云应用密码。
//
// 返回：已有应用密码时为 true。
func (c *Controller) HasNutstorePassword() bool {
	pwd, err := c.host.Secrets().Get(domain.NutstoreSecretRef)
	return err == nil && pwd != ""
}

// NutstoreReady 报告备份所需的两项是否就绪（账号 + 应用密码）。
// 密码库里存着应用密码；锁定态读不到，先按「就绪」处理，解锁后再实际校验。
//
// 返回：两项就绪时为 true。
func (c *Controller) NutstoreReady() bool {
	if strings.TrimSpace(c.host.Settings().NutstoreAccount) == "" {
		return false
	}
	if c.host.VaultLocked() {
		return true
	}
	return c.HasNutstorePassword()
}

// SavePassword 把密码草稿写进密码库并清空草稿（与服务器密码同一套语义）。
// 锁定态先弹解锁，解锁后重走一遍保存。
func (c *Controller) SavePassword() {
	if c.state.PasswordDraft == "" {
		return
	}
	c.host.WithSettingsVaultUnlocked("保存应用密码", func() {
		if err := c.host.Secrets().Set(domain.NutstoreSecretRef, c.state.PasswordDraft); err != nil {
			c.host.NotifySettingsError("保存应用密码失败：" + c.host.VaultErrText(err))
			return
		}
		c.state.PasswordDraft = ""
		c.host.NotifySettingsSuccess("应用密码已保存")
	})
}

// ClearPassword 清除应用密码（危险动作，调用方先确认）；锁定态先解锁。
func (c *Controller) ClearPassword() {
	c.host.WithSettingsVaultUnlocked("清除应用密码", func() {
		if err := c.host.Secrets().Delete(domain.NutstoreSecretRef); err != nil {
			c.host.NotifySettingsError("清除应用密码失败：" + c.host.VaultErrText(err))
			return
		}
		c.state.PasswordDraft = ""
		c.host.NotifySettingsSuccess("已清除坚果云应用密码")
	})
}

// AutoBackupPaused 报告自动备份是否因密码库锁定而暂停。
// 托管主密码时启动会自动解锁，锁定说明自动解锁失败或已闲置锁回，同样按暂停处理。
//
// 返回：自动备份暂停时为 true。
func (c *Controller) AutoBackupPaused() bool {
	return c.host.Settings().NutstoreAutoBackup && c.host.VaultLocked()
}

// StatusText 返回卡片上的状态小字：进行中 / 未配置 / 自动备份暂停 / 上次备份结果。
//
// 返回：状态文案。
func (c *Controller) StatusText() string {
	s := c.host.Settings()
	switch {
	case c.state.Running:
		return "备份中…"
	case c.state.Restoring:
		return "恢复中…"
	case c.AutoBackupPaused():
		return "密码库已锁定，自动备份暂停（解锁后恢复）"
	case s.LastBackupAt.IsZero():
		return "还没有备份过"
	}
	when := s.LastBackupAt.Format("2006-01-02 15:04")
	if s.LastBackupOK {
		return "上次备份：" + when + "（成功）"
	}
	return "上次备份：" + when + "（失败）"
}

// BackupNow 是「立即备份」的入口：锁定态先解锁，解锁后再校验应用密码并备份。
func (c *Controller) BackupNow() {
	if c.state.Running {
		return
	}
	c.host.WithSettingsVaultUnlocked("备份密码", func() {
		if !c.NutstoreReady() {
			c.host.NotifySettingsError("先在设置里填好坚果云账号与应用密码")
			return
		}
		c.runBackup(false)
	})
}

// LoadList 异步拉取云端备份列表并写回会话状态。
// 应用密码存在密码库里，锁定态先解锁再列目录。
func (c *Controller) LoadList() {
	if c.state.ListLoading {
		return
	}
	c.host.WithSettingsVaultUnlocked("查看云端备份", func() {
		auth, ok := c.nutstoreAuth()
		if !ok {
			c.host.NotifySettingsError("先在设置里填好坚果云账号与应用密码")
			return
		}
		c.state.ListLoading = true
		c.host.Invalidate()
		var files []webdav.RemoteFile
		c.host.AsyncRun(func() error {
			var err error
			files, err = c.host.Nutstore().List(auth, NutstoreDir)
			return err
		}, func(err error) {
			c.state.ListLoading = false
			if err != nil {
				c.host.NotifySettingsError("读取云端备份失败：" + c.ErrText(err))
				return
			}
			c.state.List = Entries(files)
			c.state.ListLoaded = true
		})
	})
}

// entry 按元数据文件名找列表里的聚合项；找不到时返回只有元数据的空项。
func (c *Controller) entry(name string) (Entry, bool) {
	for _, e := range c.state.List {
		if e.Document.Name == name {
			return e, true
		}
	}
	return Entry{Document: webdav.RemoteFile{Name: name}}, false
}

// StartAutoBackup 启动自动备份的检查循环（应用启动时调用一次）。
// 每 autoBackupInterval 检查一次是否该备份；已在跑时重复调用是空操作。
func (c *Controller) StartAutoBackup() { c.startLoop() }

// startLoop 见 StartAutoBackup。
func (c *Controller) startLoop() {
	if c.state.Stop != nil {
		return
	}
	stop := make(chan struct{})
	c.state.Stop = stop
	go func() {
		ticker := time.NewTicker(autoBackupInterval)
		defer ticker.Stop()
		c.CheckAutoBackup() // 启动时先检查一次
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				c.CheckAutoBackup()
			}
		}
	}()
}

// StopAutoBackupLoop 停止检查循环（退出前调用）；未启动时是空操作。
func (c *Controller) StopAutoBackupLoop() {
	if c.state.Stop == nil {
		return
	}
	close(c.state.Stop)
	c.state.Stop = nil
}

// CheckAutoBackup 在主线程上判断并触发一次自动备份（条件见 NeedAutoBackup）。
// 读设置与钥匙串都放在主线程，避免后台协程碰应用状态。
func (c *Controller) CheckAutoBackup() {
	c.host.PostMain(func() {
		if c.state.Running || !c.NutstoreReady() {
			return
		}
		if c.host.VaultLocked() {
			return // 锁定态读不到应用密码，也按约定暂停自动备份（状态小字会说明）
		}
		s := c.host.Settings()
		if !NeedAutoBackup(s.NutstoreAutoBackup, s.NutstoreAccount, true, s.LastBackupAt, time.Now()) {
			return
		}
		c.runBackup(true)
	})
}

// Restore 从云端某一份备份恢复：锁定态先解锁，下载并预检备份，
// 再二次确认（会覆盖本地数据）。
//
// 确认前先把备份本身下载下来做预检，是为了在弹窗里给出「本地 → 备份」的
// 条目差异摘要：恢复是唯一会整体覆盖本地数据的操作，用户需要先看清会消失
// 与新增哪些项目 / 服务器 / 账号。下载到的内容随后直接交给 runRestore，
// 不会重复下载。
func (c *Controller) Restore(name string) {
	if c.state.Restoring {
		return
	}
	c.host.WithSettingsVaultUnlocked("恢复备份", func() {
		auth, ok := c.nutstoreAuth()
		if !ok {
			c.host.NotifySettingsError("先在设置里填好坚果云账号与应用密码")
			return
		}
		entry, _ := c.entry(name)
		c.state.Restoring = true
		c.host.Invalidate()
		var meta []byte
		var info storage.BackupInfo
		c.host.AsyncRun(func() error {
			var err error
			meta, err = c.host.Nutstore().Download(auth, NutstoreDir, name)
			if err != nil {
				return err
			}
			info, err = storage.InspectBackup(meta)
			return err
		}, func(err error) {
			c.state.Restoring = false
			c.host.Invalidate()
			if err != nil {
				c.host.NotifySettingsError("读取备份失败：" + c.ErrText(err))
				return
			}
			diff := storage.CompareBackup(info, c.host.Projects(), c.host.Servers(), c.host.Accounts())
			msg := restoreConfirmText(name, info, diff, entry.Vault != nil, c.host.VaultFileName())
			vaultFile := entry.Vault
			c.host.AskConfirm("从坚果云恢复", msg, "恢复", func() {
				c.runRestore(auth, name, meta, vaultFile)
			})
		})
	})
}

// runRestore 用已下载的元数据（含同日密码库）在主线程替换本地数据，
// 随后重置会话状态并导航。meta 由 Restore 在确认前下载并预检，
// 因此这里不再重复下载元数据。
// 替换数据放在主线程：它是整库写入，不能与界面读取并发；写入期间的短暂停顿可接受
// （恢复是罕见的主动操作，期间卡片显示「恢复中…」）。
// 密码库先预检主密码：不匹配时元数据与本地密码库都不动。
func (c *Controller) runRestore(auth webdav.NutstoreAuth, name string, meta []byte,
	vaultFile *webdav.RemoteFile) {

	c.state.Restoring = true
	c.host.Invalidate()
	master := c.host.VaultMaster()
	var vaultData []byte
	var info storage.BackupInfo
	c.host.AsyncRun(func() error {
		var err error
		info, err = storage.InspectBackup(meta)
		if err != nil {
			return err
		}
		if vaultFile == nil {
			return nil
		}
		vaultData, err = c.host.Nutstore().Download(auth, NutstoreDir, vaultFile.Name)
		if err != nil {
			return err
		}
		// 本机已有密码库时，备份必须能用当前主密码解开才能继续；
		// 本机还没有密码库时只能先装上，等用户用备份时的主密码解锁。
		if c.host.Vault() != nil {
			return keychain.VerifyVault(vaultData, master)
		}
		return nil
	}, func(err error) {
		c.state.Restoring = false
		if err != nil {
			if errors.Is(err, keychain.ErrVaultAuth) {
				c.host.NotifySettingsError("恢复失败：备份的密码库使用了不同的主密码，未恢复任何数据")
				return
			}
			c.host.NotifySettingsError("恢复失败：" + c.ErrText(err))
			return
		}
		res, err := c.host.RestoreStorage(meta)
		if err != nil {
			c.host.NotifySettingsError("恢复失败：" + c.ErrText(err))
			return
		}
		note := ""
		switch {
		case vaultFile != nil && len(vaultData) > 0:
			if err := c.host.InstallRestoredVault(vaultData, master); err != nil {
				c.host.NotifySettingsError("元数据已恢复，但密码库替换失败：" + c.host.VaultErrText(err))
				note = ""
			} else if c.host.Vault() != nil && c.host.Vault().Locked() {
				note = "；加密密码库已恢复，请用备份时的主密码解锁"
			} else {
				note = "；加密密码库已一并恢复"
			}
		case c.host.Vault() != nil:
			note = "；这份备份不含密码库，本机密码保持现状"
		}
		c.host.ResetSession()
		c.host.NavigateStart()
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
		warning := res.FailedSecrets > 0 || info.HasPlaintextSecrets
		c.host.NotifySettingsResult(warning, msg)
		c.host.Invalidate()
	})
}

// runBackup 执行一次备份：主线程构建元数据快照 → 后台上传元数据与加密库 →
// 清理多余的云端备份 → 回主线程记录结果。
// auto 为真表示这是自动备份：成功不提示（只更新状态），失败提示在主窗口
// （用户多半不在看设置窗口）；手动备份的提示都留在设置窗口里。
func (c *Controller) runBackup(auto bool) {
	if c.state.Running {
		return
	}
	auth, ok := c.nutstoreAuth()
	if !ok {
		if !auto {
			c.host.NotifySettingsError("先在设置里填好坚果云账号与应用密码")
		}
		return
	}
	notify := c.host.NotifySettings
	if auto {
		notify = c.host.Notify
	}

	c.state.Running = true
	c.host.Invalidate()
	now := time.Now()
	name := FileName(now)
	vaultName := VaultBackupName(now)
	// 备份元数据必须在主线程序列化：Store 没有并发锁，后台协程直接遍历
	// 项目 / 服务器 / 账号切片会与界面修改竞争。数据量很小，主线程构建后
	// 后台只做网络与文件 I/O。
	res, backupErr := c.host.BackupData()
	vaultIncluded := false
	done := func(err error) {
		c.state.Running = false
		c.host.MarkBackupAttempt(time.Now(), err == nil)
		c.host.Persist()
		if err != nil {
			notify("备份失败：" + c.ErrText(err))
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
		if c.state.ListLoaded {
			c.LoadList() // 列表开着时刷新，让新备份出现
		}
	}
	if backupErr != nil {
		done(backupErr)
		return
	}
	c.host.AsyncRun(func() error {
		if err := c.host.Nutstore().Upload(auth, NutstoreDir, name, res.Data); err != nil {
			return err
		}
		// 密码库文件本身已是密文：原样上传，云端不需要也不能解开。
		data, ok, err := c.host.VaultBackupBytes()
		if err != nil {
			return err
		}
		if ok {
			if err := c.host.Nutstore().Upload(auth, NutstoreDir, vaultName, data); err != nil {
				return err
			}
			vaultIncluded = true
		}
		// 清理更早的备份：失败不影响这次备份本身（下次备份还会再清一次）。
		_ = c.pruneBackups(auth)
		return nil
	}, done)
}

// pruneBackups 删除多余的云端备份：元数据与密码库两类各自按名称倒序保留最近 7 份。
// 只在后台协程里调用（全程是网络请求）。
func (c *Controller) pruneBackups(auth webdav.NutstoreAuth) error {
	files, err := c.host.Nutstore().List(auth, NutstoreDir)
	if err != nil {
		return err
	}
	kinds := []struct{ prefix, suffix string }{
		{BackupFilePrefix, BackupFileSuffix},
		{VaultFilePrefix, VaultFileSuffix},
	}
	var firstErr error
	for _, kind := range kinds {
		names := filesOfKind(files, kind.prefix, kind.suffix)
		if len(names) <= BackupKeep {
			continue
		}
		for _, f := range names[BackupKeep:] {
			if err := c.host.Nutstore().Delete(auth, NutstoreDir, f.Name); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

// ErrText 把底层错误转成界面可读的提示。
//
// 参数：
//   - err：底层错误。
//
// 返回：界面文案；err 为空时返回空串。
func (c *Controller) ErrText(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, webdav.ErrNutstoreAuth):
		return "坚果云账号或应用密码不正确（应用密码在坚果云「账户信息 → 安全选项 → 第三方应用管理」里生成）"
	case errors.Is(err, webdav.ErrNutstoreNotFound):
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
