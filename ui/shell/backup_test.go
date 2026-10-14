package shell

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"portal/core"
	"portal/store"
)

// fakeNutstore 是内存里的坚果云实现：记录调用、按需注入失败，不发真实网络请求。
type fakeNutstore struct {
	files    map[string][]byte    // "dir/name" → 内容
	modified map[string]time.Time // "dir/name" → 修改时间（列表用）
	auths    []core.NutstoreAuth  // 每次调用带的凭据
	calls    []string             // 调用记录，形如 "upload:Portal/x.json"
	err      error                // 非空时所有调用都返回它
}

// Upload 记录一次上传并写入内存。
func (f *fakeNutstore) Upload(auth core.NutstoreAuth, dir, name string, data []byte) error {
	f.auths = append(f.auths, auth)
	f.calls = append(f.calls, "upload:"+dir+"/"+name)
	if f.err != nil {
		return f.err
	}
	if f.files == nil {
		f.files = map[string][]byte{}
	}
	f.files[dir+"/"+name] = data
	return nil
}

// List 返回 dir 下的文件。
func (f *fakeNutstore) List(auth core.NutstoreAuth, dir string) ([]core.RemoteFile, error) {
	f.auths = append(f.auths, auth)
	f.calls = append(f.calls, "list:"+dir)
	if f.err != nil {
		return nil, f.err
	}
	var out []core.RemoteFile
	for key, data := range f.files {
		gotDir, name, ok := strings.Cut(key, "/")
		if !ok || gotDir != dir {
			continue
		}
		out = append(out, core.RemoteFile{Name: name, Size: int64(len(data)), Modified: f.modified[key]})
	}
	return out, nil
}

// Download 返回指定文件的内容。
func (f *fakeNutstore) Download(auth core.NutstoreAuth, dir, name string) ([]byte, error) {
	f.auths = append(f.auths, auth)
	f.calls = append(f.calls, "download:"+dir+"/"+name)
	if f.err != nil {
		return nil, f.err
	}
	data, ok := f.files[dir+"/"+name]
	if !ok {
		return nil, core.ErrNutstoreNotFound
	}
	return data, nil
}

// Delete 删除指定文件（幂等）。
func (f *fakeNutstore) Delete(auth core.NutstoreAuth, dir, name string) error {
	f.auths = append(f.auths, auth)
	f.calls = append(f.calls, "delete:"+dir+"/"+name)
	if f.err != nil {
		return f.err
	}
	delete(f.files, dir+"/"+name)
	return nil
}

// uploads 返回上传过的文件名（按调用顺序）。
func (f *fakeNutstore) uploads() []string {
	var out []string
	for _, c := range f.calls {
		if name, ok := strings.CutPrefix(c, "upload:"+nutstoreDir+"/"); ok {
			out = append(out, name)
		}
	}
	return out
}

// backupApp 构造带注入的坚果云实现与钥匙串、并驱动「设置窗口 · 坚果云备份分类」的应用。
func backupApp(t *testing.T, nut *fakeNutstore, sec *fakeSecrets) (*App, *store.Store, *ui.Tester) {
	t.Helper()
	app, s := testApp(t, config{nutstore: nut, secrets: sec})
	app.termApps, app.editorApps = appCandidates()
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	openSettingsSection(t, tt, "坚果云备份")
	return app, s, tt
}

// configuredBackupApp 在上面的基础上预置好账号与应用密码（备份按钮转为可用）。
func configuredBackupApp(t *testing.T) (*App, *store.Store, *ui.Tester, *fakeNutstore, *fakeSecrets) {
	t.Helper()
	nut := &fakeNutstore{}
	sec := &fakeSecrets{}
	app, s, tt := backupApp(t, nut, sec)
	app.nutstoreAccount = "me@example.com"
	app.saveNutstoreAccount()
	if err := sec.Set(store.NutstoreSecretRef, "app-pwd"); err != nil {
		t.Fatal(err)
	}
	return app, s, tt, nut, sec
}

