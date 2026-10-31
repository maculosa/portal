package shell

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestWelcomeCopyMentionsVault 验证欢迎页把密码存储说成「本地加密库」，
// 并说明云端备份只上传密文。
func TestWelcomeCopyMentionsVault(t *testing.T) {
	app, _ := testApp(t, config{})
	tt := ui.NewTester(app.View, 900, 640)

	for _, want := range []string{"密码存本地加密库", "密码以密文上传"} {
		if !tt.HasText(want) {
			t.Errorf("欢迎页文案应包含 %q，当前文本：%q", want, tt.Texts())
		}
	}
	if tt.HasText("安全存钥匙串") {
		t.Errorf("欢迎页不应再承诺密码存钥匙串：%q", tt.Texts())
	}
}

// TestAboutShowsVaultFileAndState 验证「关于 Portal」显示密码库文件位置与当前状态。
func TestAboutShowsVaultFileAndState(t *testing.T) {
	app, s := testApp(t, config{})
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	openSettingsSection(t, tt, "关于 Portal")

	path := filepath.Join(s.Dir(), vaultFileName)
	if !tt.HasText(path) {
		t.Errorf("关于页应显示密码库路径 %q，当前文本：%q", path, tt.Texts())
	}
	if !tt.HasText("未创建，密码仍存系统钥匙串") {
		t.Errorf("关于页应说明密码库尚未创建，当前文本：%q", tt.Texts())
	}
}

// TestAboutVaultStateFollowsLock 验证密码库状态随解锁 / 锁定更新。
func TestAboutVaultStateFollowsLock(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, map[string]string{})
	app, _ := testAppDir(t, dir, config{})
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	openSettingsSection(t, tt, "关于 Portal")

	if !tt.HasText("已锁定，密码以密文保存") {
		t.Errorf("锁定态应显示已锁定，当前文本：%q", tt.Texts())
	}
	if err := app.vault.Unlock(shellVaultMaster); err != nil {
		t.Fatalf("解锁密码库：%v", err)
	}
	tt.Frame()
	if !tt.HasText("已解锁，密码以密文保存") {
		t.Errorf("解锁后应显示已解锁，当前文本：%q", tt.Texts())
	}
}
