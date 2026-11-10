package shell

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"

	"cc.banmao.portal/portal/internal/platform/webdav"
	"cc.banmao.portal/portal/internal/storage"
	backuppkg "cc.banmao.portal/portal/internal/ui/shell/backup"
)

func TestBackupListAndRestore(t *testing.T) {
	// 先造一份「另一台机器」的备份：一台服务器 + 一个账号。
	srcDir := t.TempDir()
	src, err := storage.Load(srcDir)
	if err != nil {
		t.Fatal(err)
	}
	src.AddServer(domain.Server{ID: "s9", Name: "云端来的服务器", Host: "backup-host"})
	src.AddAccount(domain.Account{ID: "a9", Name: "云端来的账号"})
	if err := src.Save(); err != nil {
		t.Fatal(err)
	}
	backup, err := src.Backup()
	if err != nil {
		t.Fatal(err)
	}
	name := "portal-backup-2026-10-13.json"

	nut := &fakeNutstore{
		files:    map[string][]byte{backuppkg.NutstoreDir + "/" + name: backup.Data},
		modified: map[string]time.Time{backuppkg.NutstoreDir + "/" + name: time.Date(2026, 10, 13, 10, 0, 0, 0, time.UTC)},
	}
	dir := t.TempDir()
	app, s := testAppDir(t, dir, config{nutstore: nut, secrets: &fakeSecrets{}})
	app.formsCtl.NutstoreAccount = "me@example.com"
	app.saveNutstoreAccount()
	if err := app.secrets.Set(domain.NutstoreSecretRef, "app-pwd"); err != nil {
		t.Fatal(err)
	}
	s.AddServer(domain.Server{ID: "old", Name: "本地旧服务器", Host: "old"})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	tt := newSettingsTester(app)
	openSettingsSection(t, tt, "备份与导出")

	if err := tt.Click("查看坚果云上的备份"); err != nil {
		t.Fatalf("点击查看云端备份：%v", err)
	}
	if !tt.HasText(name) {
		t.Fatalf("列表应显示云端备份：%q", tt.Texts())
	}

	var message string
	app.confirm = func(_, msg string) bool { message = msg; return true }
	if err := tt.Click("从 " + name + " 恢复"); err != nil {
		t.Fatalf("点击恢复：%v", err)
	}
	if !strings.Contains(message, "覆盖本地数据") || !strings.Contains(message, ".bak") {
		t.Errorf("确认文案应说明覆盖与兜底：%q", message)
	}
	// 备份只含配置：确认文案不再讨论运行历史。
	if strings.Contains(message, "运行历史") || strings.Contains(message, "history.json") {
		t.Errorf("确认文案不应再提运行历史：%q", message)
	}
	// 确认前应先预检备份，并给出本地与云端的两侧数量与条目差异。
	if !strings.Contains(message, "当前本地：0 个项目 / 1 台服务器 / 0 个账号") ||
		!strings.Contains(message, "该备份：  0 个项目 / 1 台服务器 / 1 个账号") {
		t.Errorf("确认文案应给出两侧数量对比：%q", message)
	}
	for _, want := range []string{
		"恢复后将消失", "服务器：本地旧服务器",
		"恢复后将新增", "服务器：云端来的服务器", "账号：云端来的账号",
	} {
		if !strings.Contains(message, want) {
			t.Errorf("确认文案应列出差异（缺 %q）：%q", want, message)
		}
	}
	if got := s.Servers(); len(got) != 1 || got[0].Host != "backup-host" {
		t.Errorf("应恢复成云端的数据：%+v", got)
	}
	// 恢复前的本地数据被另存为兜底文件。
	bak, err := os.ReadFile(filepath.Join(dir, "portal.json.pre-restore.bak"))
	if err != nil {
		t.Fatalf("应有恢复前兜底文件：%v", err)
	}
	if !strings.Contains(string(bak), "本地旧服务器") {
		t.Error("兜底文件应是恢复前的本地数据")
	}
	// 会话被重置并回到最近项目 / 欢迎页。
	if app.serverCtl.Draft() != nil || app.gitCtl.Len() != 0 || len(app.navCtl.Paths()) != 0 {
		t.Error("恢复后会话状态应已清空")
	}
	if app.router.Path() != startPath(s) {
		t.Errorf("恢复后应重新导航：%q，期望 %q", app.router.Path(), startPath(s))
	}
	if !tt.HasText("已从「" + name + "」恢复 0 个项目 / 1 台服务器 / 1 个账号") {
		t.Errorf("应有恢复提示：%q", tt.Texts())
	}
}

