// 文件：internal/ui/shell/bookmark_settings_test.go
// 功能：设置页「模型」与「书签与分享」两个分类的验收测试：大模型开关、地址与模型名
//       归一化、API Key 保存 / 清除 / 不可用 / 失败 / 密码库锁定态，分享默认值与端口校验，
//       分享服务状态与有效链接计数，以及解析器与文案辅助函数的单测。
// 作者：Portal
// 日期：2026-12-31

package shell

import (
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/keychain"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
)

// settingsWithSecrets 构造一个设置窗口测试器，允许自定义密码存储。
func settingsWithSecrets(t *testing.T, secrets keychain.SecretStore) (*App, *storage.Store, *ui.Tester) {
	t.Helper()
	app, s := testApp(t, config{secrets: secrets})
	app.appsCtl.Set(appCandidates())
	return app, s, newSettingsTester(app)
}

// openLLMSettings 打开设置窗口的「模型」分类。
func openLLMSettings(t *testing.T) (*App, *storage.Store, *ui.Tester) {
	t.Helper()
	app, s, tt := settingsWithSecrets(t, &fakeSecrets{})
	openSettingsSection(t, tt, "模型")
	return app, s, tt
}

// TestSettingsLLMSectionLayout 验证「模型」分类的控件与默认提示文案。
func TestSettingsLLMSectionLayout(t *testing.T) {
	_, _, tt := openLLMSettings(t)

	for _, want := range []string{
		"启用大模型生成每日推荐",
		"模型厂商", settingsstate.LLMProviderCustomLabel,
		"大模型服务地址", "大模型模型名", "大模型 API Key",
		"保存大模型 API Key", "清除大模型 API Key",
		"尚未保存 API Key；不填也能用离线推荐。",
		"服务需兼容 OpenAI 的 /chat/completions 接口",
	} {
		if !tt.HasText(want) {
			t.Errorf("「模型」应显示 %q：%q", want, tt.Texts())
		}
	}
	if tt.HasText("地址应以 http:// 或 https:// 开头，并包含主机名。") {
		t.Errorf("默认空地址不应报格式错误：%q", tt.Texts())
	}
}

// TestSettingsLLMToggle 验证启用开关：切换后写入设置、落盘并给出说明提示。
func TestSettingsLLMToggle(t *testing.T) {
	app, s, tt := openLLMSettings(t)
	if s.Settings().LLM.Enabled {
		t.Fatal("默认不应启用大模型")
	}

	if err := tt.Click("启用大模型生成每日推荐"); err != nil {
		t.Fatalf("打开大模型开关：%v", err)
	}
	if !s.Settings().LLM.Enabled {
		t.Error("点击后应启用大模型")
	}
	if !tt.HasText("已启用大模型推荐；若未填齐配置或调用失败会自动降级为离线推荐") {
		t.Errorf("启用后应给出说明提示：%q", tt.Texts())
	}
	if !app.formsCtl.LLMEnabled {
		t.Error("表单草稿应同步为启用")
	}

	if err := tt.Click("启用大模型生成每日推荐"); err != nil {
		t.Fatalf("关闭大模型开关：%v", err)
	}
	if s.Settings().LLM.Enabled {
		t.Error("再次点击应关闭大模型")
	}
	if !tt.HasText("已关闭大模型推荐，将使用本地规则离线推荐") {
		t.Errorf("关闭后应给出提示：%q", tt.Texts())
	}
}

