//go:build darwin

// 文件：apps_darwin_test.go
// 功能：验证 macOS 上的候选探测与打开命令构造。
// 作者：Portal
// 日期：2026-11-15

package dock

import (
	"slices"
	"strings"
	"testing"

	"cc.banmao.portal/portal/internal/platform/remote"
)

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
