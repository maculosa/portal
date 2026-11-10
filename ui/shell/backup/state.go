// 文件：state.go
// 功能：坚果云备份模块的状态模型与纯逻辑（文件名、清单聚合、自动备份条件、恢复文案）。
// 作者：Portal
// 日期：2026-11-09

package backup

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"cc.banmao.portal/portal/internal/platform/webdav"
	"cc.banmao.portal/portal/internal/storage"
)

// 坚果云备份的位置与保留策略（导出名供宿主测试与视图引用）。
const (
	// NutstoreDir 是坚果云上的备份目录（WebDAV 根下）。
	NutstoreDir = "Portal"
	// BackupFilePrefix / BackupFileSuffix 是元数据备份文件名「portal-backup-2026-10-14.json」的两端；
	// VaultFilePrefix / VaultFileSuffix 是同日的加密密码库「portal-vault-2026-10-14.portalvault」。
	// 名称里的日期是 YYYY-MM-DD，字典序即时间序。
	BackupFilePrefix = "portal-backup-"
	BackupFileSuffix = ".json"
	VaultFilePrefix  = "portal-vault-"
	VaultFileSuffix  = ".portalvault"
	// BackupKeep 是云端保留的份数（两类文件各自保留）：上传成功后，更早的会被删掉。
	BackupKeep = 7
	// autoBackupInterval 是自动备份的检查间隔，autoBackupEvery 是两次自动备份的最小间隔。
	// 用「短间隔轮询 + 间隔判断」而不是长定时器：休眠唤醒后能自然补上一次，条件也便于单测。
	autoBackupInterval = 30 * time.Minute
	autoBackupEvery    = 24 * time.Hour
	// diffNameLimit 是确认文案里每类差异最多列出的条目数，其余以「等 N 项」收尾。
	diffNameLimit = 3
)

// State 是坚果云备份的会话状态（都不落盘）。
// 成员：PasswordDraft 应用密码输入草稿（点「保存」才写密码存储）；
// Running 备份进行中（同一时间只允许一个）；List 云端备份列表（按日期聚合，展开后加载）；
// ListLoading 列表加载中；ListLoaded 列表是否已加载过（「查看云端备份」按需加载）；
// Restoring 恢复进行中；Stop 自动备份循环的停止信号；nil 表示未启动。
type State struct {
	PasswordDraft string
	Running       bool
	List          []Entry
	ListLoading   bool
	ListLoaded    bool
	Restoring     bool
	Stop          chan struct{}
}

// Entry 是云端同一天的一组备份：元数据 + 可选的加密密码库。
// 旧备份只有元数据；v2 起每次备份都附带密码库（未创建密码库时除外）。
type Entry struct {
	Date     string             // 备份日期（YYYY-MM-DD），来自文件名
	Document webdav.RemoteFile  // 元数据 JSON
	Vault    *webdav.RemoteFile // 同日的密码库；旧备份或未创建密码库时为空
}

// FileName 返回某一天的元数据备份文件名。
//
// 参数：
//   - t：备份日期。
//
// 返回：形如「portal-backup-2026-10-14.json」的文件名。
func FileName(t time.Time) string {
	return BackupFilePrefix + t.Format("2006-01-02") + BackupFileSuffix
}

// VaultBackupName 返回某一天的密码库备份文件名。
//
// 参数：
//   - t：备份日期。
//
// 返回：形如「portal-vault-2026-10-14.portalvault」的文件名。
func VaultBackupName(t time.Time) string {
	return VaultFilePrefix + t.Format("2006-01-02") + VaultFileSuffix
}

// NeedAutoBackup 判断是否该跑一次自动备份：开关打开、填了账号、钥匙串里有应用密码、
// 且距上次尝试已满 autoBackupEvery。纯函数，便于单测。
//
// 参数：
//   - enabled：自动备份开关；
//   - account：坚果云账号；
//   - hasPassword：钥匙串里是否已有应用密码；
//   - last：上次备份尝试时间；
//   - now：当前时间。
//
// 返回：需要自动备份时为 true。
func NeedAutoBackup(enabled bool, account string, hasPassword bool, last, now time.Time) bool {
	if !enabled || strings.TrimSpace(account) == "" || !hasPassword {
		return false
	}
	return now.Sub(last) >= autoBackupEvery
}

// backupDateOf 从元数据文件名里取出日期；不是元数据备份时返回 false。
func backupDateOf(name string) (string, bool) {
	return trimBackupName(name, BackupFilePrefix, BackupFileSuffix)
}

// vaultDateOf 从密码库文件名里取出日期；不是密码库备份时返回 false。
func vaultDateOf(name string) (string, bool) {
	return trimBackupName(name, VaultFilePrefix, VaultFileSuffix)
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

// Entries 把列目录的结果按日期聚合成恢复列表：元数据与同日密码库配对，
// 只有密码库、没有元数据的（无法恢复元数据）忽略；按日期倒序，最新的在最前。
//
// 参数：
//   - files：云端目录的文件清单。
//
// 返回：按日期倒序的备份条目。
func Entries(files []webdav.RemoteFile) []Entry {
	byDate := map[string]*Entry{}
	entry := func(date string) *Entry {
		e := byDate[date]
		if e == nil {
			e = &Entry{Date: date}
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
	out := make([]Entry, 0, len(byDate))
	for _, e := range byDate {
		if e.Document.Name == "" {
			continue // 没有元数据就没法恢复清单
		}
		out = append(out, *e)
	}
	slices.SortFunc(out, func(a, b Entry) int { return strings.Compare(b.Date, a.Date) })
	return out
}

// filesOfKind 从列目录结果里取出某类文件，按名称倒序（最新的在最前）。
func filesOfKind(files []webdav.RemoteFile, prefix, suffix string) []webdav.RemoteFile {
	out := make([]webdav.RemoteFile, 0, len(files))
	for _, f := range files {
		if strings.HasPrefix(f.Name, prefix) && strings.HasSuffix(f.Name, suffix) {
			out = append(out, f)
		}
	}
	slices.SortFunc(out, func(a, b webdav.RemoteFile) int { return strings.Compare(b.Name, a.Name) })
	return out
}

// restoreConfirmText 构造恢复前的确认文案：本地与备份的条目数对比、
// 恢复后会消失与新增的条目名，以及覆盖前的兜底与密码库说明。
//
// 参数：name 是备份文件名；info 是预检结果；diff 是本地与备份的差异；
// withVault 表示云端还有同日的加密密码库，会一并恢复；vaultFile 是本地密码库文件名
// （用于「当前密码库先另存」的说明）。
func restoreConfirmText(name string, info storage.BackupInfo, diff storage.BackupDiff,
	withVault bool, vaultFile string) string {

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
			vaultFile + ".pre-restore.bak。")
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
