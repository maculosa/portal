//go:build darwin

// 文件：apps_darwin.go
// 功能：macOS 上的外部应用候选表与打开命令构造。
// 作者：Portal
// 日期：2026-11-15

package dock

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/remote"
)

// terminalSpecs 是终端候选表，顺序即默认优先级；
// 系统终端（Terminal.app）恒可用，作为兜底。
var terminalSpecs = []appSpec{
	{choice: AppChoice{ID: "wezterm", Name: "WezTerm"}, cli: "wezterm"},
	{choice: AppChoice{ID: "kitty", Name: "kitty"}, cli: "kitty"},
	{choice: AppChoice{ID: "ghostty", Name: "Ghostty"}, cli: "ghostty"},
	{choice: AppChoice{ID: "alacritty", Name: "Alacritty"}, cli: "alacritty"},
	{choice: AppChoice{ID: "iterm2", Name: "iTerm2"}, app: "iTerm"},
	{choice: AppChoice{ID: "terminal", Name: "系统终端"}, app: "Terminal"},
}

// editorSpecs 是编辑器候选表，顺序即默认优先级；
// 文本编辑（TextEdit.app）恒可用，作为兜底。
var editorSpecs = []appSpec{
	{choice: AppChoice{ID: "vscode", Name: "VS Code"}, cli: "code", app: "Visual Studio Code"},
	{choice: AppChoice{ID: "cursor", Name: "Cursor"}, cli: "cursor", app: "Cursor"},
	{choice: AppChoice{ID: "zed", Name: "Zed"}, cli: "zed", app: "Zed"},
	{choice: AppChoice{ID: "subl", Name: "Sublime Text"}, cli: "subl", app: "Sublime Text"},
	{choice: AppChoice{ID: "nova", Name: "Nova"}, app: "Nova"},
	{choice: AppChoice{ID: "bbedit", Name: "BBEdit"}, app: "BBEdit"},
	{choice: AppChoice{ID: "textedit", Name: "文本编辑"}, app: "TextEdit"},
}

// Only these known executables inside the selected bundle may be used. Never probe
// PATH or another installation as a fallback. Keep the bundle itself in ExternalApp.Path.
var terminalBundleProfiles = []struct {
	launcher string
	bin      string
	name     string
}{
	{"macos-terminal", "Terminal", "系统终端"},
	{"macos-iterm2", "iTerm2", "iTerm2"},
	{"macos-wezterm", "wezterm", "WezTerm"},
	{"macos-kitty", "kitty", "kitty"},
	{"macos-ghostty", "ghostty", "Ghostty"},
	{"macos-alacritty", "alacritty", "Alacritty"},
}

func selectedApp(kind AppKind, path string) (domain.ExternalApp, error) {
	app := defaultSelectedApp(kind, path)
	if kind != AppTerminal || !strings.EqualFold(filepath.Ext(filepath.Base(path)), ".app") {
		return app, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return domain.ExternalApp{}, err
	}
	if !info.IsDir() {
		return app, nil
	}
	for _, profile := range terminalBundleProfiles {
		bin := filepath.Join(path, "Contents", "MacOS", profile.bin)
		if _, err := resolveCustomAppPath(AppTerminal, bin); err != nil {
			continue
		}
		app.Name, app.Launcher = profile.name, profile.launcher
		app.OpenArgs, app.SSHArgs = terminalTemplates(profile.bin)
		if profile.launcher == "macos-terminal" || profile.launcher == "macos-iterm2" {
			app.OpenArgs, app.SSHArgs = []string{"{path}"}, []string{"{command}"}
		}
		return app, nil
	}
	return domain.ExternalApp{}, fmt.Errorf("不支持的终端应用包 %q：未找到可执行的 Terminal、iTerm2、WezTerm、kitty、Ghostty 或 Alacritty 启动入口", path)
}

