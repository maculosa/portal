//go:build darwin

// 文件：open_darwin_test.go
// 功能：验证 macOS 上按当前选择构造的打开命令。
// 作者：Portal
// 日期：2026-11-15

package dock

import (
	"context"
	"slices"
	"testing"
)

// TestOpenCommands 验证三种打开方式按当前选择构造出的命令与参数。
func TestOpenCommands(t *testing.T) {
	const path = "/tmp/项目"
	choose := chooserOf(
		AppChoice{ID: "wezterm", Name: "WezTerm", bin: "wezterm"},
		AppChoice{ID: "vscode", Name: "VS Code", bin: "code"},
	)
	cases := []struct {
		kind OpenKind
		want []string
	}{
		{KindFinder, []string{"open", path}},
		{KindTerminal, []string{"wezterm", "start", "--cwd", path}},
		{KindEditor, []string{"code", path}},
	}
	for _, tc := range cases {
		var got []string
		record := func(name string, args ...string) { got = append([]string{name}, args...) }
		o := &opener{
			chooser: choose,
			run: func(_ context.Context, name string, args ...string) ([]byte, error) {
				record(name, args...)
				return nil, nil
			},
			launch: func(name string, args ...string) error {
				record(name, args...)
				return nil
			},
		}
		if err := o.Open(tc.kind, path); err != nil {
			t.Fatalf("%s: Open: %v", tc.kind, err)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: 命令为 %v，期望 %v", tc.kind, got, tc.want)
		}
	}
}

// TestOpenEditorAppVariant 验证 App 型编辑器经 open -a 打开文件。
func TestOpenEditorAppVariant(t *testing.T) {
	var got []string
	o := &opener{
		chooser: chooserOf(AppChoice{}, AppChoice{ID: "nova", Name: "Nova", app: "Nova"}),
		run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			got = append([]string{name}, args...)
			return nil, nil
		},
	}
	if err := o.Open(KindEditor, "/tmp/a.md"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if want := []string{"open", "-a", "Nova", "/tmp/a.md"}; !slices.Equal(got, want) {
		t.Errorf("命令为 %v，期望 %v", got, want)
	}
}

// TestOpenTerminalAppVariant 验证 App 型终端经 open -a 打开目录。
func TestOpenTerminalAppVariant(t *testing.T) {
	var got []string
	o := &opener{
		chooser: chooserOf(AppChoice{ID: "terminal", Name: "系统终端", app: "Terminal"}, AppChoice{}),
		launch: func(name string, args ...string) error {
			got = append([]string{name}, args...)
			return nil
		},
	}
	if err := o.Open(KindTerminal, "/tmp/x"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if want := []string{"open", "-a", "Terminal", "/tmp/x"}; !slices.Equal(got, want) {
		t.Errorf("命令为 %v，期望 %v", got, want)
	}
}

// TestOpenURL 验证面板地址用系统默认浏览器打开。
func TestOpenURL(t *testing.T) {
	var got []string
	o := &opener{
		chooser: chooserOf(AppChoice{bin: "wezterm"}, AppChoice{bin: "code"}),
		run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			got = append([]string{name}, args...)
			return nil, nil
		},
	}
	if err := o.Open(KindURL, "http://1.2.3.4:8888/abc"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if want := []string{"open", "http://1.2.3.4:8888/abc"}; !slices.Equal(got, want) {
		t.Errorf("命令为 %v，期望 %v", got, want)
	}
}
