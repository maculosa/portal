//go:build windows

// 文件：run_windows.go
// 功能：Windows 上的任务执行实现：用 cmd.exe 运行命令，taskkill 终止整棵进程树。
// 作者：Portal
// 日期：2026-11-15

package exec

import (
	"io"
	"os"
	"os/exec"
	"strconv"
	"sync/atomic"
	"syscall"
)

// shellRunner 用系统 cmd.exe 执行任务。
//
// Windows 的应用启动环境直接继承系统 PATH，不存在 macOS 从 Dock 启动时
// 缺少 Homebrew / 版本管理目录的问题，因此这里不需要解析登录 shell 的 PATH。
type shellRunner struct{}

// Start 见 Runner 接口说明：命令经 `cmd.exe /d /s /c` 执行，进程独立成组便于整组终止。
//
// 参数：
//   - dir：命令工作目录，空表示继承当前目录；
//   - command：交给 cmd.exe 解释的命令行文本；
//   - env：追加的环境变量，nil 表示继承；
//   - onLine、onExit：见 Runner 接口说明。
//
// 返回：可用于终止的会话；启动失败原样返回错误。
func (r *shellRunner) Start(dir, command string, env []string,
	onLine func(line string), onExit func(code int, stopped bool)) (Session, error) {

	// chcp 65001 把控制台代码页切到 UTF-8：cmd.exe 默认按系统代码页（中文为 GBK）
	// 输出，直接按 UTF-8 读取会得到乱码。
	wrapped := "chcp 65001 >nul & " + command
	name := comspec()
	cmd := exec.Command(name)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP,
		// 自行拼接完整命令行：Go 的参数转义会把命令里的引号写成 \"，
		// 而 cmd.exe 不识别反斜杠转义，会导致带引号的路径无法执行。
		CmdLine: `"` + name + `" /d /s /c "` + wrapped + `"`,
	}
	return runCmd(cmd, dir, env, onLine, onExit)
}

// Tool 在 Windows 上以独立进程组方式运行外部工具（ssh、rsync 等）：
// 停止即终止整棵进程树（对 ssh 是「断开连接」，对 rsync 是「中断传输」）。
func Tool(argv []string, onLine func(line string), onExit func(code int, stopped bool)) (Session, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP,
	}
	return runCmd(cmd, "", nil, onLine, onExit)
}

// runCmd 启动已配置好的命令，把 stdout 与 stderr 合并后逐行交给 onLine，
// 进程结束时交给 onExit。
//
// 参数：
//   - cmd：已设置可执行文件与启动属性的命令；
//   - dir：工作目录，空表示继承；
//   - env：完整环境变量，nil 表示继承；
//   - onLine、onExit：见 Runner 接口说明，来自其他协程。
//
// 返回：可用于终止的会话；启动失败原样返回错误。
func runCmd(cmd *exec.Cmd, dir string, env []string,
	onLine func(line string), onExit func(code int, stopped bool)) (Session, error) {

	cmd.Dir = dir
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}

	// 一个管道合并 stdout 与 stderr，读取协程按到达顺序切行。
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw

	if err := cmd.Start(); err != nil {
		_ = pw.Close()
		_ = pr.Close()
		return nil, err
	}

	s := &session{cmd: cmd, pid: cmd.Process.Pid, done: make(chan struct{})}
	readDone := make(chan struct{})
	go func() {
		scanLines(pr, onLine)
		_ = pr.Close()
		close(readDone)
	}()
	go func() {
		err := cmd.Wait() // 等到 os/exec 的输出复制完成（数据都已写进管道）
		_ = pw.Close()    // 让读取协程读到 EOF
		<-readDone        // 等最后几行都投递完，onExit 才可能晚于它们
		code, stopped := exitResult(err, s.stopped.Load())
		onExit(code, stopped)
		close(s.done)
	}()
	return s, nil
}

// session 是一次运行中的任务进程。
type session struct {
	cmd     *exec.Cmd
	pid     int           // 进程 ID，终止整棵进程树时使用
	done    chan struct{} // 进程结束后关闭
	stopped atomic.Bool   // 是否被主动停止
}

// Stop 见 Session 接口说明。
// Windows 没有可用的优雅终止信号，taskkill /F 直接结束整棵进程树；
// 重复调用是空操作。
func (s *session) Stop() {
	if !s.stopped.CompareAndSwap(false, true) {
		return
	}
	kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(s.pid))
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = kill.Run()
}

// comspec 返回系统命令解释器路径；环境变量缺失时回落到 PATH 里的 cmd.exe。
func comspec() string {
	if path := os.Getenv("COMSPEC"); path != "" {
		return path
	}
	return "cmd.exe"
}
