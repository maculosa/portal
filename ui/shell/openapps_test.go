package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"portal/core"
)

// appCandidates 返回固定的探测候选：两个终端与两个编辑器（供设置页测试注入）。
func appCandidates() (terms, editors []core.AppChoice) {
	terms = []core.AppChoice{
		{ID: "wezterm", Name: "WezTerm"},
		{ID: "iterm2", Name: "iTerm2"},
	}
	editors = []core.AppChoice{
		{ID: "vscode", Name: "VS Code"},
		{ID: "cursor", Name: "Cursor"},
	}
	return terms, editors
}

// settingsApp 构造带固定候选的应用与测试器（进入设置页）。
func settingsApp(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	app, _ := testApp(t, config{})
	app.termApps, app.editorApps = appCandidates()
	app.router.Push(pathSettings)
	return app, ui.NewTester(app.View, 1100, 720)
}

// TestSettingsPageEntry 验证图标栏入口与页面内容：点击「切换到设置」进入设置页。
func TestSettingsPageEntry(t *testing.T) {
	app, s := testApp(t, config{})
	app.termApps, app.editorApps = appCandidates()
	if _, err := s.Add(mkProject(t, "demo"), "demo"); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.Click("切换到设置"); err != nil {
		t.Fatalf("点击设置入口：%v", err)
	}
	if got := app.router.Path(); got != pathSettings {
		t.Errorf("路由应为 %q，得到 %q", pathSettings, got)
	}
	// 设置页通栏：不渲染侧栏（无项目搜索框等元素）
	if tt.HasText("搜索项目") || tt.HasText("添加项目") {
		t.Errorf("设置页不应有侧栏：%q", tt.Texts())
	}
	for _, want := range []string{"设置", "外部应用", "终端", "编辑器", "自动（WezTerm）", "自动（VS Code）"} {
		if !tt.HasText(want) {
			t.Errorf("设置页应显示 %q：%q", want, tt.Texts())
		}
	}
}

// TestSettingsShortcut 验证 ⌘, 打开设置页。
func TestSettingsShortcut(t *testing.T) {
	app, _ := testApp(t, config{})
	app.termApps, app.editorApps = appCandidates()
	tt := ui.NewTester(app.View, 1100, 720)

	tt.Key(ui.Cmd, ui.KeyComma)
	if got := app.router.Path(); got != pathSettings {
		t.Errorf("⌘, 应进入设置页，得到 %q", got)
	}
	// 已在设置页时再按不应重复入栈（前进后退历史不变）
	tt.Key(ui.Cmd, ui.KeyComma)
	if got := app.router.Path(); got != pathSettings {
		t.Errorf("再按 ⌘, 应停留在设置页，得到 %q", got)
	}
}

// TestSettingsTerminalSwitch 验证设置页切换终端：落盘、提示与回到自动。
func TestSettingsTerminalSwitch(t *testing.T) {
	app, tt := settingsApp(t)

	if err := tt.Click("终端应用"); err != nil {
		t.Fatalf("展开终端选择器：%v", err)
	}
	if !tt.HasText("iTerm2") || !tt.HasText("自动") {
		t.Fatalf("选项应含候选与「自动」：%q", tt.Texts())
	}
	if err := tt.Click("iTerm2"); err != nil {
		t.Fatalf("选择 iTerm2：%v", err)
	}
	if got := app.store.Settings().Terminal; got != "iterm2" {
		t.Errorf("设置应记录 iterm2，得到 %q", got)
	}
	if !tt.HasText("终端已切换：iTerm2") || !tt.HasText("iTerm2") {
		t.Errorf("应有切换提示且显示值更新为 iTerm2：%q", tt.Texts())
	}

	// 回到自动：清空设置
	if err := tt.Click("终端应用"); err != nil {
		t.Fatalf("再次展开：%v", err)
	}
	if err := tt.Click("自动"); err != nil {
		t.Fatalf("选择自动：%v", err)
	}
	if got := app.store.Settings().Terminal; got != "" {
		t.Errorf("选择自动应清空设置，得到 %q", got)
	}
	if !tt.HasText("终端已切换为自动选择") {
		t.Errorf("应有自动提示：%q", tt.Texts())
	}
}

// TestSettingsEditorSwitch 验证设置页切换编辑器。
func TestSettingsEditorSwitch(t *testing.T) {
	app, tt := settingsApp(t)

	if err := tt.Click("编辑器应用"); err != nil {
		t.Fatalf("展开编辑器选择器：%v", err)
	}
	if !tt.HasText("Cursor") {
		t.Fatalf("选项应含编辑器候选：%q", tt.Texts())
	}
	if err := tt.Click("Cursor"); err != nil {
		t.Fatalf("选择 Cursor：%v", err)
	}
	if got := app.store.Settings().Editor; got != "cursor" {
		t.Errorf("设置应记录 cursor，得到 %q", got)
	}
	if !tt.HasText("编辑器已切换：Cursor") {
		t.Errorf("应有切换提示：%q", tt.Texts())
	}
}

// TestSettingsNoopOnSameChoice 验证选择当前生效项不产生保存与提示。
func TestSettingsNoopOnSameChoice(t *testing.T) {
	app, tt := settingsApp(t)

	if err := tt.Click("终端应用"); err != nil {
		t.Fatalf("展开终端选择器：%v", err)
	}
	// 未设置时显示「自动」，选 WezTerm（当前生效的第一项）应无写入
	if err := tt.Click("WezTerm"); err != nil {
		t.Fatalf("选择 WezTerm：%v", err)
	}
	if got := app.store.Settings().Terminal; got != "" {
		t.Errorf("与生效项一致时不应写入设置，得到 %q", got)
	}
	if tt.HasText("已切换") {
		t.Errorf("不应有切换提示：%q", tt.Texts())
	}
}
