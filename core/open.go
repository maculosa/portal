package core

import (
	"context"
	"fmt"
	"time"
)

// openTimeout 是打开外部程序命令的超时。
const openTimeout = 5 * time.Second

// defaultEditor 是未配置编辑器时使用的命令。
const defaultEditor = "code"

// opener 是 Opener 的生产实现，用系统命令打开路径。
type opener struct {
	run    runner  // 命令执行，生产为 execRunner（等待结束，带超时）
	launch starter // 驻留程序的分离启动，生产为 execStart
	editor string  // 「用编辑器打开」使用的命令
}

// NewOpener 返回用系统命令打开路径的 Opener。
// editor 为「用编辑器打开」的命令（如 code、cursor），空串时回落为 code。
func NewOpener(editor string) Opener {
	if editor == "" {
		editor = defaultEditor
	}
	return &opener{run: execRunner, launch: execStart, editor: editor}
}

// Open 按 kind 打开 path：
//   - KindFinder：在文件管理器中显示（macOS：open）
//   - KindTerminal：在该目录打开 WezTerm（wezterm start --cwd <path>）
//   - KindEditor：用配置的编辑器命令打开
//   - KindURL：用系统默认浏览器打开链接（macOS：open <url>）
//
// 命令启动失败（如程序未安装）返回错误，调用方应提示用户。
func (o *opener) Open(kind OpenKind, path string) error {
	switch kind {
	case KindFinder, KindURL:
		return o.runShort("open", path)
	case KindEditor:
		return o.runShort(o.editor, path)
	case KindTerminal:
		// wezterm start 会打开窗口并继续驻留（GUI 本身或 mux 客户端），
		// 因此分离启动：等待式执行会在 5 秒超时后杀掉它，窗口随之关闭。
		return o.launch("wezterm", "start", "--cwd", path)
	}
	return fmt.Errorf("core: unknown open kind %q", kind)
}

// runShort 执行一个快速返回的外部命令，超时即终止。
func (o *opener) runShort(name, path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), openTimeout)
	defer cancel()
	_, err := o.run(ctx, name, path)
	return err
}
