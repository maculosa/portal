package shell

import (
	"bytes"
	"cc.banmao.portal/portal/internal/domain"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/keychain"
	"cc.banmao.portal/portal/internal/storage"
)

// seedVaultRefs 在储物里放一台带面板的服务器与一个带凭据的账号，
// 返回 storage.SecretRefs() 枚举出的全部密码引用名（含坚果云那一条）。
func seedVaultRefs(s *storage.Store) []string {
	s.AddServer(domain.Server{
		ID: "srv-1", Name: "生产", Host: "prod",
		Panels: []domain.Panel{{ID: "panel-1", Kind: domain.PanelKindBT}},
	})
	s.AddAccount(domain.Account{
		ID: "acc-1", Name: "前台",
		Credentials: []domain.Credential{{ID: "cred-1", Account: "admin"}},
	})
	return s.SecretRefs()
}

// vaultSettingsApp 构造应用并打开设置窗口的「密码库」分类。
func vaultSettingsApp(t *testing.T, cfg config) (*App, *storage.Store, *ui.Tester) {
	t.Helper()
	app, s := testApp(t, cfg)
	return app, s, openVaultSettings(t, app)
}

// vaultSettingsDir 与 vaultSettingsApp 相同，但数据目录由调用方提供。
func vaultSettingsDir(t *testing.T, dir string, cfg config) (*App, *storage.Store, *ui.Tester) {
	t.Helper()
	app, s := testAppDir(t, dir, cfg)
	return app, s, openVaultSettings(t, app)
}

// openVaultSettings 创建设置窗口测试器并切到「密码库」分类。
func openVaultSettings(t *testing.T, app *App) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	openSettingsSection(t, tt, "密码库")
	return tt
}

// typeInto 聚焦标有 label 的输入框并输入文本。
func typeInto(t *testing.T, tt *ui.Tester, label, text string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("聚焦 %q：%v", label, err)
	}
	tt.Type(text)
}

