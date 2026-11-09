// 文件：backup.go
// 功能：备份命名、列表、自动备份循环与状态文案。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"slices"
	"strings"
	"time"

	"portal/internal/platform"
)

// 坚果云备份的位置与保留策略。
const (
	// nutstoreDir 是坚果云上的备份目录（WebDAV 根下）。
	nutstoreDir = "Portal"
	// backupFilePrefix / backupFileSuffix 是元数据备份文件名「portal-backup-2026-10-14.json」的两端；
	// vaultFilePrefix / vaultFileSuffix 是同日的加密密码库「portal-vault-2026-10-14.portalvault」。
	// 名称里的日期是 YYYY-MM-DD，字典序即时间序。
	backupFilePrefix = "portal-backup-"
	backupFileSuffix = ".json"
	vaultFilePrefix  = "portal-vault-"
	vaultFileSuffix  = ".portalvault"
	// backupKeep 是云端保留的份数（两类文件各自保留）：上传成功后，更早的会被删掉。
	backupKeep = 7
	// autoBackupInterval 是自动备份的检查间隔，autoBackupEvery 是两次自动备份的最小间隔。
	// 用「短间隔轮询 + 间隔判断」而不是长定时器：休眠唤醒后能自然补上一次，条件也便于单测。
	autoBackupInterval = 30 * time.Minute
	autoBackupEvery    = 24 * time.Hour
)

// backupState 是坚果云备份的会话状态（都不落盘）。
type backupState struct {
	passwordDraft string        // 应用密码输入草稿（点「保存」才写密码存储）
	running       bool          // 备份进行中（同一时间只允许一个）
	list          []backupEntry // 云端备份列表（按日期聚合，展开后加载）
	listLoading   bool          // 列表加载中
	listLoaded    bool          // 列表是否已加载过（「查看云端备份」按需加载）
	restoring     bool          // 恢复进行中
	stop          chan struct{} // 自动备份循环的停止信号；nil 表示未启动
}

// backupEntry 是云端同一天的一组备份：元数据 + 可选的加密密码库。
// 旧备份只有元数据；v2 起每次备份都附带密码库（未创建密码库时除外）。
type backupEntry struct {
	Date     string               // 备份日期（YYYY-MM-DD），来自文件名
	Document platform.RemoteFile  // 元数据 JSON
	Vault    *platform.RemoteFile // 同日的密码库；旧备份或未创建密码库时为空
}

// backupFileName 返回某一天的元数据备份文件名。
func backupFileName(t time.Time) string {
	return backupFilePrefix + t.Format("2006-01-02") + backupFileSuffix
}

// vaultBackupName 返回某一天的密码库备份文件名。
func vaultBackupName(t time.Time) string {
	return vaultFilePrefix + t.Format("2006-01-02") + vaultFileSuffix
}

// needAutoBackup 判断是否该跑一次自动备份：开关打开、填了账号、钥匙串里有应用密码、
// 且距上次尝试已满 autoBackupEvery。纯函数，便于单测。
func needAutoBackup(enabled bool, account string, hasPassword bool, last, now time.Time) bool {
	if !enabled || strings.TrimSpace(account) == "" || !hasPassword {
		return false
	}
	return now.Sub(last) >= autoBackupEvery
}

// backupDateOf 从元数据文件名里取出日期；不是元数据备份时返回 false。
func backupDateOf(name string) (string, bool) {
	return trimBackupName(name, backupFilePrefix, backupFileSuffix)
}

// vaultDateOf 从密码库文件名里取出日期；不是密码库备份时返回 false。
func vaultDateOf(name string) (string, bool) {
	return trimBackupName(name, vaultFilePrefix, vaultFileSuffix)
}

// trimBackupName 校验前缀 / 后缀与日期格式，返回中间的日期部分。
func trimBackupName(name, prefix, suffix string) (string, bool) {
	if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, suffix) {
		return "", false
	}
	date := strings.TrimSuffix(strings.TrimPrefix(name, prefix), suffix)
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return "", false
	}
	return date, true
}

