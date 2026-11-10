// 文件：command.go
// 功能：外部命令执行的两种形态——等待结果取 stdout（Command）与只启动不等待（Start），
//       供 platform 下各子包（gitx / dock / remote）共用。
// 作者：Portal
// 日期：2026-11-10

package exec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
)

// Command 执行外部命令并返回标准输出；失败时把 stderr 并入错误信息。
//
// 参数：
//   - ctx：用于超时与取消的上下文；
//   - name：可执行文件名或路径；
//   - args：命令行参数。
//
// 返回：标准输出字节与错误。
func Command(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.Output()
	if err == nil {
		return out, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		return nil, fmt.Errorf("%s: %w: %s", name, err, bytes.TrimSpace(exit.Stderr))
	}
	return nil, fmt.Errorf("%s: %w", name, err)
}

// Start 启动外部程序后立刻返回：只报告是否启动成功，不等进程结束，也不在超时后终止它。
// 适用于会长时间驻留的程序，如 wezterm start（它打开的窗口随该进程存活）。
//
// 参数：
//   - name：可执行文件名或路径；
//   - args：命令行参数。
//
// 返回：启动失败时的错误。
func Start(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	go func() { _ = cmd.Wait() }() // 回收子进程，但不等待、不终止它
	return nil
}