// TestSettingsLLMEndpointAndModel 验证服务地址与模型名的写法：改动即落盘、归一化后回写草稿，
// 非法地址给出格式提示。
func TestSettingsLLMEndpointAndModel(t *testing.T) {
	app, s, tt := openLLMSettings(t)

	app.formsCtl.LLMEndpoint = "https://api.example.com/v1/"
	app.formsCtl.LLMModel = "gpt-4o-mini"
	app.saveLLMSettings()
	if got := s.Settings().LLM.Endpoint; got != "https://api.example.com/v1" {
		t.Errorf("地址应去掉末尾斜杠后保存，得到 %q", got)
	}
	if got := app.formsCtl.LLMEndpoint; got != "https://api.example.com/v1" {
		t.Errorf("归一化结果应回写草稿，得到 %q", got)
	}
	if got := s.Settings().LLM.Model; got != "gpt-4o-mini" {
		t.Errorf("模型名应保存，得到 %q", got)
	}

	// 非法地址：状态标记为不合法，界面显示格式提示。
	app.formsCtl.LLMEndpoint = "ftp://example.com"
	app.saveLLMSettings()
	st := app.settingsLLM()
	if st.EndpointValid {
		t.Errorf("ftp 地址应判为不合法：%+v", st)
	}
	tt.Frame()
	if !tt.HasText("地址应以 http:// 或 https:// 开头，并包含主机名。") {
		t.Errorf("非法地址应显示格式提示：%q", tt.Texts())
	}

	// 改回合法地址：提示消失。
	app.formsCtl.LLMEndpoint = "https://api.example.com/v1"
	app.saveLLMSettings()
	tt.Frame()
	if app.settingsLLM().EndpointValid != true {
		t.Error("合法地址应判为有效")
	}
	if tt.HasText("地址应以 http:// 或 https:// 开头，并包含主机名。") {
		t.Errorf("合法地址不应再显示格式提示：%q", tt.Texts())
	}
}

