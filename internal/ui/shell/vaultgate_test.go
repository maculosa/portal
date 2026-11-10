package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"testing"

	"github.com/egoist/mygo/ui"

	keychainpkg "cc.banmao.portal/portal/internal/platform/keychain"
	"cc.banmao.portal/portal/internal/storage"
	accpkg "cc.banmao.portal/portal/internal/ui/shell/account"
	serverpkg "cc.banmao.portal/portal/internal/ui/shell/server"
)

// lockedVaultApp 建一个已有密码库（锁定态）的应用并返回主窗口测试器。
func lockedVaultApp(t *testing.T, entries map[string]string) (*App, *ui.Tester) {
	t.Helper()
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, entries)
	app, _ := testAppDir(t, dir, config{})
	return app, ui.NewTester(app.View, 1200, 800)
}

// submitUnlockModal 在解锁弹层里输入主密码并回车提交。
func submitUnlockModal(t *testing.T, tt *ui.Tester, master string) {
	t.Helper()
	tt.Frame()
	if !tt.HasText("解锁密码库") {
		t.Fatalf("应显示解锁弹层：%q", tt.Texts())
	}
	typeInto(t, tt, "解锁密码", master)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
}

// TestCopyLockedPromptsUnlock 验证锁定态复制先弹出解锁；错误密码留在弹层，
// 正确密码后关闭弹层、自动完成复制并写入剪贴板。
func TestCopyLockedPromptsUnlock(t *testing.T) {
	app, tt := lockedVaultApp(t, map[string]string{"server:s1:ssh": "pw"})

	app.copySecret(vaultOriginMain, "server:s1:ssh", sshSecretWhat)
	if !app.vaultUI.unlockOpen || app.vaultUI.origin != vaultOriginMain {
		t.Fatalf("应打开主窗口的解锁弹层：%+v", app.vaultUI)
	}
	if app.vaultUI.pending == nil {
		t.Fatal("应记住解锁后要执行的动作")
	}
	if got := app.clipboardText(); got != "" {
		t.Errorf("解锁前不应复制：%q", got)
	}

	tt.Frame()
	if !tt.HasText("解锁密码库") {
		t.Fatalf("主窗口应显示解锁弹层：%q", tt.Texts())
	}

	// 错误主密码：弹层保留并显示错误。
	typeInto(t, tt, "解锁密码", "wrong master")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !app.vaultUI.unlockOpen {
		t.Fatal("密码错误时弹层应保留")
	}
	if !tt.HasText("主密码不正确或密码库文件已损坏") {
		t.Errorf("应显示错误提示：%q", tt.Texts())
	}
	if app.vaultUI.draft != "" {
		t.Errorf("失败后应清空草稿，得到 %q", app.vaultUI.draft)
	}

	// 正确主密码：解锁并完成复制。
	submitUnlockModal(t, tt, shellVaultMaster)
	if app.vault.Locked() {
		t.Fatal("应已解锁")
	}
	if app.vaultUI.unlockOpen || app.vaultUI.pending != nil {
		t.Errorf("解锁后应关闭弹层并清空待执行动作：%+v", app.vaultUI)
	}
	if got := app.clipboardText(); got != "pw" {
		t.Errorf("解锁后应完成复制，得到 %q", got)
	}
	if !app.vault.Has("server:s1:ssh") {
		t.Error("条目应留在密码库")
	}
}

// TestUnlockModalEscapeCancels 验证 Esc 取消：不执行待办、清空草稿、保持锁定。
func TestUnlockModalEscapeCancels(t *testing.T) {
	app, tt := lockedVaultApp(t, map[string]string{"ref": "pw"})
	app.copySecret(vaultOriginMain, "ref", "「测试」的密码")
	tt.Frame()

	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	if app.vaultUI.unlockOpen || app.vaultUI.pending != nil {
		t.Errorf("Esc 后应关闭弹层并丢弃待办：%+v", app.vaultUI)
	}
	if app.vaultUI.draft != "" || app.vaultUI.err != "" {
		t.Errorf("Esc 后应清空草稿与错误：%+v", app.vaultUI)
	}
	if !app.vault.Locked() {
		t.Error("取消后应保持锁定")
	}
	if got := app.clipboardText(); got != "" {
		t.Errorf("取消后不应复制：%q", got)
	}
}

