package dock

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"cc.banmao.portal/portal/internal/domain"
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
	ID     string
	Name   string
	Custom *domain.ExternalApp

	// 以下字段由探测填充，不落盘：
	bin string // PATH 里的可执行文件路径；空表示只能经系统打开
	app string // 系统应用名（macOS 为 .app 名）；空表示只经 CLI 打开
}

// AppFromPath builds an app from an absolute file-picker selection without executing it.
// Path is preserved (including symlinks and whitespace); ID is left for the caller.
// Known terminals receive their own argv/profile; unknown executables use generic defaults.
func AppFromPath(kind AppKind, path string) (domain.ExternalApp, error) {
	if kind != AppTerminal && kind != AppEditor {
		return domain.ExternalApp{}, fmt.Errorf("不支持的应用类型：%q", kind)
	}
	if !filepath.IsAbs(path) || strings.ContainsRune(path, 0) {
		return domain.ExternalApp{}, fmt.Errorf("请选择应用的完整绝对路径（不能包含 NUL 字符）")
	}
	resolved, err := resolveCustomAppPath(kind, path)
	if err != nil {
		return domain.ExternalApp{}, err
	}
	app, err := selectedApp(kind, resolved)
	if err != nil {
		return domain.ExternalApp{}, err
	}
	return ValidateCustomApp(kind, app)
}

// defaultSelectedApp only inspects the filename. Platform files add bundle/shell profiles.
func defaultSelectedApp(kind AppKind, path string) domain.ExternalApp {
	base := filepath.Base(path)
	if ext := filepath.Ext(base); strings.EqualFold(ext, ".app") || strings.EqualFold(ext, ".exe") {
		base = strings.TrimSuffix(base, ext)
	}
	app := domain.ExternalApp{Name: base, Path: path, OpenArgs: []string{"{path}"}}
	specs := editorSpecs
	if kind == AppTerminal {
		specs = terminalSpecs
		app.OpenArgs, app.SSHArgs = terminalTemplates(strings.ToLower(base))
	}
	for _, spec := range specs {
		if strings.EqualFold(base, spec.cli) || strings.EqualFold(base, spec.app) || strings.EqualFold(base, spec.choice.Name) {
			app.Name = spec.choice.Name
			break
		}
	}
	// These CLI applications also work on platforms where they are not auto-detected.
	if kind == AppTerminal {
		switch strings.ToLower(base) {
		case "wezterm", "wezterm-gui":
			app.Name = "WezTerm"
		case "kitty":
			app.Name = "kitty"
		case "ghostty":
			app.Name = "Ghostty"
		case "alacritty":
			app.Name = "Alacritty"
		}
	}
	return app
}

func terminalTemplates(base string) (open, ssh []string) {
	open, ssh = []string{"--working-directory={path}"}, []string{"-e", "{command}"}
	switch base {
	case "wezterm", "wezterm-gui":
		return []string{"start", "--cwd", "{path}"}, []string{"start", "--", "{command}"}
	case "kitty":
		return []string{"--directory", "{path}"}, []string{"{command}"}
	case "alacritty":
		open = []string{"--working-directory", "{path}"}
	case "foot":
		ssh = []string{"{command}"}
	case "konsole":
		open = []string{"--workdir", "{path}"}
	case "gnome-terminal":
		ssh = []string{"--", "{command}"}
	case "xfce4-terminal":
		ssh = []string{"-x", "{command}"}
	case "xterm", "x-terminal-emulator":
		// The selected directory is a positional argument, never shell source.
		open = []string{"-e", "sh", "-c", `cd -- "$1" && if [ -n "$SHELL" ]; then exec "$SHELL"; else exec sh; fi`, "sh", "{path}"}
	}
	return open, ssh
}

// ValidateCustomApp 校验自定义应用，返回可落盘的绝对路径与补齐默认值的参数。
func ValidateCustomApp(kind AppKind, app domain.ExternalApp) (domain.ExternalApp, error) {
	if kind != AppTerminal && kind != AppEditor {
		return domain.ExternalApp{}, fmt.Errorf("不支持的应用类型：%q", kind)
	}
	app.Name = strings.TrimSpace(app.Name)
	// Preserve absolute picker/stored paths exactly. Legacy typed commands may be padded.
	if !filepath.IsAbs(app.Path) {
		app.Path = strings.TrimSpace(app.Path)
	}
	if app.Name == "" {
		return domain.ExternalApp{}, fmt.Errorf("请输入应用名称")
	}
	if app.Name == "自动" {
		return domain.ExternalApp{}, fmt.Errorf("应用名称不能为「自动」，请换一个名称")
	}
	if app.Path == "" {
		return domain.ExternalApp{}, fmt.Errorf("请输入应用路径或命令名")
	}
	if strings.ContainsRune(app.ID+app.Name+app.Path, 0) {
		return domain.ExternalApp{}, fmt.Errorf("应用信息不能包含 NUL 字符")
	}
	if strings.HasPrefix(app.Path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return domain.ExternalApp{}, fmt.Errorf("无法获取用户主目录，请填写完整路径：%w", err)
		}
		app.Path = filepath.Join(home, app.Path[2:])
	}
	path, err := resolveCustomAppPath(kind, app.Path)
	if err != nil {
		return domain.ExternalApp{}, err
	}
	app.Path = path
	defaults, err := selectedApp(kind, path)
	if err != nil {
		return domain.ExternalApp{}, err
	}
	if app.Launcher != "" && app.Launcher != defaults.Launcher {
		return domain.ExternalApp{}, fmt.Errorf("应用启动配置 %q 不支持此应用类型或路径", app.Launcher)
	}
	// Infer required profiles again when reading old/tampered records; deleting Launcher
	// must not turn a shell or a bundle into an unchecked direct-template launch.
	app.Launcher = defaults.Launcher
	if len(app.OpenArgs) == 0 {
		app.OpenArgs = defaults.OpenArgs
	}
	if err := validateCustomArgs(app.OpenArgs, false); err != nil {
		return domain.ExternalApp{}, err
	}
	if kind == AppTerminal && len(app.SSHArgs) == 0 {
		app.SSHArgs = defaults.SSHArgs
	}
	if len(app.SSHArgs) > 0 {
		if err := validateCustomArgs(app.SSHArgs, true); err != nil {
			return domain.ExternalApp{}, err
		}
	}
	if app.Launcher != "" && (!slices.Equal(app.OpenArgs, defaults.OpenArgs) || !slices.Equal(app.SSHArgs, defaults.SSHArgs)) {
		return domain.ExternalApp{}, fmt.Errorf("启动配置 %q 必须使用自动生成的参数", app.Launcher)
	}
	return app, nil
}