// replaceInto 聚焦输入框、全选后输入新文本（覆盖已有内容）。
func replaceInto(t *testing.T, tt *ui.Tester, label, text string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("聚焦 %q：%v", label, err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(text)
}

// unlockShellVault 在设置页里打开解锁弹层并用正确主密码解锁。
func unlockShellVault(t *testing.T, app *App, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("输入主密码解锁"); err != nil {
		t.Fatalf("打开解锁弹层：%v", err)
	}
	submitUnlockModal(t, tt, shellVaultMaster)
	if app.vault == nil || app.vault.Locked() {
		t.Fatalf("解锁后密码库应处于解锁态：%q", tt.Texts())
	}
}

// TestVaultSettingsCategory 验证「密码库」分类的位置、未创建状态与四个小节。
func TestVaultSettingsCategory(t *testing.T) {
	_, _, tt := vaultSettingsApp(t, config{})

	owners, ok := tt.Find("设置分类：资产归属")
	if !ok {
		t.Fatal("左侧应有资产归属分类")
	}
	vaultItem, ok := tt.Find("设置分类：密码库")
	if !ok {
		t.Fatalf("左侧应有密码库分类：%q", tt.Texts())
	}
	backup, ok := tt.Find("设置分类：备份与导出")
	if !ok {
		t.Fatal("左侧应有备份与导出分类")
	}
	if !(owners.Y < vaultItem.Y && vaultItem.Y < backup.Y) {
		t.Errorf("密码库应排在资产归属与备份与导出之间：%v / %v / %v",
			owners.Y, vaultItem.Y, backup.Y)
	}

	for _, want := range []string{
		"密码库尚未创建", "主密码", "确认密码", "创建密码库",
		"闲置自动锁定", "5 分钟", "危险动作", "创建密码库后，删除入口会出现在小节标题右侧的 ⋯ 里。",
	} {
		if !tt.HasText(want) {
			t.Errorf("未创建时应有 %q：%q", want, tt.Texts())
		}
	}
	if tt.HasText("密码库已锁定") || tt.HasText("密码库已解锁") {
		t.Errorf("未创建时不应显示已锁定 / 已解锁：%q", tt.Texts())
	}
	if _, ok := tt.Find("更多密码库操作"); ok {
		t.Errorf("未创建时不应有删除按钮：%q", tt.Texts())
	}
}

// TestVaultSettingsMigratableHint 验证钥匙串里有可迁移项时显示条数。
func TestVaultSettingsMigratableHint(t *testing.T) {
	sec := &fakeSecrets{}
	app, s := testApp(t, config{secrets: sec})
	refs := seedVaultRefs(s)
	for _, ref := range refs[1:] { // 留一项不存，条数应少于引用总数
		sec.seed(ref, "pw:"+ref)
	}

	tt := openVaultSettings(t, app)
	want := fmt.Sprintf("系统钥匙串里有 %d 项密码", len(refs)-1)
	if !tt.HasText(want) {
		t.Errorf("应显示可迁移条数 %q：%q", want, tt.Texts())
	}
}

// TestVaultSettingsStates 验证锁定、解锁与损坏三种状态的内容差异。
func TestVaultSettingsStates(t *testing.T) {
	t.Run("已锁定", func(t *testing.T) {
		dir := t.TempDir()
		createShellVault(t, dir, shellVaultMaster, map[string]string{"ref": "pw"})
		_, _, tt := vaultSettingsDir(t, dir, config{})

		for _, want := range []string{"密码库已锁定", "输入主密码解锁"} {
			if !tt.HasText(want) {
				t.Errorf("锁定态应有 %q：%q", want, tt.Texts())
			}
		}
		if tt.HasText("创建密码库") || tt.HasText("密码库已解锁") {
			t.Errorf("锁定态不应显示创建或已解锁：%q", tt.Texts())
		}
	})

	t.Run("已解锁", func(t *testing.T) {
		dir := t.TempDir()
		createShellVault(t, dir, shellVaultMaster, map[string]string{"ref": "pw"})
		app, _, tt := vaultSettingsDir(t, dir, config{})
		unlockShellVault(t, app, tt)

		for _, want := range []string{"密码库已解锁", "上次使用：", "立即锁定密码库", "新主密码", "确认新主密码"} {
			if !tt.HasText(want) {
				t.Errorf("解锁态应有 %q：%q", want, tt.Texts())
			}
		}
		if tt.HasText("密码库已锁定") || tt.HasText("当前主密码") {
			t.Errorf("解锁态不应要求旧主密码：%q", tt.Texts())
		}

		if err := tt.Click("立即锁定密码库"); err != nil {
			t.Fatalf("点击立即锁定：%v", err)
		}
		if !app.vault.Locked() {
			t.Error("点击后应锁定密码库")
		}
		if !tt.HasText("密码库已锁定") {
			t.Errorf("锁定后应切换状态：%q", tt.Texts())
		}
	})

	t.Run("文件损坏", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, vaultFileName), make([]byte, 64), 0o600); err != nil {
			t.Fatal(err)
		}
		app, _, tt := vaultSettingsDir(t, dir, config{})

		if !tt.HasText("密码库文件无法读取") {
			t.Errorf("损坏态应说明文件无法读取：%q", tt.Texts())
		}
		if !tt.HasText("请从「备份与导出」恢复") {
			t.Errorf("损坏态应引导恢复：%q", tt.Texts())
		}
		if _, ok := tt.Find("更多密码库操作"); !ok {
			t.Errorf("损坏态应提供删除入口：%q", tt.Texts())
		}
		if tt.HasText("密码库主密码") || tt.HasText("创建密码库") {
			t.Errorf("损坏态不应显示创建 / 改密表单：%q", tt.Texts())
		}
		if app.vaultBroken == nil {
			t.Error("应用应记录损坏状态")
		}
	})
}

