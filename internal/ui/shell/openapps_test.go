package shell

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/dock"
	settingspage "cc.banmao.portal/portal/internal/ui/pages/settings"
)

// fakeAppPicker 返回预设路径，避免测试弹出真实系统选择对话框。
type fakeAppPicker struct {
	path  string
	err   error
	calls int
	kind  dock.AppKind
}

func (f *fakeAppPicker) PickApp(kind dock.AppKind) (string, error) {
	f.calls++
	f.kind = kind
	return f.path, f.err
}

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

	for _, label := range []string{"通用", "外观", "快捷键", "资产归属", "密码库", "备份与导出", "关于 Portal"} {
		if _, ok := tt.Find("设置分类：" + label); !ok {
			t.Errorf("左侧应有分类 %q：%q", label, tt.Texts())
		}
	}
	// 默认落在第一个分类（通用 · 默认应用），右侧只有它的内容。
	if app.formsCtl.SettingsSection != "prefs" {
		t.Errorf("默认分类应为 prefs，得到 %q", app.formsCtl.SettingsSection)
	}
	if !tt.HasText("默认应用") || tt.HasText("立即备份") {
		t.Errorf("默认应只显示通用的内容：%q", tt.Texts())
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
		t.Errorf("切换后不应再显示通用的内容：%q", tt.Texts())
	}

	// 切到关于 Portal：显示版本、统计与数据位置。
	openSettingsSection(t, tt, "关于 Portal")
	if !tt.HasText("数据位置") || !tt.HasText("当前管理") {
		t.Errorf("关于页应显示数据位置与统计：%q", tt.Texts())
	}
	if tt.HasText("立即备份") {
		t.Errorf("关于页不应显示备份控件：%q", tt.Texts())
	}

	// 切回通用：内容恢复。
	openSettingsSection(t, tt, "通用")
	if app.formsCtl.SettingsSection != "prefs" {
		t.Errorf("切回后应为 prefs，得到 %q", app.formsCtl.SettingsSection)
	}
	if !tt.HasText("默认应用") || tt.HasText("立即备份") {
		t.Errorf("切回应恢复通用的内容：%q", tt.Texts())
	}
}

// TestSettingsCategoryLayout 验证分类分组与归属：左栏按「偏好」「数据」分组；
// 自动填充在「密码库」而不在「通用」；关于页不再重复密码库的状态与路径。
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
		t.Errorf("通用不应再有自动填充开关：%q", tt.Texts())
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

	item, ok := tt.Find("设置分类：通用")
	if !ok {
		t.Fatal("设置窗口应有分类列表")
	}
	baseY, baseCenter := item.Y, item.X+item.W/2

	// 上报标题栏高度：内容整体下移一个标题栏高度；控件较窄时不动栏宽。
	tt.SetTitleBar(ui.TitleBar{Height: 28, Left: 72})
	item, _ = tt.Find("设置分类：通用")
	if got := item.Y - baseY; got != 28 {
		t.Errorf("窗口条应把内容下移 28，实际 %v", got)
	}
	if got := item.X + item.W/2; got != baseCenter {
		t.Errorf("窗口控件较窄时不应加宽左栏：中心 %v，期望 %v", got, baseCenter)
	}

	// 控件很宽时：左栏加宽到 Left+12，条目中心随之右移一半的加宽量。
	const wideLeft = 200
	tt.SetTitleBar(ui.TitleBar{Height: 28, Left: wideLeft})
	item, _ = tt.Find("设置分类：通用")
	wantCenter := baseCenter + (wideLeft+12-settingsNavWidth)/2
	if got := item.X + item.W/2; got != wantCenter {
		t.Errorf("左栏应加宽到 %v：条目中心 %v，期望 %v", wideLeft+12, got, wantCenter)
	}

	// 高度清零：回到原位。
	tt.SetTitleBar(ui.TitleBar{})
	item, _ = tt.Find("设置分类：通用")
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

	// 设置内容在独立窗口里：单独驱动设置视图断言（默认分类是通用 · 默认应用）。
	st := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	for _, want := range []string{"通用", "资产归属", "备份与导出", "关于 Portal", "默认应用", "终端", "编辑器", "自动（WezTerm）", "自动（VS Code）"} {
		if !st.HasText(want) {
			t.Errorf("设置窗口应显示 %q：%q", want, st.Texts())
		}
	}
}

