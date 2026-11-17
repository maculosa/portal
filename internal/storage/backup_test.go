package storage

import (
	"cc.banmao.portal/portal/internal/domain"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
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
	s.AddAccount(domain.Account{
		ID: "a1", Name: "前台", URL: "https://crm.example.com",
		Credentials: []domain.Credential{{ID: "c1", Account: "admin", Notes: "主账号"}},
	})
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	return s, dir
}

// sampleSecrets 返回上面那批数据的钥匙串内容（v1 旧备份用）。
func sampleSecrets() map[string]string {
	return map[string]string{
		domain.SSHSecretRef("s1"):                   "ssh-pwd",
		domain.PanelSecretRef("s1", "p1"):           "panel-pwd",
		domain.PanelSecretRef("s1", "p2"):           "panel2-pwd",
		domain.Credential{ID: "c1"}.SecretRefName(): "cred-pwd",
	}
}

// v1Backup 构造一份旧格式（version 1）备份：元数据 + 明文密码。
// 备份 v2 不再写密码，这条路径只用于验证旧备份仍可恢复。
func v1Backup(t *testing.T, src *Store, secrets map[string]string) []byte {
	t.Helper()
	doc := src.doc
	doc.Settings = stripNutstoreSettings(doc.Settings)
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("Marshal document: %v", err)
	}
	out := BackupDoc{
		Format:         BackupFormat,
		Version:        1,
		CreatedAt:      time.Now(),
		IncludeSecrets: len(secrets) > 0,
		Document:       raw,
		Secrets:        secrets,
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		t.Fatalf("Marshal backup: %v", err)
	}
	return append(data, '\n')
}