// TestRestoreKeepsTaskHistory 验证恢复不影响运行历史：确认文案与恢复提示都不再提历史，
// 本机历史保持原样且不产生 history.json.pre-restore.bak。
func TestRestoreKeepsTaskHistory(t *testing.T) {
	src, err := storage.Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	src.AppendRun(domain.RunRecord{
		ProjectID: "p1", TaskID: "t1", TaskName: "构建", Command: "make cloud",
		StartedAt: time.Now(), EndedAt: time.Now(), Status: domain.RunStatusExited,
	})
	if err := src.SaveHistory(); err != nil {
		t.Fatal(err)
	}
	backup, err := src.Backup()
	if err != nil {
		t.Fatal(err)
	}
	name := "portal-backup-2026-10-13.json"

	nut := &fakeNutstore{
		files:    map[string][]byte{backuppkg.NutstoreDir + "/" + name: backup.Data},
		modified: map[string]time.Time{backuppkg.NutstoreDir + "/" + name: time.Date(2026, 10, 13, 10, 0, 0, 0, time.UTC)},
	}
	dir := t.TempDir()
	app, s := testAppDir(t, dir, config{nutstore: nut, secrets: &fakeSecrets{}})
	app.formsCtl.NutstoreAccount = "me@example.com"
	app.saveNutstoreAccount()
	if err := app.secrets.Set(domain.NutstoreSecretRef, "app-pwd"); err != nil {
		t.Fatal(err)
	}
	s.AppendRun(domain.RunRecord{
		ProjectID: "p1", TaskID: "t1", TaskName: "构建", Command: "make local",
		StartedAt: time.Now(), EndedAt: time.Now(), Status: domain.RunStatusExited,
	})
	if err := s.SaveHistory(); err != nil {
		t.Fatal(err)
	}
	tt := newSettingsTester(app)
	openSettingsSection(t, tt, "备份与导出")
	if err := tt.Click("查看坚果云上的备份"); err != nil {
		t.Fatalf("点击查看云端备份：%v", err)
	}

	var message string
	app.confirm = func(_, msg string) bool { message = msg; return true }
	if err := tt.Click("从 " + name + " 恢复"); err != nil {
		t.Fatalf("点击恢复：%v", err)
	}
	if strings.Contains(message, "运行历史") || strings.Contains(message, "history.json") {
		t.Errorf("确认文案不应再提运行历史：%q", message)
	}
	runs := app.store.TaskRuns("p1", "t1")
	if len(runs) != 1 || runs[0].Command != "make local" {
		t.Errorf("恢复不应改动本机历史：%+v", runs)
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "运行历史") {
			t.Errorf("恢复提示不应再提运行历史：%q", text)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "history.json.pre-restore.bak")); !os.IsNotExist(err) {
		t.Errorf("恢复不改写历史，不应产生历史兜底文件：%v", err)
	}
}

