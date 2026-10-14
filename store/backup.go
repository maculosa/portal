package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// 备份格式的标识与版本：写入备份文件的 format / version 字段。
// 它独立于 portal.json 的 Version（数据结构版本），形状变化时递增。
const (
	// BackupFormat 是坚果云备份文件的 format 值。
	BackupFormat = "portal-backup"
	// BackupVersion 是当前备份格式版本。
	BackupVersion = 1
)

// preRestoreName 是恢复前的本地兜底文件名：恢复会覆盖 portal.json，
// 覆盖前先把当前内容另存一份（固定名，只保留最近一次）。
const preRestoreName = "portal.json.pre-restore.bak"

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
	// IncludeSecrets 表明文件里是否带明文密码。
	IncludeSecrets bool `json:"includeSecrets"`
	// Document 是 portal.json 的完整内容（原样嵌入，恢复时按当前结构解析并迁移）。
	Document json.RawMessage `json:"document"`
	// Secrets 是明文密码，键为钥匙串引用名（server:<ID>:ssh 等）；不含密码时省略。
	Secrets map[string]string `json:"secrets,omitempty"`
}

// BackupResult 是一次备份的产物与统计。
type BackupResult struct {
	// Data 是备份 JSON 文本（两空格缩进 + 末尾换行），可直接上传。
	Data []byte
	// Projects、Servers、Accounts 是备份到的条目数。
	Projects, Servers, Accounts int
	// MissingSecrets 是未读到的密码项数（含从未设置过的）；不含密码时为 0。
	MissingSecrets int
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
}

// Backup 构建备份文档：整库数据 +（可选）明文密码。
//
// 坚果云自身的配置（账号、自动备份开关、上次备份记录）是本机配置而非数据，
// 在备份里置零：否则恢复一份旧备份会把账号配置抹掉、备份功能随之失效（见 Restore）。
// 应用密码本身也不进备份文件（它是上传这份文件所用的凭据）。
// includeSecrets 为真时逐项读取整库密码，读不到的项留空并计入 MissingSecrets。
func (s *Store) Backup(includeSecrets bool, lookup SecretLookup) (BackupResult, error) {
	doc := s.doc
	doc.Settings = stripNutstoreSettings(doc.Settings)
	raw, err := json.Marshal(doc)
	if err != nil {
		return BackupResult{}, err
	}
	res := BackupResult{
		Projects: len(doc.Projects),
		Servers:  len(doc.Servers),
		Accounts: len(doc.Accounts),
	}
	out := BackupDoc{
		Format:         BackupFormat,
		Version:        BackupVersion,
		CreatedAt:      time.Now(),
		IncludeSecrets: includeSecrets,
		Document:       raw,
	}
	if includeSecrets {
		out.Secrets, res.MissingSecrets = collectSecrets(doc, lookup)
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return BackupResult{}, err
	}
	res.Data = append(data, '\n')
	return res, nil
}

// stripNutstoreSettings 返回清掉坚果云本机配置的设置（供备份使用）。
func stripNutstoreSettings(s Settings) Settings {
	s.NutstoreAccount = ""
	s.NutstoreAutoBackup = false
	s.LastBackupAt = time.Time{}
	s.LastBackupOK = false
	return s
}

// collectSecrets 逐项读取整库的密码（服务器 SSH / 各面板 + 各账号凭据）。
// 键是钥匙串引用名（见 secretref.go）；读不到的项留空并计入 missing。
// 一项都没读到时返回 nil（信封里省略 secrets）。
func collectSecrets(doc Document, lookup SecretLookup) (map[string]string, int) {
	out := map[string]string{}
	missing := 0
	put := func(ref string) {
		if pwd, ok := readSecret(lookup, ref); ok {
			out[ref] = pwd
			return
		}
		missing++
	}
	for _, srv := range doc.Servers {
		put(SSHSecretRef(srv.ID))
		for _, p := range srv.Panels {
			put(PanelSecretRef(srv.ID, p.ID))
		}
	}
	for _, acc := range doc.Accounts {
		for _, cred := range acc.Credentials {
			put(cred.SecretRefName())
		}
	}
	if len(out) == 0 {
		return nil, missing
	}
	return out, missing
}

// Restore 用备份文件的内容替换本地数据。
//
// 顺序：校验格式与版本 → 把当前 portal.json 另存为 portal.json.pre-restore.bak
// （固定名，只留最近一次；这一步失败就中止，不覆盖现有数据）→ 按与 Load 相同的
// 路径解析文档结构并迁移 → 写盘 →（含密码时）逐条把密码写回钥匙串。
//
// 坚果云自身的配置不被覆盖：备份里是零值，这里保留本机现值。
// 写钥匙串失败只计数、不阻断：数据已经恢复，失败条数由调用方提示用户。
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

	res := RestoreResult{
		Projects:       len(s.doc.Projects),
		Servers:        len(s.doc.Servers),
		Accounts:       len(s.doc.Accounts),
		BackupAt:       doc.CreatedAt,
		IncludeSecrets: doc.IncludeSecrets,
	}
	if write == nil {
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