func TestRestoreMigratesLinkSettings(t *testing.T) {
	s, _ := backupStore(t)
	data, err := json.Marshal(BackupDoc{
		Format: BackupFormat, Version: BackupVersion,
		Document: json.RawMessage(`{"version":2,"settings":{"linksInBrowser":true},"projects":[],"servers":[],"accounts":[]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Restore(data, nil); err != nil {
		t.Fatal(err)
	}
	if !s.Settings().LinksInBrowser || !s.Settings().PanelLinksInBrowser {
		t.Fatal("恢复旧备份应保留两类链接原有的打开方式")
	}
	s.SetPanelLinksInBrowser(false)
	s.SetEditorApp("")
	backup, err := s.Backup()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Restore(backup.Data, nil); err != nil {
		t.Fatal(err)
	}
	if !s.Settings().LinksInBrowser || s.Settings().PanelLinksInBrowser || s.Settings().Editor != "" {
		t.Fatal("恢复新备份应保留独立开关与自动编辑器设置")
	}
}

// TestRestoreRejectsUnsafeIDs 验证备份里带冒号或为空的 ID 会被拒绝：
// 这类 ID 会让钥匙串引用名撞名，读出别处的密码。
func TestRestoreRejectsUnsafeIDs(t *testing.T) {
	cases := []struct{ name, inner string }{
		{"服务器 ID 带冒号", `{"version":2,"servers":[{"id":"a:panel:b"}],"accounts":[]}`},
		{"面板 ID 带冒号", `{"version":2,"servers":[{"id":"s1","panels":[{"id":"p:1"}]}],"accounts":[]}`},
		{"凭据 ID 带冒号", `{"version":2,"servers":[],"accounts":[{"id":"a1","credentials":[{"id":"c:1"}]}]}`},
		{"服务器 ID 为空", `{"version":2,"servers":[{"id":""}],"accounts":[]}`},
	}
	for _, tc := range cases {
		s, _ := Load(t.TempDir())
		data, err := json.Marshal(BackupDoc{
			Format:   BackupFormat,
			Version:  2,
			Document: json.RawMessage(tc.inner),
		})
		if err != nil {
			t.Fatalf("%s：构造备份失败：%v", tc.name, err)
		}
		if _, err := s.Restore(data, nil); !errors.Is(err, ErrNotBackupFile) {
			t.Errorf("%s：期望 ErrNotBackupFile，得到 %v", tc.name, err)
		}
		if len(s.Servers()) != 0 || len(s.Accounts()) != 0 {
			t.Errorf("%s：拒绝时应保持本地数据不变", tc.name)
		}
	}
}

// TestBackupMetadataOnly 验证 v4 备份：只写配置元数据、不含明文密码与运行历史、
// 坚果云配置被置零。
func TestBackupMetadataOnly(t *testing.T) {
	s, _ := backupStore(t)
	s.SetNutstoreAccount("me@example.com")
	s.SetNutstoreAutoBackup(true)
	s.MarkBackupAttempt(time.Now(), true)
	s.AppendRun(historyRecord("p1", "t1")) // 本机有历史，但历史不属于配置，不应进备份

	res, err := s.Backup()
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if res.Projects != 0 || res.Servers != 1 || res.Accounts != 1 {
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
	if strings.Contains(string(res.Data), "ssh-pwd") || strings.Contains(string(res.Data), "cred-pwd") {
		t.Error("备份文本里不应出现密码")
	}
	if doc.CreatedAt.IsZero() {
		t.Error("备份应有生成时间")
	}
	if len(doc.Secrets) != 0 {
		t.Errorf("备份不应有 secrets：%v", doc.Secrets)
	}
	if strings.Contains(string(res.Data), `"history"`) {
		t.Error("备份只含配置，不应带运行历史")
	}

	var inner domain.Document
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

// TestInspectBackup 验证恢复前预检：版本、时间、是否含旧明文密码与各类错误。
func TestInspectBackup(t *testing.T) {
	s, _ := backupStore(t)
	fresh, err := s.Backup()
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	info, err := InspectBackup(fresh.Data)
	if err != nil {
		t.Fatalf("InspectBackup: %v", err)
	}
	if info.Version != BackupVersion || info.HasPlaintextSecrets {
		t.Errorf("新备份预检不符：%+v", info)
	}
	if info.CreatedAt.IsZero() || info.Servers != 1 || info.Accounts != 1 {
		t.Errorf("预检应带时间与条目数：%+v", info)
	}

	legacy := v1Backup(t, s, map[string]string{domain.SSHSecretRef("s1"): "ssh-pwd"})
	info, err = InspectBackup(legacy)
	if err != nil {
		t.Fatalf("InspectBackup v1: %v", err)
	}
	if info.Version != 1 || !info.HasPlaintextSecrets {
		t.Errorf("旧备份应标记含明文密码：%+v", info)
	}

	if _, err := InspectBackup([]byte("not json")); !errors.Is(err, ErrNotBackupFile) {
		t.Errorf("非法 JSON 应报 ErrNotBackupFile，得到 %v", err)
	}
	if _, err := InspectBackup([]byte(`{"format":"other","version":2}`)); !errors.Is(err, ErrNotBackupFile) {
		t.Errorf("别的 format 应报 ErrNotBackupFile，得到 %v", err)
	}
	newer := BackupDoc{Format: BackupFormat, Version: BackupVersion + 1, Document: json.RawMessage(`{"version":1}`)}
	data, _ := json.Marshal(newer)
	if _, err := InspectBackup(data); !errors.Is(err, ErrBackupTooNew) {
		t.Errorf("更高的备份格式版本应报 ErrBackupTooNew，得到 %v", err)
	}
	newerDoc := BackupDoc{Format: BackupFormat, Version: BackupVersion, Document: json.RawMessage(`{"version":99}`)}
	data, _ = json.Marshal(newerDoc)
	if _, err := InspectBackup(data); !errors.Is(err, ErrBackupTooNew) {
		t.Errorf("更高的数据结构版本应报 ErrBackupTooNew，得到 %v", err)
	}
}

// TestCompareBackup 验证恢复前的差异计算：按 ID 判定条目是否存在，
// 名称只用于展示（空名回退到 ID），两侧都有同 ID 条目时不算差异。
func TestCompareBackup(t *testing.T) {
	info := BackupInfo{
		Projects: 2, Servers: 1, Accounts: 1,
		ProjectRefs: []BackupEntryRef{{ID: "p1", Name: "共享项目"}, {ID: "p3", Name: ""}},
		ServerRefs:  []BackupEntryRef{{ID: "s1", Name: "共享服务器"}},
		AccountRefs: []BackupEntryRef{{ID: "a2", Name: "云端账号"}},
	}
	projects := []domain.Project{{ID: "p1", Name: "共享项目"}, {ID: "p2", Name: "本地独有项目"}}
	servers := []domain.Server{{ID: "s1", Name: "共享服务器"}}
	accounts := []domain.Account{{ID: "a1", Name: "本地账号"}}

	diff := CompareBackup(info, projects, servers, accounts)
	if diff.LocalProjects != 2 || diff.BackupProjects != 2 || diff.LocalAccounts != 1 || diff.BackupAccounts != 1 {
		t.Errorf("两侧数量应来自各自清单：%+v", diff)
	}
	if want := []string{"本地独有项目"}; !slices.Equal(diff.LostProjects, want) {
		t.Errorf("消失的项目应为 %v，得到 %v", want, diff.LostProjects)
	}
	if want := []string{"p3"}; !slices.Equal(diff.GainedProjects, want) {
		t.Errorf("空名应回退到 ID：期望 %v，得到 %v", want, diff.GainedProjects)
	}
	if diff.LostServers != nil || diff.GainedServers != nil {
		t.Errorf("同 ID 服务器不应算差异：%+v", diff)
	}
	if want := []string{"本地账号"}; !slices.Equal(diff.LostAccounts, want) {
		t.Errorf("消失的账号应为 %v，得到 %v", want, diff.LostAccounts)
	}
	if want := []string{"云端账号"}; !slices.Equal(diff.GainedAccounts, want) {
		t.Errorf("新增的账号应为 %v，得到 %v", want, diff.GainedAccounts)
	}
	if diff.IsClean() {
		t.Error("存在差异时 IsClean 应为 false")
	}

	clean := CompareBackup(info, []domain.Project{{ID: "p1"}, {ID: "p3"}}, servers, []domain.Account{{ID: "a2"}})
	if !clean.IsClean() {
		t.Errorf("两侧条目一致时 IsClean 应为 true：%+v", clean)
	}
}

// TestInspectBackupRefs 验证预检会带出条目标识与名称，供恢复前对比差异。
func TestInspectBackupRefs(t *testing.T) {
	s, _ := backupStore(t)
	fresh, err := s.Backup()
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	info, err := InspectBackup(fresh.Data)
	if err != nil {
		t.Fatalf("InspectBackup: %v", err)
	}
	if len(info.ServerRefs) != info.Servers || len(info.AccountRefs) != info.Accounts {
		t.Fatalf("条目引用数量应与条目数一致：%+v", info)
	}
	if info.ServerRefs[0].ID == "" || info.ServerRefs[0].Name == "" {
		t.Errorf("服务器引用应带 ID 与名称：%+v", info.ServerRefs[0])
	}
}

// TestRestoreReplacesData 验证恢复：配置数据被替换并落盘、当前数据先另存为 .bak，
// 运行历史不属于备份内容，恢复后保持本机原样。
func TestRestoreReplacesData(t *testing.T) {
	src, _ := backupStore(t)
	backup, err := src.Backup()
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}

	// 目标库：另一个目录，先有一份不同的数据与历史（数据被替换，历史应保留）。
	dst, dir := backupStore(t)
	dst.RemoveServer("s1")
	dst.AddServer(domain.Server{ID: "old", Name: "旧服务器", Host: "old"})
	if err := dst.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	dst.AppendRun(domain.RunRecord{
		ProjectID: "p9", TaskID: "t9", TaskName: "旧任务", Command: "make old",
		StartedAt: time.Now(), EndedAt: time.Now(), Status: domain.RunStatusExited,
	})
	if err := dst.SaveHistory(); err != nil {
		t.Fatalf("SaveHistory: %v", err)
	}

	res, err := dst.Restore(backup.Data, nil)
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if res.Servers != 1 || res.Accounts != 1 || res.SecretCount != 0 || res.FailedSecrets != 0 {
		t.Errorf("恢复统计不符：%+v", res)
	}
	if res.BackupAt.IsZero() || res.IncludeSecrets {
		t.Errorf("应带备份时间且不含明文：%+v", res)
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
	// 备份只含配置：本机历史不该被清理，也不该冒出备份源机器的历史。
	if runs := reloaded.TaskRuns("p9", "t9"); len(runs) != 1 || runs[0].Command != "make old" {
		t.Errorf("恢复后本机历史应保持原样：%+v", runs)
	}
	if runs := reloaded.TaskRuns("p1", "t1"); len(runs) != 0 {
		t.Errorf("备份不含历史，恢复后不应出现别的机器的历史：%+v", runs)
	}

	// 兜底文件是恢复前的旧数据。
	bak, err := os.ReadFile(filepath.Join(dir, preRestoreName))
	if err != nil {
		t.Fatalf("应有恢复前兜底文件：%v", err)
	}
	var old domain.Document
	if err := json.Unmarshal(bak, &old); err != nil {
		t.Fatalf("兜底文件解析失败：%v", err)
	}
	if len(old.Servers) != 1 || old.Servers[0].Host != "old" {
		t.Errorf("兜底文件应是恢复前的旧数据：%+v", old.Servers)
	}
	if _, err := os.Stat(filepath.Join(dir, "history.json.pre-restore.bak")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("恢复不改写历史，不应产生历史兜底文件：%v", err)
	}
}

// TestBackupOmitsHistory 验证本机有历史时备份文件里也没有 history 字段，
// 这类备份恢复到有历史的机器上不会清空本机历史。
func TestBackupOmitsHistory(t *testing.T) {
	src, _ := backupStore(t)
	src.AppendRun(historyRecord("p1", "t1"))
	res, err := src.Backup()
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	var doc BackupDoc
	if err := json.Unmarshal(res.Data, &doc); err != nil {
		t.Fatalf("备份 JSON 解析失败：%v", err)
	}
	if strings.Contains(string(res.Data), `"history"`) {
		t.Error("备份只含配置，不应写 history 字段")
	}

	dst, dir := backupStore(t)
	dst.AppendRun(historyRecord("p1", "t1"))
	if err := dst.SaveHistory(); err != nil {
		t.Fatalf("SaveHistory: %v", err)
	}
	if _, err := dst.Restore(res.Data, nil); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	reloaded, err := Load(dir)
	if err != nil {
		t.Fatalf("重新 Load: %v", err)
	}
	if runs := reloaded.TaskRuns("p1", "t1"); len(runs) != 1 {
		t.Errorf("本机历史应保持原样：%+v", runs)
	}
}

// TestRestoreLegacyKeepsLocalHistory 验证旧备份（v2 不含历史、v3 带 history 字段）
// 恢复后都不改动本机历史：v4 起备份不再承载历史，旧字段一律忽略。
func TestRestoreLegacyKeepsLocalHistory(t *testing.T) {
	src, _ := backupStore(t)
	doc := src.doc
	doc.Settings = stripNutstoreSettings(doc.Settings)
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("Marshal document: %v", err)
	}
	oldHistory, err := json.Marshal(historyDocument{
		Version: HistoryVersion,
		Runs:    []domain.RunRecord{historyRecord("p1", "t1")},
	})
	if err != nil {
		t.Fatalf("Marshal history: %v", err)
	}
	v2Doc, err := json.Marshal(BackupDoc{
		Format: BackupFormat, Version: 2, CreatedAt: time.Now(), Document: raw,
	})
	if err != nil {
		t.Fatalf("Marshal backup: %v", err)
	}
	// v3 备份把历史放在信封的 history 字段里：用 map 构造，因为当前结构已无该字段。
	v3Raw, err := json.Marshal(map[string]any{
		"format": BackupFormat, "version": 3, "createdAt": time.Now(),
		"document": json.RawMessage(raw), "history": json.RawMessage(oldHistory),
	})
	if err != nil {
		t.Fatalf("Marshal backup: %v", err)
	}

	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"v2 不含历史", v2Doc},
		{"v3 带历史字段", v3Raw},
	} {
		dst, dir := backupStore(t)
		dst.AppendRun(historyRecord("p1", "t1"))
		if err := dst.SaveHistory(); err != nil {
			t.Fatalf("%s：SaveHistory: %v", tc.name, err)
		}

		if _, err := dst.Restore(tc.data, nil); err != nil {
			t.Fatalf("%s：Restore: %v", tc.name, err)
		}
		reloaded, err := Load(dir)
		if err != nil {
			t.Fatalf("%s：重新 Load: %v", tc.name, err)
		}
		if runs := reloaded.TaskRuns("p1", "t1"); len(runs) != 1 {
			t.Errorf("%s：本机历史应保持原样：%+v", tc.name, runs)
		}
		if _, err := os.Stat(filepath.Join(dir, "history.json.pre-restore.bak")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s：恢复不应改写历史，也不应产生历史兜底文件：%v", tc.name, err)
		}
	}
}

// TestRestoreKeepsNutstoreSettings 验证恢复不覆盖本机的坚果云配置。
func TestRestoreKeepsNutstoreSettings(t *testing.T) {
	src, _ := backupStore(t)
	backup, err := src.Backup()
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

// TestRestoreV1WritesSecrets 验证旧备份（v1）的明文密码逐条写回，并统计成功条数。
func TestRestoreV1WritesSecrets(t *testing.T) {
	src, _ := backupStore(t)
	secrets := sampleSecrets()
	data := v1Backup(t, src, secrets)

	dst, _ := backupStore(t)
	var written []string
	res, err := dst.Restore(data, func(ref, pwd string) error {
		written = append(written, ref+"="+pwd)
		return nil
	})
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if res.SecretCount != 4 || res.FailedSecrets != 0 || !res.IncludeSecrets {
		t.Errorf("旧备份恢复统计不符：%+v", res)
	}
	if len(written) != 4 {
		t.Errorf("应写回 4 条密码，得到 %v", written)
	}
	// 按引用名排序后写入，行为确定；account:* 排在 server:* 之前。
	if len(written) > 0 && !strings.HasPrefix(written[0], "account:c1=") {
		t.Errorf("写入顺序应按引用名排序：%v", written)
	}
}

// TestRestoreCountsFailedSecrets 验证写回密码失败只计数、不阻断恢复。
func TestRestoreCountsFailedSecrets(t *testing.T) {
	src, _ := backupStore(t)
	data := v1Backup(t, src, sampleSecrets())
	dst, _ := backupStore(t)

	res, err := dst.Restore(data, func(ref, pwd string) error {
		if strings.HasSuffix(ref, ":ssh") {
			return errors.New("keychain unavailable")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("写密码失败不应阻断恢复：%v", err)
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
	backup, err := src.Backup()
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
