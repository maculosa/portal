package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// 备份格式的标识与版本：写入备份文件的 format / version 字段。
// 它独立于 portal.json 的 Version（数据结构版本），形状变化时递增。
const (
	// BackupFormat 是坚果云备份文件的 format 值。
	BackupFormat = "portal-backup"
	// BackupVersion 是当前备份格式版本。
	// v2 起备份只含元数据；密码由独立的加密密码库文件承载（见 ui/shell 的备份流程）。
	// v3 起在同一份备份文件里附带任务运行历史（history 字段）。
	BackupVersion = 3
)

// preRestoreName 是恢复前的本地兜底文件名：恢复会覆盖 portal.json，
// 覆盖前先把当前内容另存一份（固定名，只保留最近一次）。
const preRestoreName = "portal.json.pre-restore.bak"

// historyPreRestoreName 是恢复历史前的兜底文件名：备份带历史时，
// 覆盖 history.json 前先把当前历史另存一份（固定名，只保留最近一次）。
const historyPreRestoreName = "history.json.pre-restore.bak"

var (
	// ErrNotBackupFile 表示文件不是 Portal 的坚果云备份（格式或内容不符）。
	ErrNotBackupFile = errors.New("store: not a portal backup file")
	// ErrBackupTooNew 表示备份来自更新版本的 Portal（备份格式或数据结构版本更高）。
	ErrBackupTooNew = errors.New("store: backup is newer than this version")
)

// SecretWriter 按钥匙串引用名写入一条密码（恢复含密码的备份时注入）。
type SecretWriter func(ref, password string) error

// BackupDoc 是坚果云备份文件的根结构。
type BackupDoc struct {
	// Format 固定为 BackupFormat，供恢复时识别文件类型。
	Format string `json:"format"`
	// Version 是备份格式版本（BackupVersion）。
	Version int `json:"version"`
	// CreatedAt 是备份时间。
	CreatedAt time.Time `json:"createdAt"`
	// IncludeSecrets 只在读取 v1 旧备份时有意义：文件里是否带明文密码。
	IncludeSecrets bool `json:"includeSecrets"`
	// Document 是 portal.json 的完整内容（原样嵌入，恢复时按当前结构解析并迁移）。
	Document json.RawMessage `json:"document"`
	// History 是 history.json 的完整内容（v3 起附带）；旧备份或没有历史时省略。
	History json.RawMessage `json:"history,omitempty"`
	// Secrets 只在读取 v1 旧备份时出现：明文密码，键为钥匙串引用名；
	// v2 起不再写入（密码在独立的加密库文件里）。
	Secrets map[string]string `json:"secrets,omitempty"`
}

// BackupResult 是一次备份的产物与统计。
type BackupResult struct {
	// Data 是备份 JSON 文本（两空格缩进 + 末尾换行），可直接上传。
	Data []byte
	// Projects、Servers、Accounts 是备份到的条目数。
	Projects, Servers, Accounts int
	// History 是附带进备份的运行历史条数（0 表示没有历史）。
	History int
}

// BackupInfo 是恢复前的预检结果：版本、时间、是否含旧格式的明文密码与条目数。
type BackupInfo struct {
	// Version 是备份格式版本（1 / 2 / 3）。
	Version int
	// CreatedAt 是备份生成时间。
	CreatedAt time.Time
	// HasPlaintextSecrets 表明这是带 secrets 的 v1 旧备份。
	HasPlaintextSecrets bool
	// Projects、Servers、Accounts 是备份里的条目数。
	Projects, Servers, Accounts int
	// HistoryRuns 是备份附带的运行历史条数；0 表示这份备份不含历史。
	HistoryRuns int
	// ProjectRefs、ServerRefs、AccountRefs 是备份里的条目标识与显示名，
	// 供恢复前与本地数据对比差异；长度与上面的数量一致。
	ProjectRefs, ServerRefs, AccountRefs []BackupEntryRef
}

// BackupEntryRef 是一个条目的标识与显示名，用于恢复前对比本地与备份。
type BackupEntryRef struct {
	// ID 是条目的稳定标识：两侧 ID 相同才算同一条目。
	// 跨机器的备份 ID 必然不同，恢复后条目会被整体替换。
	ID string
	// Name 是显示名，仅用于确认文案；为空时展示回退到 ID。
	Name string
}

