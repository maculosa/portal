package shell

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
)

func TestShortcutDescriptions(t *testing.T) {
	app, _ := testApp(t, config{})
	seen := make(map[string]bool)
	for _, group := range app.settingsShortcutGroups() {
		for _, row := range group.Rows {
			act, ok := shortcutActionOf(row.ID)
			if !ok {
				t.Fatalf("未知快捷键动作：%s", row.ID)
			}
			if strings.TrimSpace(act.description) == "" || act.description == act.label {
				t.Errorf("快捷键 %s 应有独立的功能描述", act.id)
			}
			if row.Description != act.description {
				t.Errorf("快捷键 %s 的描述未传入设置页：%q", act.id, row.Description)
			}
			seen[row.ID] = true
		}
	}
	for _, act := range shortcutActions() {
		if !seen[act.id] {
			t.Errorf("快捷键 %s 未出现在设置页", act.id)
		}
	}
}

// TestBindingCodec 验证键位编解码：持久化文本、界面显示与解析往返。
func TestBindingCodec(t *testing.T) {
	cmd := modifierLabel("⌘", "Ctrl+")
	alt := modifierLabel("⌥", "Alt+")
	ctrl := modifierLabel("⌃", "Ctrl+")
	shift := modifierLabel("⇧", "Shift+")

	// 非 macOS 上 ui.Cmd 与 ui.Ctrl 是同一个键，组合键的持久化文本只写 cmd。
	ctrlAltText, ctrlAltLabel := "alt+ctrl+1", alt+ctrl+"1"
	if ui.Cmd == ui.Ctrl {
		ctrlAltText, ctrlAltLabel = "cmd+alt+1", cmd+alt+"1"
	}

	cases := []struct {
		mods        ui.Modifiers
		key         ui.Key
		text, label string
	}{
		{ui.Cmd, ui.KeyN, "cmd+n", cmd + "N"},
		{ui.Cmd | ui.Shift, ui.KeyC, "cmd+shift+c", cmd + shift + "C"},
		{ui.Cmd, ui.KeyComma, "cmd+comma", cmd + ","},
		{ui.Cmd, ui.KeyBackspace, "cmd+backspace", cmd + "⌫"},
		{ui.Ctrl | ui.Alt, ui.Key1, ctrlAltText, ctrlAltLabel},
		{ui.Cmd | ui.Shift, ui.KeyF12, "cmd+shift+f12", cmd + shift + "F12"},
	}
	for _, c := range cases {
		if got := formatBinding(c.mods, c.key); got != c.text {
			t.Errorf("formatBinding(%v, %v) = %q，期望 %q", c.mods, c.key, got, c.text)
		}
		if got := bindingLabel(c.mods, c.key); got != c.label {
			t.Errorf("bindingLabel(%v, %v) = %q，期望 %q", c.mods, c.key, got, c.label)
		}
		mods, key, ok := parseBinding(c.text)
		if !ok || mods != c.mods || key != c.key {
			t.Errorf("parseBinding(%q) = %v, %v, %v；期望 %v, %v, true", c.text, mods, key, ok, c.mods, c.key)
		}
	}
}

// TestParseBindingRejects 验证非法持久化文本被拒（调用方回落到默认键位）。
func TestParseBindingRejects(t *testing.T) {
	for _, s := range []string{
		"",              // 空
		"n",             // 没有修饰键
		"cmd",           // 没有主键
		"cmd+n+x",       // 主键位置不是键表里的键
		"cmd+cmd+n",     // 同一个修饰键写了两遍
		"cmd+unknown+n", // 未知名当修饰键
		"hyper+n",       // 未知名当修饰键
	} {
		if mods, key, ok := parseBinding(s); ok {
			t.Errorf("parseBinding(%q) 应失败，却得到 %v, %v", s, mods, key)
		}
	}
}

