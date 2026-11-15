//go:build windows

// 文件：apps_windows.go
// 功能：Windows 上的外部应用候选表与打开命令构造。
// 作者：Portal
// 日期：2026-11-15

package dock

import (
	"strings"

	"cc.banmao.portal/portal/internal/platform/remote"
)

// terminalSpecs 是终端候选表，顺序即默认优先级。
// cmd.exe 由系统自带，作为兜底；Windows Terminal 与 PowerShell 7 更现代，优先探测。
var terminalSpecs = []appSpec{
	{choice: AppChoice{ID: "wt", Name: "Windows Terminal"}, cli: "wt"},
	{choice: AppChoice{ID: "pwsh", Name: "PowerShell 7"}, cli: "pwsh"},
	{choice: AppChoice{ID: "powershell", Name: "Windows PowerShell"}, cli: "powershell"},
	{choice: AppChoice{ID: "cmd", Name: "命令提示符"}, cli: "cmd"},
}

// editorSpecs 是编辑器候选表，顺序即默认优先级。
// 记事本由系统自带，作为兜底。
var editorSpecs = []appSpec{
	{choice: AppChoice{ID: "vscode", Name: "VS Code"}, cli: "code"},
	{choice: AppChoice{ID: "cursor", Name: "Cursor"}, cli: "cursor"},
	{choice: AppChoice{ID: "zed", Name: "Zed"}, cli: "zed"},
	{choice: AppChoice{ID: "subl", Name: "Sublime Text"}, cli: "subl"},
	{choice: AppChoice{ID: "notepadpp", Name: "Notepad++"}, cli: "notepad++"},
	{choice: AppChoice{ID: "notepad", Name: "记事本"}, cli: "notepad"},
}

// appExists 在 Windows 上不按安装目录探测，恒返回 false（候选表统一走 PATH）。
func appExists(appProbe, string) bool { return false }

// openTargetArgv 返回用系统默认程序打开路径 / 链接的命令。
// 经 rundll32 的 FileProtocolHandler 打开，而不是 `cmd /c start`：
// Go 只给含空格的参数加引号，URL 里的 `&` 会被 cmd 当成命令分隔符截断；
// rundll32 按普通参数解析，含 `&` 的链接与路径都能完整传递。
func openTargetArgv(path string) (string, []string) {
	return "rundll32.exe", []string{"url.dll,FileProtocolHandler", path}
}

// terminalDirArgv 构造「在该终端打开目录」的命令。
// 各终端用各自的目录参数；探测为空时回落到 cmd.exe。
func terminalDirArgv(c AppChoice, dir string) (string, []string) {
	if c.bin != "" {
		switch c.ID {
		case "wt":
			return c.bin, []string{"-d", dir}
		case "pwsh", "powershell":
			return c.bin, []string{"-NoExit", "-Command", psSetLocation(dir)}
		case "cmd":
			return c.bin, []string{"/K", "cd", "/d", dir}
		}
	}
	return "cmd.exe", []string{"/K", "cd", "/d", dir}
}

// terminalSSHArgv 构造「在该终端打开 ssh 会话」的命令。
// 交互式会话需要允许输密码，与远端执行链路不同，这里不加 BatchMode / 超时。
func terminalSSHArgv(c AppChoice, target remote.RemoteTarget) (string, []string) {
	argv := sshInteractArgv(target) // ["ssh", (-p N), host]
	if c.bin != "" {
		switch c.ID {
		case "wt":
			return c.bin, argv
		case "pwsh", "powershell":
			return c.bin, []string{"-NoExit", "-Command", windowsJoin(argv)}
		case "cmd":
			return c.bin, []string{"/K", windowsJoin(argv)}
		}
	}
	return "cmd.exe", []string{"/K", windowsJoin(argv)}
}

// editorFileArgv 构造「用该编辑器打开文件（或目录）」的命令。
func editorFileArgv(c AppChoice, path string) (string, []string) {
	if c.bin != "" {
		// VS Code 等编辑器的入口是 .cmd 批处理，不能直接 CreateProcess，
		// 需要经 cmd.exe 解释；直接可执行文件则原样启动。
		if needsCmdWrap(c.bin) {
			return "cmd.exe", []string{"/d", "/c", c.bin, path}
		}
		return c.bin, []string{path}
	}
	// 探测为空时的系统兜底：交给系统默认程序（同样避开 cmd 的 & 分隔）。
	return "rundll32.exe", []string{"url.dll,FileProtocolHandler", path}
}

// needsCmdWrap 报告可执行文件是否必须经 cmd.exe 解释（批处理入口）。
func needsCmdWrap(path string) bool {
	lower := strings.ToLower(path)
	return strings.HasSuffix(lower, ".cmd") || strings.HasSuffix(lower, ".bat")
}

// psSetLocation 返回 PowerShell 把当前目录切到 dir 的命令片段。
// 路径用单引号包裹，内部的单引号按 PowerShell 规则写成两个。
func psSetLocation(dir string) string {
	return "Set-Location -LiteralPath '" + strings.ReplaceAll(dir, "'", "''") + "'"
}

// windowsJoin 把参数拼成一条命令行文本，供 cmd /K 或 PowerShell -Command 使用。
// 含空格或为空的参数用双引号包裹，内部的引号与反斜杠按 Windows 命令行规则转义。
func windowsJoin(argv []string) string {
	parts := make([]string, 0, len(argv))
	for _, arg := range argv {
		parts = append(parts, quoteWindowsArg(arg))
	}
	return strings.Join(parts, " ")
}

// quoteWindowsArg 按需要给单个参数加引号（与 os/exec 的 Windows 转义规则一致）。
func quoteWindowsArg(arg string) string {
	if arg != "" && !strings.ContainsAny(arg, " \t\"") {
		return arg
	}
	var b strings.Builder
	b.WriteByte('"')
	backslashes := 0
	for _, r := range arg {
		switch r {
		case '\\':
			backslashes++
		case '"':
			// 引号前的反斜杠数量需要翻倍，再加一个转义引号的反斜杠。
			b.WriteString(strings.Repeat(`\`, backslashes*2+1))
			b.WriteByte('"')
			backslashes = 0
		default:
			b.WriteString(strings.Repeat(`\`, backslashes))
			backslashes = 0
			b.WriteRune(r)
		}
	}
	b.WriteString(strings.Repeat(`\`, backslashes*2))
	b.WriteByte('"')
	return b.String()
}