// TestNutstoreCardRenders 验证设置窗口里的坚果云卡片：要素齐全，
// 未配置账号与密码时「立即备份」禁用并给出提示。
func TestNutstoreCardRenders(t *testing.T) {
	nut := &fakeNutstore{}
	app, s, tt := backupApp(t, nut, &fakeSecrets{})
	s.AddServer(store.Server{ID: store.NewID(), Name: "生产", Host: "prod"})

	for _, want := range []string{"坚果云备份", "坚果云账号", "立即备份", "每天自动备份", "查看云端备份"} {
		if !tt.HasText(want) {
			t.Errorf("设置窗口应显示 %q：%q", want, tt.Texts())
		}
	}
	if !tt.HasText("先填好账号与应用密码") {
		t.Errorf("未配置时应有提示：%q", tt.Texts())
	}
	// 未配置时点「立即备份」：按钮是禁用的，因此不会产生任何上传。
	if err := tt.Click("立即备份到坚果云"); err != nil {
		t.Fatalf("点击立即备份：%v", err)
	}
	if len(nut.uploads()) != 0 {
		t.Errorf("未配置时不应上传：%v", nut.uploads())
	}
	if app.backup.running {
		t.Error("未配置时不应进入备份状态")
	}
}

// TestNutstoreAccountAndPasswordSaved 验证账号改动即落盘、密码点保存才进钥匙串。
func TestNutstoreAccountAndPasswordSaved(t *testing.T) {
	sec := &fakeSecrets{}
	app, _, tt := backupApp(t, &fakeNutstore{}, sec)

	if err := tt.Click("坚果云账号"); err != nil {
		t.Fatalf("聚焦账号输入框：%v", err)
	}
	tt.Type("me@example.com")
	if got := app.store.Settings().NutstoreAccount; got != "me@example.com" {
		t.Errorf("账号应改动即落盘，得到 %q", got)
	}

	if err := tt.Click("输入坚果云应用密码"); err != nil {
		t.Fatalf("聚焦密码输入框：%v", err)
	}
	tt.Type("app-pwd")
	if len(sec.sets) != 0 {
		t.Errorf("输入过程中不应写钥匙串：%v", sec.sets)
	}
	if err := tt.Click("保存坚果云应用密码"); err != nil {
		t.Fatalf("点击保存密码：%v", err)
	}
	if want := store.NutstoreSecretRef + "=app-pwd"; !slices.Contains(sec.sets, want) {
		t.Errorf("应写入钥匙串：期望 %q，得到 %v", want, sec.sets)
	}
	if app.backup.passwordDraft != "" {
		t.Error("保存后应清空密码草稿")
	}
	if !tt.HasText("应用密码已保存到钥匙串") {
		t.Errorf("应有保存提示：%q", tt.Texts())
	}
	if !app.nutstoreReady() {
		t.Error("账号与密码齐备后应视为已配置")
	}
}

// TestBackupNowUploads 验证「立即备份」：上传到约定路径、内容是可解析的备份、
// 凭据正确、状态与提示更新。
func TestBackupNowUploads(t *testing.T) {
	app, s, tt, nut, _ := configuredBackupApp(t)
	s.AddServer(store.Server{ID: store.NewID(), Name: "生产", Host: "prod"})
	s.AddAccount(store.Account{ID: store.NewID(), Name: "前台"})

	if err := tt.Click("立即备份到坚果云"); err != nil {
		t.Fatalf("点击立即备份：%v", err)
	}
	want := backupFileName(time.Now())
	if got := nut.uploads(); len(got) != 1 || got[0] != want {
		t.Fatalf("应上传一次 %q：%v", want, got)
	}
	if len(nut.auths) == 0 || nut.auths[0].Account != "me@example.com" || nut.auths[0].Password != "app-pwd" {
		t.Errorf("应带配置的凭据：%+v", nut.auths)
	}

	var doc store.BackupDoc
	if err := json.Unmarshal(nut.files[nutstoreDir+"/"+want], &doc); err != nil {
		t.Fatalf("上传内容应是备份 JSON：%v", err)
	}
	if doc.Format != store.BackupFormat || doc.IncludeSecrets {
		t.Errorf("信封字段不符：%+v", doc)
	}
	var inner store.Document
	if err := json.Unmarshal(doc.Document, &inner); err != nil {
		t.Fatalf("document 解析失败：%v", err)
	}
	if len(inner.Servers) != 1 || len(inner.Accounts) != 1 {
		t.Errorf("备份应带整库数据：%+v", inner)
	}

	st := app.store.Settings()
	if st.LastBackupAt.IsZero() || !st.LastBackupOK {
		t.Errorf("应记录成功状态：%+v", st)
	}
	if !tt.HasText("已备份 0 个项目 / 1 台服务器 / 1 个账号 → " + want) {
		t.Errorf("应有成功提示：%q", tt.Texts())
	}
	if !tt.HasText("上次备份：") || !tt.HasText("（成功）") {
		t.Errorf("状态小字应更新：%q", tt.Texts())
	}
}