// TestRecordShortcutRules 验证录制的校验规则：合法写入、非法被拒（保持录制）、
// 与默认一致视为恢复默认、同组冲突、跨组不冲突。
func TestRecordShortcutRules(t *testing.T) {
	app, _ := testApp(t, config{})

	// 合法：新建任务 → ⌘⇧N
	if why := app.recordShortcut(actTaskNew, ui.Cmd|ui.Shift, ui.KeyN); why != "" {
		t.Fatalf("合法键位不应被拒：%s", why)
	}
	if got := app.store.ShortcutOf(actTaskNew); got != "cmd+shift+n" {
		t.Errorf("应写入 cmd+shift+n，得到 %q", got)
	}
	if mods, key, _ := app.binding(actTaskNew); mods != ui.Cmd|ui.Shift || key != ui.KeyN {
		t.Errorf("生效键位应立刻更新：%v %v", mods, key)
	}

	// 与默认一致 → 清掉自定义项（恢复默认）
	if why := app.recordShortcut(actTaskNew, ui.Cmd, ui.KeyN); why != "" {
		t.Fatalf("录回默认键不应被拒：%s", why)
	}
	if got := app.store.ShortcutOf(actTaskNew); got != "" {
		t.Errorf("录回默认键应清除自定义项，得到 %q", got)
	}

	// 同组冲突：编辑任务 录成 ⌘R（运行 / 停止任务 已是 ⌘R）
	if why := app.recordShortcut(actTaskEdit, ui.Cmd, ui.KeyR); why != "与「运行 / 停止任务」冲突" {
		t.Errorf("同组冲突应被拒并给出动作名，得到 %q", why)
	}
	if got := app.store.ShortcutOf(actTaskEdit); got != "" {
		t.Errorf("冲突时不应落盘，得到 %q", got)
	}

	// 跨组不冲突：Git 页的刷新也是 ⌘R，允许与任务页并存
	if why := app.recordShortcut(actGitRefresh, ui.Cmd|ui.Alt, ui.KeyR); why != "" {
		t.Errorf("跨组同键不应被拒：%s", why)
	}

	// 合法但有问题的组合
	if why := app.recordShortcut(actTaskEdit, ui.Shift, ui.KeyA); why != "请用 "+modifierNamesHint()+" 加一个键" {
		t.Errorf("只有 ⇧ 应被拒，得到 %q", why)
	}
	if why := app.recordShortcut(actTaskEdit, 0, ui.KeyA); why == "" {
		t.Error("没有修饰键应被拒")
	}
	if why := app.recordShortcut(actTaskEdit, ui.Cmd, ui.KeyUnknown); why != "这个键不能作为快捷键" {
		t.Errorf("键表外的键应被拒，得到 %q", why)
	}
	if why := app.recordShortcut(actTaskEdit, ui.Cmd, ui.KeyQ); why != "与系统快捷键冲突：「退出应用」" {
		t.Errorf("系统保留键应被拒，得到 %q", why)
	}
}

// TestCustomShortcutApplies 验证自定义后旧键失效、新键生效，提示文案跟着变，
// 且录制期间所有快捷键被抑制。
func TestCustomShortcutApplies(t *testing.T) {
	app, s := testApp(t, config{})
	app.AddProject(mkProject(t, "keymap-proj"))
	pid := s.Projects()[0].ID
	app.router.Push(projectRoute(pid, tabNames[0]))
	tt := ui.NewTester(app.View, 1100, 720)

	// 默认：⌘2 切到任务页
	tt.Key(ui.Cmd, ui.Key2)
	if got := app.currentTab(); got != tabNames[1] {
		t.Fatalf("默认 ⌘2 应切到任务页，得到 %q", got)
	}

	// 改键：切到任务页 → ⌘⇧2
	if why := app.recordShortcut(actNavTab2, ui.Cmd|ui.Shift, ui.Key2); why != "" {
		t.Fatalf("改键被拒：%s", why)
	}
	tt.Frame()
	// 旧键失效
	before := app.router.Path()
	tt.Key(ui.Cmd, ui.Key2)
	if app.router.Path() != before {
		t.Errorf("旧键应失效：%q → %q", before, app.router.Path())
	}
	// 新键生效（先回到概览页再按）
	app.router.Push(projectRoute(pid, tabNames[0]))
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.Key2)
	if got := app.currentTab(); got != tabNames[1] {
		t.Errorf("新键应切到任务页，得到 %q", got)
	}

	// 录制期间：连默认键也不触发
	app.shortcutCtl.StartRecord(actNavTab3)
	app.router.Push(projectRoute(pid, tabNames[0]))
	tt.Frame()
	tt.Key(ui.Cmd, ui.Key3)
	if got := app.currentTab(); got != tabNames[0] {
		t.Errorf("录制期间不应切换页签，得到 %q", got)
	}
	app.shortcutCtl.StopRecord()
}

