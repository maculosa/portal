// 文件：settings_sections_test.go
// 功能：渲染设置窗口并逐个切换分类，覆盖各分类页的绘制与状态读取。
// 作者：Portal
// 日期：2026-11-25

package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSettingsWindowSections 验证设置窗口七个分类都能渲染并不报错。
func TestSettingsWindowSections(t *testing.T) {
	app, _ := testApp(t, config{})
	app.formsCtl.SettingsSection = ""
	tt := ui.NewTester(app.settingsView, 920, 780)
	tt.Frame()

	if !tt.HasText("默认应用") {
		t.Fatalf("个人偏好应显示默认应用：%q", tt.Texts())
	}
	for _, label := range []string{"外观", "快捷键", "资产归属", "密码库", "备份与导出", "关于 Portal"} {
		openSettingsSection(t, tt, label)
		tt.Frame()
		if len(tt.Texts()) < 3 {
			t.Errorf("分类「%s」渲染后几乎没有内容", label)
		}
	}
}
