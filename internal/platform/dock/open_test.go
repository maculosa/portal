// 文件：open_test.go
// 功能：与平台无关的打开器行为测试。
// 作者：Portal
// 日期：2026-11-15

package dock

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"
	execpkg "cc.banmao.portal/portal/internal/platform/exec"
	"cc.banmao.portal/portal/internal/platform/remote"
)

func TestSelectedCLIAppDispatch(t *testing.T) {
	const dir = "/tmp/a b;'\"\\\n$(id)&{path}"
	const host = "-oProxyCommand=bad ';$(id)&\"\\\n"
	cases := []struct {
		bin  string
		open []string
		ssh  []string
	}{
		{"wezterm.exe", []string{"start", "--cwd", dir}, []string{"start", "--", "ssh", "-p", "2222", "--", host}},
		{"kitty.exe", []string{"--directory", dir}, []string{"ssh", "-p", "2222", "--", host}},
		{"ghostty.exe", []string{"--working-directory=" + dir}, []string{"-e", "ssh", "-p", "2222", "--", host}},
		{"alacritty.exe", []string{"--working-directory", dir}, []string{"-e", "ssh", "-p", "2222", "--", host}},
		{"gnome-terminal.exe", []string{"--working-directory=" + dir}, []string{"--", "ssh", "-p", "2222", "--", host}},
		{"konsole.exe", []string{"--workdir", dir}, []string{"-e", "ssh", "-p", "2222", "--", host}},
		{"foot.exe", []string{"--working-directory=" + dir}, []string{"ssh", "-p", "2222", "--", host}},
		{"xfce4-terminal.exe", []string{"--working-directory=" + dir}, []string{"-x", "ssh", "-p", "2222", "--", host}},
		{"xterm.exe", []string{"-e", "sh", "-c", `cd -- "$1" && if [ -n "$SHELL" ]; then exec "$SHELL"; else exec sh; fi`, "sh", dir}, []string{"-e", "ssh", "-p", "2222", "--", host}},
	}
	for _, tc := range cases {
		t.Run(tc.bin, func(t *testing.T) {
			bin := customExecutable(t, tc.bin)
			app, err := AppFromPath(AppTerminal, bin)
			if err != nil {
				t.Fatal(err)
			}
			choice := AppChoice{Custom: &app, ID: "terminal", bin: "must-not-run"}
			var got []string
			launch := func(name string, args ...string) error { got = append([]string{name}, args...); return nil }
			o := &opener{chooser: chooserOf(choice, choice), launch: launch}
			if err := o.Open(KindTerminal, dir); err != nil {
				t.Fatal(err)
			}
			if want := append([]string{bin}, tc.open...); !slices.Equal(got, want) {
				t.Errorf("directory argv = %q, want %q", got, want)
			}
			term := &sshTerminal{chooser: chooserOf(choice, choice), launch: launch}
			if err := term.OpenSSH(remote.RemoteTarget{Host: host, Port: 2222}); err != nil {
				t.Fatal(err)
			}
			if want := append([]string{bin}, tc.ssh...); !slices.Equal(got, want) {
				t.Errorf("SSH argv = %q, want %q", got, want)
			}
		})
	}
}

