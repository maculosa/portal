package shell

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/keychain"
	"cc.banmao.portal/portal/internal/platform/webdav"
	"cc.banmao.portal/portal/internal/storage"
	backuppkg "cc.banmao.portal/portal/internal/ui/shell/backup"
)

// fakeNutstore 是内存里的坚果云实现：记录调用、按需注入失败，不发真实网络请求。
type fakeNutstore struct {
	files    map[string][]byte     // "dir/name" → 内容
	modified map[string]time.Time  // "dir/name" → 修改时间（列表用）
	auths    []webdav.NutstoreAuth // 每次调用带的凭据
	calls    []string              // 调用记录，形如 "upload:Portal/x.json"
	err      error                 // 非空时所有调用都返回它
}

// Upload 记录一次上传并写入内存。
func (f *fakeNutstore) Upload(auth webdav.NutstoreAuth, dir, name string, data []byte) error {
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
func (f *fakeNutstore) List(auth webdav.NutstoreAuth, dir string) ([]webdav.RemoteFile, error) {
	f.auths = append(f.auths, auth)
	f.calls = append(f.calls, "list:"+dir)
	if f.err != nil {
		return nil, f.err
	}
	var out []webdav.RemoteFile
	for key, data := range f.files {
		gotDir, name, ok := strings.Cut(key, "/")
		if !ok || gotDir != dir {
			continue
		}
		out = append(out, webdav.RemoteFile{Name: name, Size: int64(len(data)), Modified: f.modified[key]})
	}
	return out, nil
}

// Download 返回指定文件的内容。
func (f *fakeNutstore) Download(auth webdav.NutstoreAuth, dir, name string) ([]byte, error) {
	f.auths = append(f.auths, auth)
	f.calls = append(f.calls, "download:"+dir+"/"+name)
	if f.err != nil {
		return nil, f.err
	}
	data, ok := f.files[dir+"/"+name]
	if !ok {
		return nil, webdav.ErrNutstoreNotFound
	}
	return data, nil
}

// Delete 删除指定文件（幂等）。
func (f *fakeNutstore) Delete(auth webdav.NutstoreAuth, dir, name string) error {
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
		if name, ok := strings.CutPrefix(c, "upload:"+backuppkg.NutstoreDir+"/"); ok {
			out = append(out, name)
		}
	}
	return out
}

// newSettingsTester 构造设置窗口的测试器。
// 导出区新增「任务历史」一行后，云端备份列表里的「恢复」会落到默认窗口高度之下，
// 因此测试窗口略高一些，保证目标按钮的点击中心可见（真实窗口里滚动即可看到）。
func newSettingsTester(app *App) *ui.Tester {
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	tt.SetSize(settingsWindowWidth, settingsWindowHeight+180)
	return tt
}

// backupApp 构造带注入的坚果云实现与钥匙串、并驱动「设置窗口 · 备份与导出分类」的应用。
func backupApp(t *testing.T, nut *fakeNutstore, sec *fakeSecrets) (*App, *storage.Store, *ui.Tester) {
	t.Helper()
	app, s := testApp(t, config{nutstore: nut, secrets: sec})
	app.appsCtl.Set(appCandidates())
	tt := newSettingsTester(app)
	openSettingsSection(t, tt, "备份与导出")
	return app, s, tt
}

// configuredBackupApp 在上面的基础上预置好账号与应用密码（备份按钮转为可用）。
func configuredBackupApp(t *testing.T) (*App, *storage.Store, *ui.Tester, *fakeNutstore, *fakeSecrets) {
	t.Helper()
	nut := &fakeNutstore{}
	sec := &fakeSecrets{}
	app, s, tt := backupApp(t, nut, sec)
	app.formsCtl.NutstoreAccount = "me@example.com"
	app.saveNutstoreAccount()
	if err := sec.Set(domain.NutstoreSecretRef, "app-pwd"); err != nil {
		t.Fatal(err)
	}
	// 就绪后「按钮不可用原因」提示消失、布局上移，先重绘一帧让点击坐标对得上。
	tt.Frame()
	return app, s, tt, nut, sec
}