// TestVaultCreateMigratesKeychain 验证创建密码库：迁移钥匙串条目、切换路由、
// 清理钥匙串、文件不含明文。
func TestVaultCreateMigratesKeychain(t *testing.T) {
	dir := t.TempDir()
	sec := &fakeSecrets{}
	app, s := testAppDir(t, dir, config{secrets: sec})
	refs := seedVaultRefs(s)
	seeded := map[string]string{}
	for _, ref := range refs {
		if ref == domain.NutstoreSecretRef {
			continue // 坚果云密码不存在：迁移时跳过
		}
		value := "pw:" + ref
		sec.seed(ref, value)
		seeded[ref] = value
	}

	tt := openVaultSettings(t, app)
	typeInto(t, tt, "密码库主密码", "new-master-123")
	typeInto(t, tt, "确认主密码", "new-master-123")
	if err := tt.Click("创建密码库"); err != nil {
		t.Fatalf("点击创建密码库：%v", err)
	}

	if app.vault == nil || app.vault.Locked() {
		t.Fatalf("创建后应得到已解锁的密码库：%q", tt.Texts())
	}
	if app.secretRouter == nil || app.secrets != app.secretRouter {
		t.Fatal("创建后 secrets 应走密码库路由")
	}
	for ref, want := range seeded {
		got, err := app.vault.Get(ref)
		if err != nil || got != want {
			t.Errorf("密码库应含 %q：%q, %v", ref, got, err)
		}
		if sec.Has(ref) {
			t.Errorf("已迁移的钥匙串项应被清理：%q", ref)
		}
	}
	if _, err := app.vault.Get(domain.NutstoreSecretRef); !errors.Is(err, keychain.ErrNoSecret) {
		t.Errorf("不存在的项不应迁移，得到 %v", err)
	}
	if len(sec.deletes) != len(seeded) {
		t.Errorf("应清理 %d 项钥匙串，得到 %v", len(seeded), sec.deletes)
	}

	// 密码库文件不含任何明文密码。
	data, err := os.ReadFile(filepath.Join(dir, vaultFileName))
	if err != nil {
		t.Fatalf("读取密码库文件：%v", err)
	}
	for _, value := range seeded {
		if bytes.Contains(data, []byte(value)) {
			t.Errorf("密码库文件不应包含明文 %q", value)
		}
	}
	if bytes.Contains(data, []byte("new-master-123")) {
		t.Error("密码库文件不应包含主密码")
	}

	if !tt.HasText("密码库已解锁") {
		t.Errorf("创建后应显示已解锁：%q", tt.Texts())
	}
	want := fmt.Sprintf("已从系统钥匙串迁移 %d 项", len(seeded))
	if !tt.HasText(want) {
		t.Errorf("应显示迁移条数 %q：%q", want, tt.Texts())
	}

	// 新库可以用新主密码重新打开。
	app.vault.Lock()
	if err := app.vault.Unlock("new-master-123"); err != nil {
		t.Errorf("新主密码应能解锁：%v", err)
	}
}

// TestVaultCreateValidation 验证创建前的校验：长度不足与两次输入不一致。
func TestVaultCreateValidation(t *testing.T) {
	t.Run("长度不足", func(t *testing.T) {
		app, _, tt := vaultSettingsApp(t, config{})
		typeInto(t, tt, "密码库主密码", "short")
		typeInto(t, tt, "确认主密码", "short")
		if err := tt.Click("创建密码库"); err != nil {
			t.Fatalf("点击创建密码库：%v", err)
		}
		if !tt.HasText("主密码至少 8 个字符") {
			t.Errorf("应提示长度不足：%q", tt.Texts())
		}
		if app.vault != nil {
			t.Error("校验失败不应创建密码库")
		}
	})

	t.Run("两次不一致", func(t *testing.T) {
		app, _, tt := vaultSettingsApp(t, config{})
		typeInto(t, tt, "密码库主密码", "long-enough-1")
		typeInto(t, tt, "确认主密码", "long-enough-2")
		if err := tt.Click("创建密码库"); err != nil {
			t.Fatalf("点击创建密码库：%v", err)
		}
		if !tt.HasText("两次输入的主密码不一致") {
			t.Errorf("应提示两次输入不一致：%q", tt.Texts())
		}
		if app.vault != nil {
			t.Error("校验失败不应创建密码库")
		}
	})
}

