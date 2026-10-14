package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// backupStore 返回一个带数据的库：一台服务器（含两个面板）与一个账号（含凭据）。
func backupStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	s.AddServer(sampleServer("s1"))
	s.AddAccount(Account{
		ID: "a1", Name: "前台", URL: "https://crm.example.com",
		Credentials: []Credential{{ID: "c1", Account: "admin", Notes: "主账号"}},
	})
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	return s, dir
}

// sampleSecrets 返回上面那批数据的钥匙串内容。
func sampleSecrets() map[string]string {
	return map[string]string{
		SSHSecretRef("s1"):                   "ssh-pwd",
		PanelSecretRef("s1", "p1"):           "panel-pwd",
		PanelSecretRef("s1", "p2"):           "panel2-pwd",
		Credential{ID: "c1"}.SecretRefName(): "cred-pwd",
	}
}

// TestBackupWithoutSecrets 验证不含密码的备份：信封字段与计数、
// 完全不读钥匙串、document 里带数据、坚果云配置被置零。
func TestBackupWithoutSecrets(t *testing.T) {
	s, _ := backupStore(t)
	s.SetNutstoreAccount("me@example.com")
	s.SetNutstoreAutoBackup(true)
	s.MarkBackupAttempt(time.Now(), true)

	read := false
	res, err := s.Backup(false, func(string) (string, error) {
		read = true
		return "", nil
	})
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if read {
		t.Error("不含密码时不应读取钥匙串")
	}
	if res.Projects != 0 || res.Servers != 1 || res.Accounts != 1 || res.MissingSecrets != 0 {
		t.Errorf("计数不符：%+v", res)
	}
	if !strings.HasSuffix(string(res.Data), "\n") {
		t.Error("备份文本应以换行结尾")
	}

	var doc BackupDoc
	if err := json.Unmarshal(res.Data, &doc); err != nil {
		t.Fatalf("备份 JSON 解析失败：%v", err)
	}
	if doc.Format != BackupFormat || doc.Version != BackupVersion || doc.IncludeSecrets {
		t.Errorf("信封字段不符：%+v", doc)
	}
	if doc.CreatedAt.IsZero() {
		t.Error("备份应有生成时间")
	}
	if len(doc.Secrets) != 0 {
		t.Errorf("不含密码时不应有 secrets：%v", doc.Secrets)
	}

	var inner Document
	if err := json.Unmarshal(doc.Document, &inner); err != nil {
		t.Fatalf("document 解析失败：%v", err)
	}
	if len(inner.Servers) != 1 || len(inner.Accounts) != 1 || inner.Servers[0].Host != "prod-web-1" {
		t.Errorf("document 应有整库数据：%+v", inner)
	}
	// 坚果云自身的配置是本机配置，不进备份文件。
	if inner.Settings.NutstoreAccount != "" || inner.Settings.NutstoreAutoBackup ||
		!inner.Settings.LastBackupAt.IsZero() || inner.Settings.LastBackupOK {
		t.Errorf("备份不应带坚果云配置：%+v", inner.Settings)
	}
}

// TestBackupWithSecrets 验证含密码的备份：secrets 表按引用名收录，缺失项计数。
func TestBackupWithSecrets(t *testing.T) {
	s, _ := backupStore(t)
	secrets := sampleSecrets()
	delete(secrets, PanelSecretRef("s1", "p2")) // 少一项，应计入 missing
	delete(secrets, Credential{ID: "c1"}.SecretRefName())

	res, err := s.Backup(true, mapLookup(secrets))
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if res.MissingSecrets != 2 {
		t.Errorf("应有 2 项未读到，得到 %d", res.MissingSecrets)
	}
	var doc BackupDoc
	if err := json.Unmarshal(res.Data, &doc); err != nil {
		t.Fatalf("备份 JSON 解析失败：%v", err)
	}
	if !doc.IncludeSecrets {
		t.Error("含密码时 includeSecrets 应为真")
	}
	want := map[string]string{
		SSHSecretRef("s1"):         "ssh-pwd",
		PanelSecretRef("s1", "p1"): "panel-pwd",
	}
	if len(doc.Secrets) != len(want) {
		t.Fatalf("secrets 条数应为 %d，得到 %v", len(want), doc.Secrets)
	}
	for ref, pwd := range want {
		if doc.Secrets[ref] != pwd {
			t.Errorf("%s 应为 %q，得到 %q", ref, pwd, doc.Secrets[ref])
		}
	}
}

