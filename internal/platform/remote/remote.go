package remote

import (
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	execpkg "cc.banmao.portal/portal/internal/platform/exec"
)

// RemoteTarget 描述一次远端执行的目标。
type RemoteTarget struct {
	// Host 必填：ssh 目标（~/.ssh/config 别名，或 user@host 形式）。
	Host string
	// Port 是 ssh 端口；0 表示由 ssh 决定（含配置文件里的 Port）。
	Port int
	// User 是登录用户；空表示由 Host 或 ssh 配置决定。
	User string
	// Dir 非空时，远端命令先 cd 到该目录再执行。
	Dir string
}

// RemoteRunner 通过系统 ssh 在远端执行命令。
type RemoteRunner interface {
	// Start 在 target 上执行 command：每读到一行输出调用 onLine（stdout 与 stderr 合并），
	// 进程结束时调用 onExit（退出码；被主动停止时 code 为 -1 且 stopped 为 true）。
	// 两个回调都可能来自其他协程，实现方需自行保证并发安全。
	Start(target RemoteTarget, command string,
		onLine func(line string), onExit func(code int, stopped bool)) (execpkg.Session, error)
}

// NewRemote 返回经系统 ssh 执行的 RemoteRunner。
func NewRemote() RemoteRunner { return &remoteRunner{} }

// SSHTerminal 在终端窗口里打开一条可交互的 ssh 会话（可输密码、适合调试）。
type SSHTerminal interface {
	// OpenSSH 在终端新窗口里执行 ssh [-p <port>] [<user>@]<host>；
	// 分离启动（不等待窗口结束），启动失败返回错误。
	OpenSSH(target RemoteTarget) error
}

// HostString 返回 ssh 目标串：User 非空时为 user@host，否则只用 host。
//
// 返回：ssh 目标串。
func (t RemoteTarget) HostString() string {
	return sshHost(t)
}

// remoteRunner 用 `ssh` 在远端执行命令；凭据完全交给系统 ssh（密钥、agent、config）。
type remoteRunner struct {
	// sshPath 是 ssh 可执行文件路径；空表示用 PATH 里的 ssh。测试注入假脚本时使用。
	sshPath string
}

// Start 见 RemoteRunner 接口说明：非交互（BatchMode）连接，输出与停止语义同本地任务。
func (r *remoteRunner) Start(target RemoteTarget, command string,
	onLine func(line string), onExit func(code int, stopped bool)) (execpkg.Session, error) {

	if err := r.check(); err != nil {
		return nil, err
	}
	return execpkg.Tool(sshArgv(r.path(), target, command), onLine, onExit)
}

// check 确认 ssh 可用：未注入路径时按命令名在 PATH 中查找，缺失时返回可操作的中文提示。
func (r *remoteRunner) check() error {
	if r.sshPath != "" {
		return nil
	}
	if _, err := exec.LookPath("ssh"); err != nil {
		return fmt.Errorf("未找到 ssh 命令：%s", sshHint())
	}
	return nil
}

// sshHint 返回 ssh 缺失时的安装提示。
func sshHint() string {
	if runtime.GOOS == "windows" {
		return "请在「设置 → 应用 → 可选功能」中安装 OpenSSH Client"
	}
	return "请先安装 OpenSSH 客户端"
}

// path 返回 ssh 可执行文件；未注入时用 PATH 里的 ssh。
func (r *remoteRunner) path() string {
	if r.sshPath == "" {
		return "ssh"
	}
	return r.sshPath
}

// sshArgv 构造一次 ssh 调用：
//
//	ssh [-p <port>] [-o BatchMode=yes] [-o ConnectTimeout=10] [-o ServerAliveInterval=30]
//	    [<user>@]<host> -- <远程命令行>
//
// 远程命令行作为单个参数放在 `--` 之后，由远端登录 shell 解析，
// 不经过本地 shell，避免二次转义。
func sshArgv(ssh string, target RemoteTarget, command string) []string {
	argv := append([]string{ssh}, sshArgs(target)...)
	return append(argv, "--", sshHost(target), remoteCommand(target.Dir, command))
}

// sshArgs 返回 ssh 的连接参数（不含可执行文件与目标）：端口与三项选项。
// ssh 调用与 rsync 的 -e 共用，保证两条连接链路的语义一致。
func sshArgs(target RemoteTarget) []string {
	var args []string
	if target.Port > 0 {
		args = append(args, "-p", strconv.Itoa(target.Port))
	}
	// BatchMode：需要密码或口令时立刻失败，而不是把界面挂在密码提示上；
	// ConnectTimeout：主机不可达时快速失败；ServerAliveInterval：长任务保持连接。
	return append(args,
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=10",
		"-o", "ServerAliveInterval=30",
	)
}

// sshCommand 返回 rsync 的 -e 参数值：ssh 与它的连接参数拼成一条命令。
func sshCommand(target RemoteTarget) string {
	return strings.Join(append([]string{"ssh"}, sshArgs(target)...), " ")
}

// sshHost 返回 ssh 的目标写法：[<user>@]<host>。
func sshHost(target RemoteTarget) string {
	if target.User == "" {
		return target.Host
	}
	return target.User + "@" + target.Host
}

// QuoteRemotePath 把远端路径转义为可安全嵌入远端 shell 的单个词：
// 单引号包裹并把内部的 ' 写成 '\”；开头的 ~ 或 ~/ 保留在引号外，
// 否则 ~ 不会被远端 shell 展开。
//
// 远端命令的 `cd` 前置与部署的远端建目录共用这套规则。
func QuoteRemotePath(path string) string { return quoteDir(path) }

// remoteCommand 把远端目录与命令拼成一条交给远端登录 shell 解析的命令行。
// dir 为空时原样返回 command。
func remoteCommand(dir, command string) string {
	if dir == "" {
		return command
	}
	return "cd " + quoteDir(dir) + " && " + command
}

// quoteDir 把目录转义为可安全嵌入 shell 的单个词：
// 单引号包裹并把内部的 ' 写成 '\”；
// 开头的 ~ 或 ~/ 保留在引号外，否则 ~ 不会被远端 shell 展开。
func quoteDir(dir string) string {
	if dir == "~" {
		return "~"
	}
	if rest, ok := strings.CutPrefix(dir, "~/"); ok {
		return "~/" + shellQuote(rest)
	}
	return shellQuote(dir)
}

// QuoteShell 用单引号包裹 s，内部的 ' 以 '\” 形式转义；供拼接 shell 命令时复用。
//
// 参数：
//   - s：原始字符串。
//
// 返回：可直接放进 shell 命令行的片段。
func QuoteShell(s string) string { return shellQuote(s) }

// shellQuote 用单引号包裹 s，内部的 ' 以 '\” 形式转义。
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
