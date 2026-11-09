// Package platform 提供 Portal 的领域服务：项目探测（git 状态、技术栈、路径有效性）
// 与在外部程序中打开项目。
//
// 本包只依赖标准库，不依赖 UI 框架；系统交互（选择文件夹、执行命令）经窄接口
// 与函数注入，便于在测试中用记录器替换。
package platform

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
)

// OpenKind 表示「在外部程序中打开」的目标程序。
type OpenKind string

// 支持的打开目标。
const (
	KindFinder   OpenKind = "finder"   // 在文件管理器中显示
	KindTerminal OpenKind = "terminal" // 在终端中打开目录
	KindEditor   OpenKind = "editor"   // 用配置的编辑器命令打开
	KindURL      OpenKind = "url"      // 用系统默认浏览器打开链接（面板地址等）
)

// Picker 选择本地文件夹，生产实现包装系统的目录选择对话框。
type Picker interface {
	// PickFolder 打开选择器并返回所选目录的路径。
	// 用户取消时返回空路径且 err 为 nil；选择器不可用等异常才返回错误。
	PickFolder() (string, error)
}

// Opener 在外部程序中打开路径。
type Opener interface {
	// Open 按 kind 用对应程序打开 path；命令启动失败返回错误，供界面提示。
	Open(kind OpenKind, path string) error
}

// Prober 探测项目的运行时信息。
type Prober interface {
	// Probe 返回 path 的探测结果；可预期的失败写入 Info.Err，不返回错误。
	Probe(path string) Info
}

// runner 抽象外部命令执行，返回标准输出。测试用记录器替换以断言命令与参数。
type runner func(ctx context.Context, name string, args ...string) ([]byte, error)

// starter 分离启动外部程序：只报告是否启动成功，不等进程结束，也不在超时后终止它。
// 适用于会长时间驻留的程序，如 wezterm start（它打开的窗口随该进程存活）。
type starter func(name string, args ...string) error

// execStart 是 starter 的生产实现：启动后立刻返回，退出由独立协程回收。
func execStart(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	go func() { _ = cmd.Wait() }() // 回收子进程，但不等待、不终止它
	return nil
}

// execRunner 是生产实现：执行命令并返回 stdout，失败时把 stderr 并入错误信息。
func execRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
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
