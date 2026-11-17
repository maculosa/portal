//go:build darwin

// 文件：open_darwin_test.go
// 功能：验证 macOS 上按当前选择构造的打开命令。
// 作者：Portal
// 日期：2026-11-15

package dock

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"cc.banmao.portal/portal/internal/domain"
)

func TestOpenCustomEditorBundle(t *testing.T) {
	bundle := filepath.Join(t.TempDir(), "Editor spaces ;$&.app")
	if err := os.Mkdir(bundle, 0o700); err != nil {
		t.Fatal(err)
	}
	const path = "/tmp/a b;'\"$(id)&{path}.txt"
	cases := []struct {
		name string
		args []string
		want []string
	}{
		{"default", nil, []string{"open", "-a", bundle, path}},
		{"normalized default", []string{"{path}"}, []string{"open", "-a", bundle, path}},
		{"custom flags", []string{"--new-window", "{path}"}, []string{"open", "-a", bundle, "--args", "--new-window", path}},
		{"embedded path", []string{"--file={path}"}, []string{"open", "-a", bundle, "--args", "--file=" + path}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := domain.ExternalApp{Name: "编辑器", Path: bundle, OpenArgs: tc.args}
			var got []string
			o := &opener{
				chooser: chooserOf(AppChoice{}, AppChoice{Custom: &app}),
				launch: func(name string, args ...string) error {
					got = append([]string{name}, args...)
					return nil
				},
			}
			if err := o.Open(KindEditor, path); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("argv = %q, want %q", got, tc.want)
			}
		})
	}
	if err := os.Remove(bundle); err != nil {
		t.Fatal(err)
	}
	app := domain.ExternalApp{Name: "编辑器", Path: bundle}
	o := &opener{
		chooser: chooserOf(AppChoice{}, AppChoice{app: "TextEdit", Custom: &app}),
		launch: func(string, ...string) error {
			t.Fatal("missing bundle must not fall back")
			return nil
		},
	}
	if err := o.Open(KindEditor, path); err == nil {
		t.Error("missing bundle must fail")
	}
}

func TestOpenCustomExecutableWithAppExtension(t *testing.T) {
	bin := customExecutable(t, "editor.app")
	app := domain.ExternalApp{Name: "编辑器", Path: bin}
	var got []string
	o := &opener{
		chooser: chooserOf(AppChoice{}, AppChoice{Custom: &app}),
		launch: func(name string, args ...string) error {
			got = append([]string{name}, args...)
			return nil
		},
	}
	if err := o.Open(KindEditor, "/tmp/file"); err != nil {
		t.Fatal(err)
	}
	if want := []string{bin, "/tmp/file"}; !slices.Equal(got, want) {
		t.Errorf("argv = %q, want %q", got, want)
	}
}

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
		launch: func(name string, args ...string) error {
			got = append([]string{name}, args...)
			return nil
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
