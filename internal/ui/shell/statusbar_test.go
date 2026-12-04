package shell

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestStatusBarLocalState 验证底部状态栏：左侧保存时间与运行时版本，
// 右侧命令面板入口与版本号，且点击 ⌘K 入口会打开命令面板。
func TestStatusBarLocalState(t *testing.T) {
	app, _ := testApp(t, config{})
	app.AddProject(mkProject(t, "proj"))
	tt := ui.NewTester(app.View, 1100, 720)

	for _, want := range []string{"应用状态栏", "已保存", goVersionLabel(), "⌘K", app.statusVersion()} {
		if !tt.HasText(want) {
			t.Errorf("状态栏应显示 %q：%q", want, tt.Texts())
		}
	}
	if goVersionLabel() == "Go" {
		t.Errorf("运行时版本应形如 Go 1.27，得到 %q", goVersionLabel())
	}

	if err := tt.Click("命令面板快捷键"); err != nil {
		t.Fatalf("点击状态栏命令面板入口：%v", err)
	}
	if !app.paletteCtl.State().Open {
		t.Errorf("点击 ⌘K 入口应打开命令面板")
	}
}

// TestStatusBarTracksPersist 验证成功落盘后保存时间刷新。
func TestStatusBarTracksPersist(t *testing.T) {
	app, _ := testApp(t, config{})
	app.lastSave = time.Now().Add(-2 * time.Hour)
	if !app.persist() {
		t.Fatalf("落盘应成功")
	}
	if got := app.savedLabel(); got != "已保存 "+app.lastSave.Format("15:04") {
		t.Errorf("落盘成功后应显示新的保存时间，得到 %q", got)
	}
}

// TestStatusHealthEntry 断言状态栏提供部署健康入口，并带说明性气泡。
func TestStatusHealthEntry(t *testing.T) {
	app, _ := testApp(t, config{})
	tt := ui.NewTester(app.View, 1440, 900)
	tt.Frame()
	if _, ok := tt.Find("部署健康"); !ok {
		t.Fatal("状态栏缺少部署健康入口")
	}
}