func resolveCustomAppPath(kind AppKind, path string) (string, error) {
	absolute := filepath.IsAbs(path)
	if absolute {
		info, err := os.Stat(path)
		if err != nil {
			return "", fmt.Errorf("无法访问应用 %q，请检查路径或是否已安装：%w", path, err)
		}
		if info.IsDir() {
			if runtime.GOOS == "darwin" && strings.EqualFold(filepath.Ext(filepath.Base(path)), ".app") {
				return path, nil
			}
			if kind == AppTerminal {
				return "", fmt.Errorf("请选择命令行可执行文件或受支持的 macOS .app 终端应用包")
			}
			return "", fmt.Errorf("请选择可执行文件或 macOS .app 应用包")
		}
	}
	resolved, err := exec.LookPath(path)
	if err != nil {
		return "", fmt.Errorf("找不到可执行应用 %q，请检查路径、安装情况和执行权限：%w", path, err)
	}
	if !absolute {
		path, err = filepath.Abs(resolved)
		if err != nil {
			return "", fmt.Errorf("无法解析应用路径：%w", err)
		}
	}
	if runtime.GOOS == "windows" {
		ext := strings.ToLower(filepath.Ext(path))
		if ext == ".cmd" || ext == ".bat" {
			return "", fmt.Errorf("自定义应用不支持 .cmd 或 .bat 脚本，请选择原生可执行文件（如 .exe）")
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("无法访问应用 %q，请检查路径或是否已安装：%w", path, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("应用路径 %q 不是普通可执行文件", path)
	}
	return path, nil
}

func validateCustomArgs(args []string, ssh bool) error {
	label, placeholder := "打开参数", "{path}"
	if ssh {
		label, placeholder = "SSH 参数", "{command}"
	}
	count := 0
	for i, arg := range args {
		if strings.ContainsRune(arg, 0) {
			return fmt.Errorf("%s第 %d 项不能包含 NUL 字符", label, i+1)
		}
		if ssh && strings.Contains(arg, placeholder) && arg != placeholder {
			return fmt.Errorf("SSH 参数中的 {command} 必须单独作为一项，不能嵌入字符串")
		}
		if strings.ContainsAny(strings.ReplaceAll(arg, placeholder, ""), "{}") {
			return fmt.Errorf("%s第 %d 项含未知或不完整的占位符，仅支持 %s", label, i+1, placeholder)
		}
		count += strings.Count(arg, placeholder)
	}
	if ssh && count != 1 {
		return fmt.Errorf("SSH 参数必须包含且仅包含一个独立的 {command}")
	}
	if !ssh && count == 0 {
		return fmt.Errorf("打开参数必须包含 {path}，用于传入文件或目录路径")
	}
	return nil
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
	choice := t.chooser.Terminal()
	if choice.Custom != nil {
		app, err := ValidateCustomApp(AppTerminal, *choice.Custom)
		if err != nil {
			return err
		}
		if strings.ContainsRune(target.HostString(), 0) {
			return fmt.Errorf("SSH 目标不能包含 NUL 字符")
		}
		if app.Launcher != "" {
			name, argv, err := customLauncherArgv(app, "", &target)
			if err != nil {
				return err
			}
			return t.launch(name, argv...)
		}
		return t.launch(app.Path, customSSHArgs(app, target)...)
	}
	name, argv := terminalSSHArgv(choice, target)
	return t.launch(name, argv...)
}

func customOpenArgs(app domain.ExternalApp, path string) []string {
	argv := make([]string, len(app.OpenArgs))
	for i, arg := range app.OpenArgs {
		argv[i] = strings.ReplaceAll(arg, "{path}", path)
	}
	return argv
}

func customSSHArgs(app domain.ExternalApp, target remote.RemoteTarget) []string {
	command := sshInteractArgv(target)
	// Even a host beginning with '-' is data, not an ssh option.
	command = append(command[:len(command)-1], "--", command[len(command)-1])
	var argv []string
	for _, arg := range app.SSHArgs {
		if arg == "{command}" {
			argv = append(argv, command...)
		} else {
			argv = append(argv, arg)
		}
	}
	return argv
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