// TestRestoreWithVault 验证配对恢复：元数据与加密库一并替换，主密码不变；
// 当前密码库先另存为 vault.portalvault.pre-restore.bak。
func TestRestoreWithVault(t *testing.T) {
	// 「另一台机器」：一台服务器 + 一个密码库。
	remoteDir := t.TempDir()
	remote, err := storage.Load(remoteDir)
	if err != nil {
		t.Fatal(err)
	}
	remote.AddServer(domain.Server{ID: "s9", Name: "云端来的服务器", Host: "backup-host"})
	if err := remote.Save(); err != nil {
		t.Fatal(err)
	}
	createShellVault(t, remoteDir, shellVaultMaster, map[string]string{domain.SSHSecretRef("s9"): "remote-pw"})
	meta, err := remote.Backup()
	if err != nil {
		t.Fatal(err)
	}
	remoteVault, err := os.ReadFile(filepath.Join(remoteDir, vaultFileName))
	if err != nil {
		t.Fatal(err)
	}

	// 本机：旧服务器 + 另一个密码库。
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, map[string]string{
		"old": "old-pw", domain.NutstoreSecretRef: "app-pwd",
	})
	localBefore, err := os.ReadFile(filepath.Join(dir, vaultFileName))
	if err != nil {
		t.Fatal(err)
	}
	nut := &fakeNutstore{}
	metaName, vaultName := seedBackupFiles(nut, time.Date(2026, 10, 13, 10, 0, 0, 0, time.UTC), meta.Data, remoteVault)
	app, s := testAppDir(t, dir, config{nutstore: nut})
	app.formsCtl.NutstoreAccount = "me@example.com"
	app.saveNutstoreAccount()
	if err := app.vault.Unlock(shellVaultMaster); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	app.rememberVaultMaster(shellVaultMaster)
	s.AddServer(domain.Server{ID: "old", Name: "本地旧服务器", Host: "old"})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	app.backupCtl.State().List = backuppkg.Entries([]webdav.RemoteFile{{Name: vaultName}, {Name: metaName}})
	app.backupCtl.State().ListLoaded = true

	app.confirm = func(_, msg string) bool {
		if !strings.Contains(msg, "加密密码库") || !strings.Contains(msg, vaultFileName+".pre-restore.bak") {
			t.Errorf("确认文案应说明密码库一并恢复与兜底：%q", msg)
		}
		return true
	}
	app.backupCtl.Restore(metaName)

	if got := s.Servers(); len(got) != 1 || got[0].Host != "backup-host" {
		t.Errorf("元数据应恢复成云端的数据：%+v", got)
	}
	gotVault, err := os.ReadFile(filepath.Join(dir, vaultFileName))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotVault, remoteVault) {
		t.Error("本地密码库应被云端版本替换")
	}
	if app.vault.Locked() {
		t.Error("恢复后应保持解锁（用备份时的主密码）")
	}
	if pwd, err := app.vault.Get(domain.SSHSecretRef("s9")); err != nil || pwd != "remote-pw" {
		t.Errorf("恢复后的密码库应含云端条目：%q, %v", pwd, err)
	}
	if app.vault.Has("old") {
		t.Error("旧密码库的条目不应残留")
	}
	bak, err := os.ReadFile(filepath.Join(dir, vaultFileName+".pre-restore.bak"))
	if err != nil {
		t.Fatalf("应有恢复前密码库兜底：%v", err)
	}
	if !bytes.Equal(bak, localBefore) {
		t.Error("兜底文件应是恢复前的本地密码库")
	}
	if !strings.Contains(app.settingsPending, "加密密码库已一并恢复") {
		t.Errorf("恢复提示应说明密码库已恢复：%q", app.settingsPending)
	}
}

// TestRestoreVaultWrongMaster 验证预检主密码：云端密码库用了不同主密码时，
// 元数据与本地密码库都不被改动。
func TestRestoreVaultWrongMaster(t *testing.T) {
	remoteDir := t.TempDir()
	remote, err := storage.Load(remoteDir)
	if err != nil {
		t.Fatal(err)
	}
	remote.AddServer(domain.Server{ID: "s9", Name: "云端来的服务器", Host: "backup-host"})
	if err := remote.Save(); err != nil {
		t.Fatal(err)
	}
	otherMaster := "another master password"
	createShellVault(t, remoteDir, otherMaster, map[string]string{domain.SSHSecretRef("s9"): "remote-pw"})
	meta, err := remote.Backup()
	if err != nil {
		t.Fatal(err)
	}
	remoteVault, err := os.ReadFile(filepath.Join(remoteDir, vaultFileName))
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, map[string]string{
		"old": "old-pw", domain.NutstoreSecretRef: "app-pwd",
	})
	localBefore, err := os.ReadFile(filepath.Join(dir, vaultFileName))
	if err != nil {
		t.Fatal(err)
	}
	nut := &fakeNutstore{}
	metaName, vaultName := seedBackupFiles(nut, time.Date(2026, 10, 13, 10, 0, 0, 0, time.UTC), meta.Data, remoteVault)
	app, s := testAppDir(t, dir, config{nutstore: nut})
	app.formsCtl.NutstoreAccount = "me@example.com"
	app.saveNutstoreAccount()
	if err := app.vault.Unlock(shellVaultMaster); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	app.rememberVaultMaster(shellVaultMaster)
	s.AddServer(domain.Server{ID: "old", Name: "本地旧服务器", Host: "old"})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	app.backupCtl.State().List = backuppkg.Entries([]webdav.RemoteFile{{Name: vaultName}, {Name: metaName}})

	app.confirm = func(string, string) bool { return true }
	app.backupCtl.Restore(metaName)

	if !strings.Contains(app.settingsPending, "不同的主密码") {
		t.Errorf("应提示主密码不匹配：%q", app.settingsPending)
	}
	if got := s.Servers(); len(got) != 1 || got[0].Host != "old" {
		t.Errorf("主密码不匹配时不应恢复元数据：%+v", got)
	}
	gotVault, err := os.ReadFile(filepath.Join(dir, vaultFileName))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotVault, localBefore) {
		t.Error("主密码不匹配时不应替换本地密码库")
	}
	if _, err := os.Stat(filepath.Join(dir, vaultFileName+".pre-restore.bak")); !errors.Is(err, os.ErrNotExist) {
		t.Error("主密码不匹配时不应产生密码库兜底文件")
	}
}

