package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// aboutApp 构造停在「关于 Portal」分类的设置窗口测试器。
func aboutApp(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	app, _ := testApp(t, config{})
	app.termApps, app.editorApps = appCandidates()
	tt := ui.NewTester(app.settingsView, settingsWindowWidth, settingsWindowHeight)
	openSettingsSection(t, tt, "关于 Portal")
	return app, tt
}

// TestAboutVersionAndUpdateButton 验证关于页有版本行与「检查更新」按钮。
func TestAboutVersionAndUpdateButton(t *testing.T) {
	_, tt := aboutApp(t)
	for _, want := range []string{"Portal", "v" + appVersion(), "检查更新"} {
		if !tt.HasText(want) {
			t.Errorf("关于页应显示 %q：%q", want, tt.Texts())
		}
	}
}

// TestAboutUpdateButtonCallsHook 验证注入入口后点「检查更新」会调用它。
// 未注入时按钮禁用，因此这里只验证接入后的行为。
func TestAboutUpdateButtonCallsHook(t *testing.T) {
	app, tt := aboutApp(t)
	called := 0
	app.SetUpdateCheck(func() { called++ })
	tt.Frame()

	if err := tt.Click("检查更新"); err != nil {
		t.Fatalf("点击检查更新：%v", err)
	}
	if called != 1 {
		t.Errorf("应调用一次检查更新入口，得到 %d", called)
	}
}
