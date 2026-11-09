// 文件：states_test.go
// 功能：验证空态 / 错误态 / 加载态的布局文案，以及主行动按钮真的可点。
// 作者：Portal
// 日期：2026-11-09

package widget

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// testView 把一段内容包成可测的根视图。
func testView(content func(c *ui.Context)) func(c *ui.Context) {
	return func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { content(c) })
	}
}

// TestEmptyStatePrimaryAction 验证空态渲染标题 / 说明 / 主按钮，且主按钮真的可点。
func TestEmptyStatePrimaryAction(t *testing.T) {
	clicked := false
	tt := ui.NewTester(testView(func(c *ui.Context) {
		EmptyState(c, EmptyOptions{
			Title:   "还没有项目",
			Detail:  "把文件夹拖进窗口，或点下面的按钮选择目录。",
			Primary: StateAction{Label: "选择文件夹", OnClick: func() { clicked = true }},
		})
	}), 640, 480)

	for _, want := range []string{"还没有项目", "把文件夹拖进窗口，或点下面的按钮选择目录。", "选择文件夹"} {
		if !tt.HasText(want) {
			t.Errorf("空态应显示 %q：%q", want, tt.Texts())
		}
	}
	if err := tt.Click("选择文件夹"); err != nil {
		t.Fatalf("点击主按钮：%v", err)
	}
	if !clicked {
		t.Error("主按钮应触发回调")
	}
}

// TestEmptyStateCompactWithoutAction 验证紧凑空态省掉主按钮，只留标题与说明。
func TestEmptyStateCompactWithoutAction(t *testing.T) {
	tt := ui.NewTester(testView(func(c *ui.Context) {
		EmptyState(c, EmptyOptions{Title: "没有匹配的项目", Detail: "换个关键词试试。", Compact: true})
	}), 320, 480)

	if !tt.HasText("没有匹配的项目") || !tt.HasText("换个关键词试试。") {
		t.Errorf("紧凑空态应显示标题与说明：%q", tt.Texts())
	}
}

// TestErrorStateRetry 验证错误态就地展示原因，重试按钮可点。
func TestErrorStateRetry(t *testing.T) {
	retried := false
	tt := ui.NewTester(testView(func(c *ui.Context) {
		ErrorState(c, ErrorOptions{
			Title:  "读取失败",
			Reason: "没有权限",
			Retry:  StateAction{Label: "重试", OnClick: func() { retried = true }},
		})
	}), 640, 480)

	for _, want := range []string{"读取失败", "没有权限", "重试"} {
		if !tt.HasText(want) {
			t.Errorf("错误态应显示 %q：%q", want, tt.Texts())
		}
	}
	if err := tt.Click("重试"); err != nil {
		t.Fatalf("点击重试：%v", err)
	}
	if !retried {
		t.Error("重试按钮应触发回调")
	}
}

// TestLoadingStateLabel 验证加载态展示给定的说明文案。
func TestLoadingStateLabel(t *testing.T) {
	tt := ui.NewTester(testView(func(c *ui.Context) {
		LoadingState(c, "正在读取 Git 历史…")
	}), 640, 480)

	if !tt.HasText("正在读取 Git 历史…") {
		t.Errorf("加载态应显示说明文案：%q", tt.Texts())
	}
}
