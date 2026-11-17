//go:build !darwin && !linux && !windows

// 文件：apps_other.go
// 功能：尚未适配的平台上保持可编译的最小实现。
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

// terminalSpecs / editorSpecs 在未适配的平台上为空，由界面回退系统默认。
var (
	terminalSpecs []appSpec
	editorSpecs   []appSpec
)

// appExists 在未适配的平台上恒返回 false。
func appExists(appProbe, string) bool { return false }

// openTargetArgv 在未适配的平台上沿用 open 命令。
func openTargetArgv(path string) (string, []string) { return "open", []string{path} }

// terminalDirArgv 在未适配的平台上直接打开目录。
func terminalDirArgv(c AppChoice, dir string) (string, []string) {
	if c.bin != "" {
		return c.bin, []string{dir}
	}
	return "open", []string{dir}
}

// terminalSSHArgv 在未适配的平台上把 ssh 参数交给终端或系统打开器。
func terminalSSHArgv(c AppChoice, target remote.RemoteTarget) (string, []string) {
	argv := sshInteractArgv(target)
	if c.bin != "" {
		return c.bin, argv
	}
	return "open", argv
}

// editorFileArgv 在未适配的平台上直接打开文件。
func editorFileArgv(c AppChoice, path string) (string, []string) {
	if c.bin != "" {
		return c.bin, []string{path}
	}
	return "open", []string{path}
}