// TestVaultCreatePartialFailures 验证读取 / 清理钥匙串的部分失败：
// 密码库照常创建，失败项保留在钥匙串并分别提示。
func TestVaultCreatePartialFailures(t *testing.T) {
	dir := t.TempDir()
	sec := &fakeSecrets{
		getErrs:    map[string]error{},
		deleteErrs: map[string]error{},
	}
	app, s := testAppDir(t, dir, config{secrets: sec})
	refs := seedVaultRefs(s)
	sec.seed(refs[2], "pw:"+refs[2])
	sec.seed(refs[3], "pw:"+refs[3])
	sec.getErrs[refs[0]] = errors.New("钥匙串拒绝读取")
	sec.deleteErrs[refs[2]] = errors.New("钥匙串拒绝删除")

	tt := openVaultSettings(t, app)
	typeInto(t, tt, "密码库主密码", "new-master-123")
	typeInto(t, tt, "确认主密码", "new-master-123")
	if err := tt.Click("创建密码库"); err != nil {
		t.Fatalf("点击创建密码库：%v", err)
	}

	if app.vault == nil {
		t.Fatalf("部分失败仍应创建密码库：%q", tt.Texts())
	}
	if _, err := app.vault.Get(refs[0]); !errors.Is(err, keychain.ErrNoSecret) {
		t.Errorf("读取失败的项不应进入密码库，得到 %v", err)
	}
	for _, ref := range []string{refs[2], refs[3]} {
		if _, err := app.vault.Get(ref); err != nil {
			t.Errorf("读取成功的项应进入密码库 %q：%v", ref, err)
		}
	}
	if !sec.Has(refs[2]) {
		t.Error("清理失败的项应保留在钥匙串")
	}
	if sec.Has(refs[3]) {
		t.Error("清理成功的项不应留在钥匙串")
	}
	if !tt.HasText("1 项密码读取失败，仍保留在钥匙串") {
		t.Errorf("应提示读取失败：%q", tt.Texts())
	}
	if !tt.HasText("1 项未能从钥匙串清理（不影响使用）") {
		t.Errorf("应提示清理失败：%q", tt.Texts())
	}
	if !tt.HasText("已迁移 2 项") {
		t.Errorf("应提示成功迁移 2 项：%q", tt.Texts())
	}
}

// TestVaultCreateWriteFailure 验证写盘失败时保持钥匙串模式并提示。
func TestVaultCreateWriteFailure(t *testing.T) {
	dir := t.TempDir()
	sec := &fakeSecrets{}
	app, s := testAppDir(t, dir, config{secrets: sec})
	refs := seedVaultRefs(s)
	sec.seed(refs[2], "pw:"+refs[2])

	tt := openVaultSettings(t, app)
	typeInto(t, tt, "密码库主密码", "new-master-123")
	typeInto(t, tt, "确认主密码", "new-master-123")

	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	if err := tt.Click("创建密码库"); err != nil {
		t.Fatalf("点击创建密码库：%v", err)
	}
	if app.vault != nil || app.secretRouter != nil {
		t.Error("写盘失败时不应切换到密码库")
	}
	if app.secrets != app.keychain {
		t.Error("写盘失败时应保持钥匙串模式")
	}
	if !sec.Has(refs[2]) {
		t.Error("写盘失败时不应删除钥匙串里的密码")
	}
	if !tt.HasText("创建密码库失败") {
		t.Errorf("应提示创建失败：%q", tt.Texts())
	}
}

// TestVaultUnlockModal 验证设置页解锁弹层：错误主密码提示、正确后切换状态。
func TestVaultUnlockModal(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, map[string]string{"ref": "pw"})
	app, _, tt := vaultSettingsDir(t, dir, config{})

	if err := tt.Click("输入主密码解锁"); err != nil {
		t.Fatalf("打开解锁弹层：%v", err)
	}
	typeInto(t, tt, "解锁密码", "wrong master")
	if err := tt.Click("解锁"); err != nil {
		t.Fatalf("点击解锁：%v", err)
	}
	if !app.vault.Locked() {
		t.Fatal("错误主密码不应解锁")
	}
	if !tt.HasText("主密码不正确或密码库文件已损坏") {
		t.Errorf("应提示主密码不正确：%q", tt.Texts())
	}
	if app.vaultUI.draft != "" {
		t.Errorf("失败后应清空输入草稿，得到 %q", app.vaultUI.draft)
	}

	typeInto(t, tt, "解锁密码", shellVaultMaster)
	if err := tt.Click("解锁"); err != nil {
		t.Fatalf("点击解锁：%v", err)
	}
	if app.vault.Locked() {
		t.Fatal("正确主密码应解锁")
	}
	if app.vaultUI.err != "" {
		t.Errorf("成功后应清空错误：%q", app.vaultUI.err)
	}
	if !tt.HasText("密码库已解锁") {
		t.Errorf("解锁后应切换状态：%q", tt.Texts())
	}
	if got := string(app.vaultMaster); got != shellVaultMaster {
		t.Errorf("解锁后应记住主密码以便托管，得到 %q", got)
	}
}