// BackupDiff 是本地数据与一份备份之间的条目差异。
//
// 差异按 ID 判定：只在本地出现的条目恢复后会消失，只在备份里出现的会新增。
// 名称只用于展示，不参与判定。
type BackupDiff struct {
	// LocalProjects、BackupProjects 等是两侧的条目数，用于确认文案的数量对比。
	LocalProjects, BackupProjects int
	LocalServers, BackupServers   int
	LocalAccounts, BackupAccounts int

	// Lost* 是恢复后会消失的条目名；Gained* 是恢复后会新增的条目名。
	LostProjects, GainedProjects []string
	LostServers, GainedServers   []string
	LostAccounts, GainedAccounts []string
}

// IsClean 报告两侧条目集合是否完全一致（没有会消失或新增的条目）。
func (d BackupDiff) IsClean() bool {
	return len(d.LostProjects) == 0 && len(d.GainedProjects) == 0 &&
		len(d.LostServers) == 0 && len(d.GainedServers) == 0 &&
		len(d.LostAccounts) == 0 && len(d.GainedAccounts) == 0
}

// CompareBackup 计算本地数据与一份备份的条目差异，供恢复前的确认文案使用。
// 纯函数，便于单测。
//
// 参数：info 来自 InspectBackup；projects / servers / accounts 是本地当前清单
// （一般直接传 Store 的 Projects / Servers / Accounts）。
// 返回：两侧数量与按 ID 判定出的消失 / 新增条目名。
func CompareBackup(info BackupInfo, projects []Project, servers []Server, accounts []Account) BackupDiff {
	diff := BackupDiff{
		LocalProjects:  len(projects),
		BackupProjects: info.Projects,
		LocalServers:   len(servers),
		BackupServers:  info.Servers,
		LocalAccounts:  len(accounts),
		BackupAccounts: info.Accounts,
	}
	localProjects := make([]BackupEntryRef, 0, len(projects))
	for _, p := range projects {
		localProjects = append(localProjects, BackupEntryRef{ID: p.ID, Name: p.Name})
	}
	localServers := make([]BackupEntryRef, 0, len(servers))
	for _, s := range servers {
		localServers = append(localServers, BackupEntryRef{ID: s.ID, Name: s.Name})
	}
	localAccounts := make([]BackupEntryRef, 0, len(accounts))
	for _, ac := range accounts {
		localAccounts = append(localAccounts, BackupEntryRef{ID: ac.ID, Name: ac.Name})
	}
	diff.LostProjects, diff.GainedProjects = diffRefs(localProjects, info.ProjectRefs)
	diff.LostServers, diff.GainedServers = diffRefs(localServers, info.ServerRefs)
	diff.LostAccounts, diff.GainedAccounts = diffRefs(localAccounts, info.AccountRefs)
	return diff
}

// diffRefs 对比两组条目：lost 是只在 local 里的名称，gained 是只在 backup 里的名称。
// 结果保持各自来源列表的顺序，便于与界面中的清单顺序一致。
func diffRefs(local, backup []BackupEntryRef) (lost, gained []string) {
	inBackup := make(map[string]bool, len(backup))
	for _, r := range backup {
		inBackup[r.ID] = true
	}
	inLocal := make(map[string]bool, len(local))
	for _, r := range local {
		inLocal[r.ID] = true
	}
	for _, r := range local {
		if !inBackup[r.ID] {
			lost = append(lost, refName(r))
		}
	}
	for _, r := range backup {
		if !inLocal[r.ID] {
			gained = append(gained, refName(r))
		}
	}
	return lost, gained
}

// refName 返回条目的展示名；名称为空时回退到 ID，避免确认文案里出现空项。
func refName(r BackupEntryRef) string {
	if name := strings.TrimSpace(r.Name); name != "" {
		return name
	}
	return r.ID
}

