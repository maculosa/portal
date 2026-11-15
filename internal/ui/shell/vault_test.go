package shell

import (
	"cc.banmao.portal/portal/internal/domain"

	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	keychainpkg "cc.banmao.portal/portal/internal/platform/keychain"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/vaultstate"
)

// shellVaultParams 是测试用的低成本 Argon2 参数（与 core 包测试一致）。
var shellVaultParams = domain.KDFParams{Time: 1, MemoryKiB: 8 * 1024, Threads: 1}

// shellVaultMaster 是测试密码库的主密码。
const shellVaultMaster = "correct horse battery staple"

// createShellVault 在 dir 下创建密码库文件。
func createShellVault(t *testing.T, dir, master string, entries map[string]string) {
	t.Helper()
	if _, err := keychainpkg.CreateVault(filepath.Join(dir, vaultFileName), master, entries, shellVaultParams); err != nil {
		t.Fatalf("CreateVault: %v", err)
	}
}

// setShellVaultCustody 把「主密码交给钥匙串保管」写进同一数据目录的设置。
func setShellVaultCustody(t *testing.T, dir string, on bool) {
	t.Helper()
	s, err := storage.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	s.SetVaultKeychainCustody(on)
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
}

// TestVaultStartupKeychainMode 验证没有密码库文件时保持旧行为：直接使用钥匙串。
func TestVaultStartupKeychainMode(t *testing.T) {
	app, _ := testApp(t, config{})
	if app.vault != nil {
		t.Fatalf("没有密码库文件时不应打开密码库：%+v", app.vault)
	}
	if app.vaultBroken != nil {
		t.Errorf("没有文件不应是损坏状态：%v", app.vaultBroken)
	}
	if app.secretRouter != nil {
		t.Errorf("钥匙串模式不应创建路由：%+v", app.secretRouter)
	}
	if app.secrets != app.keychain {
		t.Errorf("钥匙串模式下 secrets 应直接指向钥匙串")
	}
}

// TestVaultStartupOpensLocked 验证已有密码库时以锁定态启动，读写返回锁定错误。
func TestVaultStartupOpensLocked(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, map[string]string{"ref": "pw"})
	app, _ := testAppDir(t, dir, config{})

	if app.vault == nil {
		t.Fatal("已有密码库文件时应打开它")
	}
	if app.vaultBroken != nil {
		t.Errorf("文件有效时不应是损坏状态：%v", app.vaultBroken)
	}
	if !app.vault.Locked() {
		t.Fatal("启动时应处于锁定态")
	}
	if app.secretRouter == nil || app.secrets != app.secretRouter {
		t.Fatal("已有密码库时 secrets 应走路由")
	}
	if !app.secrets.Available() {
		t.Error("锁定态的路由也应可用（由界面提示解锁）")
	}
	if _, err := app.secrets.Get("ref"); !errors.Is(err, keychainpkg.ErrVaultLocked) {
		t.Errorf("锁定时读取应返回 ErrVaultLocked，得到 %v", err)
	}
	if err := app.secrets.Set("ref", "next"); !errors.Is(err, keychainpkg.ErrVaultLocked) {
		t.Errorf("锁定时写入应返回 ErrVaultLocked，得到 %v", err)
	}
}

// TestVaultStartupBrokenFile 验证损坏的密码库文件：不回退钥匙串，所有读写报格式错误。
func TestVaultStartupBrokenFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, vaultFileName), make([]byte, 64), 0o600); err != nil {
		t.Fatal(err)
	}
	keychain := &fakeSecrets{}
	keychain.seed("ref", "keychain-pw") // 即使钥匙串里有值也不能回退
	app, _ := testAppDir(t, dir, config{secrets: keychain})

	if app.vault != nil {
		t.Fatal("损坏的文件不应得到密码库句柄")
	}
	if !errors.Is(app.vaultBroken, keychainpkg.ErrVaultFormat) {
		t.Fatalf("应记录格式错误，得到 %v", app.vaultBroken)
	}
	if app.secretRouter == nil {
		t.Fatal("损坏时也应创建路由，避免回退钥匙串")
	}
	if _, err := app.secrets.Get("ref"); !errors.Is(err, keychainpkg.ErrVaultFormat) {
		t.Errorf("损坏时读取应返回 ErrVaultFormat，得到 %v", err)
	}
	if err := app.secrets.Set("ref", "pw"); !errors.Is(err, keychainpkg.ErrVaultFormat) {
		t.Errorf("损坏时写入应返回 ErrVaultFormat，得到 %v", err)
	}
	if app.secrets.Has("ref") {
		t.Error("损坏时 Has 应为 false")
	}
}

// TestVaultStartupCustodyUnlock 验证托管主密码时，启动即用钥匙串里的主密码解锁。
func TestVaultStartupCustodyUnlock(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, map[string]string{"ref": "pw"})
	setShellVaultCustody(t, dir, true)
	keychain := &fakeSecrets{}
	keychain.seed(keychainpkg.VaultMasterRef, shellVaultMaster)

	app, _ := testAppDir(t, dir, config{secrets: keychain})
	if app.vault == nil {
		t.Fatal("应打开密码库")
	}
	if app.vault.Locked() {
		t.Fatal("托管主密码时启动应自动解锁")
	}
	if got, err := app.secrets.Get("ref"); err != nil || got != "pw" {
		t.Errorf("自动解锁后应能读取：%q, %v", got, err)
	}
}