// TestSettingsLLMProviderPresets 验证「模型厂商」下拉：选预设自动填入地址与推荐模型并提示
// 确认 API Key 归属、重复选同一项不提示；切回自定义只改标记并保留已填地址与模型名；
// 手动改地址转为自定义，只改模型名保留厂商标记；改动落盘；旧数据未选厂商时保持为空。
func TestSettingsLLMProviderPresets(t *testing.T) {
	app, s, tt := openLLMSettings(t)
	if got := app.settingsLLM().ProviderLabel; got != settingsstate.LLMProviderCustomLabel {
		t.Fatalf("默认厂商下拉应显示自定义，得到 %q", got)
	}

	// 选 DeepSeek：写入厂商标记、地址与推荐模型，草稿同步，并提示确认 API Key 归属。
	if err := tt.Click(settingsstate.LLMProviderCustomLabel); err != nil {
		t.Fatalf("展开模型厂商下拉：%v", err)
	}
	if err := tt.Click("DeepSeek"); err != nil {
		t.Fatalf("选择 DeepSeek：%v", err)
	}
	deepseek, ok := domain.LLMProviderByID("deepseek")
	if !ok {
		t.Fatal("缺少 DeepSeek 预设")
	}
	cfg := s.Settings().LLM
	if cfg.Provider != "deepseek" || cfg.Endpoint != deepseek.Endpoint || cfg.Model != deepseek.Model {
		t.Errorf("选 DeepSeek 后设置应为 %+v，得到 %+v", deepseek, cfg)
	}
	if app.formsCtl.LLMEndpoint != deepseek.Endpoint || app.formsCtl.LLMModel != deepseek.Model {
		t.Errorf("草稿应同步为预设值：%q / %q", app.formsCtl.LLMEndpoint, app.formsCtl.LLMModel)
	}
	if got := app.settingsLLM().ProviderLabel; got != deepseek.Name {
		t.Errorf("状态快照的厂商显示名应为 %q，得到 %q", deepseek.Name, got)
	}
	if cfg.Enabled {
		t.Error("选厂商不应改动启用开关")
	}
	if !tt.HasText("已填入 DeepSeek 的配置，请确认 API Key 属于该厂商") {
		t.Errorf("应提示确认 API Key 归属：%q", tt.Texts())
	}

	// 重复选同一项：地址与模型未改动，不重复提示。
	app.settingsPending = ""
	app.SettingsSetLLMProvider(deepseek.Name)
	if app.settingsPending != "" {
		t.Errorf("已是该预设且未改动时不应提示，得到 %q", app.settingsPending)
	}

	// 再切 OpenAI：覆盖地址与模型名。
	if err := tt.Click("DeepSeek"); err != nil {
		t.Fatalf("再次展开模型厂商下拉：%v", err)
	}
	if err := tt.Click("OpenAI"); err != nil {
		t.Fatalf("选择 OpenAI：%v", err)
	}
	openai, ok := domain.LLMProviderByID("openai")
	if !ok {
		t.Fatal("缺少 OpenAI 预设")
	}
	cfg = s.Settings().LLM
	if cfg.Provider != "openai" || cfg.Endpoint != openai.Endpoint || cfg.Model != openai.Model {
		t.Errorf("选 OpenAI 后设置应为 %+v，得到 %+v", openai, cfg)
	}
	if got := app.settingsLLM().ProviderLabel; got != openai.Name {
		t.Errorf("状态快照的厂商显示名应为 %q，得到 %q", openai.Name, got)
	}

	// 切回自定义：只改标记，已填的地址与模型名保留。
	if err := tt.Click("OpenAI"); err != nil {
		t.Fatalf("展开模型厂商下拉：%v", err)
	}
	if err := tt.Click(settingsstate.LLMProviderCustomLabel); err != nil {
		t.Fatalf("选择自定义：%v", err)
	}
	cfg = s.Settings().LLM
	if cfg.Provider != domain.LLMProviderCustom {
		t.Errorf("切回自定义应写入 custom，得到 %q", cfg.Provider)
	}
	if cfg.Endpoint != openai.Endpoint || cfg.Model != openai.Model {
		t.Errorf("切回自定义不应改动地址与模型名：%+v", cfg)
	}
	if app.formsCtl.LLMEndpoint != openai.Endpoint || app.formsCtl.LLMModel != openai.Model {
		t.Errorf("切回自定义不应改动草稿：%q / %q", app.formsCtl.LLMEndpoint, app.formsCtl.LLMModel)
	}
	if got := app.settingsLLM().ProviderLabel; got != settingsstate.LLMProviderCustomLabel {
		t.Errorf("切回自定义后下拉应显示自定义，得到 %q", got)
	}
	// 重复选自定义：已是自定义，不再改动也不再提示。
	app.settingsPending = ""
	app.SettingsSetLLMProvider(settingsstate.LLMProviderCustomLabel)
	if app.settingsPending != "" {
		t.Errorf("已是自定义时不应提示，得到 %q", app.settingsPending)
	}
	if got := s.Settings().LLM.Provider; got != domain.LLMProviderCustom {
		t.Errorf("重复选自定义后应为 custom，得到 %q", got)
	}

	// 手动改地址：与所选预设不一致时转为自定义，模型名保留。
	app.SettingsSetLLMProvider(deepseek.Name)
	app.formsCtl.LLMEndpoint = "https://api.example.com/v1"
	app.saveLLMSettings()
	cfg = s.Settings().LLM
	if cfg.Provider != domain.LLMProviderCustom {
		t.Errorf("手动改地址后应转为 custom，得到 %q", cfg.Provider)
	}
	if cfg.Endpoint != "https://api.example.com/v1" || cfg.Model != deepseek.Model {
		t.Errorf("手动改地址应保存新地址并保留模型名：%+v", cfg)
	}

	// 只改模型名：保留厂商标记。
	app.SettingsSetLLMProvider(deepseek.Name)
	app.formsCtl.LLMModel = "deepseek-chat"
	app.saveLLMSettings()
	cfg = s.Settings().LLM
	if cfg.Provider != deepseek.ID {
		t.Errorf("只改模型名应保留厂商标记 %q，得到 %q", deepseek.ID, cfg.Provider)
	}
	if cfg.Model != "deepseek-chat" || cfg.Endpoint != deepseek.Endpoint {
		t.Errorf("只改模型名应保存新模型名并保留地址：%+v", cfg)
	}
	reloaded, err := storage.Load(app.store.Dir())
	if err != nil {
		t.Fatalf("重新加载数据文件：%v", err)
	}
	if got := reloaded.Settings().LLM; got.Provider != deepseek.ID || got.Model != "deepseek-chat" {
		t.Errorf("厂商与模型名应落盘，重新加载得到 %+v", got)
	}

	// 旧数据没有厂商标记：手动保存后 Provider 保持为空。
	s.SetLLMSettings(domain.LLMSettings{Endpoint: "https://api.example.com/v1", Model: "m"})
	app.formsCtl.LLMEndpoint = "https://api.example.com/v1"
	app.formsCtl.LLMModel = "m"
	app.saveLLMSettings()
	if got := s.Settings().LLM.Provider; got != "" {
		t.Errorf("未选厂商时 Provider 应保持为空，得到 %q", got)
	}
}