// RestoreResult 是一次恢复的统计。
type RestoreResult struct {
	// Projects、Servers、Accounts 是恢复后的条目数。
	Projects, Servers, Accounts int
	// BackupAt 是这份备份的生成时间。
	BackupAt time.Time
	// IncludeSecrets 表明这份备份是否带明文密码。
	IncludeSecrets bool
	// SecretCount、FailedSecrets 是写回钥匙串的成功条数与失败条数。
	SecretCount, FailedSecrets int
	// HistoryRuns 是随备份恢复的运行历史条数；0 表示备份不含历史，本机历史保持原样。
	HistoryRuns int
}

// Backup 构建备份文档：整库元数据 + 任务运行历史，不含任何密码。
//
// 坚果云自身的配置（账号、自动备份开关、上次备份记录）是本机配置而非数据，
// 在备份里置零：否则恢复一份旧备份会把账号配置抹掉、备份功能随之失效（见 Restore）。
// 应用密码本身也不进备份文件（它是上传这份文件所用的凭据）。
// 密码由调用方另行上传加密后的密码库文件（密文，云端无法读取）。
// 历史独立于 portal.json 存放，这里原样嵌入 history 字段，恢复时一并写回。
func (s *Store) Backup() (BackupResult, error) {
	doc := s.doc
	doc.Settings = stripNutstoreSettings(doc.Settings)
	raw, err := json.Marshal(doc)
	if err != nil {
		return BackupResult{}, err
	}
	// 没有历史时不写 history 字段：恢复端把「没有该字段」视为本机历史保持现状，
	// 免得一份空历史把另一台机器上已有的历史清掉。
	var historyRaw json.RawMessage
	if len(s.history.Runs) > 0 {
		historyRaw, err = json.Marshal(s.history)
		if err != nil {
			return BackupResult{}, err
		}
	}
	res := BackupResult{
		Projects: len(doc.Projects),
		Servers:  len(doc.Servers),
		Accounts: len(doc.Accounts),
		History:  len(s.history.Runs),
	}
	out := BackupDoc{
		Format:    BackupFormat,
		Version:   BackupVersion,
		CreatedAt: time.Now(),
		Document:  raw,
		History:   historyRaw,
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return BackupResult{}, err
	}
	res.Data = append(data, '\n')
	return res, nil
}

// InspectBackup 预检一份备份：校验格式与版本，返回版本、时间、是否含旧格式明文密码
// 与条目数。恢复前用它决定提示文案；错误与 Restore 一致。
func InspectBackup(data []byte) (BackupInfo, error) {
	var doc BackupDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return BackupInfo{}, fmt.Errorf("%w：%v", ErrNotBackupFile, err)
	}
	if doc.Format != BackupFormat {
		return BackupInfo{}, ErrNotBackupFile
	}
	if doc.Version > BackupVersion {
		return BackupInfo{}, ErrBackupTooNew
	}
	var inner Document
	if err := json.Unmarshal(doc.Document, &inner); err != nil {
		return BackupInfo{}, fmt.Errorf("%w：%v", ErrNotBackupFile, err)
	}
	if inner.Version > Version {
		return BackupInfo{}, ErrBackupTooNew
	}
	historyRuns, err := inspectBackupHistory(doc.History)
	if err != nil {
		return BackupInfo{}, err
	}
	return BackupInfo{
		Version:             doc.Version,
		CreatedAt:           doc.CreatedAt,
		HasPlaintextSecrets: len(doc.Secrets) > 0,
		Projects:            len(inner.Projects),
		Servers:             len(inner.Servers),
		Accounts:            len(inner.Accounts),
		HistoryRuns:         historyRuns,
		ProjectRefs:         backupProjectRefs(inner.Projects),
		ServerRefs:          backupServerRefs(inner.Servers),
		AccountRefs:         backupAccountRefs(inner.Accounts),
	}, nil
}

// inspectBackupHistory 校验备份附带的历史并返回记录条数。
//
// 参数：raw 是备份的 history 字段，旧备份（v2 及以前）为空。
// 返回：历史条数；解析失败或历史数据版本更高时返回对应的备份错误。
func inspectBackupHistory(raw json.RawMessage) (int, error) {
	if len(raw) == 0 {
		return 0, nil
	}
	var hist historyDocument
	if err := json.Unmarshal(raw, &hist); err != nil {
		return 0, fmt.Errorf("%w：备份里的历史数据无法解析", ErrNotBackupFile)
	}
	if hist.Version > HistoryVersion {
		return 0, ErrBackupTooNew
	}
	return len(hist.Runs), nil
}