func TestOpenCustomAppArgv(t *testing.T) {
	bin := customExecutable(t, "My App ;$&().exe")
	const path = "/tmp/项目 space 'quote\" ;$(touch nope)&`id`\\\n{path}{command}"
	cases := []struct {
		name string
		kind OpenKind
		args []string
		want []string
	}{
		{"editor default", KindEditor, nil, []string{bin, path}},
		{"editor flags", KindEditor, []string{"--new-window", "--title=a b;$(id)&", "", "{path}", "--file={path}"},
			[]string{bin, "--new-window", "--title=a b;$(id)&", "", path, "--file=" + path}},
		{"terminal default", KindTerminal, nil, []string{bin, "--working-directory=" + path}},
		{"terminal flags", KindTerminal, []string{"start", "--cwd", "{path}", "--title= ;$&"},
			[]string{bin, "start", "--cwd", path, "--title= ;$&"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := domain.ExternalApp{Name: "应用", Path: bin, OpenArgs: slices.Clone(tc.args)}
			choice := AppChoice{ID: "wezterm", bin: "must-not-run", app: "must-not-open", Custom: &app}
			var got []string
			o := &opener{
				chooser: chooserOf(choice, choice),
				run: func(context.Context, string, ...string) ([]byte, error) {
					t.Fatal("custom apps must use detached launch")
					return nil, nil
				},
				launch: func(name string, args ...string) error {
					got = append([]string{name}, args...)
					return nil
				},
			}
			if err := o.Open(tc.kind, path); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("argv = %q, want %q", got, tc.want)
			}
			if !slices.Equal(app.OpenArgs, tc.args) {
				t.Errorf("launch modified the saved template: %q", app.OpenArgs)
			}
		})
	}
}

func TestCustomAppLaunchErrors(t *testing.T) {
	bin := customExecutable(t, "custom.exe")
	for _, action := range []string{"editor", "terminal", "ssh"} {
		t.Run(action, func(t *testing.T) {
			cases := []struct {
				name string
				app  domain.ExternalApp
				path string
				fail bool
			}{
				{"missing executable", domain.ExternalApp{Name: "应用", Path: bin + "-missing"}, "/tmp/project", false},
				{"invalid template", domain.ExternalApp{Name: "应用", Path: bin, OpenArgs: []string{"{unknown}"}}, "/tmp/project", false},
				{"NUL target", domain.ExternalApp{Name: "应用", Path: bin}, "target\x00", false},
				{"launch failure", domain.ExternalApp{Name: "应用", Path: bin}, "/tmp/project", true},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					boom := errors.New("launch failed")
					calls := 0
					launch := func(string, ...string) error { calls++; return boom }
					choice := AppChoice{ID: "wezterm", bin: "must-not-run", Custom: &tc.app}
					chooser := chooserOf(choice, choice)
					var err error
					if action == "ssh" {
						term := &sshTerminal{chooser: chooser, launch: launch}
						err = term.OpenSSH(remote.RemoteTarget{Host: tc.path})
					} else {
						o := &opener{chooser: chooser, launch: launch}
						err = o.Open(OpenKind(action), tc.path)
					}
					if err == nil {
						t.Fatal("expected error")
					}
					if tc.fail {
						if !errors.Is(err, boom) || calls != 1 {
							t.Errorf("launch failure = %v, calls = %d", err, calls)
						}
					} else if calls != 0 {
						t.Errorf("invalid custom app attempted %d launches", calls)
					}
				})
			}
		})
	}
}

func TestCustomAppMissingAfterValidation(t *testing.T) {
	bin := customExecutable(t, "custom.exe")
	app, err := ValidateCustomApp(AppTerminal, domain.ExternalApp{Name: "应用", Path: bin})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(bin); err != nil {
		t.Fatal(err)
	}
	replacement := customExecutable(t, filepath.Base(bin))
	t.Setenv("PATH", filepath.Dir(replacement))
	choice := AppChoice{ID: "wezterm", bin: replacement, Custom: &app}
	chooser := chooserOf(choice, choice)
	launch := func(string, ...string) error {
		t.Fatal("missing saved executable must not fall back to PATH or built-in app")
		return nil
	}
	o := &opener{chooser: chooser, launch: launch}
	for _, kind := range []OpenKind{KindEditor, KindTerminal} {
		if err := o.Open(kind, "/tmp/project"); err == nil {
			t.Errorf("%s must report missing executable", kind)
		}
	}
	term := &sshTerminal{chooser: chooser, launch: launch}
	if err := term.OpenSSH(remote.RemoteTarget{Host: "server"}); err == nil {
		t.Error("SSH must report missing executable")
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
