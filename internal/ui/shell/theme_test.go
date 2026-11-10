package shell

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/storage"
)

// TestThemeChoiceMapping 验证存储值与下拉显示名之间的双向映射：
// 空串与非法值都归一到「跟随系统」，落盘时跟随系统写回空串。
func TestThemeChoiceMapping(t *testing.T) {
	choices := map[string]string{
		"":         themeSystem,
		"light":    themeLight,
		"dark":     themeDark,
		"nonsense": themeSystem,
	}
	for stored, want := range choices {
		if got := themeChoice(stored); got != want {
			t.Errorf("themeChoice(%q) = %q，期望 %q", stored, got, want)
		}
	}

	for _, choice := range []string{themeLight, themeDark, themeSystem} {
		label := themeLabel(choice)
		if got := themeChoiceOfLabel(label); got != choice {
			t.Errorf("%q 的显示名 %q 反解为 %q", choice, label, got)
		}
	}

	if got := themeSetting(themeSystem); got != "" {
		t.Errorf("跟随系统应落盘为空串，得到 %q", got)
	}
	if got := themeSetting(themeLight); got != themeLight {
		t.Errorf("亮色应落盘 light，得到 %q", got)
	}
	if got := themeSetting(themeDark); got != themeDark {
		t.Errorf("暗色应落盘 dark，得到 %q", got)
	}

	sources := map[string]mygo.ThemeSource{
		themeLight:  mygo.ThemeLight,
		themeDark:   mygo.ThemeDark,
		themeSystem: mygo.ThemeSystem,
	}
	for choice, want := range sources {
		if got := themeSource(choice); got != want {
			t.Errorf("themeSource(%q) = %q，期望 %q", choice, got, want)
		}
	}
}

// TestThemeSettingPersists 验证「通用设置 · 基础设置 · 主题」：
// 默认显示跟随系统，选择暗色后立即应用并落盘，切回跟随系统时清空存储值。
func TestThemeSettingPersists(t *testing.T) {
	dir := t.TempDir()
	app, _ := testAppDir(t, dir, config{})
	app.appsCtl.Set(appCandidates())
	var applied []string
	app.themeApply = func(theme string) { applied = append(applied, theme) }
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)

	openSettingsSection(t, tt, "通用设置")
	if app.formsCtl.SettingsSection != "general" {
		t.Fatalf("应切到通用设置，得到 %q", app.formsCtl.SettingsSection)
	}
	for _, want := range []string{"基础设置", "主题", "跟随系统"} {
		if !tt.HasText(want) {
			t.Errorf("通用设置应显示 %q：%q", want, tt.Texts())
		}
	}

	// 展开下拉并选择暗色：立即应用、落盘，下拉显示随之更新。
	if err := tt.Click("跟随系统"); err != nil {
		t.Fatalf("展开主题下拉：%v", err)
	}
	for _, opt := range themeOptions {
		if !tt.HasText(opt) {
			t.Errorf("主题下拉应包含 %q：%q", opt, tt.Texts())
		}
	}
	if err := tt.Click("暗色"); err != nil {
		t.Fatalf("选择暗色：%v", err)
	}
	if got := app.store.Settings().Theme; got != themeDark {
		t.Errorf("选择暗色后应保存 dark，得到 %q", got)
	}
	if len(applied) != 1 || applied[0] != themeDark {
		t.Errorf("应把 dark 应用到界面，得到 %q", applied)
	}
	if !tt.HasText("暗色") {
		t.Errorf("下拉应显示暗色：%q", tt.Texts())
	}

	// 落盘：重新加载同一目录仍是暗色。
	reloaded, err := storage.Load(dir)
	if err != nil {
		t.Fatalf("重新加载：%v", err)
	}
	if got := reloaded.Settings().Theme; got != themeDark {
		t.Errorf("暗色应写入数据文件，重新加载得到 %q", got)
	}

	// 切回跟随系统：存储清空，应用 system。
	if err := tt.Click("暗色"); err != nil {
		t.Fatalf("再次展开主题下拉：%v", err)
	}
	if err := tt.Click("跟随系统"); err != nil {
		t.Fatalf("选择跟随系统：%v", err)
	}
	if got := app.store.Settings().Theme; got != "" {
		t.Errorf("跟随系统应清空存储值，得到 %q", got)
	}
	if len(applied) != 2 || applied[1] != "" {
		t.Errorf("应把空值（跟随系统）应用到界面，得到 %q", applied)
	}
}
