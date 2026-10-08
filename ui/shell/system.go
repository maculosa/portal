package shell

import "github.com/egoist/mygo"

// confirmFunc 询问用户是否继续；测试注入以避免弹出真实对话框。
type confirmFunc func(title, message string) bool

// dialogPicker 用系统的目录选择对话框实现 core.Picker。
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
