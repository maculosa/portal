// 文件：dochost.go
// 功能：把 App 的内部能力适配成文档模块需要的宿主接口（doc.Host）。
//       模块只依赖接口，迁移到子包后不会反向引用 shell。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"portal/internal/platform"
	"portal/ui/shell/doc"
)

// 编译期断言：App 实现了文档模块的宿主接口。
var _ doc.Host = (*App)(nil)

// DocReader 返回文档扫描与读写句柄。
//
// 返回：应用持有的 DocReader。
func (a *App) DocReader() platform.DocReader {
	return a.docs
}

// NotifySuccess 以成功样式提示一条消息。
//
// 参数：
//   - msg：提示文案。
func (a *App) NotifySuccess(msg string) {
	a.notifySuccess(msg)
}

// NotifyWarn 以警告样式提示一条消息。
//
// 参数：
//   - msg：提示文案。
func (a *App) NotifyWarn(msg string) {
	a.notifyWarn(msg)
}

// AskConfirm 弹出二次确认，用户确认后执行 onOK。
//
// 参数：
//   - title：对话框标题；
//   - message：说明文案；
//   - okLabel：确认按钮文案；
//   - onOK：确认后的回调。
func (a *App) AskConfirm(title, message, okLabel string, onOK func()) {
	a.askConfirm(title, message, okLabel, onOK)
}

// InvalidateDocSearch 丢弃全局文档正文索引，下次搜索时重建。
func (a *App) InvalidateDocSearch() {
	a.invalidateDocSearch()
}
