package dock

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"cc.banmao.portal/portal/internal/domain"
	execpkg "cc.banmao.portal/portal/internal/platform/exec"
)

// openTimeout 是打开外部程序命令的超时。
const openTimeout = 5 * time.Second

// opener 是 Opener 的生产实现，用系统命令打开路径。
type opener struct {
	run     runner  // 命令执行，生产为 execpkg.Command（等待结束，带超时）
	launch  starter // 驻留程序的分离启动，生产为 execpkg.Start
	chooser AppChooser
}

// NewOpener 返回用系统命令打开路径的 Opener。
// chooser 提供当前选择的终端与编辑器（每次打开时查询，设置改动立即生效）。
func NewOpener(chooser AppChooser) Opener {
	return &opener{run: execpkg.Command, launch: execpkg.Start, chooser: chooser}
}

// Open 按 kind 打开 path：
//   - KindFinder：在文件管理器中显示（macOS：open；Linux：xdg-open；Windows：rundll32）
//   - KindTerminal：用当前选择的终端在该目录打开（CLI 型直启；App 型 open -a）
//   - KindEditor：用当前选择的编辑器打开
//   - KindURL：用系统默认浏览器打开链接（macOS：open；Linux：xdg-open；Windows：rundll32）
//
// 命令启动失败（如程序未安装）返回错误，调用方应提示用户。
func (o *opener) Open(kind OpenKind, path string) error {
	switch kind {
	case KindFinder, KindURL:
		name, argv := openTargetArgv(path)
		return o.runShort(name, argv...)
	case KindEditor:
		choice := o.chooser.Editor()
		if choice.Custom != nil {
			return o.openCustom(AppEditor, *choice.Custom, path)
		}
		// 编辑器与终端一样是驻留程序（如 Windows 记事本会一直开着窗口），
		// 等待式执行会在超时后杀掉它，因此同样分离启动。
		name, argv := editorFileArgv(choice, path)
		return o.launch(name, argv...)
	case KindTerminal:
		choice := o.chooser.Terminal()
		if choice.Custom != nil {
			return o.openCustom(AppTerminal, *choice.Custom, path)
		}
		// 终端窗口随终端进程存活，因此分离启动：
		// 等待式执行会在超时后杀掉进程，窗口随之关闭。
		name, argv := terminalDirArgv(choice, path)
		return o.launch(name, argv...)
	}
	return fmt.Errorf("platform: unknown open kind %q", kind)
}

func (o *opener) openCustom(kind AppKind, app domain.ExternalApp, path string) error {
	app, err := ValidateCustomApp(kind, app)
	if err != nil {
		return err
	}
	if strings.ContainsRune(path, 0) {
		return fmt.Errorf("打开路径不能包含 NUL 字符")
	}
	if app.Launcher != "" {
		name, argv, err := customLauncherArgv(app, path, nil)
		if err != nil {
			return err
		}
		return o.launch(name, argv...)
	}
	argv := customOpenArgs(app, path)
	if kind == AppEditor && runtime.GOOS == "darwin" && strings.EqualFold(filepath.Ext(filepath.Base(app.Path)), ".app") {
		info, err := os.Stat(app.Path)
		if err != nil {
			return fmt.Errorf("无法访问编辑器应用包：%w", err)
		}
		if info.IsDir() {
			if len(app.OpenArgs) == 1 && app.OpenArgs[0] == "{path}" {
				return o.launch("open", "-a", app.Path, path)
			}
			return o.launch("open", append([]string{"-a", app.Path, "--args"}, argv...)...)
		}
	}
	return o.launch(app.Path, argv...)
}

// runShort 执行一个快速返回的外部命令，超时即终止。
func (o *opener) runShort(name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), openTimeout)
	defer cancel()
	_, err := o.run(ctx, name, args...)
	return err
}
