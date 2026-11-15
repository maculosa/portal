// 文件：docviewhost.go
// 功能：把 App 的内部能力适配成文档页视图需要的宿主接口（docpage.Host）。
//       视图包只依赖接口，因此 ui/pages/doc 不会反向引用外壳。
// 作者：Portal
// 日期：2026-11-15

package shell

import (
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/ui/docstate"
	docpage "cc.banmao.portal/portal/internal/ui/pages/doc"
)

// 编译期断言：App 实现了文档页视图的宿主接口。
var _ docpage.Host = (*App)(nil)

// DocController 返回文档页的状态控制器。
//
// 返回：应用持有的文档控制器。
func (a *App) DocController() *docstate.Controller {
	return a.docCtl
}

// DocPaneWidth 返回文件列表宽度的可写指针，拖拽结果由退出时统一落盘。
//
// 返回：指向面板宽度状态的指针。
func (a *App) DocPaneWidth() *float32 {
	return &a.layoutCtl.Doc
}

// DocShortcuts 注册文档页快捷键。
//
// 参数：
//   - c：界面上下文；
//   - projectID：项目 ID；
//   - s：文档页状态。
func (a *App) DocShortcuts(c *ui.Context, projectID string, s *docstate.State) {
	a.docShortcuts(c, projectID, s)
}

// DocOverwriteButton 构建冲突提示里的「覆盖」按钮。
//
// 参数：
//   - c：界面上下文。
//
// 返回：可链式判断点击的按钮。
func (a *App) DocOverwriteButton(c *ui.Context) *ui.Element {
	return a.iconButton(c, buttonSpec{
		icon: saveIcon, text: "覆盖", meaning: "用当前编辑内容覆盖磁盘上的文件",
	})
}

// DocReloadButton 构建工具行上的「重新加载」纯图标按钮。
//
// 参数：
//   - c：界面上下文。
//
// 返回：可链式判断点击的按钮。
func (a *App) DocReloadButton(c *ui.Context) *ui.Element {
	return a.iconOnlyButton(c, refreshIcon, actDocReload, "重新加载", "重新读取磁盘上的文档")
}

// DocEditorButton 构建工具行上的「在编辑器中打开」纯图标按钮。
//
// 参数：
//   - c：界面上下文。
//
// 返回：可链式判断点击的按钮。
func (a *App) DocEditorButton(c *ui.Context) *ui.Element {
	return a.iconOnlyButton(c, externalIcon, "", "在编辑器中打开", "用系统默认编辑器打开这份文档")
}

// DocOpenInEditor 用系统默认编辑器打开项目下的指定文档。
//
// 参数：
//   - p：项目；
//   - rel：相对项目根的文件路径。
func (a *App) DocOpenInEditor(p *domain.Project, rel string) {
	if rel == "" {
		return
	}
	a.openIn(dock.KindEditor, filepath.Join(p.Path, filepath.FromSlash(rel)))
}

// DocRelativeTime 把修改时间格式化为相对时间文案。
//
// 参数：
//   - t：修改时间。
//
// 返回：如「3 分钟前」的文案。
func (a *App) DocRelativeTime(t time.Time) string {
	return relativeTime(t)
}
