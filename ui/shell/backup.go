package shell

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	Date     string           // 备份日期（YYYY-MM-DD），来自文件名
	Document core.RemoteFile  // 元数据 JSON
	Vault    *core.RemoteFile // 同日的密码库；旧备份或未创建密码库时为空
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
func backupEntries(files []core.RemoteFile) []backupEntry {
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
func filesOfKind(files []core.RemoteFile, prefix, suffix string) []core.RemoteFile {
	out := make([]core.RemoteFile, 0, len(files))
	for _, f := range files {
		if strings.HasPrefix(f.Name, prefix) && strings.HasSuffix(f.Name, suffix) {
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
		if err := a.secrets.Set(store.NutstoreSecretRef, a.backup.passwordDraft); err != nil {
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
		if err := a.secrets.Delete(store.NutstoreSecretRef); err != nil {
			a.notifySettingsError("清除应用密码失败：" + vaultErrText(err))
			return
		}
		a.backup.passwordDraft = ""
		a.notifySettingsSuccess("已清除坚果云应用密码")
	})
}

// copyNutstorePassword 把应用密码复制到剪贴板；提示留在设置窗口。
func (a *App) copyNutstorePassword(_ *ui.Context) {
	a.copySecret(vaultOriginSettings, store.NutstoreSecretRef, "坚果云应用密码")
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
	var res store.BackupResult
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
		if res.History > 0 {
			msg += fmt.Sprintf(" / %d 条运行历史", res.History)
		}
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
func (a *App) pruneBackups(auth core.NutstoreAuth) error {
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
		var files []core.RemoteFile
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
	return backupEntry{Document: core.RemoteFile{Name: name}}, false
}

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
		var info store.BackupInfo
		a.asyncRun(func() error {
			var err error
			meta, err = a.nutstore.Download(auth, nutstoreDir, name)
			if err != nil {
				return err
			}
			info, err = store.InspectBackup(meta)
			return err
		}, func(err error) {
			a.backup.restoring = false
			a.invalidate()
			if err != nil {
				a.notifySettingsError("读取备份失败：" + a.nutstoreErrText(err))
				return
			}
			diff := store.CompareBackup(info, a.store.Projects(), a.store.Servers(), a.store.Accounts())
			msg := restoreConfirmText(name, info, diff, entry.Vault != nil, a.store.HistoryRunCount())
			vaultFile := entry.Vault
			a.askConfirm("从坚果云恢复", msg, "恢复", func() {
				a.runRestore(auth, name, meta, vaultFile)
			})
		})
	})
}

// restoreConfirmText 构造恢复前的确认文案：本地与备份的条目数对比、
// 恢复后会消失与新增的条目名，以及覆盖前的兜底、密码库与历史说明。
//
// 参数：name 是备份文件名；info 是预检结果；diff 是本地与备份的差异；
// withVault 表示云端还有同日的加密密码库，会一并恢复；
// localHistory 是本机当前的运行历史条数。
func restoreConfirmText(name string, info store.BackupInfo, diff store.BackupDiff, withVault bool,
	localHistory int) string {
	var b strings.Builder
	b.WriteString("确定用「" + name + "」覆盖本地数据吗？\n\n")
	fmt.Fprintf(&b, "当前本地：%d 个项目 / %d 台服务器 / %d 个账号\n",
		diff.LocalProjects, diff.LocalServers, diff.LocalAccounts)
	fmt.Fprintf(&b, "该备份：  %d 个项目 / %d 台服务器 / %d 个账号\n",
		diff.BackupProjects, diff.BackupServers, diff.BackupAccounts)
	if info.HistoryRuns > 0 {
		fmt.Fprintf(&b, "运行历史：本机 %d 条 → 备份 %d 条\n", localHistory, info.HistoryRuns)
	} else {
		b.WriteString("运行历史：备份里没有，本机历史保持现状\n")
	}
	if lines := restoreDiffLines(diff); len(lines) > 0 {
		b.WriteString("\n")
		b.WriteString(strings.Join(lines, "\n"))
		b.WriteString("\n")
	}
	b.WriteString("\n当前数据会先另存为 portal.json.pre-restore.bak，" +
		"备份里没有的项目 / 服务器 / 账号会从清单里消失。")
	if info.HistoryRuns > 0 {
		b.WriteString("本机历史会先另存为 history.json.pre-restore.bak，再替换为备份里的历史。")
	}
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
func restoreDiffLines(diff store.BackupDiff) []string {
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

// diffNameLimit 是确认文案里每类差异最多列出的条目数，其余以「等 N 项」收尾。
const diffNameLimit = 3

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
func (a *App) runRestore(auth core.NutstoreAuth, name string, meta []byte, vaultFile *core.RemoteFile) {
	a.backup.restoring = true
	a.invalidate()
	master := string(a.vaultMaster)
	var vaultData []byte
	var info store.BackupInfo
	a.asyncRun(func() error {
		var err error
		info, err = store.InspectBackup(meta)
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
			return core.VerifyVault(vaultData, master)
		}
		return nil
	}, func(err error) {
		a.backup.restoring = false
		if err != nil {
			if errors.Is(err, core.ErrVaultAuth) {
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
		switch {
		case res.HistoryRuns > 0:
			msg += fmt.Sprintf("；已一并恢复 %d 条运行历史", res.HistoryRuns)
		case info.HistoryRuns == 0:
			msg += "；这份备份不含运行历史，本机历史保持现状"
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
	if err := core.ReplaceVaultFile(path, data); err != nil {
		return err
	}
	v, err := core.OpenVault(path)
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
func (a *App) rebindVault(v *core.Vault) {
	if a.secretRouter != nil {
		a.secretRouter.UseVault(v)
		return
	}
	a.secretRouter = core.NewSecretRouter(a.keychain, v, nil)
	a.secrets = a.secretRouter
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