func TestShortcutDescriptionLayout(t *testing.T) {
	for _, width := range []int{settingsstate.MinWindowWidth, settingsWindowWidth} {
		app, _ := testApp(t, config{})
		tt := ui.NewTester(app.settingsView, width, settingsWindowHeight)
		openSettingsSection(t, tt, "快捷键")
		var previousBottom float32
		for _, id := range []string{actAppSettings, actAppAccounts, actAppPalette} {
			act, _ := shortcutActionOf(id)
			label, labelOK := tt.Find(act.label)
			desc, descOK := tt.Find(act.description)
			keys, keysOK := tt.Find("快捷键：" + act.label)
			if !labelOK || !descOK || !keysOK {
				t.Fatalf("宽度 %d 下应显示 %s 的名称、描述和键位", width, id)
			}
			if desc.Y < label.Y+label.H || desc.W <= 0 || desc.H <= 0 {
				t.Errorf("宽度 %d 下描述应位于名称下方：%+v %+v", width, label, desc)
			}
			if desc.X+desc.W > keys.X || keys.X+keys.W > float32(width) {
				t.Errorf("宽度 %d 下描述不应与键位重叠或超出窗口：%+v %+v", width, desc, keys)
			}
			if keys.W+2 != 128 {
				t.Errorf("宽度 %d 下键位按钮组应为 128（含边框），实际 %.2f", width, keys.W+2)
			}
			if previousBottom > 0 && label.Y-previousBottom < design.SpaceLG-0.1 {
				t.Errorf("宽度 %d 下快捷键条目之间应留出至少 %.0f 的间距，实际 %.2f", width, design.SpaceLG, label.Y-previousBottom)
			}
			previousBottom = desc.Y + desc.H
		}
	}
}