// TestBackupKeepsSeven 验证云端只保留最近 7 份：多出来的旧备份被删除。
func TestBackupKeepsSeven(t *testing.T) {
	app, _, tt, nut, _ := configuredBackupApp(t)
	_ = app
	nut.files = map[string][]byte{}
	// 预置 8 份旧备份（日期从早到晚）。
	var names []string
	for day := 1; day <= 8; day++ {
		name := backupFileName(time.Date(2026, 10, day, 10, 0, 0, 0, time.UTC))
		names = append(names, name)
		nut.files[nutstoreDir+"/"+name] = []byte("{}")
	}

	if err := tt.Click("立即备份到坚果云"); err != nil {
		t.Fatalf("点击立即备份：%v", err)
	}
	// 新备份 + 8 份旧的 = 9 份，应删掉最旧的 1 份（10-01），剩 8 份？不：
	// 保留 7 份，即新备份 + 6 份旧的，应删掉最旧的 2 份（10-01、10-02）。
	survived := 0
	for key := range nut.files {
		if _, name, _ := strings.Cut(key, "/"); strings.HasPrefix(name, backupFilePrefix) {
			survived++
		}
	}
	if survived != backupKeep {
		t.Errorf("云端应保留 %d 份，得到 %d：%v", backupKeep, survived, nut.files)
	}
	for _, gone := range names[:2] {
		if _, ok := nut.files[nutstoreDir+"/"+gone]; ok {
			t.Errorf("最旧的 %q 应被删除", gone)
		}
	}
	if _, ok := nut.files[nutstoreDir+"/"+names[2]]; !ok {
		t.Errorf("第 3 旧的 %q 应保留", names[2])
	}
}

// TestBackupWithSecretsConfirm 验证勾选「包含密码」：先二次确认，
// 取消不上传；确认后备份里带明文密码。
func TestBackupWithSecretsConfirm(t *testing.T) {
	app, s, tt, nut, sec := configuredBackupApp(t)
	cred := store.Credential{ID: store.NewID(), Account: "admin"}
	s.AddAccount(store.Account{ID: store.NewID(), Name: "前台", Credentials: []store.Credential{cred}})
	sec.seed(cred.SecretRefName(), "cred-pwd")

	allow := false
	app.confirm = func(_, message string) bool {
		if !strings.Contains(message, "明文") {
			t.Errorf("确认文案应说明明文：%q", message)
		}
		return allow
	}
	if err := tt.Click("备份包含密码"); err != nil {
		t.Fatalf("勾选包含密码：%v", err)
	}
	if !app.backup.includeSecrets {
		t.Fatal("勾选后开关应打开")
	}

	if err := tt.Click("立即备份到坚果云"); err != nil {
		t.Fatalf("点击立即备份：%v", err)
	}
	if len(nut.uploads()) != 0 {
		t.Fatalf("取消确认后不应上传：%v", nut.uploads())
	}

	allow = true
	if err := tt.Click("立即备份到坚果云"); err != nil {
		t.Fatalf("再次点击立即备份：%v", err)
	}
	name := backupFileName(time.Now())
	var doc store.BackupDoc
	if err := json.Unmarshal(nut.files[nutstoreDir+"/"+name], &doc); err != nil {
		t.Fatalf("上传内容应是备份 JSON：%v", err)
	}
	if !doc.IncludeSecrets {
		t.Error("应标记含密码")
	}
	if doc.Secrets[cred.SecretRefName()] != "cred-pwd" {
		t.Errorf("应带上凭据密码：%v", doc.Secrets)
	}
}

