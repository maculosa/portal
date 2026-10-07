//go:build unix

package core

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
	cmd := exec.Command("/bin/sh", "-c", command)
	cmd.Dir = dir
	cmd.Env = withLoginPATH(os.Environ(), r.loginPATH())
	if len(env) > 0 {
		cmd.Env = append(cmd.Env, env...)
	}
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
	go func() {
		scanLines(pr, onLine)
		_ = pr.Close()
	}()
	go func() {
		err := cmd.Wait() // 等到所有输出复制完成
		_ = pw.Close()    // 让读取协程读到 EOF 后收尾
		code, stopped := exitResult(err, s.stopped.Load())
		onExit(code, stopped)
		close(s.done)
	}()
	return s, nil
}

// loginPATH 返回登录 shell 的 PATH（只解析一次）。
// 从 Finder/Dock 启动的应用，其环境里的 PATH 往往缺少 Homebrew、版本管理等目录，
// 而任务应当跑在用户的开发环境里。
func (r *shellRunner) loginPATH() string {
	r.pathOnce.Do(func() {
		out, err := exec.Command("/bin/sh", "-lc", `printf %s "$PATH"`).Output()
		if err == nil {
			r.path = strings.TrimSpace(string(out))
		}
	})
	return r.path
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