// backupEntries 把列目录的结果按日期聚合成恢复列表：元数据与同日密码库配对，
// 只有密码库、没有元数据的（无法恢复元数据）忽略；按日期倒序，最新的在最前。
func backupEntries(files []platform.RemoteFile) []backupEntry {
	byDate := map[string]*backupEntry{}
	entry := func(date string) *backupEntry {
		e := byDate[date]
		if e == nil {
			e = &backupEntry{Date: date}
			byDate[date] = e
		}
		return e
	}
	for _, f := range files {
		if date, ok := backupDateOf(f.Name); ok {
			entry(date).Document = f
			continue
		}
		if date, ok := vaultDateOf(f.Name); ok {
			vault := f
			entry(date).Vault = &vault
		}
	}
	out := make([]backupEntry, 0, len(byDate))
	for _, e := range byDate {
		if e.Document.Name == "" {
			continue // 没有元数据就没法恢复清单
		}
		out = append(out, *e)
	}
	slices.SortFunc(out, func(a, b backupEntry) int { return strings.Compare(b.Date, a.Date) })
	return out
}

// filesOfKind 从列目录结果里取出某类文件，按名称倒序（最新的在最前）。
func filesOfKind(files []platform.RemoteFile, prefix, suffix string) []platform.RemoteFile {
	out := make([]platform.RemoteFile, 0, len(files))
	for _, f := range files {
		if strings.HasPrefix(f.Name, prefix) && strings.HasSuffix(f.Name, suffix) {
			out = append(out, f)
		}
	}
	slices.SortFunc(out, func(a, b platform.RemoteFile) int { return strings.Compare(b.Name, a.Name) })
	return out
}

// autoBackupPaused 报告自动备份是否因密码库锁定而暂停。
// 托管主密码时启动会自动解锁，锁定说明自动解锁失败或已闲置锁回，同样按暂停处理。
func (a *App) autoBackupPaused() bool {
	return a.store.Settings().NutstoreAutoBackup && a.vaultLocked()
}

// backupStatusText 返回卡片上的状态小字：进行中 / 未配置 / 自动备份暂停 / 上次备份结果。
func (a *App) backupStatusText() string {
	s := a.store.Settings()
	switch {
	case a.backup.running:
		return "备份中…"
	case a.backup.restoring:
		return "恢复中…"
	case a.autoBackupPaused():
		return "密码库已锁定，自动备份暂停（解锁后恢复）"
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

// backupNow 是「立即备份」的入口：锁定态先解锁，解锁后再校验应用密码并备份。
func (a *App) backupNow() {
	if a.backup.running {
		return
	}
	a.withUnlocked(vaultOriginSettings, "备份密码", func() {
		if !a.nutstoreReady() {
			a.notifySettingsError("先在设置里填好坚果云账号与应用密码")
			return
		}
		a.runBackup(false)
	})
}

// loadBackupList 异步拉取云端备份列表并写回会话状态。
// 应用密码存在密码库里，锁定态先解锁再列目录。
func (a *App) loadBackupList() {
	if a.backup.listLoading {
		return
	}
	a.withUnlocked(vaultOriginSettings, "查看云端备份", func() {
		auth, ok := a.nutstoreAuth()
		if !ok {
			a.notifySettingsError("先在设置里填好坚果云账号与应用密码")
			return
		}
		a.backup.listLoading = true
		a.invalidate()
		var files []platform.RemoteFile
		a.asyncRun(func() error {
			var err error
			files, err = a.nutstore.List(auth, nutstoreDir)
			return err
		}, func(err error) {
			a.backup.listLoading = false
			if err != nil {
				a.notifySettingsError("读取云端备份失败：" + a.nutstoreErrText(err))
				return
			}
			a.backup.list = backupEntries(files)
			a.backup.listLoaded = true
		})
	})
}

// backupEntry 按元数据文件名找列表里的聚合项；找不到时返回只有元数据的空项。
func (a *App) backupEntry(name string) (backupEntry, bool) {
	for _, e := range a.backup.list {
		if e.Document.Name == name {
			return e, true
		}
	}
	return backupEntry{Document: platform.RemoteFile{Name: name}}, false
}

// diffNameLimit 是确认文案里每类差异最多列出的条目数，其余以「等 N 项」收尾。
const diffNameLimit = 3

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
		if a.vaultLocked() {
			return // 锁定态读不到应用密码，也按约定暂停自动备份（状态小字会说明）
		}
		s := a.store.Settings()
		if !needAutoBackup(s.NutstoreAutoBackup, s.NutstoreAccount, true, s.LastBackupAt, time.Now()) {
			return
		}
		a.runBackup(true)
	})
}
