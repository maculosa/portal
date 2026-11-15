//go:build linux

// 文件：apps_linux_test.go
// 功能：验证 Linux 上的候选探测与打开命令构造。
// 作者：Portal
// 日期：2026-11-15

package dock

import (
	"slices"
	"testing"

	"cc.banmao.portal/portal/internal/platform/remote"
)

// TestDetectAppsLinux 验证按候选表顺序探测 PATH 里的命令。
func TestDetectAppsLinux(t *testing.T) {
	clis := map[string]string{
		"wezterm":           "/usr/bin/wezterm",
		"gnome-terminal":    "/usr/bin/gnome-terminal",
		"code":              "/usr/bin/code",
		"gnome-text-editor": "/usr/bin/gnome-text-editor",
	}
	terms, editors := detectApps(probeWith(clis, nil))

	if want := []string{"wezterm", "gnome-terminal"}; !slices.Equal(appIDs(terms), want) {
		t.Errorf("终端候选为 %v，期望 %v", appIDs(terms), want)
	}
	if want := []string{"vscode", "gnome-text-editor"}; !slices.Equal(appIDs(editors), want) {
		t.Errorf("编辑器候选为 %v，期望 %v", appIDs(editors), want)
	}
	if c := terms[0]; c.bin != "/usr/bin/wezterm" {
		t.Errorf("wezterm 应经 CLI 命中：%+v", c)
	}
}

// TestTerminalDirArgvLinux 验证各终端在 Linux 上的目录打开命令。
func TestTerminalDirArgvLinux(t *testing.T) {
	const dir = "/tmp/项目"
	cases := []struct {
		choice AppChoice
		want   []string
	}{
		{AppChoice{ID: "wezterm", bin: "wezterm"}, []string{"wezterm", "start", "--cwd", dir}},
		{AppChoice{ID: "kitty", bin: "kitty"}, []string{"kitty", "--directory", dir}},
		{AppChoice{ID: "ghostty", bin: "ghostty"}, []string{"ghostty", "--working-directory=" + dir}},
		{AppChoice{ID: "alacritty", bin: "alacritty"}, []string{"alacritty", "--working-directory", dir}},
		{AppChoice{ID: "foot", bin: "foot"}, []string{"foot", "--working-directory=" + dir}},
		{AppChoice{ID: "konsole", bin: "konsole"}, []string{"konsole", "--workdir", dir}},
		{AppChoice{ID: "gnome-terminal", bin: "gnome-terminal"},
			[]string{"gnome-terminal", "--working-directory=" + dir}},
		{AppChoice{ID: "xfce4-terminal", bin: "xfce4-terminal"},
			[]string{"xfce4-terminal", "--working-directory=" + dir}},
		{AppChoice{ID: "xterm", bin: "xterm"},
			[]string{"xterm", "-e", "sh", "-c", `cd '/tmp/项目' && exec "${SHELL:-sh}"`}},
		{AppChoice{},
			[]string{"x-terminal-emulator", "-e", "sh", "-c", `cd '/tmp/项目' && exec "${SHELL:-sh}"`}},
	}
	for _, tc := range cases {
		name, argv := terminalDirArgv(tc.choice, dir)
		got := append([]string{name}, argv...)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: 命令为 %v，期望 %v", tc.choice.ID, got, tc.want)
		}
	}
}

// TestTerminalSSHArgvLinux 验证各终端在 Linux 上的 ssh 打开命令。
func TestTerminalSSHArgvLinux(t *testing.T) {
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
		{"gnome-terminal", AppChoice{ID: "gnome-terminal", bin: "gnome-terminal"}, plain,
			[]string{"gnome-terminal", "--", "ssh", "web-1"}},
		{"xfce4-terminal", AppChoice{ID: "xfce4-terminal", bin: "xfce4-terminal"}, plain,
			[]string{"xfce4-terminal", "-x", "ssh", "web-1"}},
		{"xterm", AppChoice{ID: "xterm", bin: "xterm"}, plain,
			[]string{"xterm", "-e", "ssh", "web-1"}},
		{"兜底", AppChoice{}, plain,
			[]string{"x-terminal-emulator", "-e", "ssh", "web-1"}},
	}
	for _, tc := range cases {
		name, argv := terminalSSHArgv(tc.choice, tc.target)
		got := append([]string{name}, argv...)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: 命令为 %v，期望 %v", tc.name, got, tc.want)
		}
	}
}

// TestEditorFileArgvLinux 验证编辑器的打开命令：CLI 型直启，兜底 xdg-open。
func TestEditorFileArgvLinux(t *testing.T) {
	cases := []struct {
		choice AppChoice
		want   []string
	}{
		{AppChoice{ID: "vscode", bin: "/usr/bin/code"}, []string{"/usr/bin/code", "/tmp/a.md"}},
		{AppChoice{}, []string{"xdg-open", "/tmp/a.md"}},
	}
	for _, tc := range cases {
		name, argv := editorFileArgv(tc.choice, "/tmp/a.md")
		got := append([]string{name}, argv...)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: 命令为 %v，期望 %v", tc.choice.ID, got, tc.want)
		}
	}
}

// TestOpenTargetArgvLinux 验证文件管理器与链接经 xdg-open 打开。
func TestOpenTargetArgvLinux(t *testing.T) {
	name, argv := openTargetArgv("/tmp/项目")
	if name != "xdg-open" || !slices.Equal(argv, []string{"/tmp/项目"}) {
		t.Errorf("命令为 %s %v，期望 xdg-open", name, argv)
	}
}
