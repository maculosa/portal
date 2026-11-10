package dock

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"cc.banmao.portal/portal/internal/platform/remote"
)

// fakeChooser 是返回固定选择的 AppChooser，供 opener / sshTerminal 测试共用。
type fakeChooser struct{ terminal, editor AppChoice }

// Terminal 返回固定的终端选择。
func (f fakeChooser) Terminal() AppChoice { return f.terminal }

// Editor 返回固定的编辑器选择。
func (f fakeChooser) Editor() AppChoice { return f.editor }

// chooserOf 构造固定选择的 AppChooser。
func chooserOf(term, editor AppChoice) AppChooser {
	return fakeChooser{terminal: term, editor: editor}
}

// probeWith 构造注入固定环境的探测依赖：clis 是 PATH 里可用的命令，
// apps 是存在的 .app 路径集合。
func probeWith(clis map[string]string, apps map[string]bool) appProbe {
	return appProbe{
		look: func(name string) (string, error) {
			if path, ok := clis[name]; ok {
				return path, nil
			}
			return "", errors.New("not found")
		},
		stat: func(path string) (os.FileInfo, error) {
			if apps[path] {
				return nil, nil // 只看 err，FileInfo 用不上
			}
			return nil, errors.New("missing")
		},
	}
}

// appIDs 提取候选的 ID 序列，便于断言顺序。
func appIDs(list []AppChoice) []string {
	ids := make([]string, 0, len(list))
	for _, choice := range list {
		ids = append(ids, choice.ID)
	}
	return ids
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

// TestResolveApp 验证按 ID 解析：命中取该项，空 / 未命中回落第一项。
func TestResolveApp(t *testing.T) {
	list := []AppChoice{
		{ID: "wezterm", Name: "WezTerm"},
		{ID: "iterm2", Name: "iTerm2"},
	}
	if got := ResolveApp("iterm2", list); got.ID != "iterm2" {
		t.Errorf("命中项应为 iterm2，得到 %q", got.ID)
	}
	if got := ResolveApp("", list); got.ID != "wezterm" {
		t.Errorf("空值应回落第一项，得到 %q", got.ID)
	}
	if got := ResolveApp("不存在的", list); got.ID != "wezterm" {
		t.Errorf("未命中应回落第一项，得到 %q", got.ID)
	}
	if got := ResolveApp("wezterm", nil); got.ID != "" {
		t.Errorf("空候选应返回零值，得到 %q", got.ID)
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
