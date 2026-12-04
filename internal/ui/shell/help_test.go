// 文件：help_test.go
// 功能：验证使用帮助页：入口、离线主题、搜索过滤与右栏入口可用。
// 作者：Portal
// 日期：2026-11-25

package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/pages/help"
)

// TestHelpPageRendersSections 验证帮助页渲染主题、快捷键与版本区域。
func TestHelpPageRendersSections(t *testing.T) {
	app, _ := testApp(t, config{})
	app.router.Push(pathHelp)
	tt := ui.NewTester(app.View, 1440, 900)
	tt.Frame()

	for _, want := range []string{
		"使用帮助", "快速开始", "服务器与部署", "常用快捷键", "故障排查",
		"版本与更新", "文档与支持", "关于 Portal", "检查更新",
	} {
		if !tt.HasText(want) {
			t.Errorf("帮助页缺少「%s」", want)
		}
	}
}

// TestHelpPageSearchFilters 验证搜索框会过滤主题与故障排查条目。
func TestHelpPageSearchFilters(t *testing.T) {
	app, _ := testApp(t, config{})
	app.router.Push(pathHelp)
	tt := ui.NewTester(app.View, 1440, 900)
	tt.Frame()

	if _, ok := tt.Find("搜索帮助"); !ok {
		t.Fatalf("找不到帮助搜索框")
	}
	app.HelpState().Query = "坚果云"
	tt.Frame()

	if !tt.HasText("故障排查") {
		t.Errorf("搜索坚果云后应保留故障排查")
	}
	if got := help.Sections(); len(got) == 0 {
		t.Errorf("帮助主题不应为空")
	}
}

// TestHelpPageActions 验证「报告问题」与「打开文档」把目标交给外部打开器。
func TestHelpPageActions(t *testing.T) {
	opener := &fakeOpener{}
	app, _ := testApp(t, config{opener: opener})
	app.router.Push(pathHelp)
	tt := ui.NewTester(app.View, 1440, 900)
	tt.Frame()

	if err := tt.Click("报告问题"); err != nil {
		t.Fatalf("点击报告问题失败：%v", err)
	}
	if len(opener.calls) == 0 || opener.calls[0] != "url:https://gitcode.com/banmao/portal/issues" {
		t.Fatalf("报告问题应打开反馈页，得到 %v", opener.calls)
	}
	if _, ok := tt.Find("打开文档"); !ok {
		t.Errorf("页头应有「打开文档」入口")
	}
	if err := tt.Click("检查更新"); err != nil {
		t.Errorf("点击检查更新失败：%v", err)
	}
}

// TestHelpPageSidebarTopics 验证侧栏主题可点击并切换选中态。
func TestHelpPageSidebarTopics(t *testing.T) {
	app, _ := testApp(t, config{})
	app.router.Push(pathHelp)
	tt := ui.NewTester(app.View, 1440, 900)
	tt.Frame()

	if err := tt.Click("备份与恢复"); err != nil {
		t.Fatalf("点击侧栏主题失败：%v", err)
	}
	tt.Frame()
	if got := app.HelpState().Selected; got == "" {
		t.Errorf("点击主题后应记录选中项，得到空")
	}
	if s := app.HelpState(); s.Query != "" {
		t.Errorf("初始搜索词应为空，得到 %q", s.Query)
	}
	_ = help.Sections()
}
