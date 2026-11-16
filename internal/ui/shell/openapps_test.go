package shell

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/dock"
)

// appCandidates 返回固定的探测候选：两个终端与两个编辑器（供设置页测试注入）。
func appCandidates() (terms, editors []dock.AppChoice) {
	terms = []dock.AppChoice{
		{ID: "wezterm", Name: "WezTerm"},
		{ID: "iterm2", Name: "iTerm2"},
	}
	editors = []dock.AppChoice{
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
	app.appsCtl.Set(appCandidates())
	return app, ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
}

// TestSettingsOnboardIsAction 验证「首次引导」是独立按钮而不是可选中的分类。
func TestSettingsOnboardIsAction(t *testing.T) {
	_, tt := settingsApp(t)
	if _, ok := tt.Find("设置分类：首次引导"); ok {
		t.Fatal("首次引导不应作为设置分类出现")
	}
	if _, ok := tt.Find("打开首次引导"); !ok {
		t.Fatalf("左栏应有「打开首次引导」按钮：%q", tt.Texts())
	}
}

// TestSettingsSectionSwitch 验证设置窗口的左右两列：左侧分类列表切换右侧内容。
func TestSettingsSectionSwitch(t *testing.T) {
	app, tt := settingsApp(t)

	for _, label := range []string{"个人偏好", "外观", "快捷键", "资产归属", "密码库", "备份与导出", "关于 Portal"} {
		if _, ok := tt.Find("设置分类：" + label); !ok {
			t.Errorf("左侧应有分类 %q：%q", label, tt.Texts())
		}
	}
	// 默认落在第一个分类（个人偏好 · 默认应用），右侧只有它的内容。
	if app.formsCtl.SettingsSection != "prefs" {
		t.Errorf("默认分类应为 prefs，得到 %q", app.formsCtl.SettingsSection)
	}
	if !tt.HasText("默认应用") || tt.HasText("立即备份") {
		t.Errorf("默认应只显示个人偏好的内容：%q", tt.Texts())
	}

	// 切到备份与导出：右侧同时含导出与坚果云两个小节，默认应用的内容消失。
	openSettingsSection(t, tt, "备份与导出")
	if app.formsCtl.SettingsSection != "backup" {
		t.Fatalf("点击后应切到 backup，得到 %q", app.formsCtl.SettingsSection)
	}
	if !tt.HasText("导出到本地文件") || !tt.HasText("坚果云备份（WebDAV）") || !tt.HasText("立即备份") {
		t.Errorf("右侧应含导出与坚果云两个小节：%q", tt.Texts())
	}
	if tt.HasText("默认应用") {
		t.Errorf("切换后不应再显示个人偏好的内容：%q", tt.Texts())
	}

	// 切到关于 Portal：显示版本、统计与数据位置。
	openSettingsSection(t, tt, "关于 Portal")
	if !tt.HasText("数据位置") || !tt.HasText("当前管理") {
		t.Errorf("关于页应显示数据位置与统计：%q", tt.Texts())
	}
	if tt.HasText("立即备份") {
		t.Errorf("关于页不应显示备份控件：%q", tt.Texts())
	}

	// 切回个人偏好：内容恢复。
	openSettingsSection(t, tt, "个人偏好")
	if app.formsCtl.SettingsSection != "prefs" {
		t.Errorf("切回后应为 prefs，得到 %q", app.formsCtl.SettingsSection)
	}
	if !tt.HasText("默认应用") || tt.HasText("立即备份") {
		t.Errorf("切回应恢复个人偏好的内容：%q", tt.Texts())
	}
}

// TestSettingsCategoryLayout 验证分类分组与归属：左栏按「偏好」「数据」分组；
// 自动填充在「密码库」而不在「个人偏好」；关于页不再重复密码库的状态与路径。
func TestSettingsCategoryLayout(t *testing.T) {
	app, tt := settingsApp(t)

	for _, group := range []string{"偏好", "数据"} {
		if !tt.HasText(group) {
			t.Errorf("左栏应有分组 %q：%q", group, tt.Texts())
		}
	}
	prefs, okPrefs := tt.Find("设置分类：快捷键")
	data, okData := tt.Find("设置分类：资产归属")
	if !okPrefs || !okData || prefs.Y >= data.Y {
		t.Errorf("「快捷键」应排在「偏好」组、位于「数据」组之前：%+v %+v", prefs, data)
	}

	const autoFill = "允许「打开并登录」自动填充账号密码"
	if tt.HasText(autoFill) {
		t.Errorf("个人偏好不应再有自动填充开关：%q", tt.Texts())
	}
	openSettingsSection(t, tt, "密码库")
	tt.Scroll(settingsWindowWidth/2, settingsWindowHeight/2, 0, 500)
	if err := tt.Click(autoFill); err != nil {
		t.Fatalf("密码库应有自动填充开关：%v %q", err, tt.Texts())
	}
	if !app.store.Settings().AutoFillPassword {
		t.Error("在密码库里勾选后应开启自动填充")
	}

	openSettingsSection(t, tt, "关于 Portal")
	if tt.HasText("密码以密文保存") || tt.HasText("未创建，密码仍存系统钥匙串") {
		t.Errorf("关于页不应重复密码库状态：%q", tt.Texts())
	}
	for _, text := range tt.Texts() {
		if strings.HasSuffix(text, vaultFileName) {
			t.Errorf("关于页不应再列密码库路径：%q", text)
		}
	}
}

// TestSettingsTitleBarStrip 验证隐藏标题栏的设置窗口：顶部窗口条占位把内容下移；
// 窗口控件很宽时左栏加宽到能包住红绿灯；平台不上报高度时不占位。
func TestSettingsTitleBarStrip(t *testing.T) {
	_, tt := settingsApp(t)

	item, ok := tt.Find("设置分类：个人偏好")
	if !ok {
		t.Fatal("设置窗口应有分类列表")
	}
	baseY, baseCenter := item.Y, item.X+item.W/2

	// 上报标题栏高度：内容整体下移一个标题栏高度；控件较窄时不动栏宽。
	tt.SetTitleBar(ui.TitleBar{Height: 28, Left: 72})
	item, _ = tt.Find("设置分类：个人偏好")
	if got := item.Y - baseY; got != 28 {
		t.Errorf("窗口条应把内容下移 28，实际 %v", got)
	}
	if got := item.X + item.W/2; got != baseCenter {
		t.Errorf("窗口控件较窄时不应加宽左栏：中心 %v，期望 %v", got, baseCenter)
	}

	// 控件很宽时：左栏加宽到 Left+12，条目中心随之右移一半的加宽量。
	const wideLeft = 200
	tt.SetTitleBar(ui.TitleBar{Height: 28, Left: wideLeft})
	item, _ = tt.Find("设置分类：个人偏好")
	wantCenter := baseCenter + (wideLeft+12-settingsNavWidth)/2
	if got := item.X + item.W/2; got != wantCenter {
		t.Errorf("左栏应加宽到 %v：条目中心 %v，期望 %v", wideLeft+12, got, wantCenter)
	}

	// 高度清零：回到原位。
	tt.SetTitleBar(ui.TitleBar{})
	item, _ = tt.Find("设置分类：个人偏好")
	if item.Y != baseY || item.X+item.W/2 != baseCenter {
		t.Errorf("标题栏清零后内容应回到原位：%+v", item)
	}
}

// TestSettingsWindowContent 验证设置窗口的独立视图内容渲染。
// 图标栏的「设置」入口已随侧边栏精简移除，现在从 ⌘, 或命令面板打开。
func TestSettingsWindowContent(t *testing.T) {
	app, s := testApp(t, config{})
	app.appsCtl.Set(appCandidates())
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

	tt.Key(ui.Cmd, ui.KeyComma)
	if opened != 1 {
		t.Fatalf("⌘, 应打开设置窗口：调用 %d 次", opened)
	}
	if !app.settingsOpen {
		t.Fatal("打开后状态应置位")
	}
	if got := app.router.Path(); got != before {
		t.Errorf("设置是独立窗口、不应切换页面：%q → %q", before, got)
	}

	// 设置内容在独立窗口里：单独驱动设置视图断言（默认分类是个人偏好 · 默认应用）。
	st := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	for _, want := range []string{"个人偏好", "资产归属", "备份与导出", "关于 Portal", "默认应用", "终端", "编辑器", "自动（WezTerm）", "自动（VS Code）"} {
		if !st.HasText(want) {
			t.Errorf("设置窗口应显示 %q：%q", want, st.Texts())
		}
	}
}

// TestSettingsShortcut 验证 ⌘, 打开设置窗口。
func TestSettingsShortcut(t *testing.T) {
	app, _ := testApp(t, config{})
	app.appsCtl.Set(appCandidates())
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