// TestUnlockModalSettingsOrigin 验证弹层只挂在发起动作的窗口：
// 设置窗口发起的动作在主窗口不可见，且在设置窗口里完成解锁。
func TestUnlockModalSettingsOrigin(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, map[string]string{domain.NutstoreSecretRef: "pw"})
	app, _ := testAppDir(t, dir, config{})
	settingsTT := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	mainTT := ui.NewTester(app.View, 1200, 800)

	app.copySecret(vaultOriginSettings, domain.NutstoreSecretRef, "坚果云应用密码")
	settingsTT.Frame()
	mainTT.Frame()

	if !settingsTT.HasText("解锁密码库") {
		t.Fatalf("设置窗口应显示解锁弹层：%q", settingsTT.Texts())
	}
	if mainTT.HasText("解锁密码库") {
		t.Error("设置窗口发起的弹层不应出现在主窗口")
	}

	submitUnlockModal(t, settingsTT, shellVaultMaster)
	if app.vault.Locked() {
		t.Fatal("应已解锁")
	}
	if got := app.clipboardText(); got != "pw" {
		t.Errorf("解锁后应完成复制，得到 %q", got)
	}
	if !settingsTT.HasText("坚果云应用密码已复制到剪贴板") {
		t.Errorf("提示应留在设置窗口：%q", settingsTT.Texts())
	}
	if mainTT.HasText("坚果云应用密码已复制到剪贴板") {
		t.Error("设置窗口的提示不应出现在主窗口")
	}
}

// TestSecretCopyable 验证复制按钮的可见性：锁定态可点（点击后解锁），
// 解锁后只在条目存在时可点；未创建密码库时沿用钥匙串可用性。
func TestSecretCopyable(t *testing.T) {
	app, _ := lockedVaultApp(t, map[string]string{"ref": "pw"})

	if !app.secretCopyable("ref") {
		t.Error("锁定态已存在的条目应可点（点击后解锁）")
	}
	if !app.secretCopyable("missing") {
		t.Error("锁定态无法判断条目是否存在，应可点")
	}
	if app.secretCopyable("") {
		t.Error("空引用不应可点")
	}

	if err := app.vault.Unlock(shellVaultMaster); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if !app.secretCopyable("ref") {
		t.Error("解锁后存在的条目应可点")
	}
	if app.secretCopyable("missing") {
		t.Error("解锁后不存在的条目应禁用")
	}

	// 未创建密码库：钥匙串可用即可点，不可用则禁用。
	keychain := &fakeSecrets{}
	keychain.seed("ref", "pw")
	app2, _ := testApp(t, config{secrets: keychain})
	if !app2.secretCopyable("ref") {
		t.Error("钥匙串模式下应可点")
	}
	app3, _ := testApp(t, config{secrets: &fakeSecrets{unsupported: true}})
	if app3.secretCopyable("ref") {
		t.Error("钥匙串不可用时不应可点")
	}
}

// TestSaveServerLockedGate 验证保存服务器时的密码写入受解锁门禁保护：
// 锁定态先弹层，解锁后才落盘并写入密码。
func TestSaveServerLockedGate(t *testing.T) {
	app, tt := lockedVaultApp(t, nil)
	d := &serverpkg.Draft{ForID: "new", Host: "10.0.0.1", SSHPassword: "hunter2"}

	app.serverCtl.Save(d)
	if n := len(app.store.Servers()); n != 0 {
		t.Fatalf("锁定态不应落盘，已有 %d 台服务器", n)
	}
	if !app.vaultUI.unlockOpen || app.vaultUI.origin != vaultOriginMain {
		t.Fatalf("应打开解锁弹层：%+v", app.vaultUI)
	}

	submitUnlockModal(t, tt, shellVaultMaster)
	servers := app.store.Servers()
	if len(servers) != 1 {
		t.Fatalf("解锁后应保存服务器，得到 %d 台", len(servers))
	}
	if got, err := app.vault.Get(domain.SSHSecretRef(servers[0].ID)); err != nil || got != "hunter2" {
		t.Errorf("密码应写入密码库：%q, %v", got, err)
	}
	if d.SSHPassword != "" {
		t.Errorf("写入成功后应清空草稿，得到 %q", d.SSHPassword)
	}
}

