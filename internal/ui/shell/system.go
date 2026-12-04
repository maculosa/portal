package shell

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"

	"cc.banmao.portal/portal/internal/platform/dock"
)

// goVersionLabel 把 runtime.Version()（如 go1.27.4）压成「Go 1.27」。
// 概览技术栈与底部状态栏共用，放在系统适配层避免依赖状态栏文件。
func goVersionLabel() string {
	v := strings.TrimPrefix(runtime.Version(), "go")
	if v == "" || v[0] < '0' || v[0] > '9' {
		return "Go"
	}
	parts := strings.Split(v, ".")
	if len(parts) >= 2 {
		return "Go " + parts[0] + "." + parts[1]
	}
	return "Go " + v
}

// confirmFunc 询问用户是否继续；测试注入以避免弹出真实对话框。
type confirmFunc func(title, message string) bool

// dialogPicker 用系统的目录选择对话框实现 dock.Picker。
type dialogPicker struct {
	win *mygo.Window // 对话框的父窗口，创建窗口后回填
}

// PickFolder 打开目录选择对话框并返回所选目录。
// 用户取消时返回空路径且 err 为 nil；对话框本身失败才返回错误。
func (p *dialogPicker) PickFolder() (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:            p.win,
		Title:             "选择项目目录",
		ButtonLabel:       "添加",
		Directory:         true,
		CreateDirectories: true,
	})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil
	}
	return paths[0], nil
}

// appPicker 选择本机已安装的终端或编辑器；生产实现包装系统「打开」对话框，测试注入。
type appPicker interface {
	// PickApp 打开应用选择对话框并返回所选应用路径。
	// 用户取消时返回空路径且 err 为 nil；对话框本身失败才返回错误。
	PickApp(kind dock.AppKind) (string, error)
}

// dialogAppPicker 用系统的「打开」对话框实现 appPicker。
type dialogAppPicker struct {
	win *mygo.Window // 对话框的父窗口，创建窗口后回填
}

// PickApp 打开应用选择对话框：macOS 选择 .app 应用包或命令行可执行文件，
// Windows 选择 .exe，Linux 选择可执行文件。
// 用户取消时返回空路径且 err 为 nil。
func (p *dialogAppPicker) PickApp(kind dock.AppKind) (string, error) {
	label := "终端"
	if kind == dock.AppEditor {
		label = "编辑器"
	}
	opts := mygo.OpenDialogOptions{
		Parent:      p.win,
		Title:       "选择" + label + "应用",
		ButtonLabel: "添加",
		Message:     "选择已安装的应用，名称与启动方式会自动识别。",
	}
	switch runtime.GOOS {
	case "darwin":
		opts.DefaultPath = "/Applications"
		opts.Filters = []mygo.FileFilter{
			{Name: "应用程序", Extensions: []string{"app"}},
			{Name: "可执行文件", MIMETypes: []string{"public.unix-executable"}},
		}
	case "windows":
		if dir := os.Getenv("ProgramFiles"); dir != "" {
			opts.DefaultPath = dir
		}
		opts.Filters = []mygo.FileFilter{{Name: "应用程序", Extensions: []string{"exe"}}}
	default:
		opts.DefaultPath = "/usr/bin"
		opts.Filters = []mygo.FileFilter{{Name: "可执行文件", MIMETypes: []string{"application/x-executable", "application/x-sharedlib"}}}
	}
	paths, err := mygo.Dialog.Open(opts)
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil
	}
	return paths[0], nil
}

// fileSaver 选择导出文件的保存位置；生产实现包装系统「另存为」对话框，测试注入。
type fileSaver interface {
	// SaveFile 打开「另存为」对话框并返回目标路径。
	// 用户取消时返回空路径且 err 为 nil；对话框本身失败才返回错误。
	SaveFile(title, defaultName string) (string, error)
}

// imagePicker 选择背景图片文件；生产实现包装系统「打开」对话框，测试注入。
type imagePicker interface {
	// PickImage 打开图片选择对话框并返回所选文件路径。
	// 用户取消时返回空路径且 err 为 nil；对话框本身失败才返回错误。
	PickImage() (string, error)
}

// dialogImagePicker 用系统的「打开」对话框实现 imagePicker。
type dialogImagePicker struct {
	win *mygo.Window // 对话框的父窗口，创建窗口后回填
}

// PickImage 打开图片选择对话框，只显示常见位图格式。
// 用户取消时返回空路径且 err 为 nil。
func (p *dialogImagePicker) PickImage() (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      p.win,
		Title:       "选择背景图片",
		ButtonLabel: "使用",
		Filters: []mygo.FileFilter{{
			Name:       "图片",
			Extensions: []string{"png", "jpg", "jpeg", "webp", "bmp", "gif"},
		}},
	})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil
	}
	return paths[0], nil
}

// dialogSaver 用系统的「另存为」对话框实现 fileSaver。
type dialogSaver struct {
	win *mygo.Window // 对话框的父窗口，创建窗口后回填
}

// SaveFile 打开「另存为」对话框并返回目标路径，默认落在用户主目录、
// 文件名为 defaultName；用户取消时返回空路径且 err 为 nil。
func (s *dialogSaver) SaveFile(title, defaultName string) (string, error) {
	opts := mygo.SaveDialogOptions{
		Parent:      s.win,
		Title:       title,
		ButtonLabel: "导出",
		Filters:     []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
	}
	// 主目录拿不到时不给默认路径，对话框退回系统上次的位置。
	if home, err := os.UserHomeDir(); err == nil {
		opts.DefaultPath = filepath.Join(home, defaultName)
	}
	path, err := mygo.Dialog.Save(opts)
	if err != nil {
		return "", err
	}
	return path, nil
}