// TestSettingsLLMKeySaveAndClear 验证 API Key 的保存与清除：写入密码存储的 ref 正确、
// 成功后清空草稿并显示已保存提示，清除前二次确认、确认后删除并落空。
func TestSettingsLLMKeySaveAndClear(t *testing.T) {
	secrets := &fakeSecrets{}
	app, _, tt := settingsWithSecrets(t, secrets)
	openSettingsSection(t, tt, "模型")

	app.formsCtl.LLMKeyDraft = "sk-secret-1"
	if err := tt.Click("保存大模型 API Key"); err != nil {
		t.Fatalf("点击保存 API Key：%v", err)
	}
	tt.Frame()
	if got := secrets.items[domain.LLMSecretRef]; got != "sk-secret-1" {
		t.Errorf("应把 Key 写入密码存储 %q，得到 %q", domain.LLMSecretRef, got)
	}
	if app.formsCtl.LLMKeyDraft != "" {
		t.Errorf("保存成功后应清空草稿，得到 %q", app.formsCtl.LLMKeyDraft)
	}
	if !app.settingsLLM().HasKey {
		t.Error("保存后应报告已保存 Key")
	}
	if !tt.HasText("已保存大模型 API Key") {
		t.Errorf("应提示已保存：%q", tt.Texts())
	}
	if !tt.HasText("已保存 API Key（密文存于" + keychain.StoreName() + "，界面上不再显示）。") {
		t.Errorf("应显示已保存提示：%q", tt.Texts())
	}

	// 清除：先二次确认，确认后删除。
	app.confirm = func(string, string) bool { return true }
	if err := tt.Click("清除大模型 API Key"); err != nil {
		t.Fatalf("点击清除 API Key：%v", err)
	}
	tt.Frame()
	if !hasString(secrets.deletes, domain.LLMSecretRef) {
		t.Errorf("应删除密码存储里的 Key：%v", secrets.deletes)
	}
	if app.settingsLLM().HasKey {
		t.Error("清除后不应再报告已保存 Key")
	}
	if !tt.HasText("已清除大模型 API Key") {
		t.Errorf("应提示已清除：%q", tt.Texts())
	}
	if !tt.HasText("尚未保存 API Key；不填也能用离线推荐。") {
		t.Errorf("清除后应回到未保存提示：%q", tt.Texts())
	}
}

// TestSettingsLLMKeyCancelClear 验证清除 API Key 的取消分支：不删除。
func TestSettingsLLMKeyCancelClear(t *testing.T) {
	secrets := &fakeSecrets{}
	secrets.seed(domain.LLMSecretRef, "sk-1")
	app, _, _ := settingsWithSecrets(t, secrets)
	app.confirm = func(string, string) bool { return false }
	app.clearLLMKey()
	if len(secrets.deletes) != 0 {
		t.Errorf("取消后不应删除 Key：%v", secrets.deletes)
	}
	if secrets.items[domain.LLMSecretRef] != "sk-1" {
		t.Error("取消后 Key 应保留")
	}
}