// TestSaveAccountLockedGate 验证账号页保存密码同样受解锁门禁保护。
func TestSaveAccountLockedGate(t *testing.T) {
	app, tt := lockedVaultApp(t, nil)
	credID := storage.NewID()
	app.accountCtl.Lib().Draft = &accpkg.Draft{
		ID: storage.NewID(), Name: "前台",
		Credentials: []accpkg.CredentialDraft{{ID: credID, Account: "admin", Password: "pw"}},
	}

	app.accountCtl.SaveLib("new")
	if n := len(app.store.Accounts()); n != 0 {
		t.Fatalf("锁定态不应保存账号，已有 %d 个", n)
	}
	if !app.vaultUI.unlockOpen {
		t.Fatal("应打开解锁弹层")
	}

	submitUnlockModal(t, tt, shellVaultMaster)
	accounts := app.store.Accounts()
	if len(accounts) != 1 {
		t.Fatalf("解锁后应保存账号，得到 %d 个", len(accounts))
	}
	ref := domain.Credential{ID: credID}.SecretRefName()
	if got, err := app.vault.Get(ref); err != nil || got != "pw" {
		t.Errorf("密码应写入密码库：%q, %v", got, err)
	}
	if app.accountCtl.Lib().Draft != nil {
		t.Error("保存成功后应退出编辑态")
	}
}

// TestClearSecretLockedGate 验证清除密码前先解锁，解锁后条目被删除。
func TestClearSecretLockedGate(t *testing.T) {
	app, tt := lockedVaultApp(t, map[string]string{"ref": "pw"})

	app.clearSecret("ref", "测试密码")
	if !app.vaultUI.unlockOpen {
		t.Fatal("锁定态清除密码应先弹解锁")
	}
	if app.vault.Has("ref") && !app.vault.Locked() {
		t.Error("解锁前不应删除")
	}

	submitUnlockModal(t, tt, shellVaultMaster)
	if app.vault.Has("ref") {
		t.Error("解锁后应删除条目")
	}
}

// TestDeleteSecretsLockedKeepsOrphan 验证删除服务器等元数据时不因锁定报错：
// 加密孤儿留在库里，解锁后仍在。
func TestDeleteSecretsLockedKeepsOrphan(t *testing.T) {
	app, _ := lockedVaultApp(t, map[string]string{"ref": "pw"})

	app.deleteSecrets([]string{"ref"})
	if app.pending != "" {
		t.Errorf("锁定态清理密码不应报错，得到 %q", app.pending)
	}
	if !app.vault.Locked() {
		t.Error("锁定态不应被解锁")
	}
	if err := app.vault.Unlock(shellVaultMaster); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if !app.vault.Has("ref") {
		t.Error("锁定期间删除的密码应作为加密孤儿保留")
	}
}

// TestUnlockModalKeychainButton 验证托管主密码时可一键用钥匙串解锁。
func TestUnlockModalKeychainButton(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, map[string]string{"ref": "pw"})
	keychain := &fakeSecrets{}
	keychain.seed(keychainpkg.VaultMasterRef, shellVaultMaster)
	app, _ := testAppDir(t, dir, config{secrets: keychain})
	tt := ui.NewTester(app.View, 1200, 800)

	app.copySecret(vaultOriginMain, "ref", "测试密码")
	tt.Frame()
	if !tt.HasText("用钥匙串解锁") {
		t.Fatalf("钥匙串里有主密码时应提供一键解锁：%q", tt.Texts())
	}
	if err := tt.Click("用钥匙串解锁"); err != nil {
		t.Fatalf("点击用钥匙串解锁：%v", err)
	}
	tt.Frame()
	if app.vault.Locked() {
		t.Fatal("应已用钥匙串解锁")
	}
	if got := app.clipboardText(); got != "pw" {
		t.Errorf("解锁后应完成复制，得到 %q", got)
	}
}
