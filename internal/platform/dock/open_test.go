package dock

import (
	"context"

	execpkg "cc.banmao.portal/portal/internal/platform/exec"
	"errors"
	"slices"
	"testing"
	"time"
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

// TestOpenTerminalIsDetached 验证终端用分离启动：不经过等待式执行，
// 避免驻留的终端进程被超时杀掉、连带关闭刚打开的窗口。
func TestOpenTerminalIsDetached(t *testing.T) {
	var launched []string
	o := &opener{
		chooser: chooserOf(AppChoice{ID: "wezterm", bin: "wezterm"}, AppChoice{}),
		run: func(context.Context, string, ...string) ([]byte, error) {
			t.Error("终端不应走等待式执行")
			return nil, errors.New("不应调用")
		},
		launch: func(name string, args ...string) error {
			launched = append([]string{name}, args...)
			return nil
		},
	}
	if err := o.Open(KindTerminal, "/tmp/x"); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if want := []string{"wezterm", "start", "--cwd", "/tmp/x"}; !slices.Equal(launched, want) {
		t.Errorf("启动命令为 %v，期望 %v", launched, want)
	}
}

// TestExecStartDoesNotWait 验证 execpkg.Start 启动后立刻返回，不等子进程结束。
func TestExecStartDoesNotWait(t *testing.T) {
	start := time.Now()
	if err := execpkg.Start("sh", "-c", "sleep 3"); err != nil {
		t.Fatalf("execpkg.Start: %v", err)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("启动耗时应远小于子进程寿命，实际 %v", d)
	}
	if err := execpkg.Start("没有这个命令-xyz"); err == nil {
		t.Error("命令不存在应返回错误")
	}
}

// TestOpenErrors 验证命令失败与未知打开方式都返回错误。
func TestOpenErrors(t *testing.T) {
	boom := errors.New("boom")
	o := &opener{
		chooser: chooserOf(AppChoice{bin: "wezterm"}, AppChoice{bin: "code"}),
		run: func(context.Context, string, ...string) ([]byte, error) {
			return nil, boom
		},
		launch: func(string, ...string) error { return boom },
	}
	if err := o.Open(KindFinder, "/tmp/x"); !errors.Is(err, boom) {
		t.Errorf("命令失败应向上传递错误，得到 %v", err)
	}
	if err := o.Open(KindTerminal, "/tmp/x"); !errors.Is(err, boom) {
		t.Errorf("终端启动失败应向上传递错误，得到 %v", err)
	}
	if err := o.Open("其它", "/tmp/x"); err == nil {
		t.Error("未知打开方式应返回错误")
	}
}