// backupProjectRefs 提取备份里的项目条目（保持备份内顺序）。
func backupProjectRefs(list []Project) []BackupEntryRef {
	refs := make([]BackupEntryRef, 0, len(list))
	for _, p := range list {
		refs = append(refs, BackupEntryRef{ID: p.ID, Name: p.Name})
	}
	return refs
}

// backupServerRefs 提取备份里的服务器条目（保持备份内顺序）。
func backupServerRefs(list []Server) []BackupEntryRef {
	refs := make([]BackupEntryRef, 0, len(list))
	for _, s := range list {
		refs = append(refs, BackupEntryRef{ID: s.ID, Name: s.Name})
	}
	return refs
}

// backupAccountRefs 提取备份里的账号条目（保持备份内顺序）。
func backupAccountRefs(list []Account) []BackupEntryRef {
	refs := make([]BackupEntryRef, 0, len(list))
	for _, ac := range list {
		refs = append(refs, BackupEntryRef{ID: ac.ID, Name: ac.Name})
	}
	return refs
}

// stripNutstoreSettings 返回清掉坚果云本机配置的设置（供备份使用）。
func stripNutstoreSettings(s Settings) Settings {
	s.NutstoreAccount = ""
	s.NutstoreAutoBackup = false
	s.LastBackupAt = time.Time{}
	s.LastBackupOK = false
	return s
}

// Restore 用备份文件的内容替换本地数据。
//
// 顺序：校验格式与版本（含备份附带的历史）→ 把当前 portal.json 另存为
// portal.json.pre-restore.bak（固定名，只留最近一次；这一步失败就中止，不覆盖现有数据）
// → 按与 Load 相同的路径解析文档结构并迁移 → 写盘 →（备份带历史时）把当前历史另存为
// history.json.pre-restore.bak 后写回历史 →（仅 v1 旧备份）逐条把明文密码写回密码存储。
//
// 坚果云自身的配置不被覆盖：备份里是零值，这里保留本机现值。
// 备份不含历史时本机历史保持原样（与密码库缺失时的处理一致）。
// 写密码失败只计数、不阻断：数据已经恢复，失败条数由调用方提示用户。
func (s *Store) Restore(data []byte, write SecretWriter) (RestoreResult, error) {
	var doc BackupDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return RestoreResult{}, fmt.Errorf("%w：%v", ErrNotBackupFile, err)
	}
	if doc.Format != BackupFormat {
		return RestoreResult{}, ErrNotBackupFile
	}
	if doc.Version > BackupVersion {
		return RestoreResult{}, ErrBackupTooNew
	}
	restored := Document{}
	if err := json.Unmarshal(doc.Document, &restored); err != nil {
		return RestoreResult{}, fmt.Errorf("%w：%v", ErrNotBackupFile, err)
	}
	if restored.Version > Version {
		return RestoreResult{}, ErrBackupTooNew
	}
	if err := checkRefIDs(restored); err != nil {
		return RestoreResult{}, err
	}
	var restoredHistory *historyDocument
	if len(doc.History) > 0 {
		hist := historyDocument{}
		if err := json.Unmarshal(doc.History, &hist); err != nil {
			return RestoreResult{}, fmt.Errorf("%w：备份里的历史数据无法解析", ErrNotBackupFile)
		}
		if hist.Version > HistoryVersion {
			return RestoreResult{}, ErrBackupTooNew
		}
		if hist.Version <= 0 {
			hist.Version = HistoryVersion
		}
		// 空历史与「备份里没有历史」同等对待：不覆盖本机已有历史。
		if len(hist.Runs) > 0 {
			restoredHistory = &hist
		}
	}

	if err := s.savePreRestore(); err != nil {
		return RestoreResult{}, err
	}

	keep := s.doc.Settings // 本机的坚果云配置（备份里是零值，不能跟着被抹掉）
	s.doc = restored
	s.doc.Settings.NutstoreAccount = keep.NutstoreAccount
	s.doc.Settings.NutstoreAutoBackup = keep.NutstoreAutoBackup
	s.doc.Settings.LastBackupAt = keep.LastBackupAt
	s.doc.Settings.LastBackupOK = keep.LastBackupOK
	s.migrateV1(doc.Document) // 与 Load 同一路径：旧结构备份也能恢复
	s.applyDefaults()
	if err := s.Save(); err != nil {
		return RestoreResult{}, fmt.Errorf("写入恢复数据失败：%w", err)
	}
	historyRuns := 0
	if restoredHistory != nil {
		if err := s.savePreRestoreHistory(); err != nil {
			return RestoreResult{}, err
		}
		s.history = *restoredHistory
		s.trimRuns() // 防御备份被手工改过：恢复时仍遵守当前保留上限
		if err := s.SaveHistory(); err != nil {
			return RestoreResult{}, fmt.Errorf("写入恢复历史失败：%w", err)
		}
		historyRuns = len(s.history.Runs)
	}

	res := RestoreResult{
		Projects:       len(s.doc.Projects),
		Servers:        len(s.doc.Servers),
		Accounts:       len(s.doc.Accounts),
		BackupAt:       doc.CreatedAt,
		IncludeSecrets: doc.IncludeSecrets,
		HistoryRuns:    historyRuns,
	}
	// v2 起密码在独立的加密库文件里，备份信封不再收密码；
	// 只有 v1 旧备份才需要把明文密码写回。
	if doc.Version > 1 || write == nil {
		return res, nil
	}
	// 按引用名排序后写入，行为确定（便于测试与排查）。
	refs := make([]string, 0, len(doc.Secrets))
	for ref := range doc.Secrets {
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	for _, ref := range refs {
		if err := write(ref, doc.Secrets[ref]); err != nil {
			res.FailedSecrets++
			continue
		}
		res.SecretCount++
	}
	return res, nil
}

