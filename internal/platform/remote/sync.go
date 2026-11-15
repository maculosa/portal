package remote

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	execpkg "cc.banmao.portal/portal/internal/platform/exec"
)

// SyncOptions 是一次上传的选项。
type SyncOptions struct {
	// Excludes 是 rsync 排除规则，每项一条（--exclude）。
	Excludes []string
	// DeleteExtraneous 为真时删除远端目录里多余的文件（--delete）。
	DeleteExtraneous bool
}

// SyncEngine 用系统 rsync 把本地目录的内容同步到远端目录（经系统 ssh）。
type SyncEngine interface {
	// Start 把 local 目录（绝对路径）的内容同步到 target 的远端目录：
	// 每读到一行输出调用 onLine（rsync 的 stdout 与 stderr 合并，已处理 \r 覆盖），
	// 进程结束时调用 onExit（退出码；被主动停止时 code 为 -1 且 stopped 为 true）。
	// 两个回调都可能来自其他协程，实现方需自行保证并发安全。
	Start(target RemoteTarget, local string, opts SyncOptions,
		onLine func(line string), onExit func(code int, stopped bool)) (execpkg.Session, error)
}

// NewSync 返回经系统 rsync 上传的 SyncEngine。
func NewSync() SyncEngine { return &syncRunner{} }

// syncRunner 用 `rsync` 同步目录；凭据完全交给系统 ssh（密钥、agent、config）。
type syncRunner struct {
	// bin 是 rsync 可执行文件路径；空表示用 PATH 里的 rsync。测试注入假脚本时使用。
	bin string
}

// Start 见 SyncEngine 接口说明：停止即中断本地 rsync 进程组（已上传的文件不回滚）。
func (r *syncRunner) Start(target RemoteTarget, local string, opts SyncOptions,
	onLine func(line string), onExit func(code int, stopped bool)) (execpkg.Session, error) {

	if err := r.check(); err != nil {
		return nil, err
	}
	return execpkg.Tool(syncArgv(r.path(), target, local, opts), onLine, onExit)
}

// check 确认 rsync 可用：未注入路径时按命令名在 PATH 中查找，缺失时返回可操作的中文提示。
func (r *syncRunner) check() error {
	if r.bin != "" {
		return nil
	}
	if _, err := exec.LookPath("rsync"); err != nil {
		return fmt.Errorf("未找到 rsync 命令：%s", rsyncHint())
	}
	return nil
}

// rsyncHint 返回 rsync 缺失时的安装提示。
func rsyncHint() string {
	if runtime.GOOS == "windows" {
		return "请通过 Git for Windows、cwRsync 或 WSL 安装 rsync"
	}
	return "请先安装 rsync"
}

// path 返回 rsync 可执行文件；未注入时用 PATH 里的 rsync。
func (r *syncRunner) path() string {
	if r.bin == "" {
		return "rsync"
	}
	return r.bin
}

// syncArgv 构造一次上传：
//
//	rsync -avz --human-readable [--delete] [--exclude <规则> ...]
//	      -e "<ssh 与连接参数>" <本地目录>/ <[user@]host>:<远端目录>/
//
// 本地与远端路径都补尾斜杠：同步的是「目录的内容」而不是目录本身。
// 只用 rsync 2.6.9 时代就有的选项，新旧版本都能跑（不用 --info=progress2 等新参数）。
func syncArgv(rsync string, target RemoteTarget, local string, opts SyncOptions) []string {
	argv := []string{rsync, "-avz", "--human-readable"}
	if opts.DeleteExtraneous {
		argv = append(argv, "--delete")
	}
	for _, rule := range opts.Excludes {
		if rule = strings.TrimSpace(rule); rule != "" {
			argv = append(argv, "--exclude", rule)
		}
	}
	argv = append(argv, "-e", sshCommand(target))
	return append(argv, localSyncPath(local), sshHost(target)+":"+withSlash(target.Dir))
}

// localSyncPath 返回 rsync 的本地源路径。
// Windows 上统一把反斜杠换成斜杠：rsync 会把 "C:\foo" 里的冒号误判为远程主机分隔符，
// "C:/foo" 才会被识别为本地驱动器路径。
func localSyncPath(local string) string {
	if runtime.GOOS == "windows" {
		local = filepath.ToSlash(local)
	}
	return withSlash(local)
}

// withSlash 给路径补尾斜杠；已是斜杠结尾或为空时原样返回。
func withSlash(path string) string {
	if path == "" || strings.HasSuffix(path, "/") {
		return path
	}
	return path + "/"
}