// TestVaultStartupCustodyWrongMaster 验证托管的主密码不对：保持锁定并提示手动解锁。
func TestVaultStartupCustodyWrongMaster(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, nil)
	setShellVaultCustody(t, dir, true)
	keychain := &fakeSecrets{}
	keychain.seed(keychainpkg.VaultMasterRef, "wrong master")

	app, _ := testAppDir(t, dir, config{secrets: keychain})
	if app.vault == nil || !app.vault.Locked() {
		t.Fatal("主密码不对时应保持锁定")
	}
	if !strings.Contains(app.pending, "自动解锁失败") {
		t.Errorf("应提示手动解锁，得到 %q", app.pending)
	}
}

// TestVaultStartupCustodyDisabled 验证未开启托管时，即使钥匙串里有主密码也不自动解锁。
func TestVaultStartupCustodyDisabled(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, nil)
	keychain := &fakeSecrets{}
	keychain.seed(keychainpkg.VaultMasterRef, shellVaultMaster)

	app, _ := testAppDir(t, dir, config{secrets: keychain})
	if app.vault == nil || !app.vault.Locked() {
		t.Fatal("未开启托管时启动应保持锁定")
	}
}

// TestVaultIdleBoundaries 验证闲置锁定的边界：未到设置时长不锁，到点即锁。
func TestVaultIdleBoundaries(t *testing.T) {
	cases := []struct {
		name    string
		minutes int
		limit   time.Duration
	}{
		{"默认 5 分钟", 0, 5 * time.Minute},
		{"1 分钟", 1, time.Minute},
		{"15 分钟", 15, 15 * time.Minute},
		{"30 分钟", 30, 30 * time.Minute},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			createShellVault(t, dir, shellVaultMaster, nil)
			app, _ := testAppDir(t, dir, config{})
			app.store.SetVaultAutoLockMinutes(tc.minutes)
			if err := app.vault.Unlock(shellVaultMaster); err != nil {
				t.Fatalf("Unlock: %v", err)
			}
			base := app.vault.LastUse()

			app.checkVaultIdle(base.Add(tc.limit - time.Second))
			if app.vault.Locked() {
				t.Fatalf("未到 %v 不应锁定", tc.limit)
			}

			app.checkVaultIdle(base.Add(tc.limit))
			if !app.vault.Locked() {
				t.Fatalf("到达 %v 应锁定", tc.limit)
			}
			if !strings.Contains(app.pending, "密码库已锁定") {
				t.Errorf("锁定后应有提示，得到 %q", app.pending)
			}
		})
	}
}

// TestVaultIdleSkipsLocked 验证锁定态下闲置检查不再提示。
func TestVaultIdleSkipsLocked(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, nil)
	app, _ := testAppDir(t, dir, config{})

	app.checkVaultIdle(time.Now().Add(24 * time.Hour))
	if strings.Contains(app.pending, "密码库已锁定") {
		t.Errorf("已锁定时不应再次提示，得到 %q", app.pending)
	}
}

// TestVaultLockClearsClipboardAndDraft 验证锁定会清掉本次复制的密码与解锁草稿。
func TestVaultLockClearsClipboardAndDraft(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, nil)
	app, _ := testAppDir(t, dir, config{})
	app.store.SetVaultAutoLockMinutes(1)
	if err := app.vault.Unlock(shellVaultMaster); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	app.clip.copy("s3cret")
	app.vaultUI = vaultstate.UIState{UnlockOpen: true, Draft: "typed"}

	app.checkVaultIdle(app.vault.LastUse().Add(time.Minute))
	if !app.vault.Locked() {
		t.Fatal("闲置到点应锁定")
	}
	if got := app.clipboardText(); got != "" {
		t.Errorf("锁定时应清空剪贴板，得到 %q", got)
	}
	if app.vaultUI.UnlockOpen || app.vaultUI.Draft != "" {
		t.Errorf("锁定时应关闭弹层并清空草稿：%+v", app.vaultUI)
	}
}

// TestVaultFlushLocksAndClears 验证退出前停止闲置循环、锁定密码库并清剪贴板。
func TestVaultFlushLocksAndClears(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, nil)
	app, _ := testAppDir(t, dir, config{})
	if err := app.vault.Unlock(shellVaultMaster); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	app.clip.copy("s3cret")
	app.StartVaultAutoLock()
	if app.vaultStop == nil {
		t.Fatal("StartVaultAutoLock 应启动循环")
	}

	app.Flush()
	if !app.vault.Locked() {
		t.Error("退出前应锁定密码库")
	}
	if got := app.clipboardText(); got != "" {
		t.Errorf("退出前应清空剪贴板，得到 %q", got)
	}
	if app.vaultStop != nil {
		t.Error("退出前应停止闲置检查循环")
	}
}

// TestVaultMainWindowClosedLocks 验证关闭主窗口时锁定密码库并清剪贴板。
func TestVaultMainWindowClosedLocks(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, nil)
	app, _ := testAppDir(t, dir, config{})
	if err := app.vault.Unlock(shellVaultMaster); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	app.clip.copy("s3cret")

	app.MainWindowClosed()
	if !app.vault.Locked() {
		t.Error("关闭主窗口应锁定密码库")
	}
	if got := app.clipboardText(); got != "" {
		t.Errorf("关闭主窗口应清空剪贴板，得到 %q", got)
	}
}
