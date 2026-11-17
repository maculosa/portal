//go:build darwin

// 文件：apps_darwin_test.go
// 功能：验证 macOS 上的候选探测与打开命令构造。
// 作者：Portal
// 日期：2026-11-15

package dock

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/remote"
)

func selectedBundle(t *testing.T, name, executable string) string {
	t.Helper()
	bundle := filepath.Join(t.TempDir(), "selected 'quote\"\\\n;$(id)", name+".app")
	macOS := filepath.Join(bundle, "Contents", "MacOS")
	if err := os.MkdirAll(macOS, 0o700); err != nil {
		t.Fatal(err)
	}
	if executable != "" {
		if err := os.WriteFile(filepath.Join(macOS, executable), []byte("#!/bin/sh\nexit 99\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return bundle
}

func TestAppFromPathTerminalBundles(t *testing.T) {
	cases := []struct {
		bundle, bin, name, launcher string
		open, ssh                   []string
	}{
		{"Terminal", "Terminal", "系统终端", "macos-terminal", []string{"{path}"}, []string{"{command}"}},
		{"iTerm", "iTerm2", "iTerm2", "macos-iterm2", []string{"{path}"}, []string{"{command}"}},
		{"WezTerm", "wezterm", "WezTerm", "macos-wezterm", []string{"start", "--cwd", "{path}"}, []string{"start", "--", "{command}"}},
		{"kitty", "kitty", "kitty", "macos-kitty", []string{"--directory", "{path}"}, []string{"{command}"}},
		{"Ghostty", "ghostty", "Ghostty", "macos-ghostty", []string{"--working-directory={path}"}, []string{"-e", "{command}"}},
		{"Alacritty", "alacritty", "Alacritty", "macos-alacritty", []string{"--working-directory", "{path}"}, []string{"-e", "{command}"}},
	}
	const dir = "/tmp/a b;'\"\\\n$(touch nope)&{path}"
	target := remote.RemoteTarget{Host: "-oProxyCommand=bad;'\"\\\n$(touch nope)&{command}", User: "deploy", Port: 2222}
	for _, tc := range cases {
		t.Run(tc.bundle, func(t *testing.T) {
			bundle := selectedBundle(t, tc.bundle, tc.bin)
			app, err := AppFromPath(AppTerminal, bundle)
			if err != nil {
				t.Fatal(err)
			}
			want := domain.ExternalApp{Name: tc.name, Path: bundle, Launcher: tc.launcher, OpenArgs: tc.open, SSHArgs: tc.ssh}
			if !reflect.DeepEqual(app, want) {
				t.Fatalf("app = %#v, want %#v", app, want)
			}
			if trailing, err := AppFromPath(AppTerminal, bundle+"/"); err != nil || trailing.Path != bundle+"/" || trailing.Launcher != app.Launcher {
				t.Errorf("trailing bundle separator not preserved: %#v, %v", trailing, err)
			}
			choice := AppChoice{ID: "terminal", bin: "must-not-run", app: "must-not-open", Custom: &app}
			var got []string
			launch := func(name string, args ...string) error { got = append([]string{name}, args...); return nil }
			o := &opener{chooser: chooserOf(choice, choice), launch: launch}
			if err := o.Open(KindTerminal, dir); err != nil {
				t.Fatal(err)
			}
			bin := filepath.Join(bundle, "Contents", "MacOS", tc.bin)
			wantOpen := append([]string{bin}, customOpenArgs(app, dir)...)
			appleScript := tc.bin == "Terminal" || tc.bin == "iTerm2"
			if appleScript {
				wantOpen = []string{"/usr/bin/open", "-a", bundle, "--", dir}
			}
			if !slices.Equal(got, wantOpen) {
				t.Errorf("open = %q, want %q", got, wantOpen)
			}
			term := &sshTerminal{chooser: chooserOf(choice, choice), launch: launch}
			if err := term.OpenSSH(target); err != nil {
				t.Fatal(err)
			}
			if appleScript {
				if len(got) != 5 || got[0] != "/usr/bin/osascript" || got[1] != "-e" || got[3] != "--" {
					t.Fatalf("SSH = %q", got)
				}
				if !strings.Contains(got[2], `tell application "`+appleScriptEscape(bundle)+`"`) || strings.Contains(got[2], target.HostString()) {
					t.Errorf("script did not safely target selected bundle: %q", got[2])
				}
				action := "do script (item 1 of argv)"
				if tc.bin == "iTerm2" {
					action = "create window with default profile command (item 1 of argv)"
				}
				if !strings.Contains(got[2], action) {
					t.Errorf("incorrect script action: %s", got[2])
				}
				line := "'ssh' '-p' '2222' '--' " + remote.QuoteShell(target.HostString())
				if got[4] != line {
					t.Errorf("shell line = %q, want %q", got[4], line)
				}
			} else if want := append([]string{bin}, customSSHArgs(app, target)...); !slices.Equal(got, want) {
				t.Errorf("SSH = %q, want %q", got, want)
			}
			// Profiles cannot be attached to another kind or edited into shell templates.
			if _, err := ValidateCustomApp(AppEditor, app); err == nil {
				t.Error("editor accepted terminal launcher")
			}
			bad := app
			bad.Launcher = "macos-unknown"
			if _, err := ValidateCustomApp(AppTerminal, bad); err == nil {
				t.Error("unknown stored launcher accepted")
			}
			bad = app
			bad.SSHArgs = []string{"sh", "-c", "{command}"}
			if _, err := ValidateCustomApp(AppTerminal, bad); err == nil {
				t.Error("modified profile template accepted")
			}
			bad = app
			bad.Launcher = ""
			if inferred, err := ValidateCustomApp(AppTerminal, bad); err != nil || inferred.Launcher != app.Launcher {
				t.Errorf("required launcher not inferred: %#v, %v", inferred, err)
			}
			if err := os.Remove(bin); err != nil {
				t.Fatal(err)
			}
			got = nil
			if err := o.Open(KindTerminal, dir); err == nil || got != nil {
				t.Error("missing bundle executable fell back during directory open")
			}
			if err := term.OpenSSH(target); err == nil || got != nil {
				t.Error("missing bundle executable fell back during SSH")
			}
		})
	}
}

func TestAppFromPathBundleFailuresAndEditors(t *testing.T) {
	for _, name := range []string{"Unknown", "WezTerm", "Terminal"} {
		bundle := selectedBundle(t, name, "unrelated")
		if _, err := AppFromPath(AppTerminal, bundle); err == nil || !strings.Contains(err.Error(), "不支持的终端应用包") {
			t.Errorf("invalid terminal bundle %q: %v", bundle, err)
		}
	}
	bundle := selectedBundle(t, "WezTerm", "wezterm")
	if err := os.Chmod(filepath.Join(bundle, "Contents", "MacOS", "wezterm"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := AppFromPath(AppTerminal, bundle); err == nil {
		t.Error("non-executable bundle CLI accepted")
	}
	for _, name := range []string{"Zed", "Custom.Editor"} {
		bundle := selectedBundle(t, name, "")
		app, err := AppFromPath(AppEditor, bundle)
		if err != nil || app.Name != name || app.Path != bundle || app.Launcher != "" || !slices.Equal(app.OpenArgs, []string{"{path}"}) {
			t.Errorf("editor bundle = %#v, %v", app, err)
		}
	}
}

func TestAppFromPathSystemTerminal(t *testing.T) {
	const path = "/System/Applications/Utilities/Terminal.app"
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("system Terminal is not installed")
	}
	app, err := AppFromPath(AppTerminal, path)
	if err != nil || app.Path != path || app.Name != "系统终端" || app.Launcher != "macos-terminal" {
		t.Fatalf("system Terminal selection = %#v, %v", app, err)
	}
}

func TestAppleScriptEscapeControls(t *testing.T) {
	if got, want := appleScriptEscape("a\"\\\r\n\tb"), `a\"\\\r\n\tb`; got != want {
		t.Errorf("escape = %q, want %q", got, want)
	}
}

// TestDetectApps 验证按候选表顺序探测：CLI 优先，App 次之，兜底恒在。
func TestDetectApps(t *testing.T) {
	clis := map[string]string{
		"wezterm": "/usr/local/bin/wezterm",
		"code":    "/usr/local/bin/code",
	}
	apps := map[string]bool{
		"/Applications/iTerm.app":                     true,
		"/Applications/Cursor.app":                    true,
		"/System/Applications/Utilities/Terminal.app": true,
		"/System/Applications/TextEdit.app":           true,
	}
	terms, editors := detectApps(probeWith(clis, apps))

	if want := []string{"wezterm", "iterm2", "terminal"}; !slices.Equal(appIDs(terms), want) {
		t.Errorf("终端候选为 %v，期望 %v", appIDs(terms), want)
	}
	if want := []string{"vscode", "cursor", "textedit"}; !slices.Equal(appIDs(editors), want) {
		t.Errorf("编辑器候选为 %v，期望 %v", appIDs(editors), want)
	}
	// CLI 命中填 bin，App 命中填 app
	if c := terms[0]; c.bin != "/usr/local/bin/wezterm" || c.app != "" {
		t.Errorf("wezterm 应经 CLI 命中：%+v", c)
	}
	if c := terms[1]; c.app != "iTerm" || c.bin != "" {
		t.Errorf("iTerm2 应经 App 命中：%+v", c)
	}
	if c := editors[1]; c.app != "Cursor" {
		t.Errorf("Cursor 应经 App 命中：%+v", c)
	}
}

// TestDetectAppsFallback 验证系统兜底项：环境里什么都没有时仍能给出候选。
func TestDetectAppsFallback(t *testing.T) {
	// 连系统 App 也不可见（理论极端）：两类都为空
	terms, editors := detectApps(probeWith(nil, nil))
	if len(terms) != 0 || len(editors) != 0 {
		t.Errorf("空环境应为空候选，得到 %v / %v", appIDs(terms), appIDs(editors))
	}
	// 只有系统 App：兜底项出现
	apps := map[string]bool{
		"/System/Applications/Utilities/Terminal.app": true,
		"/System/Applications/TextEdit.app":           true,
	}
	terms, editors = detectApps(probeWith(nil, apps))
	if want := []string{"terminal"}; !slices.Equal(appIDs(terms), want) {
		t.Errorf("终端兜底为 %v，期望 %v", appIDs(terms), want)
	}
	if want := []string{"textedit"}; !slices.Equal(appIDs(editors), want) {
		t.Errorf("编辑器兜底为 %v，期望 %v", appIDs(editors), want)
	}
}

// TestTerminalDirArgv 验证各终端的目录打开命令。
func TestTerminalDirArgv(t *testing.T) {
	const dir = "/tmp/项目"
	cases := []struct {
		choice AppChoice
		want   []string
	}{
		{AppChoice{ID: "wezterm", bin: "wezterm"}, []string{"wezterm", "start", "--cwd", dir}},
		{AppChoice{ID: "kitty", bin: "kitty"}, []string{"kitty", "--directory", dir}},
		{AppChoice{ID: "ghostty", bin: "ghostty"}, []string{"ghostty", "--working-directory=" + dir}},
		{AppChoice{ID: "alacritty", bin: "alacritty"}, []string{"alacritty", "--working-directory", dir}},
		{AppChoice{ID: "iterm2", app: "iTerm"}, []string{"open", "-a", "iTerm", dir}},
		{AppChoice{ID: "terminal", app: "Terminal"}, []string{"open", "-a", "Terminal", dir}},
		{AppChoice{}, []string{"open", "-a", "Terminal", dir}}, // 探测为空时的兜底
	}
	for _, tc := range cases {
		name, argv := terminalDirArgv(tc.choice, dir)
		got := append([]string{name}, argv...)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: 命令为 %v，期望 %v", tc.choice.ID, got, tc.want)
		}
	}
}

// TestTerminalSSHArgv 验证各终端的 ssh 打开命令（含端口与用户）。
func TestTerminalSSHArgv(t *testing.T) {
	target := remote.RemoteTarget{Host: "1.2.3.4", User: "deploy", Port: 2222}
	plain := remote.RemoteTarget{Host: "web-1"}
	cases := []struct {
		name   string
		choice AppChoice
		target remote.RemoteTarget
		want   []string
	}{
		{"wezterm 带端口", AppChoice{ID: "wezterm", bin: "wezterm"}, target,
			[]string{"wezterm", "start", "--", "ssh", "-p", "2222", "deploy@1.2.3.4"}},
		{"kitty", AppChoice{ID: "kitty", bin: "kitty"}, plain,
			[]string{"kitty", "+kitten", "ssh", "web-1"}},
		{"ghostty", AppChoice{ID: "ghostty", bin: "ghostty"}, plain,
			[]string{"ghostty", "-e", "ssh", "web-1"}},
		{"alacritty", AppChoice{ID: "alacritty", bin: "alacritty"}, plain,
			[]string{"alacritty", "-e", "ssh", "web-1"}},
		{"iTerm2 经 osascript", AppChoice{ID: "iterm2", app: "iTerm"}, plain,
			[]string{"osascript", "-e",
				`tell application "iTerm" to create window with default profile command "ssh 'web-1'"`}},
		{"系统终端经 osascript", AppChoice{ID: "terminal", app: "Terminal"}, plain,
			[]string{"osascript", "-e",
				`tell application "Terminal" to do script "ssh 'web-1'"` + "\n" +
					`tell application "Terminal" to activate`}},
	}
	for _, tc := range cases {
		name, argv := terminalSSHArgv(tc.choice, tc.target)
		got := append([]string{name}, argv...)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: 命令为 %v，期望 %v", tc.name, got, tc.want)
		}
	}
}

// TestEditorFileArgv 验证编辑器的打开命令：CLI 型直启，App 型 open -a。
func TestEditorFileArgv(t *testing.T) {
	cases := []struct {
		choice AppChoice
		want   []string
	}{
		{AppChoice{ID: "vscode", bin: "/usr/local/bin/code"}, []string{"/usr/local/bin/code", "/tmp/a.md"}},
		{AppChoice{ID: "nova", app: "Nova"}, []string{"open", "-a", "Nova", "/tmp/a.md"}},
		{AppChoice{}, []string{"open", "/tmp/a.md"}}, // 探测为空时的兜底
	}
	for _, tc := range cases {
		name, argv := editorFileArgv(tc.choice, "/tmp/a.md")
		got := append([]string{name}, argv...)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: 命令为 %v，期望 %v", tc.choice.ID, got, tc.want)
		}
	}
}

// TestSSHLine 验证 osascript 脚本里的 ssh 行：端口与主机转义。
func TestSSHLine(t *testing.T) {
	cases := []struct {
		target remote.RemoteTarget
		want   string
	}{
		{remote.RemoteTarget{Host: "web-1"}, "ssh 'web-1'"},
		{remote.RemoteTarget{Host: "1.2.3.4", User: "deploy", Port: 2222}, "ssh -p 2222 'deploy@1.2.3.4'"},
	}
	for _, tc := range cases {
		if got := sshLine(tc.target); got != tc.want {
			t.Errorf("ssh 行为 %q，期望 %q", got, tc.want)
		}
	}
}

// TestAppleScriptEscape 验证脚本字符串转义。
func TestAppleScriptEscape(t *testing.T) {
	if got := appleScriptEscape(`a"b\c`); !strings.Contains(got, `\"`) || !strings.Contains(got, `\\`) {
		t.Errorf("转义结果不对：%q", got)
	}
}
