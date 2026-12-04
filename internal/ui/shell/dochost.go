// 文件：dochost.go
// 功能：把 App 的内部能力适配成文档状态模块需要的宿主接口（docstate.Host）。
//       模块只依赖接口，迁移到子包后不会反向引用 shell。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/platform/docs"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/docstate"
)

// docDefaultPaneWidth 是文档页文件列表的默认宽度（DIP），可拖拽调整。
const docDefaultPaneWidth = 205

// 编译期断言：App 实现了文档模块的宿主接口。
var _ docstate.Host = (*App)(nil)

// docPaneWidth 返回设置里保存的文档列表宽度，未设置时用默认值。
//
// 参数：
//   - s：数据存储，读取设置里的面板宽度。
//
// 返回：文档列表的初始宽度。
func docPaneWidth(s *storage.Store) float32 {
	if w := s.Settings().DocPaneWidth; w > 0 {
		return w
	}
	return docDefaultPaneWidth
}

// DocReader 返回文档扫描与读写句柄。
//
// 返回：应用持有的 DocReader。
func (a *App) DocReader() docs.DocReader {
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