// TestVaultCustodyToggle 验证托管开关：开启写入钥匙串并落盘，关闭删除并落盘。
func TestVaultCustodyToggle(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, nil)
	sec := &fakeSecrets{}
	app, _, tt := vaultSettingsDir(t, dir, config{secrets: sec})
	unlockShellVault(t, app, tt)

	if !tt.HasText("主密码交给系统钥匙串保管") {
		t.Fatalf("应有托管复选框：%q", tt.Texts())
	}
	if err := tt.Click("主密码交给系统钥匙串保管"); err != nil {
		t.Fatalf("开启托管：%v", err)
	}
	if !app.store.Settings().VaultKeychainCustody {
		t.Error("开启后设置应为 true")
	}
	if got := sec.items[keychain.VaultMasterRef]; got != shellVaultMaster {
		t.Errorf("钥匙串应保存主密码，得到 %q", got)
	}
	if !tt.HasText("已交给系统钥匙串保管") {
		t.Errorf("开启后应有提示：%q", tt.Texts())
	}

	reloaded, err := storage.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.Settings().VaultKeychainCustody {
		t.Error("托管开关应落盘")
	}

	if err := tt.Click("主密码交给系统钥匙串保管"); err != nil {
		t.Fatalf("关闭托管：%v", err)
	}
	if app.store.Settings().VaultKeychainCustody {
		t.Error("关闭后设置应为 false")
	}
	if sec.Has(keychain.VaultMasterRef) {
		t.Error("关闭后应删除钥匙串里的主密码")
	}
	if !tt.HasText("已关闭钥匙串托管") {
		t.Errorf("关闭后应有提示：%q", tt.Texts())
	}
}

// TestVaultCustodyLockedAndUnsupported 验证锁定时与钥匙串不可用时的托管开关。
func TestVaultCustodyLockedAndUnsupported(t *testing.T) {
	t.Run("锁定时禁用", func(t *testing.T) {
		dir := t.TempDir()
		createShellVault(t, dir, shellVaultMaster, nil)
		sec := &fakeSecrets{}
		app, _, tt := vaultSettingsDir(t, dir, config{secrets: sec})

		if !tt.HasText("解锁后才能把主密码交给系统钥匙串保管") {
			t.Errorf("锁定时应说明先解锁：%q", tt.Texts())
		}
		if err := tt.Click("主密码交给系统钥匙串保管"); err != nil {
			t.Fatalf("点击托管：%v", err)
		}
		if app.store.Settings().VaultKeychainCustody {
			t.Error("锁定时不应开启托管")
		}
		if sec.Has(keychain.VaultMasterRef) {
			t.Error("锁定时不应写入钥匙串")
		}
	})

	t.Run("钥匙串不可用", func(t *testing.T) {
		dir := t.TempDir()
		createShellVault(t, dir, shellVaultMaster, nil)
		sec := &fakeSecrets{unsupported: true}
		app, _, tt := vaultSettingsDir(t, dir, config{secrets: sec})
		unlockShellVault(t, app, tt)

		if !tt.HasText("当前平台不支持系统钥匙串") {
			t.Errorf("应说明钥匙串不可用：%q", tt.Texts())
		}
		if err := tt.Click("主密码交给系统钥匙串保管"); err != nil {
			t.Fatalf("点击托管：%v", err)
		}
		if app.store.Settings().VaultKeychainCustody {
			t.Error("钥匙串不可用时不应开启托管")
		}
	})
}