// vaultBackupApp 构造带密码库（已解锁）的应用：坚果云应用密码存在密码库里，
// 备份与恢复都要在解锁态下进行。返回数据目录以便读取密码库文件。
func vaultBackupApp(t *testing.T, entries map[string]string, cfg config) (*App, *storage.Store, *ui.Tester, *fakeNutstore, string) {
	t.Helper()
	dir := t.TempDir()
	seeded := map[string]string{domain.NutstoreSecretRef: "app-pwd"}
	for ref, pwd := range entries {
		seeded[ref] = pwd
	}
	createShellVault(t, dir, shellVaultMaster, seeded)
	nut := &fakeNutstore{}
	cfg.nutstore = nut
	app, s := testAppDir(t, dir, cfg)
	app.appsCtl.Set(appCandidates())
	app.formsCtl.NutstoreAccount = "me@example.com"
	app.saveNutstoreAccount()
	if err := app.vault.Unlock(shellVaultMaster); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	app.rememberVaultMaster(shellVaultMaster)
	tt := newSettingsTester(app)
	openSettingsSection(t, tt, "备份与导出")
	return app, s, tt, nut, dir
}

// seedBackupFiles 往假云端放一份元数据 + 同日密码库（内容由调用方提供）。
func seedBackupFiles(nut *fakeNutstore, day time.Time, meta, vault []byte) (metaName, vaultName string) {
	metaName = backuppkg.FileName(day)
	vaultName = backuppkg.VaultBackupName(day)
	if nut.files == nil {
		nut.files = map[string][]byte{}
	}
	nut.files[backuppkg.NutstoreDir+"/"+metaName] = meta
	nut.files[backuppkg.NutstoreDir+"/"+vaultName] = vault
	return metaName, vaultName
}