// TestBackupListAndRestore 验证「查看云端备份」列表与「恢复」：
// 二次确认 → 覆盖本地数据（先另存 .bak）→ 重置会话并导航。
func TestBackupListAndRestore(t *testing.T) {
	// 先造一份「另一台机器」的备份：一台服务器 + 一个账号。
	srcDir := t.TempDir()
	src, err := store.Load(srcDir)
	if err != nil {
		t.Fatal(err)
	}
	src.AddServer(store.Server{ID: "s9", Name: "云端来的服务器", Host: "backup-host"})
	src.AddAccount(store.Account{ID: "a9", Name: "云端来的账号"})
	if err := src.Save(); err != nil {
		t.Fatal(err)
	}
	backup, err := src.Backup(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	name := "portal-backup-2026-10-13.json"

	nut := &fakeNutstore{
		files:    map[string][]byte{nutstoreDir + "/" + name: backup.Data},
		modified: map[string]time.Time{nutstoreDir + "/" + name: time.Date(2026, 10, 13, 10, 0, 0, 0, time.UTC)},
	}
	dir := t.TempDir()
	app, s := testAppDir(t, dir, config{nutstore: nut, secrets: &fakeSecrets{}})
	app.nutstoreAccount = "me@example.com"
	app.saveNutstoreAccount()
	if err := app.secrets.Set(store.NutstoreSecretRef, "app-pwd"); err != nil {
		t.Fatal(err)
	}
	s.AddServer(store.Server{ID: "old", Name: "本地旧服务器", Host: "old"})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	openSettingsSection(t, tt, "坚果云备份")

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
	if app.serverDraft != nil || len(app.gitStates) != 0 || len(app.modulePaths) != 0 {
		t.Error("恢复后会话状态应已清空")
	}
	if app.router.Path() != startPath(s) {
		t.Errorf("恢复后应重新导航：%q，期望 %q", app.router.Path(), startPath(s))
	}
	if !tt.HasText("已从「" + name + "」恢复 0 个项目 / 1 台服务器 / 1 个账号") {
		t.Errorf("应有恢复提示：%q", tt.Texts())
	}
}

// TestBackupFailureSurfacesAuthError 验证备份失败：提示可读文案并记下失败状态。
func TestBackupFailureSurfacesAuthError(t *testing.T) {
	app, _, tt, nut, _ := configuredBackupApp(t)
	nut.err = core.ErrNutstoreAuth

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
	if app.backup.running {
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
		{core.ErrNutstoreAuth, "坚果云账号或应用密码不正确"},
		{core.ErrNutstoreNotFound, "云端文件不存在"},
		{store.ErrNotBackupFile, "这不是 Portal 的坚果云备份文件"},
		{store.ErrBackupTooNew, "备份来自更新版本的 Portal"},
		{errors.New("某种未知错误"), "某种未知错误"},
	}
	for _, tc := range cases {
		if got := app.nutstoreErrText(tc.err); !strings.Contains(got, tc.want) {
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
		got := needAutoBackup(tc.enabled, tc.account, tc.password, tc.last, now)
		if got != tc.want {
			t.Errorf("%s：needAutoBackup = %v，期望 %v", tc.name, got, tc.want)
		}
	}
}

// TestBackupFilesFilterAndOrder 验证列表过滤与倒序：只留备份文件、最新在最前。
func TestBackupFilesFilterAndOrder(t *testing.T) {
	files := []core.RemoteFile{
		{Name: "notes.txt"},
		{Name: "portal-backup-2026-10-12.json"},
		{Name: "portal-backup-2026-10-14.json"},
		{Name: "other-2026-10-14.json"},
	}
	got := backupFiles(files)
	want := []string{"portal-backup-2026-10-14.json", "portal-backup-2026-10-12.json"}
	names := make([]string, 0, len(got))
	for _, f := range got {
		names = append(names, f.Name)
	}
	if !slices.Equal(names, want) {
		t.Errorf("过滤与排序不符：%v，期望 %v", names, want)
	}
}
