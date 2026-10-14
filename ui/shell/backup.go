package shell

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"portal/core"
	"portal/store"
)

// 坚果云备份的位置与保留策略。
const (
	// nutstoreDir 是坚果云上的备份目录（WebDAV 根下）。
	nutstoreDir = "Portal"
	// backupFilePrefix / backupFileSuffix 是备份文件名「portal-backup-2026-10-14.json」的两端；
	// 名称里的日期是 YYYY-MM-DD，字典序即时间序。
	backupFilePrefix = "portal-backup-"
	backupFileSuffix = ".json"
	// backupKeep 是云端保留的份数：上传成功后，更早的备份会被删掉。
	backupKeep = 7
	// autoBackupInterval 是自动备份的检查间隔，autoBackupEvery 是两次自动备份的最小间隔。
	// 用「短间隔轮询 + 间隔判断」而不是长定时器：休眠唤醒后能自然补上一次，条件也便于单测。
	autoBackupInterval = 30 * time.Minute
	autoBackupEvery    = 24 * time.Hour
)

// backupState 是坚果云备份的会话状态（都不落盘）。
type backupState struct {
	passwordDraft  string            // 应用密码输入草稿（点「保存」才写钥匙串）
	includeSecrets bool              // 「包含密码」开关（会话级、默认关）
	running        bool              // 备份进行中（同一时间只允许一个）
	list           []core.RemoteFile // 云端备份列表（展开后加载）
	listLoading    bool              // 列表加载中
	listLoaded     bool              // 列表是否已加载过（「查看云端备份」按需加载）
	restoring      bool              // 恢复进行中
	stop           chan struct{}     // 自动备份循环的停止信号；nil 表示未启动
}

// backupFileName 返回某一天的备份文件名。
func backupFileName(t time.Time) string {
	return backupFilePrefix + t.Format("2006-01-02") + backupFileSuffix
}

// needAutoBackup 判断是否该跑一次自动备份：开关打开、填了账号、钥匙串里有应用密码、
// 且距上次尝试已满 autoBackupEvery。纯函数，便于单测。
func needAutoBackup(enabled bool, account string, hasPassword bool, last, now time.Time) bool {
	if !enabled || strings.TrimSpace(account) == "" || !hasPassword {
		return false
	}
	return now.Sub(last) >= autoBackupEvery
}

// backupFiles 从列目录的结果里只留下备份文件，按名称倒序（最新的在最前）。
// 名称里的日期是 YYYY-MM-DD，字典序即时间序。
func backupFiles(files []core.RemoteFile) []core.RemoteFile {
	out := make([]core.RemoteFile, 0, len(files))
	for _, f := range files {
		if strings.HasPrefix(f.Name, backupFilePrefix) && strings.HasSuffix(f.Name, backupFileSuffix) {
			out = append(out, f)
		}
	}
	slices.SortFunc(out, func(a, b core.RemoteFile) int { return strings.Compare(b.Name, a.Name) })
	return out
}

// nutstoreAuth 返回当前配置的坚果云凭据：账号来自设置，应用密码来自钥匙串。
// 任一缺失时返回 false。
func (a *App) nutstoreAuth() (core.NutstoreAuth, bool) {
	account := strings.TrimSpace(a.store.Settings().NutstoreAccount)
	if account == "" {
		return core.NutstoreAuth{}, false
	}
	pwd, err := a.secrets.Get(store.NutstoreSecretRef)
	if err != nil || pwd == "" {
		return core.NutstoreAuth{}, false
	}
	return core.NutstoreAuth{Account: account, Password: pwd}, true
}

// hasNutstorePassword 报告钥匙串里有没有坚果云应用密码。
func (a *App) hasNutstorePassword() bool {
	pwd, err := a.secrets.Get(store.NutstoreSecretRef)
	return err == nil && pwd != ""
}