// TestSettingsLLMKeyErrors 验证保存 API Key 的异常分支：空草稿、密码存储不可用、
// 写入失败分别给出对应提示且不改动状态。
func TestSettingsLLMKeyErrors(t *testing.T) {
	t.Run("空草稿", func(t *testing.T) {
		app, _, _ := openLLMSettings(t)
		app.saveLLMKey()
		if app.settingsPending != "请输入大模型 API Key" {
			t.Errorf("空草稿应提示输入，得到 %q", app.settingsPending)
		}
		if app.settingsPendingKind != toastWarning {
			t.Errorf("应为警告提示，得到 %v", app.settingsPendingKind)
		}
	})
	t.Run("密码存储不可用", func(t *testing.T) {
		secrets := &fakeSecrets{unsupported: true}
		app, _, tt := settingsWithSecrets(t, secrets)
		openSettingsSection(t, tt, "模型")
		if app.settingsLLM().SecretAvailable {
			t.Error("不支持的存储应报告不可用")
		}
		if got := app.settingsLLM(); got.HasKey {
			t.Errorf("不支持的存储不应报告有 Key：%+v", got)
		}
		if !tt.HasText("当前平台不支持" + keychain.StoreName()) {
			t.Errorf("应提示平台不支持密码存储：%q", tt.Texts())
		}
		app.formsCtl.LLMKeyDraft = "sk-x"
		app.saveLLMKey()
		if app.settingsPending != "当前环境没有可用的密码存储，无法保存 API Key" {
			t.Errorf("应提示无可用密码存储，得到 %q", app.settingsPending)
		}
		if app.formsCtl.LLMKeyDraft != "sk-x" {
			t.Errorf("失败时不应清空草稿，得到 %q", app.formsCtl.LLMKeyDraft)
		}
	})
	t.Run("写入失败", func(t *testing.T) {
		secrets := &fakeSecrets{err: errors.New("keychain locked")}
		app, _, _ := settingsWithSecrets(t, secrets)
		app.formsCtl.LLMKeyDraft = "sk-x"
		app.saveLLMKey()
		if !strings.Contains(app.settingsPending, "保存大模型 API Key 失败：") {
			t.Errorf("应提示保存失败：%q", app.settingsPending)
		}
		if app.settingsPendingKind != toastError {
			t.Errorf("应为错误提示，得到 %v", app.settingsPendingKind)
		}
		if app.formsCtl.LLMKeyDraft != "sk-x" {
			t.Errorf("失败时不应清空草稿：%q", app.formsCtl.LLMKeyDraft)
		}
	})
}

// TestSettingsLLMKeyLockedVault 验证密码库锁定态：提示改为锁定说明，清除按钮不可用，
// 输入新 Key 点保存会弹出解锁层并记住动作。
func TestSettingsLLMKeyLockedVault(t *testing.T) {
	dir := t.TempDir()
	createShellVault(t, dir, shellVaultMaster, map[string]string{domain.LLMSecretRef: "sk-in-vault"})
	app, _ := testAppDir(t, dir, config{})
	app.appsCtl.Set(appCandidates())
	tt := newSettingsTester(app)
	openSettingsSection(t, tt, "模型")

	st := app.settingsLLM()
	if !st.VaultLocked {
		t.Fatalf("应处于密码库锁定态：%+v", st)
	}
	if !st.HasKey {
		t.Error("锁定态应仍报告已保存 Key")
	}
	if st.SecretAvailable != true {
		t.Error("锁定态下密码库仍算可用的密码存储")
	}
	if !tt.HasText("密码库已锁定：解锁后才能读取或更换 API Key。") {
		t.Errorf("应提示密码库已锁定：%q", tt.Texts())
	}
	// 锁定态清除按钮禁用：点击不弹出解锁层也不发确认。
	app.settingsPending = ""
	_ = tt.Click("清除大模型 API Key")
	if app.vaultUI.UnlockOpen {
		t.Error("锁定态清除按钮应禁用，不应打开解锁层")
	}
	if app.settingsPending != "" {
		t.Errorf("锁定态清除按钮应禁用，不应产生提示：%q", app.settingsPending)
	}

	app.formsCtl.LLMKeyDraft = "sk-new"
	app.saveLLMKey()
	if !app.vaultUI.UnlockOpen {
		t.Fatalf("锁定态保存应弹出解锁层：%+v", app.vaultUI)
	}
	if app.vaultUI.Origin != vaultOriginSettings || app.vaultUI.What != "保存大模型 API Key" {
		t.Errorf("解锁层应记住来源与动作：%+v", app.vaultUI)
	}
}