// TestNutstoreCardRenders 验证设置窗口里的坚果云卡片：要素齐全，
// 未配置账号与密码时「立即备份」禁用并给出提示。
func TestNutstoreCardRenders(t *testing.T) {
	nut := &fakeNutstore{}
	app, s, tt := backupApp(t, nut, &fakeSecrets{})
	s.AddServer(domain.Server{ID: storage.NewID(), Name: "生产", Host: "prod"})

	for _, want := range []string{"坚果云备份", "坚果云账号", "立即备份", "每天自动备份", "查看云端备份"} {
		if !tt.HasText(want) {
			t.Errorf("设置窗口应显示 %q：%q", want, tt.Texts())
		}
	}
	if !tt.HasText("先填好账号与应用密码") {
		t.Errorf("未配置时应有提示：%q", tt.Texts())
	}
	if tt.HasText("备份包含密码") {
		t.Errorf("云端备份不应再有「包含密码」开关：%q", tt.Texts())
	}
	if !tt.HasText("密文") {
		t.Errorf("应说明密码库以密文上传：%q", tt.Texts())
	}
	for _, want := range []string{"旧版备份", "删除云端旧文件"} {
		if !tt.HasText(want) {
			t.Errorf("应提示旧备份含明文、恢复后删除云端旧文件（缺 %q）：%q", want, tt.Texts())
		}
	}
	// 未配置时点「立即备份」：按钮是禁用的，因此不会产生任何上传。
	if err := tt.Click("立即备份到坚果云"); err != nil {
		t.Fatalf("点击立即备份：%v", err)
	}
	if len(nut.uploads()) != 0 {
		t.Errorf("未配置时不应上传：%v", nut.uploads())
	}
	if app.backupCtl.State().Running {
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
	if want := domain.NutstoreSecretRef + "=app-pwd"; !slices.Contains(sec.sets, want) {
		t.Errorf("应写入钥匙串：期望 %q，得到 %v", want, sec.sets)
	}
	if app.backupCtl.State().PasswordDraft != "" {
		t.Error("保存后应清空密码草稿")
	}
	if !tt.HasText("应用密码已保存") {
		t.Errorf("应有保存提示：%q", tt.Texts())
	}
	if !app.backupCtl.NutstoreReady() {
		t.Error("账号与密码齐备后应视为已配置")
	}
}

// TestBackupNowUploads 验证「立即备份」：上传到约定路径、内容是可解析的 v4 备份（只含配置）、
// 凭据正确、状态与提示更新。
func TestBackupNowUploads(t *testing.T) {
	app, s, tt, nut, _ := configuredBackupApp(t)
	s.AddServer(domain.Server{ID: storage.NewID(), Name: "生产", Host: "prod"})
	s.AddAccount(domain.Account{ID: storage.NewID(), Name: "前台"})
	s.AppendRun(domain.RunRecord{
		ProjectID: "p1", TaskID: "t1", TaskName: "构建", Command: "make build",
		StartedAt: time.Now(), EndedAt: time.Now(), Status: domain.RunStatusExited,
		Lines: []string{"ok"},
	})
	if err := s.SaveHistory(); err != nil {
		t.Fatal(err)
	}

	if err := tt.Click("立即备份到坚果云"); err != nil {
		t.Fatalf("点击立即备份：%v", err)
	}
	want := backuppkg.FileName(time.Now())
	if got := nut.uploads(); len(got) != 1 || got[0] != want {
		t.Fatalf("应只上传一次元数据 %q：%v", want, got)
	}
	if len(nut.auths) == 0 || nut.auths[0].Account != "me@example.com" || nut.auths[0].Password != "app-pwd" {
		t.Errorf("应带配置的凭据：%+v", nut.auths)
	}

	uploaded := string(nut.files[backuppkg.NutstoreDir+"/"+want])
	var doc storage.BackupDoc
	if err := json.Unmarshal([]byte(uploaded), &doc); err != nil {
		t.Fatalf("上传内容应是备份 JSON：%v", err)
	}
	if doc.Format != storage.BackupFormat || doc.Version != storage.BackupVersion || doc.IncludeSecrets {
		t.Errorf("信封字段不符：%+v", doc)
	}
	var inner domain.Document
	if err := json.Unmarshal(doc.Document, &inner); err != nil {
		t.Fatalf("document 解析失败：%v", err)
	}
	if len(inner.Servers) != 1 || len(inner.Accounts) != 1 {
		t.Errorf("备份应带整库数据：%+v", inner)
	}
	// 本机有历史，但备份只含配置：文件里不应出现 history 字段。
	if strings.Contains(uploaded, `"history"`) {
		t.Error("备份只含配置，不应附带运行历史")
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

// TestBackupUploadsVaultCiphertext 验证有密码库时：元数据与加密库各上传一份，
// 库文件字节与本地文件一致、不含明文密码，提示里标明含加密密码库。
func TestBackupUploadsVaultCiphertext(t *testing.T) {
	app, s, tt, nut, dir := vaultBackupApp(t, map[string]string{"server:s1:ssh": "plain-secret"}, config{})
	s.AddServer(domain.Server{ID: storage.NewID(), Name: "生产", Host: "prod"})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	if err := tt.Click("立即备份到坚果云"); err != nil {
		t.Fatalf("点击立即备份：%v", err)
	}
	wantMeta := backuppkg.FileName(time.Now())
	wantVault := backuppkg.VaultBackupName(time.Now())
	if got := nut.uploads(); len(got) != 2 || got[0] != wantMeta || got[1] != wantVault {
		t.Fatalf("应依次上传元数据与密码库：%v", got)
	}

	local, err := os.ReadFile(filepath.Join(dir, vaultFileName))
	if err != nil {
		t.Fatalf("读取本地密码库：%v", err)
	}
	remote := nut.files[backuppkg.NutstoreDir+"/"+wantVault]
	if !bytes.Equal(remote, local) {
		t.Error("上传的密码库应与本地文件逐字节一致")
	}
	if bytes.Contains(remote, []byte("plain-secret")) {
		t.Error("上传的密码库不应含明文密码")
	}

	var doc storage.BackupDoc
	if err := json.Unmarshal(nut.files[backuppkg.NutstoreDir+"/"+wantMeta], &doc); err != nil {
		t.Fatalf("上传内容应是备份 JSON：%v", err)
	}
	if doc.Version != storage.BackupVersion || doc.IncludeSecrets || len(doc.Secrets) != 0 {
		t.Errorf("元数据不应含明文密码：%+v", doc)
	}
	if !tt.HasText("（含加密密码库）") {
		t.Errorf("成功提示应标明含加密密码库：%q", tt.Texts())
	}
	_ = app
}

// TestBackupKeepsSevenEach 验证两类文件各保留最近 7 份。
func TestBackupKeepsSevenEach(t *testing.T) {
	app, _, tt, nut, _ := vaultBackupApp(t, nil, config{})
	_ = app
	nut.files = map[string][]byte{}
	var metas, vaults []string
	for day := 1; day <= 8; day++ {
		d := time.Date(2026, 10, day, 10, 0, 0, 0, time.UTC)
		meta, vault := seedBackupFiles(nut, d, []byte("{}"), []byte("vault"))
		metas = append(metas, meta)
		vaults = append(vaults, vault)
	}

	if err := tt.Click("立即备份到坚果云"); err != nil {
		t.Fatalf("点击立即备份：%v", err)
	}
	count := func(prefix, suffix string) int {
		n := 0
		for key := range nut.files {
			_, name, _ := strings.Cut(key, "/")
			if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, suffix) {
				n++
			}
		}
		return n
	}
	if got := count(backuppkg.BackupFilePrefix, backuppkg.BackupFileSuffix); got != backuppkg.BackupKeep {
		t.Errorf("云端应保留 %d 份元数据，得到 %d", backuppkg.BackupKeep, got)
	}
	if got := count(backuppkg.VaultFilePrefix, backuppkg.VaultFileSuffix); got != backuppkg.BackupKeep {
		t.Errorf("云端应保留 %d 份密码库，得到 %d", backuppkg.BackupKeep, got)
	}
	for _, gone := range [][]string{metas[:2], vaults[:2]} {
		for _, name := range gone {
			if _, ok := nut.files[backuppkg.NutstoreDir+"/"+name]; ok {
				t.Errorf("最旧的 %q 应被删除", name)
			}
		}
	}
	if _, ok := nut.files[backuppkg.NutstoreDir+"/"+metas[2]]; !ok {
		t.Errorf("第 3 旧的 %q 应保留", metas[2])
	}
	if _, ok := nut.files[backuppkg.NutstoreDir+"/"+vaults[2]]; !ok {
		t.Errorf("第 3 旧的 %q 应保留", vaults[2])
	}
}

// TestAutoBackupPausedWhenLocked 验证锁定且未托管时自动备份暂停；
// 手动备份会先弹解锁，解锁后照常上传元数据与密码库。
func TestAutoBackupPausedWhenLocked(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, map[string]string{domain.NutstoreSecretRef: "app-pwd"})
	nut := &fakeNutstore{}
	app, s := testAppDir(t, dir, config{nutstore: nut})
	app.formsCtl.NutstoreAccount = "me@example.com"
	app.saveNutstoreAccount()
	s.SetNutstoreAutoBackup(true)
	if !app.store.Settings().NutstoreAutoBackup {
		t.Fatal("自动备份开关应已打开")
	}

	app.backupCtl.CheckAutoBackup()
	if got := nut.uploads(); len(got) != 0 {
		t.Fatalf("锁定态不应自动备份：%v", got)
	}
	if !strings.Contains(app.backupCtl.StatusText(), "自动备份暂停") {
		t.Errorf("状态小字应说明自动备份暂停：%q", app.backupCtl.StatusText())
	}

	app.backupCtl.BackupNow()
	if !app.vaultUI.UnlockOpen || app.vaultUI.Origin != vaultOriginSettings {
		t.Fatalf("手动备份应先弹设置窗口的解锁弹层：%+v", app.vaultUI)
	}
	tt := newSettingsTester(app)
	submitUnlockModal(t, tt, shellVaultMaster)
	if got := nut.uploads(); len(got) != 2 {
		t.Fatalf("解锁后应上传元数据与密码库：%v", got)
	}
}

// TestAutoBackupWithCustodyRuns 验证开启钥匙串托管时启动即自动解锁，自动备份照常执行。
func TestAutoBackupWithCustodyRuns(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, map[string]string{domain.NutstoreSecretRef: "app-pwd"})
	setShellVaultCustody(t, dir, true)
	sec := &fakeSecrets{}
	sec.seed(keychain.VaultMasterRef, shellVaultMaster)
	nut := &fakeNutstore{}
	app, s := testAppDir(t, dir, config{nutstore: nut, secrets: sec})
	if app.vault.Locked() {
		t.Fatal("托管时启动应自动解锁")
	}
	app.formsCtl.NutstoreAccount = "me@example.com"
	app.saveNutstoreAccount()
	s.SetNutstoreAutoBackup(true)

	app.backupCtl.CheckAutoBackup()
	if got := nut.uploads(); len(got) != 2 {
		t.Fatalf("托管解锁后应自动上传元数据与密码库：%v", got)
	}
	if strings.Contains(app.backupCtl.StatusText(), "自动备份暂停") {
		t.Errorf("解锁态不应提示自动备份暂停：%q", app.backupCtl.StatusText())
	}
}

// TestBackupListAndRestore 验证「查看云端备份」列表与「恢复」：
// 二次确认 → 覆盖本地数据（先另存 .bak）→ 重置会话并导航。
