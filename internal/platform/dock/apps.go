package dock

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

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
	bin string // PATH 里的可执行文件路径；空表示只能经 App 打开
	app string // .app 名称（open -a 用）；空表示只经 CLI 打开
}

// appSpec 是候选表的条目：标识、显示名与探测方式。
// cli 非空时查 PATH，命中优先；其后按 app 查 .app 是否存在。
type appSpec struct {
	choice AppChoice
	cli    string // PATH 里的命令名；空表示只查 App
	app    string // .app 名（不带后缀）；空表示只查 CLI
}

// terminalSpecs 是终端候选表，顺序即默认优先级；
// 系统终端（Terminal.app）恒可用，作为兜底。
var terminalSpecs = []appSpec{
	{choice: AppChoice{ID: "wezterm", Name: "WezTerm"}, cli: "wezterm"},
	{choice: AppChoice{ID: "kitty", Name: "kitty"}, cli: "kitty"},
	{choice: AppChoice{ID: "ghostty", Name: "Ghostty"}, cli: "ghostty"},
	{choice: AppChoice{ID: "alacritty", Name: "Alacritty"}, cli: "alacritty"},
	{choice: AppChoice{ID: "iterm2", Name: "iTerm2"}, app: "iTerm"},
	{choice: AppChoice{ID: "terminal", Name: "系统终端"}, app: "Terminal"},
}

// editorSpecs 是编辑器候选表，顺序即默认优先级；
// 文本编辑（TextEdit.app）恒可用，作为兜底。
var editorSpecs = []appSpec{
	{choice: AppChoice{ID: "vscode", Name: "VS Code"}, cli: "code", app: "Visual Studio Code"},
	{choice: AppChoice{ID: "cursor", Name: "Cursor"}, cli: "cursor", app: "Cursor"},
	{choice: AppChoice{ID: "zed", Name: "Zed"}, cli: "zed", app: "Zed"},
	{choice: AppChoice{ID: "subl", Name: "Sublime Text"}, cli: "subl", app: "Sublime Text"},
	{choice: AppChoice{ID: "nova", Name: "Nova"}, app: "Nova"},
	{choice: AppChoice{ID: "bbedit", Name: "BBEdit"}, app: "BBEdit"},
	{choice: AppChoice{ID: "textedit", Name: "文本编辑"}, app: "TextEdit"},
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

// DetectApps 探测系统里可用的终端与编辑器候选，按候选表顺序返回；
// 每类至少含系统兜底项（Terminal.app / TextEdit.app 必装）。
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
				continue // CLI 可用就不再查 App
			}
		}
		if spec.app != "" && appExists(p, spec.app) {
			choice.app = spec.app
			out = append(out, choice)
		}
	}
	return out
}

// appExists 判断 .app 是否安装：依次查 /Applications、系统目录与 ~/Applications。
func appExists(p appProbe, name string) bool {
	paths := []string{
		"/Applications/" + name + ".app",
		"/System/Applications/" + name + ".app",
		"/System/Applications/Utilities/" + name + ".app",
	}
	if p.home != "" {
		paths = append(paths, filepath.Join(p.home, "Applications", name+".app"))
	}
	for _, path := range paths {
		if _, err := p.stat(path); err == nil {
			return true
		}
	}
	return false
}

// ResolveApp 在探测结果里按 id 解析应用；空串或未命中时回落第一项（自动默认）。
// detected 为空时返回零值，调用方回退系统默认（open -a Terminal / open）。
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

// terminalDirArgv 构造「在该终端打开目录」的命令。
// CLI 型用各自的目录参数；App 型用 open -a 打开目录。
func terminalDirArgv(c AppChoice, dir string) (string, []string) {
	if c.bin != "" {
		switch c.ID {
		case "kitty":
			return c.bin, []string{"--directory", dir}
		case "ghostty":
			return c.bin, []string{"--working-directory=" + dir}
		case "alacritty":
			return c.bin, []string{"--working-directory", dir}
		case "wezterm":
			return c.bin, []string{"start", "--cwd", dir}
		}
	}
	if c.app != "" {
		return "open", []string{"-a", c.app, dir}
	}
	// 探测为空时的系统兜底：用系统终端打开目录。
	return "open", []string{"-a", "Terminal", dir}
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
// （CLI 型如 wezterm start -- ssh …；iTerm2 与系统终端经 osascript）。
type sshTerminal struct {
	launch  starter    // 驻留程序的分离启动，生产为 execpkg.Start（说明见 open.go）
	chooser AppChooser // 当前终端选择
}

// OpenSSH 见 remote.SSHTerminal 接口说明。
func (t *sshTerminal) OpenSSH(target remote.RemoteTarget) error {
	name, argv := terminalSSHArgv(t.chooser.Terminal(), target)
	return t.launch(name, argv...)
}

// terminalSSHArgv 构造「在该终端打开 ssh 会话」的命令。
// CLI 型把 ssh 交给终端执行；iTerm2 与系统终端经 osascript 执行（首次会弹出
// 「控制终端」授权，属预期）。
func terminalSSHArgv(c AppChoice, target remote.RemoteTarget) (string, []string) {
	if c.bin != "" {
		argv := sshInteractArgv(target) // ["ssh", (-p N), host]
		switch c.ID {
		case "kitty":
			return c.bin, append([]string{"+kitten"}, argv...)
		case "ghostty", "alacritty":
			return c.bin, append([]string{"-e"}, argv...)
		case "wezterm":
			return c.bin, append([]string{"start", "--"}, argv...)
		}
	}
	line := appleScriptEscape(sshLine(target))
	switch c.ID {
	case "iterm2":
		script := `tell application "iTerm" to create window with default profile command "` + line + `"`
		return "osascript", []string{"-e", script}
	default:
		// 系统终端与探测为空时的兜底：do script 自动开窗，再激活到前台。
		script := `tell application "Terminal" to do script "` + line + `"` + "\n" +
			`tell application "Terminal" to activate`
		return "osascript", []string{"-e", script}
	}
}

// editorFileArgv 构造「用该编辑器打开文件（或目录）」的命令。
func editorFileArgv(c AppChoice, path string) (string, []string) {
	if c.bin != "" {
		return c.bin, []string{path}
	}
	if c.app != "" {
		return "open", []string{"-a", c.app, path}
	}
	// 探测为空时的系统兜底：交给系统默认处理。
	return "open", []string{path}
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

// sshLine 返回 AppleScript 里要执行的 ssh 命令行文本：ssh [-p N] '<host>'。
func sshLine(target remote.RemoteTarget) string {
	line := "ssh"
	if target.Port > 0 {
		line += " -p " + strconv.Itoa(target.Port)
	}
	return line + " " + remote.QuoteShell(target.HostString())
}

// appleScriptEscape 转义 AppleScript 字符串字面量里的反斜杠与双引号。
func appleScriptEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, `"`, `\"`)
}
