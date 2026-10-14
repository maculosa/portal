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

// settingsApp 构造带固定候选的应用与驱动「设置窗口内容」的测试器。
// 设置是独立窗口，测试直接驱动它的视图（app.settingsView）。
func settingsApp(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	app, _ := testApp(t, config{})
	app.termApps, app.editorApps = appCandidates()
	return app, ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
}

// TestSettingsSectionSwitch 验证设置窗口的左右两列：左侧分类列表切换右侧内容。
func TestSettingsSectionSwitch(t *testing.T) {
	app, tt := settingsApp(t)

	// 左侧列全部四个分类。
	for _, label := range []string{"外部应用", "归属", "导出", "坚果云备份"} {
		if _, ok := tt.Find("设置分类：" + label); !ok {
			t.Errorf("左侧应有分类 %q：%q", label, tt.Texts())
		}
	}
	// 默认落在第一个分类，右侧只有它的内容。
	if app.settingsSection != "apps" {
		t.Errorf("默认分类应为 apps，得到 %q", app.settingsSection)
	}
	if !tt.HasText("自动（WezTerm）") || tt.HasText("立即备份") {
		t.Errorf("默认应只显示外部应用的内容：%q", tt.Texts())
	}

	// 切到坚果云备份：右侧换内容，原内容消失。
	openSettingsSection(t, tt, "坚果云备份")
	if app.settingsSection != "nutstore" {
		t.Fatalf("点击后应切到 nutstore，得到 %q", app.settingsSection)
	}
	if !tt.HasText("立即备份") || tt.HasText("自动（WezTerm）") {
		t.Errorf("切换后右侧应换成坚果云的内容：%q", tt.Texts())
	}

	// 切回外部应用：内容恢复。
	openSettingsSection(t, tt, "外部应用")
	if app.settingsSection != "apps" {
		t.Errorf("切回后应为 apps，得到 %q", app.settingsSection)
	}
	if !tt.HasText("自动（WezTerm）") || tt.HasText("立即备份") {
		t.Errorf("切回应恢复外部应用的内容：%q", tt.Texts())
	}
}

// TestSettingsWindowEntry 验证图标栏入口：点击「切换到设置」打开设置窗口（不切页面），
// 设置内容在独立窗口的视图里渲染。
func TestSettingsWindowEntry(t *testing.T) {
	app, s := testApp(t, config{})
	app.termApps, app.editorApps = appCandidates()
	opened := 0
	app.openSettings = func() { // 测试里替换真实窗口创建
		opened++
		app.settingsOpen = true
	}
	if _, err := s.Add(mkProject(t, "demo"), "demo"); err != nil {
		t.Fatal(err)
	}
	before := app.router.Path()
	tt := ui.NewTester(app.View, 1100, 720)

	if err := tt.Click("切换到设置"); err != nil {
		t.Fatalf("点击设置入口：%v", err)
	}
	if opened != 1 {
		t.Fatalf("点击图标栏「设置」应打开设置窗口：调用 %d 次", opened)
	}
	if !app.settingsOpen {
		t.Fatal("打开后状态应置位（图标栏「设置」点亮）")
	}
	if got := app.router.Path(); got != before {
		t.Errorf("设置是独立窗口、不应切换页面：%q → %q", before, got)
	}

	// 设置内容在独立窗口里：单独驱动设置视图断言。
	st := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	for _, want := range []string{"外部应用", "终端", "编辑器", "自动（WezTerm）", "自动（VS Code）", "归属", "导出"} {
		if !st.HasText(want) {
			t.Errorf("设置窗口应显示 %q：%q", want, st.Texts())
		}
	}
}

// TestSettingsShortcut 验证 ⌘, 打开设置窗口。
func TestSettingsShortcut(t *testing.T) {
	app, _ := testApp(t, config{})
	app.termApps, app.editorApps = appCandidates()
	opened := 0
	app.openSettings = func() { opened++; app.settingsOpen = true }
	tt := ui.NewTester(app.View, 1100, 720)

	tt.Key(ui.Cmd, ui.KeyComma)
	if opened != 1 {
		t.Fatalf("⌘, 应打开设置窗口：调用 %d 次", opened)
	}
	if !app.settingsOpen {
		t.Fatalf("⌘, 后状态应置位：%q", tt.Texts())
	}
	// 已打开时再按：仍走入口（真实实现只会把窗口带到前台，不重复创建）
	tt.Key(ui.Cmd, ui.KeyComma)
	if opened != 2 {
		t.Errorf("再按 ⌘, 应再次走到入口：调用 %d 次", opened)
	}
}

// TestSettingsEscCloses 验证设置窗口里 Esc 关闭（走 closeSettingsWindow，清状态）。
func TestSettingsEscCloses(t *testing.T) {
	app, tt := settingsApp(t)
	app.settingsOpen = true
	tt.Frame() // 让设置视图的快捷键注册进入上一帧

	tt.Key(0, ui.KeyEscape)
	if app.settingsOpen {
		t.Errorf("Esc 应关闭设置窗口：%q", tt.Texts())
	}
}

// TestSettingsEscClosesSelectFirst 验证设置在独立窗口里后，Esc 的优先级不变：
// 先关打开的下拉弹层，再关窗口（弹层作为 overlay 先拿到按键）。
func TestSettingsEscClosesSelectFirst(t *testing.T) {
	app, tt := settingsApp(t)
	app.settingsOpen = true
	tt.Frame()

	if err := tt.Click("终端应用"); err != nil {
		t.Fatalf("展开下拉：%v", err)
	}
	if !tt.HasText("iTerm2") {
		t.Fatal("下拉应已打开")
	}
	tt.Key(0, ui.KeyEscape)
	if tt.HasText("iTerm2") {
		t.Errorf("第一次 Esc 应关下拉：%q", tt.Texts())
	}
	if !app.settingsOpen {
		t.Fatal("第一次 Esc 不应关窗口")
	}
	tt.Key(0, ui.KeyEscape)
	if app.settingsOpen {
		t.Errorf("第二次 Esc 应关窗口：%q", tt.Texts())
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