// savePreRestore 把当前 portal.json 另存为恢复前的兜底文件。
// 数据文件还不存在（首次启动）时无需兜底，直接返回。
func (s *Store) savePreRestore() error {
	cur, err := os.ReadFile(filepath.Join(s.dir, fileName))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("读取当前数据失败：%w", err)
	}
	if err := os.WriteFile(filepath.Join(s.dir, preRestoreName), cur, 0o600); err != nil {
		return fmt.Errorf("另存当前数据失败：%w", err)
	}
	return nil
}

// savePreRestoreHistory 把当前 history.json 另存为恢复前的兜底文件。
// 历史文件还不存在（从未运行过任务）时无需兜底，直接返回。
func (s *Store) savePreRestoreHistory() error {
	cur, err := os.ReadFile(filepath.Join(s.dir, historyFileName))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("读取当前历史失败：%w", err)
	}
	if err := os.WriteFile(filepath.Join(s.dir, historyPreRestoreName), cur, 0o600); err != nil {
		return fmt.Errorf("另存当前历史失败：%w", err)
	}
	return nil
}

// checkRefIDs 校验备份里的服务器 / 面板 / 凭据 ID 能安全参与钥匙串引用名拼接。
// 引用名靠冒号连接各段（server:<服务器ID>:panel:<面板ID>），ID 里若带冒号就可能与
// 另一条引用撞成同一个名字，让密码读写跨条目错位；空 ID 也会撞名，一并拒绝。
func checkRefIDs(doc Document) error {
	bad := func(kind string) error {
		return fmt.Errorf("%w：备份里的%s ID 非法", ErrNotBackupFile, kind)
	}
	for _, srv := range doc.Servers {
		if !validRefID(srv.ID) {
			return bad("服务器")
		}
		for _, panel := range srv.Panels {
			if !validRefID(panel.ID) {
				return bad("面板")
			}
		}
	}
	for _, acc := range doc.Accounts {
		for _, cred := range acc.Credentials {
			if !validRefID(cred.ID) {
				return bad("凭据")
			}
		}
	}
	return nil
}

// validRefID 判断 ID 是否可用于引用名：非空且不含分隔符冒号。
func validRefID(id string) bool {
	return id != "" && !strings.Contains(id, ":")
}