// TestRestoreV1PlaintextBackup 验证旧备份（v1）的明文密码在恢复时写回密码存储，
// 提示里建议清理云端旧文件。
func TestRestoreV1PlaintextBackup(t *testing.T) {
	srcDir := t.TempDir()
	src, err := storage.Load(srcDir)
	if err != nil {
		t.Fatal(err)
	}
	src.AddServer(domain.Server{ID: "s9", Name: "旧备份服务器", Host: "legacy-host"})
	if err := src.Save(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(src.Path())
	if err != nil {
		t.Fatal(err)
	}
	legacy := map[string]any{
		"format":         storage.BackupFormat,
		"version":        1,
		"createdAt":      time.Now(),
		"includeSecrets": true,
		"document":       json.RawMessage(raw),
		"secrets":        map[string]string{domain.NutstoreSecretRef: "legacy-pw"},
	}
	data, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	name := "portal-backup-2026-10-13.json"
	nut := &fakeNutstore{files: map[string][]byte{backuppkg.NutstoreDir + "/" + name: data}}
	app, s := testAppDir(t, t.TempDir(), config{nutstore: nut, secrets: &fakeSecrets{}})
	app.formsCtl.NutstoreAccount = "me@example.com"
	app.saveNutstoreAccount()
	if err := app.secrets.Set(domain.NutstoreSecretRef, "app-pwd"); err != nil {
		t.Fatal(err)
	}
	app.backupCtl.State().List = backuppkg.Entries([]webdav.RemoteFile{{Name: name}})
	app.backupCtl.State().ListLoaded = true

	app.confirm = func(string, string) bool { return true }
	app.backupCtl.Restore(name)

	if got := s.Servers(); len(got) != 1 || got[0].Host != "legacy-host" {
		t.Errorf("应恢复旧备份的数据：%+v", got)
	}
	sec := app.keychain.(*fakeSecrets)
	if got := sec.items[domain.NutstoreSecretRef]; got != "legacy-pw" {
		t.Errorf("旧备份的明文密码应写回钥匙串，得到 %q", got)
	}
	if !strings.Contains(app.settingsPending, "旧备份") || !strings.Contains(app.settingsPending, "明文密码") {
		t.Errorf("提示应提醒旧备份与明文密码：%q", app.settingsPending)
	}
}

// TestRestoreNoVaultConfirmMentionsLegacy 验证没有配对密码库的备份：
// 列表标注「不含密码库」，恢复确认提醒旧版明文密码会写回本机。
func TestRestoreNoVaultConfirmMentionsLegacy(t *testing.T) {
	app, _, tt, nut, _ := configuredBackupApp(t)
	day := time.Date(2026, 10, 13, 10, 0, 0, 0, time.UTC)
	name := backuppkg.FileName(day)
	// 恢复前会先下载并预检备份，因此这里要给一份合法的旧版（v1，含明文密码）备份。
	legacy := []byte(`{"format":"portal-backup","version":1,` +
		`"createdAt":"2026-10-13T10:00:00Z","includeSecrets":true,` +
		`"document":{"version":2,"settings":{},"projects":[]},"secrets":{"k":"v"}}`)
	nut.files = map[string][]byte{backuppkg.NutstoreDir + "/" + name: legacy}
	nut.modified = map[string]time.Time{backuppkg.NutstoreDir + "/" + name: day}
	if err := tt.Click("查看云端备份"); err != nil {
		t.Fatalf("点击查看云端备份：%v", err)
	}
	if !tt.HasText("不含密码库") {
		t.Errorf("没有密码库的备份应标注：%q", tt.Texts())
	}

	var message string
	app.confirm = func(_, msg string) bool {
		message = msg
		return false
	}
	if err := tt.Click("从 " + name + " 恢复"); err != nil {
		t.Fatalf("点击恢复：%v", err)
	}
	if !strings.Contains(message, "旧版备份") || !strings.Contains(message, "写回本机密码存储") {
		t.Errorf("恢复确认应提醒旧版明文密码：%q", message)
	}
}

// TestRestoreBrokenBackupNoConfirm 验证确认前先预检：云端内容不是合法备份时
// 直接提示读取失败，不弹覆盖确认，本地数据保持原样。
func TestRestoreBrokenBackupNoConfirm(t *testing.T) {
	app, s, tt, nut, _ := configuredBackupApp(t)
	day := time.Date(2026, 10, 13, 10, 0, 0, 0, time.UTC)
	name := backuppkg.FileName(day)
	nut.files = map[string][]byte{backuppkg.NutstoreDir + "/" + name: []byte("not a backup")}
	nut.modified = map[string]time.Time{backuppkg.NutstoreDir + "/" + name: day}
	if err := tt.Click("查看坚果云上的备份"); err != nil {
		t.Fatalf("点击查看云端备份：%v", err)
	}

	confirmed := false
	app.confirm = func(string, string) bool { confirmed = true; return true }
	if err := tt.Click("从 " + name + " 恢复"); err != nil {
		t.Fatalf("点击恢复：%v", err)
	}
	if confirmed {
		t.Error("预检失败时不应弹覆盖确认")
	}
	if !tt.HasText("读取备份失败") {
		t.Errorf("应提示读取失败：%q", tt.Texts())
	}
	if got := s.Servers(); len(got) != 0 {
		t.Errorf("预检失败时本地数据不应变化：%+v", got)
	}
	if app.backupCtl.State().Restoring {
		t.Error("失败后应退出恢复中状态")
	}
}

// TestBackupListShowsVault 验证列表按日期聚合：同一天有密码库时标注「含加密密码库」。
func TestBackupListShowsVault(t *testing.T) {
	app, _, tt, nut, _ := configuredBackupApp(t)
	_ = app
	day := time.Date(2026, 10, 14, 10, 0, 0, 0, time.UTC)
	metaName, vaultName := seedBackupFiles(nut, day, []byte("{}"), []byte("vault"))
	nut.modified = map[string]time.Time{
		backuppkg.NutstoreDir + "/" + metaName:  day,
		backuppkg.NutstoreDir + "/" + vaultName: day.Add(time.Minute),
	}

	if err := tt.Click("查看坚果云上的备份"); err != nil {
		t.Fatalf("点击查看云端备份：%v", err)
	}
	if !tt.HasText(metaName) {
		t.Errorf("列表应显示元数据文件名：%q", tt.Texts())
	}
	if !tt.HasText("含加密密码库") {
		t.Errorf("配对密码库应标注：%q", tt.Texts())
	}
	if tt.HasText(vaultName) {
		t.Errorf("密码库文件不应单独成行：%q", tt.Texts())
	}
}

// TestBackupFailureSurfacesAuthError 验证备份失败：提示可读文案并记下失败状态。
func TestBackupFailureSurfacesAuthError(t *testing.T) {
	app, _, tt, nut, _ := configuredBackupApp(t)
	nut.err = webdav.ErrNutstoreAuth

	if err := tt.Click("立即备份到坚果云"); err != nil {
		t.Fatalf("点击立即备份：%v", err)
	}
	if !tt.HasText("坚果云账号或应用密码不正确") {
		t.Errorf("应给出可读提示：%q", tt.Texts())
	}
	st := app.store.Settings()
	if st.LastBackupAt.IsZero() || st.LastBackupOK {
		t.Errorf("应记下失败状态：%+v", st)
	}
	if app.backupCtl.State().Running {
		t.Error("失败后不应停在进行中")
	}
}

// TestBackupListLoadFailure 验证列表读取失败（网络错误）时的提示。
func TestBackupListLoadFailure(t *testing.T) {
	_, _, tt, nut, _ := configuredBackupApp(t)
	nut.err = errors.New("dial tcp: connection refused")

	if err := tt.Click("查看坚果云上的备份"); err != nil {
		t.Fatalf("点击查看云端备份：%v", err)
	}
	if !tt.HasText("读取云端备份失败") {
		t.Errorf("应提示读取失败：%q", tt.Texts())
	}
}

// TestNutstoreErrText 验证错误文案映射：鉴权、不存在、超时与其它。
func TestNutstoreErrText(t *testing.T) {
	app, _, _ := backupApp(t, &fakeNutstore{}, &fakeSecrets{})

	cases := []struct {
		err  error
		want string
	}{
		{webdav.ErrNutstoreAuth, "坚果云账号或应用密码不正确"},
		{webdav.ErrNutstoreNotFound, "云端文件不存在"},
		{storage.ErrNotBackupFile, "这不是 Portal 的坚果云备份文件"},
		{storage.ErrBackupTooNew, "备份来自更新版本的 Portal"},
		{errors.New("某种未知错误"), "某种未知错误"},
	}
	for _, tc := range cases {
		if got := app.backupCtl.ErrText(tc.err); !strings.Contains(got, tc.want) {
			t.Errorf("nutstoreErrText(%v) = %q，应含 %q", tc.err, got, tc.want)
		}
	}
}

// TestNeedAutoBackup 验证自动备份的判断：开关、账号、密码与 24 小时间隔。
func TestNeedAutoBackup(t *testing.T) {
	now := time.Date(2026, 10, 14, 12, 0, 0, 0, time.Local)
	cases := []struct {
		name     string
		enabled  bool
		account  string
		password bool
		last     time.Time
		want     bool
	}{
		{"全齐且从未备份过", true, "me@example.com", true, time.Time{}, true},
		{"开关关闭", false, "me@example.com", true, time.Time{}, false},
		{"没填账号", true, "  ", true, time.Time{}, false},
		{"钥匙串里没有密码", true, "me@example.com", false, time.Time{}, false},
		{"不足 24 小时", true, "me@example.com", true, now.Add(-23 * time.Hour), false},
		{"刚好 24 小时", true, "me@example.com", true, now.Add(-24 * time.Hour), true},
		{"超过 24 小时", true, "me@example.com", true, now.Add(-25 * time.Hour), true},
	}
	for _, tc := range cases {
		got := backuppkg.NeedAutoBackup(tc.enabled, tc.account, tc.password, tc.last, now)
		if got != tc.want {
			t.Errorf("%s：needAutoBackup = %v，期望 %v", tc.name, got, tc.want)
		}
	}
}

// TestBackupEntriesGroups 验证列表聚合：元数据与同日密码库配对、孤儿密码库忽略、
// 按日期倒序（最新的在最前）。
func TestBackupEntriesGroups(t *testing.T) {
	files := []webdav.RemoteFile{
		{Name: "notes.txt"},
		{Name: "portal-backup-2026-10-12.json"},
		{Name: "portal-vault-2026-10-14.portalvault"},
		{Name: "portal-backup-2026-10-14.json"},
		{Name: "portal-vault-2026-10-12.portalvault"},
		{Name: "portal-vault-2026-10-13.portalvault"}, // 没有同日元数据，忽略
	}
	got := backuppkg.Entries(files)
	if len(got) != 2 {
		t.Fatalf("应聚合成 2 份备份，得到 %d：%+v", len(got), got)
	}
	if got[0].Date != "2026-10-14" || got[0].Document.Name != "portal-backup-2026-10-14.json" || got[0].Vault == nil {
		t.Errorf("最新一份应是 10-14 且含密码库：%+v", got[0])
	}
	if got[1].Date != "2026-10-12" || got[1].Vault == nil || got[1].Vault.Name != "portal-vault-2026-10-12.portalvault" {
		t.Errorf("旧一份应是 10-12 且含密码库：%+v", got[1])
	}
}
