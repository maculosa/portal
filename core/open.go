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
	run    runner // 命令执行，生产为 execRunner
	editor string // 「用编辑器打开」使用的命令
}

// NewOpener 返回用系统命令打开路径的 Opener。
// editor 为「用编辑器打开」的命令（如 code、cursor），空串时回落为 code。
func NewOpener(editor string) Opener {
	if editor == "" {
		editor = defaultEditor
	}
	return &opener{run: execRunner, editor: editor}
}

// Open 按 kind 打开 path：
//   - KindFinder：在文件管理器中显示（macOS：open）
//   - KindTerminal：在该目录打开 WezTerm（wezterm start --cwd <path>）
//   - KindEditor：用配置的编辑器命令打开
//
// 命令启动失败（如程序未安装）返回错误，调用方应提示用户。
func (o *opener) Open(kind OpenKind, path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), openTimeout)
	defer cancel()

	switch kind {
	case KindFinder:
		_, err := o.run(ctx, "open", path)
		return err
	case KindTerminal:
		_, err := o.run(ctx, "wezterm", "start", "--cwd", path)
		return err
	case KindEditor:
		_, err := o.run(ctx, o.editor, path)
		return err
	}
	return fmt.Errorf("core: unknown open kind %q", kind)
}