func TestShortcutButtonTooltip(t *testing.T) {
	app, _ := testApp(t, config{})
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	openSettingsSection(t, tt, "快捷键")
	button, ok := tt.Find("快捷键：打开设置")
	if !ok {
		t.Fatal("应显示打开设置的键位按钮")
	}
	tt.Move(button.X+button.W/2, button.Y+button.H/2)
	tt.Advance(time.Second)
	if !tt.HasText("点击修改快捷键") || !tt.HasText("当前键位："+bindingLabel(ui.Cmd, ui.KeyComma)) {
		t.Errorf("悬停应显示修改提示和完整键位：%q", tt.Texts())
	}

	mods := ui.Cmd | ui.Ctrl | ui.Alt | ui.Shift
	if why := app.recordShortcut(actAppSettings, mods, ui.KeyF12); why != "" {
		t.Fatalf("修改键位：%s", why)
	}
	tt.Frame()
	if !tt.HasText("当前键位：" + bindingLabel(mods, ui.KeyF12)) {
		t.Errorf("自定义后悬停提示应显示完整的新键位：%q", tt.Texts())
	}

	if err := tt.Click("快捷键：打开设置"); err != nil {
		t.Fatalf("开始录制：%v", err)
	}
	tt.Frame()
	tt.Move(0, 0)
	tt.Advance(time.Second)
	button, ok = tt.Find("正在录制打开设置的快捷键，Esc 取消")
	if !ok {
		t.Fatal("应显示录制中的键位按钮")
	}
	tt.Move(button.X+button.W/2, button.Y+button.H/2)
	tt.Advance(time.Second)
	if !tt.HasText("正在录制快捷键，按 Esc 取消") || tt.HasText("点击修改快捷键") {
		t.Errorf("录制时悬停提示应改为取消说明：%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if app.shortcutCtl.Recording() != "" {
		t.Error("Esc 应取消录制")
	}
}

// 全部动作及描述展开后需足够高的视口，才能点击底部的恢复默认按钮。
const shortcutTestViewport = 3600

// TestShortcutSectionUI 验证设置页「快捷键」分类：列出全部动作与当前键位，
// 录制 / 取消 / 冲突提示 / 重置 / 全部恢复默认。
func TestShortcutSectionUI(t *testing.T) {
	app, _ := testApp(t, config{})
	app.appsCtl.Set(appCandidates())
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, shortcutTestViewport)
	openSettingsSection(t, tt, "快捷键")

	// 分组与键位都在（抽样）。
	for _, want := range []string{
		groupGlobal, groupNav, groupProject, groupTask, groupGit, groupDoc, groupServer, groupAccount,
		bindingLabel(ui.Cmd, ui.KeyComma), bindingLabel(ui.Cmd|ui.Shift, ui.KeyA),
		bindingLabel(ui.Cmd, ui.Key1), bindingLabel(ui.Cmd|ui.Shift, ui.KeyC),
		bindingLabel(ui.Cmd, ui.KeyBackspace), bindingLabel(ui.Cmd, ui.KeyN),
		bindingLabel(ui.Cmd, ui.KeyR), bindingLabel(ui.Cmd, ui.KeyD),
		bindingLabel(ui.Cmd, ui.KeyS),
	} {
		if !tt.HasText(want) {
			t.Errorf("快捷键分类应显示 %q：%q", want, tt.Texts())
		}
	}
	for _, act := range shortcutActions() {
		if !tt.HasText(act.label) || !tt.HasText(act.description) {
			t.Errorf("快捷键 %s 应显示动作名称和描述：%q", act.id, tt.Texts())
		}
	}
	// 默认没有自定义项：没有重置按钮与「全部恢复默认」
	if tt.HasText("全部恢复默认") {
		t.Errorf("默认不应显示「全部恢复默认」：%q", tt.Texts())
	}

	// 进入录制：按钮文案变化
	if err := tt.Click("快捷键：新建任务"); err != nil {
		t.Fatalf("点键位按钮：%v", err)
	}
	tt.Frame()
	if app.shortcutCtl.Recording() != actTaskNew {
		t.Fatalf("应进入录制态，得到 %q", app.shortcutCtl.Recording())
	}
	if !tt.HasText("键入新快捷键") || !tt.HasText("取消快捷键录制") || !tt.HasText("按下新组合键，Esc 取消") {
		t.Errorf("录制中应显示输入提示与取消按钮：%q", tt.Texts())
	}
	act, _ := shortcutActionOf(actTaskNew)
	if !tt.HasText(act.description) {
		t.Error("录制期间应保留快捷键描述")
	}

	// Esc 取消录制：不落盘
	tt.Key(0, ui.KeyEscape)
	if app.shortcutCtl.Recording() != "" {
		t.Errorf("Esc 应结束录制，得到 %q", app.shortcutCtl.Recording())
	}
	if got := app.store.ShortcutOf(actTaskNew); got != "" {
		t.Errorf("取消不应落盘，得到 %q", got)
	}
	if !tt.HasText("已取消录制") {
		t.Errorf("应有取消提示：%q", tt.Texts())
	}

	// 重新录制为 ⌘⇧N：落盘 + 行上键位更新 + 重置按钮出现
	if err := tt.Click("快捷键：新建任务"); err != nil {
		t.Fatalf("再次点键位按钮：%v", err)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyN)
	if app.shortcutCtl.Recording() != "" {
		t.Fatalf("合法键应结束录制，得到 %q", app.shortcutCtl.Recording())
	}
	if got := app.store.ShortcutOf(actTaskNew); got != "cmd+shift+n" {
		t.Errorf("应落盘 cmd+shift+n，得到 %q", got)
	}
	tt.Frame()
	if !tt.HasText(bindingLabel(ui.Cmd|ui.Shift, ui.KeyN)) || !tt.HasText("已改为") {
		t.Errorf("应显示新键位与提示：%q", tt.Texts())
	}
	if !tt.HasText("全部恢复默认") {
		t.Errorf("有自定义项时应出现「全部恢复默认」：%q", tt.Texts())
	}

	// 冲突：把「编辑任务」录成 ⌘R（与「运行 / 停止任务」同组同键）
	if err := tt.Click("快捷键：编辑任务"); err != nil {
		t.Fatalf("点编辑任务的键位按钮：%v", err)
	}
	tt.Key(ui.Cmd, ui.KeyR)
	if app.shortcutCtl.Recording() != actTaskEdit {
		t.Errorf("冲突时应保持录制，得到 %q", app.shortcutCtl.Recording())
	}
	if !tt.HasText("与「运行 / 停止任务」冲突") {
		t.Errorf("应提示冲突：%q", tt.Texts())
	}
	if got := app.store.ShortcutOf(actTaskEdit); got != "" {
		t.Errorf("冲突不应落盘，得到 %q", got)
	}
	tt.Key(0, ui.KeyEscape)

	// 单个重置
	if err := tt.Click("重置新建任务的快捷键"); err != nil {
		t.Fatalf("点重置：%v", err)
	}
	if got := app.store.ShortcutOf(actTaskNew); got != "" {
		t.Errorf("重置后应恢复默认，得到 %q", got)
	}
	if !tt.HasText("已恢复默认：" + bindingLabel(ui.Cmd, ui.KeyN)) {
		t.Errorf("重置应给出提示：%q", tt.Texts())
	}

	// 全部恢复默认
	if why := app.recordShortcut(actTaskEdit, ui.Cmd|ui.Alt, ui.KeyE); why != "" {
		t.Fatalf("改键被拒：%s", why)
	}
	tt.Frame()
	if err := tt.Click("全部恢复默认"); err != nil {
		t.Fatalf("点全部恢复默认：%v", err)
	}
	if app.hasCustomShortcuts() {
		t.Errorf("全部恢复默认后不应还有自定义项")
	}
	if got := app.store.ShortcutOf(actTaskEdit); got != "" {
		t.Errorf("全部恢复默认后应清空，得到 %q", got)
	}
}