// customLauncherArgv receives a validated profile. A nil target means directory open.
func customLauncherArgv(app domain.ExternalApp, path string, target *remote.RemoteTarget) (string, []string, error) {
	for _, profile := range terminalBundleProfiles {
		if app.Launcher != profile.launcher {
			continue
		}
		if profile.launcher == "macos-terminal" || profile.launcher == "macos-iterm2" {
			if target == nil {
				return "/usr/bin/open", []string{"-a", app.Path, "--", path}, nil
			}
			// Only a fully escaped application-path literal enters script source. The
			// shell command is passed as argv, and every ssh argument is shell-quoted.
			action := "do script (item 1 of argv)"
			if profile.launcher == "macos-iterm2" {
				action = "create window with default profile command (item 1 of argv)"
			}
			script := "on run argv\n tell application \"" + appleScriptEscape(app.Path) + "\"\n  " + action + "\n  activate\n end tell\nend run"
			command := customSSHArgs(app, *target)
			for i, arg := range command {
				command[i] = remote.QuoteShell(arg)
			}
			return "/usr/bin/osascript", []string{"-e", script, "--", strings.Join(command, " ")}, nil
		}
		bin := filepath.Join(app.Path, "Contents", "MacOS", profile.bin)
		if target != nil {
			return bin, customSSHArgs(app, *target), nil
		}
		return bin, customOpenArgs(app, path), nil
	}
	return "", nil, fmt.Errorf("不支持的启动配置：%q", app.Launcher)
}

// appExists 判断 .app 是否安装：依次查 /Applications、系统目录与 ~/Applications。
func appExists(p appProbe, name string) bool {
	paths := []string{
		"/Applications/" + name + ".app",
		"/System/Applications/" + name + ".app",
		"/System/Applications/Utilities/" + name + ".app",
	}
	if p.home != "" {
		paths = append(paths, filepath.Join(p.home, "Applications", name+".app"))
	}
	for _, path := range paths {
		if _, err := p.stat(path); err == nil {
			return true
		}
	}
	return false
}

// openTargetArgv 返回用系统默认程序打开路径 / 链接的命令（macOS：open）。
func openTargetArgv(path string) (string, []string) {
	return "open", []string{path}
}

// terminalDirArgv 构造「在该终端打开目录」的命令。
// CLI 型用各自的目录参数；App 型用 open -a 打开目录。
func terminalDirArgv(c AppChoice, dir string) (string, []string) {
	if c.bin != "" {
		switch c.ID {
		case "kitty":
			return c.bin, []string{"--directory", dir}
		case "ghostty":
			return c.bin, []string{"--working-directory=" + dir}
		case "alacritty":
			return c.bin, []string{"--working-directory", dir}
		case "wezterm":
			return c.bin, []string{"start", "--cwd", dir}
		}
	}
	if c.app != "" {
		return "open", []string{"-a", c.app, dir}
	}
	// 探测为空时的系统兜底：用系统终端打开目录。
	return "open", []string{"-a", "Terminal", dir}
}

// terminalSSHArgv 构造「在该终端打开 ssh 会话」的命令。
// CLI 型把 ssh 交给终端执行；iTerm2 与系统终端经 osascript 执行（首次会弹出
// 「控制终端」授权，属预期）。
func terminalSSHArgv(c AppChoice, target remote.RemoteTarget) (string, []string) {
	if c.bin != "" {
		argv := sshInteractArgv(target) // ["ssh", (-p N), host]
		switch c.ID {
		case "kitty":
			return c.bin, append([]string{"+kitten"}, argv...)
		case "ghostty", "alacritty":
			return c.bin, append([]string{"-e"}, argv...)
		case "wezterm":
			return c.bin, append([]string{"start", "--"}, argv...)
		}
	}
	line := appleScriptEscape(sshLine(target))
	switch c.ID {
	case "iterm2":
		script := `tell application "iTerm" to create window with default profile command "` + line + `"`
		return "osascript", []string{"-e", script}
	default:
		// 系统终端与探测为空时的兜底：do script 自动开窗，再激活到前台。
		script := `tell application "Terminal" to do script "` + line + `"` + "\n" +
			`tell application "Terminal" to activate`
		return "osascript", []string{"-e", script}
	}
}

// editorFileArgv 构造「用该编辑器打开文件（或目录）」的命令。
func editorFileArgv(c AppChoice, path string) (string, []string) {
	if c.bin != "" {
		return c.bin, []string{path}
	}
	if c.app != "" {
		return "open", []string{"-a", c.app, path}
	}
	// 探测为空时的系统兜底：交给系统默认处理。
	return "open", []string{path}
}

// sshLine 返回 AppleScript 里要执行的 ssh 命令行文本：ssh [-p N] '<host>'。
func sshLine(target remote.RemoteTarget) string {
	line := "ssh"
	if target.Port > 0 {
		line += " -p " + strconv.Itoa(target.Port)
	}
	return line + " " + remote.QuoteShell(target.HostString())
}

// appleScriptEscape escapes data for an AppleScript string literal, including line breaks.
func appleScriptEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`).Replace(s)
}
