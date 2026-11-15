package dock

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"

	execpkg "cc.banmao.portal/portal/internal/platform/exec"
	"cc.banmao.portal/portal/internal/platform/remote"
)

// AppKind 区分外部应用的类别：终端与编辑器。
type AppKind string

// 支持的应用类别。
const (
	AppTerminal AppKind = "terminal" // 打开目录与 ssh 会话的终端
	AppEditor   AppKind = "editor"   // 打开文件与目录的编辑器
)

// AppChoice 是一个可用的外部应用候选。
// ID 是稳定标识（落盘到设置，如 wezterm / iterm2 / vscode），Name 是界面显示名。
type AppChoice struct {
	ID   string
	Name string

	// 以下字段由探测填充，不落盘：
	bin string // PATH 里的可执行文件路径；空表示只能经系统打开
	app string // 系统应用名（macOS 为 .app 名）；空表示只经 CLI 打开
}

// appSpec 是候选表的条目：标识、显示名与探测方式。
// cli 非空时查 PATH，命中优先；其后按 app 查系统应用是否存在。
type appSpec struct {
	choice AppChoice
	cli    string // PATH 里的命令名；空表示只查系统应用
	app    string // 系统应用名（macOS 的 .app 名）；空表示只查 CLI
}

// appProbe 抽象探测依赖，测试注入 fake 以固定环境。
type appProbe struct {
	look func(name string) (string, error)      // PATH 查找（exec.LookPath）
	stat func(path string) (os.FileInfo, error) // 文件存在性（os.Stat）
	home string                                 // 用户主目录，用于 ~/Applications
}

// newProbe 返回生产探测依赖。
func newProbe() appProbe {
	home, _ := os.UserHomeDir() // 拿不到主目录只少查一个目录，不影响探测
	return appProbe{look: exec.LookPath, stat: os.Stat, home: home}
}

// DetectApps 探测系统里可用的终端与编辑器候选，按候选表顺序返回。
func DetectApps() (terminals, editors []AppChoice) {
	return detectApps(newProbe())
}

// detectApps 是 DetectApps 的可注入实现。
func detectApps(p appProbe) (terminals, editors []AppChoice) {
	return detectSpecs(terminalSpecs, p), detectSpecs(editorSpecs, p)
}

// detectSpecs 按候选表顺序探测一类的可用项。
func detectSpecs(specs []appSpec, p appProbe) []AppChoice {
	var out []AppChoice
	for _, spec := range specs {
		choice := spec.choice
		if spec.cli != "" {
			if path, err := p.look(spec.cli); err == nil {
				choice.bin = path
				out = append(out, choice)
				continue // CLI 可用就不再查系统应用
			}
		}
		if spec.app != "" && appExists(p, spec.app) {
			choice.app = spec.app
			out = append(out, choice)
		}
	}
	return out
}

// ResolveApp 在探测结果里按 id 解析应用；空串或未命中时回落第一项（自动默认）。
// detected 为空时返回零值，调用方回退系统默认。
func ResolveApp(id string, detected []AppChoice) AppChoice {
	for _, choice := range detected {
		if id != "" && choice.ID == id {
			return choice
		}
	}
	if len(detected) > 0 {
		return detected[0]
	}
	return AppChoice{}
}

// AppChooser 提供当前应使用的外部应用（终端 / 编辑器）。
// 由界面层实现（读设置并解析）；每次打开时查询，设置改动立即生效。
type AppChooser interface {
	Terminal() AppChoice
	Editor() AppChoice
}

// NewSSHTerminal 返回用当前选择的终端打开 ssh 会话的 SSHTerminal 实现。
//
// 参数：
//   - chooser：当前终端 / 编辑器选择。
//
// 返回：remote.SSHTerminal 实现。
func NewSSHTerminal(chooser AppChooser) remote.SSHTerminal {
	return &sshTerminal{launch: execpkg.Start, chooser: chooser}
}

// sshTerminal 是 remote.SSHTerminal 的生产实现：按当前终端选择构造命令
// （平台差异见各平台的 terminalSSHArgv）。
type sshTerminal struct {
	launch  starter    // 驻留程序的分离启动，生产为 execpkg.Start（说明见 open.go）
	chooser AppChooser // 当前终端选择
}

// OpenSSH 见 remote.SSHTerminal 接口说明。
func (t *sshTerminal) OpenSSH(target remote.RemoteTarget) error {
	name, argv := terminalSSHArgv(t.chooser.Terminal(), target)
	return t.launch(name, argv...)
}

// sshInteractArgv 返回交互式 ssh 的参数：ssh [-p N] <host>。
// 与远端执行链路不同，这里不做 BatchMode / 超时——交互会话要允许输密码。
func sshInteractArgv(target remote.RemoteTarget) []string {
	argv := []string{"ssh"}
	if target.Port > 0 {
		argv = append(argv, "-p", strconv.Itoa(target.Port))
	}
	return append(argv, target.HostString())
}

// FileManagerName 返回当前平台文件管理器的用户可见名称。
// macOS 为「访达」，Windows 为「资源管理器」，Linux 等平台为「文件管理器」。
func FileManagerName() string {
	switch runtime.GOOS {
	case "darwin":
		return "访达"
	case "windows":
		return "资源管理器"
	}
	return "文件管理器"
}

// RevealInFileManagerLabel 返回「在文件管理器中显示」的界面文案，
// 供项目菜单、概览快捷入口与设置页共用。
func RevealInFileManagerLabel() string {
	return "在" + FileManagerName() + "中显示"
}