// nutstoreReady 报告备份所需的两项都已就绪（账号 + 应用密码）。
func (a *App) nutstoreReady() bool {
	if strings.TrimSpace(a.store.Settings().NutstoreAccount) == "" {
		return false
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

// saveNutstorePassword 把密码草稿写进钥匙串并清空草稿（与服务器密码同一套语义）。
func (a *App) saveNutstorePassword() {
	if a.backup.passwordDraft == "" {
		return
	}
	if err := a.secrets.Set(store.NutstoreSecretRef, a.backup.passwordDraft); err != nil {
		a.notifyInSettings("写入钥匙串失败：" + err.Error())
		return
	}
	a.backup.passwordDraft = ""
	a.notifyInSettings("应用密码已保存到钥匙串")
}

// clearNutstorePassword 清除钥匙串里的应用密码（危险动作，调用方先确认）。
func (a *App) clearNutstorePassword() {
	if err := a.secrets.Delete(store.NutstoreSecretRef); err != nil {
		a.notifyInSettings("清除钥匙串失败：" + err.Error())
		return
	}
	a.backup.passwordDraft = ""
	a.notifyInSettings("已清除坚果云应用密码")
}

// copyNutstorePassword 把应用密码复制到剪贴板。
// 与 copySecret 的差别只在提示通道：这张卡片在设置窗口里，提示要留在那儿。
func (a *App) copyNutstorePassword(c *ui.Context) {
	var password string
	a.asyncRun(func() error {
		var err error
		password, err = a.secrets.Get(store.NutstoreSecretRef)
		return err
	}, func(err error) {
		switch {
		case errors.Is(err, core.ErrNoSecret):
			a.notifyInSettings("钥匙串里还没有坚果云应用密码，先保存一次")
		case err != nil:
			a.notifyInSettings("读取钥匙串失败：" + err.Error())
		default:
			c.WriteClipboard(password)
			a.notifyInSettings("坚果云应用密码已复制到剪贴板")
		}
	})
}

// backupStatusText 返回卡片上的状态小字：进行中 / 未配置 / 上次备份结果。
func (a *App) backupStatusText() string {
	s := a.store.Settings()
	switch {
	case a.backup.running:
		return "备份中…"
	case a.backup.restoring:
		return "恢复中…"
	case s.LastBackupAt.IsZero():
		if !a.nutstoreReady() {
			return "先填好账号与应用密码，再点「立即备份」"
		}
		return "还没有备份过"
	}
	when := s.LastBackupAt.Format("2006-01-02 15:04")
	if s.LastBackupOK {
		return "上次备份：" + when + "（成功）"
	}
	return "上次备份：" + when + "（失败）"
}

// backupNow 是「立即备份」的入口：勾了「包含密码」时先二次确认（与导出同一约定）。
func (a *App) backupNow() {
	if a.backup.running {
		return
	}
	if !a.nutstoreReady() {
		a.notifyInSettings("先在设置里填好坚果云账号与应用密码")
		return
	}
	if !a.backup.includeSecrets {
		a.runBackup(false, false)
		return
	}
	a.askConfirm("备份包含明文密码",
		"备份文件会把服务器 SSH / 面板密码与账号凭据密码以明文上传到坚果云，"+
			"请确认这个账号足够安全（建议开启二次验证）。",
		"继续备份", func() { a.runBackup(true, false) })
}

// runBackup 执行一次备份：后台构建并上传 → 清理多余的云端备份 → 回主线程记录结果。
// auto 为真表示这是自动备份：成功不提示（只更新状态），失败提示在主窗口
// （用户多半不在看设置窗口）；手动备份的提示都留在设置窗口里。
func (a *App) runBackup(includeSecrets, auto bool) {
	if a.backup.running {
		return
	}
	auth, ok := a.nutstoreAuth()
	if !ok {
		if !auto {
			a.notifyInSettings("先在设置里填好坚果云账号与应用密码")
		}
		return
	}
	notify := a.notifyInSettings
	if auto {
		notify = a.notify
	}

	a.backup.running = true
	a.invalidate()
	name := backupFileName(time.Now())
	var res store.BackupResult
	a.asyncRun(func() error {
		// 构建备份（含密码时要逐条读钥匙串）与上传都在后台，避免卡住界面。
		var err error
		res, err = a.store.Backup(includeSecrets, a.secretLookup())
		if err != nil {
			return err
		}
		if err := a.nutstore.Upload(auth, nutstoreDir, name, res.Data); err != nil {
			return err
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
		msg := fmt.Sprintf("已备份 %d 个项目 / %d 台服务器 / %d 个账号 → %s",
			res.Projects, res.Servers, res.Accounts, name)
		if res.MissingSecrets > 0 {
			msg += fmt.Sprintf("（%d 项密码未读到，已留空）", res.MissingSecrets)
		}
		notify(msg)
		if a.backup.listLoaded {
			a.loadBackupList() // 列表开着时刷新，让新备份出现
		}
	})
}

// pruneBackups 删除多余的云端备份：按名称倒序保留最近 backupKeep 份。
// 只在后台协程里调用（全程是网络请求）。
func (a *App) pruneBackups(auth core.NutstoreAuth) error {
	files, err := a.nutstore.List(auth, nutstoreDir)
	if err != nil {
		return err
	}
	names := backupFiles(files)
	if len(names) <= backupKeep {
		return nil
	}
	var firstErr error
	for _, f := range names[backupKeep:] {
		if err := a.nutstore.Delete(auth, nutstoreDir, f.Name); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// loadBackupList 异步拉取云端备份列表并写回会话状态。
func (a *App) loadBackupList() {
	if a.backup.listLoading {
		return
	}
	auth, ok := a.nutstoreAuth()
	if !ok {
		a.notifyInSettings("先在设置里填好坚果云账号与应用密码")
		return
	}
	a.backup.listLoading = true
	a.invalidate()
	var files []core.RemoteFile
	a.asyncRun(func() error {
		var err error
		files, err = a.nutstore.List(auth, nutstoreDir)
		return err
	}, func(err error) {
		a.backup.listLoading = false
		if err != nil {
			a.notifyInSettings("读取云端备份失败：" + a.nutstoreErrText(err))
			return
		}
		a.backup.list = backupFiles(files)
		a.backup.listLoaded = true
	})
}

// restoreBackup 从云端某一份备份恢复：先二次确认（会覆盖本地数据），再执行。
func (a *App) restoreBackup(name string) {
	if a.backup.restoring {
		return
	}
	auth, ok := a.nutstoreAuth()
	if !ok {
		a.notifyInSettings("先在设置里填好坚果云账号与应用密码")
		return
	}
	a.askConfirm("从坚果云恢复",
		"确定用「"+name+"」覆盖本地数据吗？当前数据会先另存为 portal.json.pre-restore.bak，"+
			"备份里没有的项目 / 服务器 / 账号会从清单里消失。",
		"恢复", func() { a.runRestore(auth, name) })
}

// runRestore 下载选定的备份并在主线程替换本地数据，随后重置会话状态并导航。
// 替换数据放在主线程：它是整库写入，不能与界面读取并发；写入期间的短暂停顿可接受
// （恢复是罕见的主动操作，期间卡片显示「恢复中…」）。
func (a *App) runRestore(auth core.NutstoreAuth, name string) {
	a.backup.restoring = true
	a.invalidate()
	var data []byte
	a.asyncRun(func() error {
		var err error
		data, err = a.nutstore.Download(auth, nutstoreDir, name)
		return err
	}, func(err error) {
		a.backup.restoring = false
		if err != nil {
			a.notifyInSettings("恢复失败：" + a.nutstoreErrText(err))
			return
		}
		res, err := a.store.Restore(data, a.secrets.Set)
		if err != nil {
			a.notifyInSettings("恢复失败：" + a.nutstoreErrText(err))
			return
		}
		a.resetSession()
		a.router.Replace(startPath(a.store))
		msg := fmt.Sprintf("已从「%s」恢复 %d 个项目 / %d 台服务器 / %d 个账号",
			name, res.Projects, res.Servers, res.Accounts)
		if res.FailedSecrets > 0 {
			msg += fmt.Sprintf("；%d 个密码未能写回钥匙串，可在对应页面重新保存", res.FailedSecrets)
		}
		a.notifyInSettings(msg)
		a.invalidate()
	})
}

// nutstoreErrText 把底层错误转成界面可读的提示。
func (a *App) nutstoreErrText(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, core.ErrNutstoreAuth):
		return "坚果云账号或应用密码不正确（应用密码在坚果云「账户信息 → 安全选项 → 第三方应用管理」里生成）"
	case errors.Is(err, core.ErrNutstoreNotFound):
		return "云端文件不存在"
	case errors.Is(err, store.ErrNotBackupFile):
		return "这不是 Portal 的坚果云备份文件"
	case errors.Is(err, store.ErrBackupTooNew):
		return "备份来自更新版本的 Portal，请升级后再恢复"
	}
	var timeout interface{ Timeout() bool }
	if errors.As(err, &timeout) && timeout.Timeout() {
		return "网络请求超时，稍后再试"
	}
	return err.Error()
}

// StartAutoBackup 启动自动备份的检查循环（应用启动时调用一次）。
// 每 autoBackupInterval 检查一次是否该备份；已在跑时重复调用是空操作。
func (a *App) StartAutoBackup() { a.startAutoBackupLoop() }

// startAutoBackupLoop 见 StartAutoBackup。
func (a *App) startAutoBackupLoop() {
	if a.backup.stop != nil {
		return
	}
	stop := make(chan struct{})
	a.backup.stop = stop
	go func() {
		ticker := time.NewTicker(autoBackupInterval)
		defer ticker.Stop()
		a.checkAutoBackup() // 启动时先检查一次
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				a.checkAutoBackup()
			}
		}
	}()
}

// stopAutoBackupLoop 停止检查循环（退出前调用）；未启动时是空操作。
func (a *App) stopAutoBackupLoop() {
	if a.backup.stop == nil {
		return
	}
	close(a.backup.stop)
	a.backup.stop = nil
}

// checkAutoBackup 在主线程上判断并触发一次自动备份（条件见 needAutoBackup）。
// 读设置与钥匙串都放在主线程，避免后台协程碰应用状态。
func (a *App) checkAutoBackup() {
	a.postMain(func() {
		if a.backup.running || !a.nutstoreReady() {
			return
		}
		s := a.store.Settings()
		if !needAutoBackup(s.NutstoreAutoBackup, s.NutstoreAccount, true, s.LastBackupAt, time.Now()) {
			return
		}
		a.runBackup(false, true) // 自动备份默认不含密码
	})
}
