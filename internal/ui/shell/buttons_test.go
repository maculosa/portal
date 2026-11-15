package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestActionIconCoverage 验证动作图标表与快捷键注册表一一对应：
// 每个可自定义动作都有图标，也没有登记了却用不到的多余条目。
func TestActionIconCoverage(t *testing.T) {
	acts := shortcutActions()
	registered := make(map[string]bool, len(acts))
	for _, act := range acts {
		registered[act.id] = true
		if actionIcons[act.id] == nil {
			t.Errorf("动作 %q（%s）缺少图标", act.id, act.label)
		}
	}
	for id := range actionIcons {
		if !registered[id] {
			t.Errorf("图标表登记了未定义的动作 %q", id)
		}
	}
}

// TestButtonTip 验证气泡文案：含义 + 当前快捷键，未知动作或自定义键位时相应变化。
func TestButtonTip(t *testing.T) {
	app, _ := testApp(t, config{})

	if got, want := app.buttonTip(actTaskRun, "运行任务"), "运行任务 · "+bindingLabel(ui.Cmd, ui.KeyR); got != want {
		t.Errorf("默认键位气泡应为 %q，得到 %q", want, got)
	}
	// 没有动作的按钮只显示含义
	if got, want := app.buttonTip("", "复制路径"), "复制路径"; got != want {
		t.Errorf("无动作气泡应为 %q，得到 %q", want, got)
	}
	// 未知动作拿不到键位，只显示含义
	if got, want := app.buttonTip("act.notExist", "未知动作"), "未知动作"; got != want {
		t.Errorf("未知动作气泡应为 %q，得到 %q", want, got)
	}
	// 含义留空时退回动作注册表里的名称
	if got, want := app.buttonTip(actTaskRun, ""), "运行 / 停止任务 · "+bindingLabel(ui.Cmd, ui.KeyR); got != want {
		t.Errorf("空含义气泡应为 %q，得到 %q", want, got)
	}

	// 自定义键位后气泡随之变化
	app.store.SetShortcut(actTaskRun, "cmd+shift+r")
	app.shortcutCtl.Invalidate()
	if got, want := app.buttonTip(actTaskRun, "运行任务"), "运行任务 · "+bindingLabel(ui.Cmd|ui.Shift, ui.KeyR); got != want {
		t.Errorf("自定义键位气泡应为 %q，得到 %q", want, got)
	}
}

// TestIconButtonKeepsLabel 验证纯图标按钮的无障碍名保持纯动作名：
// 按钮上只画图标，测试与读屏仍能按「清空」定位，气泡另载含义与快捷键。
func TestIconButtonKeepsLabel(t *testing.T) {
	app, pid := tasksTestApp(t, &fakeRunner{})
	addTask(t, app, pid, "构建", "make build")
	tt := taskView(t, app, pid)

	for _, label := range []string{"运行", "清空"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("纯图标按钮应仍可按 %q 定位：%q", label, tt.Texts())
		}
	}
	// 图标按钮不显示文字，快捷键只在气泡里
	if tt.HasText("清空 " + bindingLabel(ui.Cmd|ui.Shift, ui.KeyK)) {
		t.Errorf("工具栏按钮不应把快捷键写在界面上：%q", tt.Texts())
	}
}

// TestIconOnlyButtonSpacing 验证纯图标按钮之间只隔父行的一个间距（10 DIP）：
// 旧实现把按钮包进一个与其并列的空容器，空容器也占一个间距位，间距被撑成两倍。
func TestIconOnlyButtonSpacing(t *testing.T) {
	app, pid := tasksTestApp(t, &fakeRunner{})
	addTask(t, app, pid, "构建", "make build")
	tt := taskView(t, app, pid)

	prev, ok := tt.Find("清空")
	if !ok {
		t.Fatalf("工具栏应显示清空按钮：%q", tt.Texts())
	}
	next, ok := tt.Find("历史")
	if !ok {
		t.Fatalf("工具栏应显示历史按钮：%q", tt.Texts())
	}
	if gap := next.X - (prev.X + prev.W); gap > 12 {
		t.Errorf("相邻图标按钮的间距应为父行的 10 DIP，得到 %.0f", gap)
	}
}

// TestButtonFocusesFormInput 验证点开表单类按钮后焦点自动落到第一个输入框，
// 用户可以立刻打字，不必再点一次输入框。
func TestButtonFocusesFormInput(t *testing.T) {
	// 任务页：新建任务 → 名称
	app, pid := tasksTestApp(t, &fakeRunner{})
	tt := taskView(t, app, pid)
	if err := tt.Click("新建任务"); err != nil {
		t.Fatalf("点击新建任务：%v", err)
	}
	if !tt.Focused("任务名称") {
		t.Errorf("新建任务后焦点应在任务名称，当前文本：%q", tt.Texts())
	}

	// 任务页：编辑任务 → 名称（另起一个应用，避免沿用上一步未关闭的新建表单）
	appEdit, pidEdit := tasksTestApp(t, &fakeRunner{})
	addTask(t, appEdit, pidEdit, "构建", "make build")
	ttEdit := taskView(t, appEdit, pidEdit)
	if err := ttEdit.Click("编辑"); err != nil {
		t.Fatalf("点击编辑任务：%v", err)
	}
	if !ttEdit.Focused("任务名称") {
		t.Errorf("编辑任务后焦点应在任务名称，当前文本：%q", ttEdit.Texts())
	}

	// 账号页：新建账号 → 服务名
	app2, _ := accountsTestApp(t)
	tt2 := accountView(t, app2)
	if err := tt2.Click("新建账号"); err != nil {
		t.Fatalf("点击新建账号：%v", err)
	}
	if !tt2.Focused("账号服务名") {
		t.Errorf("新建账号后焦点应在账号服务名，当前文本：%q", tt2.Texts())
	}

	// 服务器页：新建服务器 → 名称
	app3, _ := testApp(t, config{})
	app3.router.Push(serverNewRoute)
	tt3 := ui.NewTester(app3.View, 1100, 1600)
	if !tt3.Focused("服务器名称") {
		t.Errorf("新建服务器页的焦点应在服务器名称，当前文本：%q", tt3.Texts())
	}
}
