//go:build linux

// 文件：apps_linux.go
// 功能：Linux 上的外部应用候选表与打开命令构造。
// 作者：Portal
// 日期：2026-11-15

package dock

import (
	"fmt"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/remote"
)

func selectedApp(kind AppKind, path string) (domain.ExternalApp, error) {
	return defaultSelectedApp(kind, path), nil
}

func customLauncherArgv(app domain.ExternalApp, _ string, _ *remote.RemoteTarget) (string, []string, error) {
	return "", nil, fmt.Errorf("不支持的启动配置：%q", app.Launcher)
}

// terminalSpecs 是终端候选表，顺序即默认优先级。
// Linux 桌面没有统一的「系统终端」，x-terminal-emulator 是 Debian 系的通用入口，
// 作为兜底；其余终端按常见程度排序。
var terminalSpecs = []appSpec{
	{choice: AppChoice{ID: "wezterm", Name: "WezTerm"}, cli: "wezterm"},
	{choice: AppChoice{ID: "kitty", Name: "kitty"}, cli: "kitty"},
	{choice: AppChoice{ID: "ghostty", Name: "Ghostty"}, cli: "ghostty"},
	{choice: AppChoice{ID: "alacritty", Name: "Alacritty"}, cli: "alacritty"},
	{choice: AppChoice{ID: "foot", Name: "foot"}, cli: "foot"},
	{choice: AppChoice{ID: "konsole", Name: "Konsole"}, cli: "konsole"},
	{choice: AppChoice{ID: "gnome-terminal", Name: "GNOME 终端"}, cli: "gnome-terminal"},
	{choice: AppChoice{ID: "xfce4-terminal", Name: "Xfce 终端"}, cli: "xfce4-terminal"},
	{choice: AppChoice{ID: "xterm", Name: "xterm"}, cli: "xterm"},
	{choice: AppChoice{ID: "x-terminal-emulator", Name: "系统终端"}, cli: "x-terminal-emulator"},
}

// editorSpecs 是编辑器候选表，顺序即默认优先级。
var editorSpecs = []appSpec{
	{choice: AppChoice{ID: "vscode", Name: "VS Code"}, cli: "code"},
	{choice: AppChoice{ID: "cursor", Name: "Cursor"}, cli: "cursor"},
	{choice: AppChoice{ID: "zed", Name: "Zed"}, cli: "zed"},
	{choice: AppChoice{ID: "subl", Name: "Sublime Text"}, cli: "subl"},
	{choice: AppChoice{ID: "kate", Name: "Kate"}, cli: "kate"},
	{choice: AppChoice{ID: "gnome-text-editor", Name: "文本编辑器"}, cli: "gnome-text-editor"},
	{choice: AppChoice{ID: "gedit", Name: "gedit"}, cli: "gedit"},
	{choice: AppChoice{ID: "mousepad", Name: "Mousepad"}, cli: "mousepad"},
	{choice: AppChoice{ID: "xed", Name: "Xed"}, cli: "xed"},
}

// appExists 在 Linux 上不按 .app 探测，恒返回 false。
func appExists(appProbe, string) bool { return false }

// openTargetArgv 返回用系统默认程序打开路径 / 链接的命令（Linux：xdg-open）。
func openTargetArgv(path string) (string, []string) {
	return "xdg-open", []string{path}
}

// terminalDirArgv 构造「在该终端打开目录」的命令。
// 支持目录参数的终端直接传参；其余终端经 sh -c 切换目录后启动用户 shell。
func terminalDirArgv(c AppChoice, dir string) (string, []string) {
	if c.bin != "" {
		switch c.ID {
		case "kitty":
			return c.bin, []string{"--directory", dir}
		case "ghostty", "foot":
			return c.bin, []string{"--working-directory=" + dir}
		case "alacritty":
			return c.bin, []string{"--working-directory", dir}
		case "wezterm":
			return c.bin, []string{"start", "--cwd", dir}
		case "konsole":
			return c.bin, []string{"--workdir", dir}
		case "gnome-terminal", "xfce4-terminal":
			return c.bin, []string{"--working-directory=" + dir}
		}
		return c.bin, append([]string{"-e"}, shellInDirArgv(dir)...)
	}
	// 探测为空时的兜底：Debian 系的通用终端入口。
	return "x-terminal-emulator", append([]string{"-e"}, shellInDirArgv(dir)...)
}

// terminalSSHArgv 构造「在该终端打开 ssh 会话」的命令。
// 各终端把 ssh 作为前台命令执行；探测为空时用 x-terminal-emulator。
func terminalSSHArgv(c AppChoice, target remote.RemoteTarget) (string, []string) {
	argv := sshInteractArgv(target) // ["ssh", (-p N), host]
	if c.bin != "" {
		switch c.ID {
		case "kitty":
			return c.bin, append([]string{"+kitten"}, argv...)
		case "wezterm":
			return c.bin, append([]string{"start", "--"}, argv...)
		case "gnome-terminal":
			return c.bin, append([]string{"--"}, argv...)
		case "xfce4-terminal":
			return c.bin, append([]string{"-x"}, argv...)
		}
		return c.bin, append([]string{"-e"}, argv...)
	}
	return "x-terminal-emulator", append([]string{"-e"}, argv...)
}

// editorFileArgv 构造「用该编辑器打开文件（或目录）」的命令。
func editorFileArgv(c AppChoice, path string) (string, []string) {
	if c.bin != "" {
		return c.bin, []string{path}
	}
	// 探测为空时的系统兜底：交给 xdg-open 处理。
	return "xdg-open", []string{path}
}

// shellInDirArgv 返回在 dir 中启动用户 shell 的参数，
// 供不支持目录参数的终端跟在 -e 之后执行。
func shellInDirArgv(dir string) []string {
	return []string{"sh", "-c", "cd " + remote.QuoteShell(dir) + ` && exec "${SHELL:-sh}"`}
}