// TestSettingsAppCardsLayout 验证「通用 · 默认应用」的两张设置卡随窗口宽度重排：
// 窄窗（< 1000）上下堆叠且两卡等宽，宽窗（≥ 1000）左右并排、顶对齐、等宽；
// 单卡有宽度上限，窗口继续变宽时卡片不再被拉长（下拉保持最易扫读的宽度）。
func TestSettingsAppCardsLayout(t *testing.T) {
	app, _ := testApp(t, config{})
	app.appsCtl.Set(appCandidates())

	// selects 在指定窗口宽度下渲染设置视图，返回终端与编辑器两个下拉的位置。
	selects := func(width int) (term, editor ui.Rect) {
		t.Helper()
		tt := ui.NewTester(app.settingsView, width, settingsWindowHeight)
		var ok bool
		if term, ok = tt.Find("终端应用"); !ok {
			t.Fatalf("窗口宽 %d 应显示终端下拉：%q", width, tt.Texts())
		}
		if editor, ok = tt.Find("编辑器应用"); !ok {
			t.Fatalf("窗口宽 %d 应显示编辑器下拉：%q", width, tt.Texts())
		}
		return term, editor
	}

	// 默认窄窗（780）：上下堆叠，编辑器卡在终端卡下方，两卡等宽。
	narrowTerm, narrowEditor := selects(settingsWindowWidth)
	if narrowEditor.Y <= narrowTerm.Y+narrowTerm.H {
		t.Errorf("窄窗应上下堆叠：终端 %+v，编辑器 %+v", narrowTerm, narrowEditor)
	}
	if d := narrowTerm.W - narrowEditor.W; d > 1 || d < -1 {
		t.Errorf("窄窗两卡应等宽：终端 %v，编辑器 %v", narrowTerm.W, narrowEditor.W)
	}

	// 阈值 1000：并排且顶对齐，编辑器在终端右侧。
	wideTerm, wideEditor := selects(1000)
	if d := wideTerm.Y - wideEditor.Y; d > 1 || d < -1 {
		t.Errorf("宽窗两卡应顶对齐：终端 %v，编辑器 %v", wideTerm.Y, wideEditor.Y)
	}
	if wideEditor.X <= wideTerm.X+wideTerm.W {
		t.Errorf("宽窗两卡应左右并排：终端 %+v，编辑器 %+v", wideTerm, wideEditor)
	}
	if d := wideTerm.W - wideEditor.W; d > 1 || d < -1 {
		t.Errorf("宽窗两卡应等宽：终端 %v，编辑器 %v", wideTerm.W, wideEditor.W)
	}

	// 更宽的窗口（1120 → 1600）：单卡宽度封顶，下拉不再随窗口变长。
	cappedTerm, _ := selects(1120)
	ultraTerm, _ := selects(1600)
	if d := ultraTerm.W - cappedTerm.W; d > 1 || d < -1 {
		t.Errorf("单卡宽度应有上限：1120 宽 %v，1600 宽 %v", cappedTerm.W, ultraTerm.W)
	}
	if ultraTerm.W <= wideTerm.W {
		t.Errorf("窗格变宽时卡片应先随内容区变宽再封顶：1000 宽 %v，1600 宽 %v",
			wideTerm.W, ultraTerm.W)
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

func TestSettingsPinsAutomaticChoice(t *testing.T) {
	app, tt := settingsApp(t)

	if err := tt.Click("终端应用"); err != nil {
		t.Fatalf("展开终端选择器：%v", err)
	}
	// 显式选择不能继续跟随自动优先级。
	if err := tt.Click("WezTerm"); err != nil {
		t.Fatalf("选择 WezTerm：%v", err)
	}
	if got := app.store.Settings().Terminal; got != "wezterm" {
		t.Errorf("应固定默认应用，得到 %q", got)
	}
	if !tt.HasText("终端已切换：WezTerm") {
		t.Errorf("应有切换提示：%q", tt.Texts())
	}
}

func TestCustomAppLifecycle(t *testing.T) {
	for _, kind := range []settingspage.AppKind{settingspage.AppTerminal, settingspage.AppEditor} {
		t.Run(string(kind), func(t *testing.T) {
			dir := t.TempDir()
			path, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			picker := &fakeAppPicker{path: path}
			app, _ := testAppDir(t, dir, config{appPicker: picker})
			app.appsCtl.Set(appCandidates())
			app.SettingsAddApp(kind)
			if picker.calls != 1 || picker.kind != settingsAppKind(kind) {
				t.Fatalf("应打开对应类别的应用选择器：%+v", picker)
			}
			appKind := settingsAppKind(kind)
			items := app.appsCtl.List(app.store.Settings(), appKind)
			if len(items) != 3 || items[2].Custom == nil {
				t.Fatalf("自定义项未加入列表：%+v", items)
			}
			id := items[2].ID
			app.SettingsDefaultApp(kind, id)
			chooser := appChooser{settings: app.store.Settings, apps: app.appsCtl}
			current := chooser.Terminal
			if kind == settingspage.AppEditor {
				current = chooser.Editor
			}
			if current().ID != id {
				t.Fatal("选择器未实时使用自定义应用")
			}
			again, _ := testAppDir(t, dir, config{})
			again.appsCtl.Set(appCandidates())
			if got := again.appsCtl.Current(again.store.Settings(), appKind); got.ID != id || got.Custom.Path != path {
				t.Fatalf("重启丢失默认项或路径：%+v", got)
			}
			app.SettingsRemoveApp(kind, id)
			if app.appSettingID(appKind) != "" || current().ID == id {
				t.Fatal("移除默认项后未恢复自动选择")
			}
			again, _ = testAppDir(t, dir, config{})
			again.appsCtl.Set(appCandidates())
			if again.appSettingID(appKind) != "" || len(again.appsCtl.List(again.store.Settings(), appKind)) != 2 {
				t.Fatal("移除与自动选择未落盘")
			}
		})
	}
}

func TestSettingsManageDetectedApps(t *testing.T) {
	app, tt := settingsApp(t)
	if err := tt.Click("管理终端"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("设为默认 WezTerm"); err != nil {
		t.Fatal(err)
	}
	if app.store.Settings().Terminal != "wezterm" {
		t.Fatal("管理列表未固定默认应用")
	}
	if err := tt.Click("移除应用 WezTerm"); err != nil {
		t.Fatal(err)
	}
	if app.store.Settings().Terminal != "" || app.appsCtl.Current(app.store.Settings(), dock.AppTerminal).ID != "iterm2" {
		t.Fatal("默认项删除后应自动使用下一候选")
	}
	if err := tt.Click("恢复自动识别列表"); err != nil {
		t.Fatal(err)
	}
	if len(app.appsCtl.List(app.store.Settings(), dock.AppTerminal)) != 2 {
		t.Fatal("没有恢复自动识别列表")
	}
	if err := tt.Click("收起应用管理"); err != nil {
		t.Fatal(err)
	}
	if app.formsCtl.AppManager != "" || tt.HasText("选择本机应用") {
		t.Fatal("应用管理没有收起")
	}
}

func TestSettingsAddAppThroughPicker(t *testing.T) {
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	picker := &fakeAppPicker{path: path}
	app, _ := testApp(t, config{appPicker: picker})
	app.appsCtl.Set(appCandidates())
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	if err := tt.Click("管理编辑器"); err != nil {
		t.Fatal(err)
	}
	// 不应再有手动名称 / 路径 / JSON 参数输入框。
	for _, label := range []string{"自定义应用名称", "自定义应用路径", "自定义应用打开参数", "自定义应用 SSH 参数"} {
		if _, ok := tt.Find(label); ok {
			t.Fatalf("不应再显示手动配置输入框 %q：%q", label, tt.Texts())
		}
	}
	tt.Scroll(settingsWindowWidth-100, settingsWindowHeight/2, 0, 400)
	if err := tt.Click("添加编辑器"); err != nil {
		t.Fatal(err)
	}
	if picker.calls != 1 || picker.kind != dock.AppEditor {
		t.Fatalf("点击添加应打开编辑器选择器：%+v", picker)
	}
	if got := app.store.Settings().CustomEditors; len(got) != 1 || got[0].Path != path {
		t.Fatalf("选择器未保存应用：%+v", got)
	}
	if app.formsCtl.AppPicking != "" {
		t.Fatal("选择完成后应清除等待状态")
	}
}

func TestSettingsAddAppCancelAndError(t *testing.T) {
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		picker fakeAppPicker
		want   int
	}{
		{"取消", fakeAppPicker{path: ""}, 0},
		{"对话框失败", fakeAppPicker{err: errors.New("dialog failed")}, 0},
		{"无效路径", fakeAppPicker{path: "/missing/app"}, 0},
		{"有效选择", fakeAppPicker{path: path}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			picker := tc.picker
			app, _ := testApp(t, config{appPicker: &picker})
			app.appsCtl.Set(appCandidates())
			app.SettingsAddApp(settingspage.AppTerminal)
			if got := len(app.store.Settings().CustomTerminals); got != tc.want {
				t.Fatalf("自定义终端数量应为 %d，得到 %d", tc.want, got)
			}
			if app.formsCtl.AppPicking != "" {
				t.Fatal("结束后应清除等待状态")
			}
		})
	}
}

func TestSettingsAddAppRestoresHiddenDetected(t *testing.T) {
	app, _ := testApp(t, config{})
	app.appsCtl.Set(appCandidates())
	// 先隐藏自动检测的 WezTerm。
	app.SettingsRemoveApp(settingspage.AppTerminal, "wezterm")
	if len(app.appsCtl.List(app.store.Settings(), dock.AppTerminal)) != 1 {
		t.Fatal("前置条件：WezTerm 应已被隐藏")
	}
	// 通过选择器再次选中同名应用：应恢复而不是新增重复项。
	// 用真实 WezTerm 路径不可控，这里直接验证 addPickedApp 的恢复分支。
	app.addPickedApp(dock.AppTerminal, domain.ExternalApp{Name: "WezTerm", Path: "/Applications/WezTerm.app"})
	items := app.appsCtl.List(app.store.Settings(), dock.AppTerminal)
	if len(items) != 2 {
		t.Fatalf("应恢复隐藏项而不是新增：%+v", items)
	}
	for _, item := range items {
		if item.Custom != nil {
			t.Fatalf("恢复的应是自动检测项而非自定义项：%+v", item)
		}
	}
	if len(app.store.Settings().HiddenTerminals) != 0 {
		t.Fatal("隐藏列表应已清空对应项")
	}
}

func TestDetectedAppRemovalPersists(t *testing.T) {
	dir := t.TempDir()
	app, _ := testAppDir(t, dir, config{})
	app.appsCtl.Set(appCandidates())
	app.SettingsRemoveApp(settingspage.AppTerminal, "wezterm")
	app.SettingsRemoveApp(settingspage.AppEditor, "vscode")
	again, _ := testAppDir(t, dir, config{})
	again.appsCtl.Set(appCandidates())
	if got := again.appsCtl.Current(again.store.Settings(), dock.AppTerminal); got.ID != "iterm2" {
		t.Fatalf("移除的终端重启后再次出现：%+v", got)
	}
	if got := again.appsCtl.Current(again.store.Settings(), dock.AppEditor); got.ID != "cursor" {
		t.Fatalf("移除的编辑器重启后再次出现：%+v", got)
	}
}

func TestSettingsLinkTogglesIndependent(t *testing.T) {
	app, tt := settingsApp(t)
	tt.Scroll(settingsWindowWidth-100, settingsWindowHeight/2, 0, 600)
	if err := tt.Click("账号链接在应用内打开"); err != nil {
		t.Fatal(err)
	}
	if !app.store.Settings().LinksInBrowser || app.store.Settings().PanelLinksInBrowser {
		t.Fatal("账号开关影响了面板开关")
	}
	if err := tt.Click("服务器面板链接在应用内打开"); err != nil {
		t.Fatal(err)
	}
	if !app.store.Settings().LinksInBrowser || !app.store.Settings().PanelLinksInBrowser {
		t.Fatal("面板开关未独立更新")
	}
	if err := tt.Click("账号链接在应用内打开"); err != nil {
		t.Fatal(err)
	}
	if app.store.Settings().LinksInBrowser || !app.store.Settings().PanelLinksInBrowser {
		t.Fatal("恢复账号开关影响了面板开关")
	}
}

func TestAccountAndPanelRoutingIndependent(t *testing.T) {
	for _, accountExternal := range []bool{false, true} {
		for _, panelExternal := range []bool{false, true} {
			opener := &fakeOpener{}
			app, store := testApp(t, config{opener: opener})
			account := store.AddAccount(domain.Account{Name: "测试", URL: "account.example.com"})
			store.SetLinksInBrowser(accountExternal)
			store.SetPanelLinksInBrowser(panelExternal)
			app.OpenAccountURL(account.ID)
			if (len(opener.calls) == 1) != accountExternal {
				t.Fatal("账号没有遵守独立开关")
			}
			opener.calls = nil
			app.OpenPanel("server", "panel", "测试面板", "panel.example.com")
			if (len(opener.calls) == 1) != panelExternal {
				t.Fatal("面板没有遵守独立开关")
			}
		}
	}
}