// TestSettingsBookmarkSectionLayout 验证「书签与分享」分类的控件与默认状态文案。
func TestSettingsBookmarkSectionLayout(t *testing.T) {
	app, _, tt := settingsWithSecrets(t, &fakeSecrets{})
	openSettingsSection(t, tt, "书签与分享")

	for _, want := range []string{
		"默认分享有效期（分钟）", "默认分享访问次数上限", "本地分享服务端口",
		"分享服务未启动（生成分享链接时自动启动） · 当前有效分享链接 0 条",
	} {
		if !tt.HasText(want) {
			t.Errorf("「书签与分享」应显示 %q：%q", want, tt.Texts())
		}
	}
	st := app.settingsBookmark()
	if st.ShareTTL != "60" || st.ShareMaxVisits != "0" || st.SharePort != "0" {
		t.Errorf("默认配置应为 60 / 0 / 0：%+v", st)
	}
	if st.ShareRunning || st.ShareLinks != 0 {
		t.Errorf("默认不应有分享服务与有效链接：%+v", st)
	}
}

// TestSettingsBookmarkSave 验证分享默认值的保存：合法值落盘并提示，非法值恢复原值并警告。
func TestSettingsBookmarkSave(t *testing.T) {
	app, s, tt := settingsWithSecrets(t, &fakeSecrets{})
	openSettingsSection(t, tt, "书签与分享")

	app.formsCtl.BookmarkShareTTL = "120"
	app.formsCtl.BookmarkShareMaxVisits = "5"
	app.formsCtl.BookmarkSharePort = "8080"
	app.saveBookmarkSettings()
	if got := s.Settings().Bookmarks; got.ShareTTLMinutes != 120 || got.ShareMaxVisits != 5 || got.SharePort != 8080 {
		t.Errorf("设置未正确保存：%+v", got)
	}
	if app.settingsPending != "已保存书签与分享设置" {
		t.Errorf("有变更应提示已保存，得到 %q", app.settingsPending)
	}
	if app.settingsPendingKind != toastSuccess {
		t.Errorf("应为成功提示，得到 %v", app.settingsPendingKind)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("已保存书签与分享设置") {
		t.Errorf("界面应显示已保存提示：%q", tt.Texts())
	}

	// 非法有效期：恢复为存储里的有效值并警告。
	app.formsCtl.BookmarkShareTTL = "0"
	app.saveBookmarkSettings()
	if app.formsCtl.BookmarkShareTTL != "120" {
		t.Errorf("非法有效期应恢复原值，得到 %q", app.formsCtl.BookmarkShareTTL)
	}
	if app.settingsPending != "默认有效期需为大于 0 的整数（分钟），已恢复原值" {
		t.Errorf("应提示有效期非法，得到 %q", app.settingsPending)
	}
	if app.settingsPendingKind != toastWarning {
		t.Errorf("应为警告提示，得到 %v", app.settingsPendingKind)
	}

	// 非法次数：负值恢复原值并警告。
	app.formsCtl.BookmarkShareMaxVisits = "-1"
	app.saveBookmarkSettings()
	if app.formsCtl.BookmarkShareMaxVisits != "5" {
		t.Errorf("非法次数应恢复原值，得到 %q", app.formsCtl.BookmarkShareMaxVisits)
	}
	if app.settingsPending != "默认次数上限需为不小于 0 的整数（0 表示不限），已恢复原值" {
		t.Errorf("应提示次数非法，得到 %q", app.settingsPending)
	}

	// 非法端口：低于 1024 恢复原值并警告。
	app.formsCtl.BookmarkSharePort = "80"
	app.saveBookmarkSettings()
	if app.formsCtl.BookmarkSharePort != "8080" {
		t.Errorf("非法端口应恢复原值，得到 %q", app.formsCtl.BookmarkSharePort)
	}
	if app.settingsPending != "分享服务端口需为 0（自动）或 1024–65535 的整数，已恢复原值" {
		t.Errorf("应提示端口非法，得到 %q", app.settingsPending)
	}
	if got := s.Settings().Bookmarks; got.ShareTTLMinutes != 120 || got.ShareMaxVisits != 5 || got.SharePort != 8080 {
		t.Errorf("非法输入不应改动存储：%+v", got)
	}

	// 合法次数 0（不限）与端口 0（自动）：空串按默认处理并归一化回写。
	app.formsCtl.BookmarkShareMaxVisits = ""
	app.formsCtl.BookmarkSharePort = "0"
	app.saveBookmarkSettings()
	if got := s.Settings().Bookmarks; got.ShareMaxVisits != 0 || got.SharePort != 0 {
		t.Errorf("空次数与 0 端口应保存为 0 / 0：%+v", got)
	}
	if app.formsCtl.BookmarkShareMaxVisits != "0" || app.formsCtl.BookmarkSharePort != "0" {
		t.Errorf("草稿应归一化成字符串 0：%q / %q", app.formsCtl.BookmarkShareMaxVisits, app.formsCtl.BookmarkSharePort)
	}
	// 无变更时不再提示「已保存」。
	app.settingsPending = ""
	app.saveBookmarkSettings()
	if app.settingsPending != "" {
		t.Errorf("值未变化时不应提示已保存，得到 %q", app.settingsPending)
	}
}

// TestSettingsBookmarkShareStatus 验证分享服务状态与有效链接计数：启动后状态带监听地址，
// 生成有效分享后计数 +1，撤销后回到 0。
func TestSettingsBookmarkShareStatus(t *testing.T) {
	app, s, tt := settingsWithSecrets(t, &fakeSecrets{})
	openSettingsSection(t, tt, "书签与分享")
	app.router.Transition = ui.TransitionNone

	if _, err := app.ensureShareServer(); err != nil {
		t.Fatalf("启动分享服务：%v", err)
	}
	defer app.stopShareServer()

	st := app.settingsBookmark()
	if !st.ShareRunning || st.ShareAddr == "" {
		t.Fatalf("启动后应报告运行中并带地址：%+v", st)
	}
	app.invalidate()
	tt.Frame()
	if !tt.HasText("分享服务正在运行（" + st.ShareAddr + "） · 当前有效分享链接 0 条") {
		t.Errorf("应显示运行状态与 0 条链接：%q", tt.Texts())
	}

	id := seedBookmark(t, s, domain.Bookmark{URL: "https://go.dev/doc/", Title: "Go 官方文档"})
	app.openShareModal(id)
	app.createBookmarkShare()
	if got := app.settingsBookmark().ShareLinks; got != 1 {
		t.Errorf("生成分享后有效链接应为 1，得到 %d", got)
	}
	tt.Frame()
	if !tt.HasText("分享服务正在运行（" + st.ShareAddr + "） · 当前有效分享链接 1 条") {
		t.Errorf("应显示 1 条有效链接：%q", tt.Texts())
	}

	app.revokeBookmarkShare(app.shareCtl().Token)
	if got := app.settingsBookmark().ShareLinks; got != 0 {
		t.Errorf("撤销后有效链接应回到 0，得到 %d", got)
	}
}

// TestSettingsBookmarkParsers 验证三个解析器对合法与非法输入的判定。
func TestSettingsBookmarkParsers(t *testing.T) {
	ttlCases := []struct {
		in   string
		want int
		ok   bool
	}{
		{"60", 60, true}, {" 15 ", 15, true}, {"0", 0, false}, {"-1", 0, false},
		{"abc", 0, false}, {"", 0, false}, {"1.5", 0, false},
	}
	for _, c := range ttlCases {
		got, ok := parsePositiveInt(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("parsePositiveInt(%q) = (%d, %v)，期望 (%d, %v)", c.in, got, ok, c.want, c.ok)
		}
	}
	visitCases := []struct {
		in   string
		want int
		ok   bool
	}{
		{"0", 0, true}, {"5", 5, true}, {" 10 ", 10, true}, {"", 0, true},
		{"-1", 0, false}, {"x", 0, false},
	}
	for _, c := range visitCases {
		got, ok := parseNonNegativeInt(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("parseNonNegativeInt(%q) = (%d, %v)，期望 (%d, %v)", c.in, got, ok, c.want, c.ok)
		}
	}
	portCases := []struct {
		in   string
		want int
		ok   bool
	}{
		{"0", 0, true}, {"", 0, true}, {"1024", 1024, true}, {"65535", 65535, true},
		{" 8080 ", 8080, true}, {"80", 0, false}, {"1023", 0, false}, {"65536", 0, false},
		{"70000", 0, false}, {"x", 0, false}, {"-1", 0, false},
	}
	for _, c := range portCases {
		got, ok := parseSharePort(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("parseSharePort(%q) = (%d, %v)，期望 (%d, %v)", c.in, got, ok, c.want, c.ok)
		}
	}
}
