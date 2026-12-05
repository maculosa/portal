// 文件：onboard_view_test.go
// 功能：无头渲染首次引导视图，逐步核对五屏文案与按钮，覆盖引导页的绘制分支。
// 作者：Portal
// 日期：2026-11-25

package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestOnboardViewSteps 验证引导五屏依次渲染标题、说明与导航按钮。
func TestOnboardViewSteps(t *testing.T) {
	app, _ := testApp(t, config{})
	app.onboardCtl.Reset()
	tt := ui.NewTester(app.onboardView, 860, 600)
	tt.Frame()

	steps := []struct {
		want   []string
		button string
	}{
		{[]string{"欢迎", "本地项目", "远端服务器", "账号凭据", "云端备份", "下一步"}, "下一步"},
		{[]string{"管理本地项目", "上一步"}, "下一步"},
		{[]string{"连接远端服务器", "上一步"}, "下一步"},
		{[]string{"集中管理账号", "上一步"}, "下一步"},
		{[]string{"开始使用", "上一步"}, "开始使用"},
	}
	for i, step := range steps {
		for _, want := range step.want {
			if !tt.HasText(want) {
				t.Fatalf("第 %d 屏缺少「%s」：%q", i+1, want, tt.Texts())
			}
		}
		if i < 4 {
			if err := tt.Click(step.button); err != nil {
				t.Fatalf("第 %d 屏点击「%s」失败：%v", i+1, step.button, err)
			}
			tt.Frame()
		}
	}
}