// TestRestoreReplacesData 验证恢复：数据被替换并落盘、当前数据先另存为 .bak、
// 密码按引用名写回钥匙串。
func TestRestoreReplacesData(t *testing.T) {
	src, _ := backupStore(t)
	backup, err := src.Backup(true, mapLookup(sampleSecrets()))
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}

	// 目标库：另一个目录，先有一份不同的数据（恢复后应被替换）。
	dst, dir := backupStore(t)
	dst.RemoveServer("s1")
	dst.AddServer(Server{ID: "old", Name: "旧服务器", Host: "old"})
	if err := dst.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	var written []string
	res, err := dst.Restore(backup.Data, func(ref, pwd string) error {
		written = append(written, ref+"="+pwd)
		return nil
	})
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if res.Servers != 1 || res.Accounts != 1 || res.SecretCount != 4 || res.FailedSecrets != 0 {
		t.Errorf("恢复统计不符：%+v", res)
	}
	if res.BackupAt.IsZero() || !res.IncludeSecrets {
		t.Errorf("应带备份时间与含密码标记：%+v", res)
	}
	if len(written) != 4 {
		t.Errorf("应写回 4 条密码，得到 %v", written)
	}

	// 数据真的换了：磁盘上的 portal.json 与备份一致。
	reloaded, err := Load(dir)
	if err != nil {
		t.Fatalf("重新 Load: %v", err)
	}
	servers := reloaded.Servers()
	if len(servers) != 1 || servers[0].Host != "prod-web-1" {
		t.Errorf("恢复后应有备份里的服务器：%+v", servers)
	}

	// 兜底文件是恢复前的旧数据。
	bak, err := os.ReadFile(filepath.Join(dir, preRestoreName))
	if err != nil {
		t.Fatalf("应有恢复前兜底文件：%v", err)
	}
	var old Document
	if err := json.Unmarshal(bak, &old); err != nil {
		t.Fatalf("兜底文件解析失败：%v", err)
	}
	if len(old.Servers) != 1 || old.Servers[0].Host != "old" {
		t.Errorf("兜底文件应是恢复前的旧数据：%+v", old.Servers)
	}
}

// TestRestoreKeepsNutstoreSettings 验证恢复不覆盖本机的坚果云配置。
func TestRestoreKeepsNutstoreSettings(t *testing.T) {
	src, _ := backupStore(t)
	backup, err := src.Backup(false, nil)
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}

	dst, _ := backupStore(t)
	at := time.Now().Round(time.Second)
	dst.SetNutstoreAccount("me@example.com")
	dst.SetNutstoreAutoBackup(true)
	dst.MarkBackupAttempt(at, true)

	if _, err := dst.Restore(backup.Data, nil); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	got := dst.Settings()
	if got.NutstoreAccount != "me@example.com" || !got.NutstoreAutoBackup ||
		!got.LastBackupAt.Equal(at) || !got.LastBackupOK {
		t.Errorf("恢复应保留本机坚果云配置：%+v", got)
	}
}

// TestRestoreRejectsForeignData 验证拒收：不是备份文件、备份来自更新版本。
func TestRestoreRejectsForeignData(t *testing.T) {
	s, _ := backupStore(t)

	if _, err := s.Restore([]byte(`{"hello":"world"}`), nil); !errors.Is(err, ErrNotBackupFile) {
		t.Errorf("非备份内容应报 ErrNotBackupFile，得到 %v", err)
	}
	if _, err := s.Restore([]byte("not json"), nil); !errors.Is(err, ErrNotBackupFile) {
		t.Errorf("非法 JSON 应报 ErrNotBackupFile，得到 %v", err)
	}
	if _, err := s.Restore([]byte(`{"format":"other","version":1}`), nil); !errors.Is(err, ErrNotBackupFile) {
		t.Errorf("别的 format 应报 ErrNotBackupFile，得到 %v", err)
	}

	newer := BackupDoc{
		Format: BackupFormat, Version: BackupVersion + 1,
		Document: json.RawMessage(`{"version":` + "2" + `}`),
	}
	data, _ := json.Marshal(newer)
	if _, err := s.Restore(data, nil); !errors.Is(err, ErrBackupTooNew) {
		t.Errorf("更高的备份格式版本应报 ErrBackupTooNew，得到 %v", err)
	}

	newerDoc := BackupDoc{
		Format: BackupFormat, Version: BackupVersion,
		Document: json.RawMessage(`{"version":` + "99" + `}`),
	}
	data, _ = json.Marshal(newerDoc)
	if _, err := s.Restore(data, nil); !errors.Is(err, ErrBackupTooNew) {
		t.Errorf("更高的数据结构版本应报 ErrBackupTooNew，得到 %v", err)
	}
}

// TestRestoreCountsFailedSecrets 验证写钥匙串失败只计数、不阻断恢复。
func TestRestoreCountsFailedSecrets(t *testing.T) {
	src, _ := backupStore(t)
	backup, err := src.Backup(true, mapLookup(sampleSecrets()))
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	dst, _ := backupStore(t)

	res, err := dst.Restore(backup.Data, func(ref, pwd string) error {
		if strings.HasSuffix(ref, ":ssh") {
			return errors.New("keychain unavailable")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("写钥匙串失败不应阻断恢复：%v", err)
	}
	if res.FailedSecrets != 1 || res.SecretCount != 3 {
		t.Errorf("应记录 1 条失败、3 条成功：%+v", res)
	}
	if len(dst.Servers()) != 1 {
		t.Error("数据应照常恢复")
	}
}

// TestBackupRoundTrip 验证备份与恢复的往返：恢复后的数据与备份来源一致。
func TestBackupRoundTrip(t *testing.T) {
	src, _ := backupStore(t)
	backup, err := src.Backup(false, nil)
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	dst, _ := Load(t.TempDir())
	if _, err := dst.Restore(backup.Data, nil); err != nil {
		t.Fatalf("Restore: %v", err)
	}

	want, _ := json.Marshal(src.Settings())
	got, _ := json.Marshal(dst.Settings())
	if string(want) != string(got) {
		t.Errorf("设置应一致：\n%s\n%s", want, got)
	}
	if len(dst.Servers()) != len(src.Servers()) || len(dst.Accounts()) != len(src.Accounts()) {
		t.Errorf("条目数应一致：服务器 %d/%d，账号 %d/%d",
			len(dst.Servers()), len(src.Servers()), len(dst.Accounts()), len(src.Accounts()))
	}
}
