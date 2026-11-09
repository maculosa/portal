//go:build unix

package platform

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// shellRunner 用系统 shell 执行任务。
type shellRunner struct {
	pathOnce sync.Once // 登录 PATH 只解析一次
	path     string    // 登录 shell 的 PATH
}

// Start 见 Runner 接口说明：命令经 `/bin/sh -c` 执行，进程独立成组便于整组终止。
func (r *shellRunner) Start(dir, command string, env []string,
	onLine func(line string), onExit func(code int, stopped bool)) (Session, error) {

	// 用非登录 shell 执行：登录 shell 每次都会重新读 profile，既慢又会把
	// profile 的输出（错误、版本管理横幅）混进任务输出；PATH 另行覆盖。
	base := withLoginPATH(os.Environ(), r.loginPATH())
	if len(env) > 0 {
		base = append(base, env...)
	}
	return execArgv([]string{"/bin/sh", "-c", command}, dir, base, onLine, onExit)
}

// execArgv 是本地 shell 与远端 ssh 共用的执行引擎：启动 argv，
// 把 stdout 与 stderr 合并后逐行交给 onLine，进程结束时交给 onExit。
//
// 参数：
//   - argv：命令及参数，直接交给 exec.Command，不经本地 shell；
//   - dir：子进程工作目录，空表示继承当前目录；
//   - env：完整环境变量（含 PATH 覆盖与追加项），nil 表示继承；
//   - onLine、onExit：见 Runner.Start 的说明，来自其他协程。
//
// 返回的 Session 可用于整组终止；启动失败原样返回错误。
func execArgv(argv []string, dir string, env []string,
	onLine func(line string), onExit func(code int, stopped bool)) (Session, error) {

	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = env
	// 独立进程组：停止时能连同子进程（如 npm 起的 node）一起终止。
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	// 一个管道合并 stdout 与 stderr，读取协程按到达顺序切行。
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw

	if err := cmd.Start(); err != nil {
		_ = pw.Close()
		_ = pr.Close()
		return nil, err
	}

	s := &session{cmd: cmd, pgid: cmd.Process.Pid, done: make(chan struct{})}
	// 读取协程：逐行投递；投递完成后关闭 readDone，供退出协程等待。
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

// execTool 在 Unix 上以本地进程组方式运行外部工具（ssh、rsync 等）：
// 停止即杀掉本地进程组（对 ssh 是「断开连接」，对 rsync 是「中断传输」）。
func execTool(argv []string, onLine func(line string), onExit func(code int, stopped bool)) (Session, error) {
	return execArgv(argv, "", nil, onLine, onExit)
}

// loginPATH 返回用户登录 shell 的 PATH（只解析一次）。
// 从 Finder/Dock 启动的应用，其环境里的 PATH 往往缺少 Homebrew、版本管理等目录，
// 而任务应当跑在用户的开发环境里。
func (r *shellRunner) loginPATH() string {
	r.pathOnce.Do(func() {
		r.path = resolveLoginPATH()
	})
	return r.path
}

// pathProbeTimeout 是解析 PATH 的等待上限：交互式 shell 会执行 .zshrc 里的插件与
// 版本管理脚本，个别环境较慢；超时就换下一个候选 shell，避免启动卡住。
const pathProbeTimeout = 8 * time.Second

// 标记包住 PATH 输出，避免 profile 打印的横幅或错误混进结果。
const (
	pathMarkBegin = "__PORTAL_PATH_BEGIN__"
	pathMarkEnd   = "__PORTAL_PATH_END__"
)

// loginShells 返回解析 PATH 时依次尝试的 shell：用户默认 shell 优先，
// 其次常见 shell，最后 /bin/sh。
//
// 说明：pnpm setup、fnm、nvm 等通常把 PATH 追加到 .zshrc，只有交互式 shell 才会读到，
// 因此不能只用 `/bin/sh -lc`（它读的是 /etc/profile 与 ~/.profile）。
func loginShells() []string {
	seen := make(map[string]bool)
	var out []string
	add := func(path string) {
		if path == "" || seen[path] {
			return
		}
		seen[path] = true
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			return
		}
		out = append(out, path)
	}
	add(os.Getenv("SHELL"))
	for _, path := range []string{"/bin/zsh", "/bin/bash", "/bin/sh"} {
		add(path)
	}
	return out
}

// resolveLoginPATH 依次用候选 shell 解析 PATH，返回第一个成功的结果；
// 全部失败时返回空串（调用方保持原环境）。
func resolveLoginPATH() string {
	for _, shell := range loginShells() {
		if path := shellPATH(shell); path != "" {
			return path
		}
	}
	return ""
}

// shellPATH 以交互式登录模式启动 shell 读取 PATH。
//
// 参数：
//   - shell：shell 可执行文件路径。
//
// 返回：PATH 的值；启动失败、超时或输出里没有标记时返回空串。
func shellPATH(shell string) string {
	script := `printf '%s%s%s' "` + pathMarkBegin + `" "$PATH" "` + pathMarkEnd + `"`
	cmd := exec.Command(shell, "-ilc", script)
	cmd.Stderr = io.Discard
	out, err := cmd.StdoutPipe()
	if err != nil {
		return ""
	}
	if err := cmd.Start(); err != nil {
		return ""
	}
	done := make(chan []byte, 1)
	go func() {
		data, _ := io.ReadAll(out)
		done <- data
	}()
	select {
	case data := <-done:
		_ = cmd.Wait()
		return pathBetween(string(data))
	case <-time.After(pathProbeTimeout):
		_ = cmd.Process.Kill()
		go func() { _ = cmd.Wait() }() // 回收进程，避免僵尸
		return ""
	}
}

// pathBetween 取标记之间的内容并去掉首尾空白。
func pathBetween(text string) string {
	i := strings.Index(text, pathMarkBegin)
	if i < 0 {
		return ""
	}
	text = text[i+len(pathMarkBegin):]
	j := strings.Index(text, pathMarkEnd)
	if j < 0 {
		return ""
	}
	return strings.TrimSpace(text[:j])
}

// withLoginPATH 用登录 shell 的 PATH 覆盖环境里的 PATH（path 为空时原样返回）。
func withLoginPATH(env []string, path string) []string {
	if path == "" {
		return env
	}
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			continue // 丢掉应用自己的 PATH
		}
		out = append(out, kv)
	}
	return append(out, "PATH="+path)
}

// session 是一次运行中的任务进程。
type session struct {
	cmd     *exec.Cmd
	pgid    int           // 进程组 ID（等于首进程 PID）
	done    chan struct{} // 进程结束后关闭
	stopped atomic.Bool   // 是否被主动停止
}

// Stop 见 Session 接口说明。
func (s *session) Stop() {
	s.stopped.Store(true)
	_ = syscall.Kill(-s.pgid, syscall.SIGTERM) // 负号：发给整个进程组
	go func() {
		select {
		case <-s.done:
		case <-time.After(taskStopGrace):
			_ = syscall.Kill(-s.pgid, syscall.SIGKILL)
		}
	}()
}

// exitResult 归纳退出情况：被停止记 -1，其余取退出码。
func exitResult(err error, stopped bool) (code int, wasStopped bool) {
	if stopped {
		return -1, true
	}
	if err == nil {
		return 0, false
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), false
	}
	return -1, false
}