// TestVaultRekeyUnlocked 验证已解锁时只需新密码即可轮换。
func TestVaultRekeyUnlocked(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, map[string]string{"ref": "pw"})
	app, _, tt := vaultSettingsDir(t, dir, config{})
	unlockShellVault(t, app, tt)

	typeInto(t, tt, "新主密码", "new-master-123")
	typeInto(t, tt, "确认新主密码", "new-master-123")
	if err := tt.Click("修改主密码"); err != nil {
		t.Fatalf("点击修改主密码：%v", err)
	}
	if !tt.HasText("主密码已修改") {
		t.Errorf("应提示修改成功：%q", tt.Texts())
	}

	app.vault.Lock()
	if err := app.vault.Unlock(shellVaultMaster); !errors.Is(err, keychain.ErrVaultAuth) {
		t.Errorf("旧主密码应失效，得到 %v", err)
	}
	if err := app.vault.Unlock("new-master-123"); err != nil {
		t.Errorf("新主密码应可用：%v", err)
	}
	if got := string(app.vaultMaster); got != "new-master-123" {
		t.Errorf("应记住新主密码，得到 %q", got)
	}
}

// TestVaultRekeyLocked 验证锁定时轮换：必须先输入正确的旧主密码。
func TestVaultRekeyLocked(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, nil)
	app, _, tt := vaultSettingsDir(t, dir, config{})

	typeInto(t, tt, "新主密码", "new-master-123")
	typeInto(t, tt, "确认新主密码", "new-master-123")
	if err := tt.Click("修改主密码"); err != nil {
		t.Fatalf("点击修改主密码：%v", err)
	}
	if !tt.HasText("请输入当前主密码") {
		t.Errorf("锁定时应要求旧主密码：%q", tt.Texts())
	}

	typeInto(t, tt, "当前主密码", "wrong master")
	if err := tt.Click("修改主密码"); err != nil {
		t.Fatalf("点击修改主密码：%v", err)
	}
	if !tt.HasText("当前主密码不正确") {
		t.Errorf("旧主密码错误时应提示：%q", tt.Texts())
	}
	if !app.vault.Locked() {
		t.Error("旧主密码错误不应解锁")
	}

	replaceInto(t, tt, "当前主密码", shellVaultMaster)
	if err := tt.Click("修改主密码"); err != nil {
		t.Fatalf("点击修改主密码：%v", err)
	}
	if app.vault.Locked() {
		t.Fatal("正确旧主密码应解锁并完成轮换")
	}
	app.vault.Lock()
	if err := app.vault.Unlock("new-master-123"); err != nil {
		t.Errorf("新主密码应可用：%v", err)
	}
}

// TestVaultRekeyCustodySyncFailure 验证轮换后更新托管失败：关闭托管并清理钥匙串项。
func TestVaultRekeyCustodySyncFailure(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, nil)
	setShellVaultCustody(t, dir, true)
	sec := &fakeSecrets{setErrs: map[string]error{
		keychain.VaultMasterRef: errors.New("钥匙串拒绝写入"),
	}}
	sec.seed(keychain.VaultMasterRef, shellVaultMaster)
	app, _, tt := vaultSettingsDir(t, dir, config{secrets: sec})
	if app.vault.Locked() {
		t.Fatal("托管应自动解锁")
	}

	typeInto(t, tt, "新主密码", "new-master-123")
	typeInto(t, tt, "确认新主密码", "new-master-123")
	if err := tt.Click("修改主密码"); err != nil {
		t.Fatalf("点击修改主密码：%v", err)
	}

	if app.store.Settings().VaultKeychainCustody {
		t.Error("更新托管失败应关闭开关")
	}
	if sec.Has(keychain.VaultMasterRef) {
		t.Error("更新托管失败应删除钥匙串里的旧主密码")
	}
	if !tt.HasText("已关闭托管") {
		t.Errorf("应提示托管已关闭：%q", tt.Texts())
	}
	app.vault.Lock()
	if err := app.vault.Unlock("new-master-123"); err != nil {
		t.Errorf("轮换仍应成功：%v", err)
	}
}

