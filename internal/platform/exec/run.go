package exec

import (
	"bufio"
	"errors"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// taskStopGrace 是停止任务时从 SIGTERM 到 SIGKILL 的等待时间。
const taskStopGrace = 2 * time.Second

// ErrUnsupported 表示当前平台不支持运行任务。
var ErrUnsupported = errors.New("platform: running tasks is not supported on this platform")

// Session 是一次运行中的任务，用于请求终止。
type Session interface {
	// Stop 请求终止：先向进程组发 SIGTERM，超过 taskStopGrace 再 SIGKILL。
	// 可以重复调用；进程已结束时是空操作。
	Stop()
}

// Runner 启动与终止任务进程。
type Runner interface {
	// Start 在 dir 下执行 command：每读到一行输出调用 onLine（stdout 与 stderr 合并，
	// 已剥离 ANSI 转义并处理过 \r 覆盖），进程结束时调用 onExit。
	// 被主动停止时 code 为 -1、stopped 为 true。
	// 两个回调都可能来自其他协程，实现方需自行保证并发安全。
	Start(dir, command string, env []string,
		onLine func(line string), onExit func(code int, stopped bool)) (Session, error)
}

// NewRunner 返回在系统 shell 中执行命令的 Runner。
func NewRunner() Runner { return &shellRunner{} }

// ansiEscape 匹配 CSI 与 OSC 转义序列（简化处理：覆盖常见的着色与光标控制）。
var ansiEscape = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]|\x1b\\][^\x07\x1b]*(?:\x07|\x1b\\\\)")

// cleanLine 清洗一行输出：去掉行尾换行、剥离 ANSI 转义、\r 只保留最后一次覆盖的内容。
func cleanLine(line string) string {
	line = strings.TrimRight(line, "\r\n")
	if i := strings.LastIndexByte(line, '\r'); i >= 0 {
		line = line[i+1:] // 进度条：只保留最后刷新的那一版
	}
	return ansiEscape.ReplaceAllString(line, "")
}

// scanLines 逐行读取 r，把清洗后的内容交给 onLine，直到流结束。
func scanLines(r io.Reader, onLine func(string)) {
	reader := bufio.NewReader(r)
	for {
		line, err := reader.ReadString('\n')
		if line != "" {
			onLine(cleanLine(line))
		}
		if err != nil {
			return
		}
	}
}

// exitResult 归纳退出情况：被停止记 -1，其余取退出码。各平台实现共用。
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
