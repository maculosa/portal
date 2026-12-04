package shell

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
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
		t.Errorf("浅色应落盘 light，得到 %q", got)
	}
	if got := themeSetting(themeDark); got != themeDark {
		t.Errorf("深色应落盘 dark，得到 %q", got)
	}

	// Graphite v2 恒为深色：无论存储 light / dark / system，themeSource 都强制 ThemeDark。
	for _, choice := range []string{themeLight, themeDark, themeSystem, "nonsense", ""} {
		if got := themeSource(choice); got != mygo.ThemeDark {
			t.Errorf("themeSource(%q) = %q，期望恒为 %q", choice, got, mygo.ThemeDark)
		}
	}
}

// TestThemeSettingPersists 验证「外观 · 主题」：
// 默认显示跟随系统，选择深色后立即应用并落盘，切回跟随系统时清空存储值。
func TestThemeSettingPersists(t *testing.T) {
	dir := t.TempDir()
	app, _ := testAppDir(t, dir, config{})
	app.appsCtl.Set(appCandidates())
	var applied []string
	app.themeApply = func(theme string) { applied = append(applied, theme) }
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)

	openSettingsSection(t, tt, "外观")
	if app.formsCtl.SettingsSection != "appearance" {
		t.Fatalf("应切到外观，得到 %q", app.formsCtl.SettingsSection)
	}
	for _, want := range []string{"主题", "跟随系统"} {
		if !tt.HasText(want) {
			t.Errorf("外观应显示 %q：%q", want, tt.Texts())
		}
	}

	// 展开下拉并选择深色：立即应用、落盘，下拉显示随之更新。
	if err := tt.Click("跟随系统"); err != nil {
		t.Fatalf("展开主题下拉：%v", err)
	}
	for _, opt := range themeOptions {
		if !tt.HasText(opt) {
			t.Errorf("主题下拉应包含 %q：%q", opt, tt.Texts())
		}
	}
	if err := tt.Click("深色"); err != nil {
		t.Fatalf("选择深色：%v", err)
	}
	if got := app.store.Settings().Theme; got != themeDark {
		t.Errorf("选择深色后应保存 dark，得到 %q", got)
	}
	if len(applied) != 1 || applied[0] != themeDark {
		t.Errorf("应把 dark 应用到界面，得到 %q", applied)
	}
	if !tt.HasText("深色") {
		t.Errorf("下拉应显示深色：%q", tt.Texts())
	}

	// 落盘：重新加载同一目录仍是深色。
	reloaded, err := storage.Load(dir)
	if err != nil {
		t.Fatalf("重新加载：%v", err)
	}
	if got := reloaded.Settings().Theme; got != themeDark {
		t.Errorf("深色应写入数据文件，重新加载得到 %q", got)
	}

	// 切回跟随系统：存储清空，应用 system。
	if err := tt.Click("深色"); err != nil {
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

func TestAccentColorPersistsAndPreviews(t *testing.T) {
	dir := t.TempDir()
	app, _ := testAppDir(t, dir, config{})
	tt := newSettingsTester(app)
	openSettingsSection(t, tt, "外观")
	if err := tt.Click("主色调 自定义颜色"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("主色调 颜色值"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("rgb(232, 131, 58)")
	if got := app.store.Settings().AccentColor; got != "#E8833A" {
		t.Fatalf("主色调未应用：%q", got)
	}
	reloaded, err := storage.Load(dir)
	if err != nil || reloaded.Settings().AccentColor != "#E8833A" {
		t.Fatalf("主色调未落盘：%v", err)
	}
	if st := app.SettingsStatus(settingsstate.SectionAppearance); st.AccentColor != "#E8833A" {
		t.Fatal("设置快照未带主色调")
	}
	app.SettingsSetAccentColor("rgb(999 0 0)")
	if app.store.Settings().AccentColor != "#E8833A" {
		t.Fatal("非法主色调不应覆盖设置")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.Click("恢复默认主色调"); err != nil {
		t.Fatal(err)
	}
	if app.store.Settings().AccentColor != "" {
		t.Fatal("主色调恢复默认未清空设置")
	}
}

func TestAccentPopoverFitsWindow(t *testing.T) {
	for _, size := range [][2]int{{620, 420}, {900, 600}} {
		app, _ := testAppDir(t, t.TempDir(), config{})
		tt := ui.NewTester(app.settingsView, size[0], size[1])
		openSettingsSection(t, tt, "外观")
		if err := tt.Click("主色调 自定义颜色"); err != nil {
			t.Fatal(err)
		}
		for _, label := range []string{"主色调 选色器", "主色调 颜色面板", "主色调 关闭选色器"} {
			r, ok := tt.Find(label)
			if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(size[0])+1 || r.Y+r.H > float32(size[1])+1 {
				t.Fatalf("%s 越界：%+v，窗口 %v", label, r, size)
			}
		}
		scroll, _ := tt.Find("主色调 颜色面板")
		target, _ := tt.Find("主色调 颜色值")
		tt.Scroll(scroll.X+scroll.W/2, scroll.Y+scroll.H/2, 0, max(0, target.Y+target.H-scroll.Y-scroll.H+8))
		if err := tt.Click("主色调 颜色值"); err != nil {
			t.Fatal(err)
		}
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type("hsl(160 45% 45%)")
		want, _ := design.ParseColor("hsl(160 45% 45%)")
		if app.store.Settings().AccentColor != design.FormatHex(want) {
			t.Fatal("窄窗口滚动后输入颜色未生效")
		}
		if err := tt.Click("主色调 关闭选色器"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if app.formsCtl.Accent.Open {
			t.Fatal("滚动后完成按钮应保持可用")
		}
	}
}

// TestGraphiteThemeTokens 验证 Graphite v2 主题恒为深色石墨调色板：
// 无论框架外观源是浅色还是深色、无论存储了什么自定义主色调，
// applyAppearanceTheme 都构造固定的石墨令牌，自定义强调色不再生效。
func TestGraphiteThemeTokens(t *testing.T) {
	app, _ := testAppDir(t, t.TempDir(), config{})
	for _, dark := range []bool{false, true} {
		var actual ui.Theme
		tt := ui.NewTester(func(c *ui.Context) {
			app.applyAppearanceTheme(c)
			actual = *c.Theme()
		}, 200, 120)
		tt.SetDark(dark)
		for _, value := range []string{"", "#000000", "#FFFFFF", "#E8833A", "#3FA796"} {
			app.store.SetAccentColor(value)
			tt.Frame()
			if !actual.Dark {
				t.Fatalf("石墨主题应恒为深色（dark=%v，accent=%q）", dark, value)
			}
			if actual.Accent != design.GraphiteAccent() || actual.AccentHover != design.GraphiteAccentHover() ||
				actual.AccentPressed != design.GraphiteAccentPressed() || actual.AccentText != design.GraphiteOnAccent() {
				t.Fatalf("自定义主色调 %q 不应覆盖石墨强调色：%+v", value, actual.Accent)
			}
			if actual.Selection != design.GraphiteAccentSoft() || actual.Focus != design.GraphiteFocus() {
				t.Fatal("选中 / 焦点色应为石墨令牌")
			}
			if actual.Background != design.GraphiteCanvas() || actual.Surface != design.GraphiteRaised() ||
				actual.Border != design.GraphiteLine() || actual.Text != design.GraphiteText() ||
				actual.TextMuted != design.GraphiteText2() {
				t.Fatal("背景 / 表面 / 描边 / 文字应为石墨令牌")
			}
			if actual.Danger != design.GraphiteDanger() || actual.Warning != design.GraphiteWarning() ||
				actual.Success != design.GraphiteSuccess() {
				t.Fatal("语义色应为石墨令牌")
			}
			if actual.Radius != design.RadiusLG {
				t.Fatalf("控件圆角应为 RadiusLG，得到 %v", actual.Radius)
			}
		}
	}
}