// TestVaultAutoLockSetting 验证闲置时长的下拉选择与落盘。
func TestVaultAutoLockSetting(t *testing.T) {
	app, _, tt := vaultSettingsApp(t, config{})

	if err := tt.Click("闲置自动锁定时间"); err != nil {
		t.Fatalf("展开闲置下拉：%v", err)
	}
	if !tt.HasText("15 分钟") || !tt.HasText("30 分钟") {
		t.Errorf("下拉应列出全部时长：%q", tt.Texts())
	}
	if err := tt.Click("15 分钟"); err != nil {
		t.Fatalf("选择 15 分钟：%v", err)
	}
	if got := app.store.Settings().VaultAutoLockMinutes; got != 15 {
		t.Errorf("应落盘 15 分钟，得到 %d", got)
	}
	if !tt.HasText("闲置超过 15 分钟后将自动锁定密码库") {
		t.Errorf("应有保存提示：%q", tt.Texts())
	}

	reloaded, err := storage.Load(app.store.Dir())
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Settings().VaultAutoLockMinutes; got != 15 {
		t.Errorf("设置应落盘，得到 %d", got)
	}
}

// TestVaultDeleteBroken 验证损坏文件的删除：二次确认默认取消，确认后删除文件并回退钥匙串。
func TestVaultDeleteBroken(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, vaultFileName)
	if err := os.WriteFile(path, make([]byte, 64), 0o600); err != nil {
		t.Fatal(err)
	}
	sec := &fakeSecrets{}
	sec.seed(keychain.VaultMasterRef, "orphan")
	var prompts []string
	app, _, tt := vaultSettingsDir(t, dir, config{
		secrets: sec,
		confirm: func(title, message string) bool {
			prompts = append(prompts, title+"|"+message)
			return len(prompts) > 1 // 第一次取消，第二次确认
		},
	})

	if err := tt.Click("更多密码库操作"); err != nil {
		t.Fatalf("打开密码库操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("删除密码库"); err != nil {
		t.Fatalf("点击删除密码库：%v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("取消后文件应保留：%v", err)
	}
	if len(prompts) != 1 || !strings.HasPrefix(prompts[0], "删除密码库|") ||
		!strings.Contains(prompts[0], "永久丢失") {
		t.Errorf("确认框文案不完整：%v", prompts)
	}

	if err := tt.Click("更多密码库操作"); err != nil {
		t.Fatalf("再次打开密码库操作菜单：%v", err)
	}
	if err := tt.ChooseMenuItem("删除密码库"); err != nil {
		t.Fatalf("再次点击删除密码库：%v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("确认后应删除文件：%v", err)
	}
	if app.vaultBroken != nil {
		t.Error("删除后应清除损坏状态")
	}
	if app.secretRouter != nil && app.secretRouter.Configured() {
		t.Error("删除后路由应回到钥匙串模式")
	}
	if sec.Has(keychain.VaultMasterRef) {
		t.Error("删除后应清理钥匙串里的托管主密码")
	}
	if !tt.HasText("密码库尚未创建") {
		t.Errorf("删除后应显示未创建：%q", tt.Texts())
	}
	if !tt.HasText("密码库已删除") {
		t.Errorf("应有删除成功提示：%q", tt.Texts())
	}
}

// TestVaultDeleteValidVault 验证删除有效密码库：清空句柄、主密码与设置，回到钥匙串。
func TestVaultDeleteValidVault(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, nil)
	setShellVaultCustody(t, dir, true)
	sec := &fakeSecrets{}
	sec.seed(keychain.VaultMasterRef, shellVaultMaster)
	sec.seed("ref", "keychain-pw")
	app, _, _ := vaultSettingsDir(t, dir, config{secrets: sec})

	app.deleteVault()

	if app.vault != nil || app.vaultBroken != nil {
		t.Error("删除后应清空密码库状态")
	}
	if len(app.vaultMaster) != 0 {
		t.Error("删除后应清空内存里的主密码")
	}
	if app.store.Settings().VaultKeychainCustody {
		t.Error("删除后应关闭托管设置")
	}
	if _, err := os.Stat(filepath.Join(dir, vaultFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("文件应被删除：%v", err)
	}
	if got, err := app.secrets.Get("ref"); err != nil || got != "keychain-pw" {
		t.Errorf("删除后应回到钥匙串：%q, %v", got, err)
	}
	if !sec.Has("ref") {
		t.Error("删除密码库不应清除业务密码的钥匙串项")
	}
}
