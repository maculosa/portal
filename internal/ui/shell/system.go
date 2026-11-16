package shell

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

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
