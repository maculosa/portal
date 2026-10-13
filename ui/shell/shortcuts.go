package shell

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"portal/core"
	"portal/store"
)

// tabShortcutKeys 是页签切换的 ⌘1–⌘6；显式列出，不依赖枚举算术。
var tabShortcutKeys = []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6}

// appShortcuts 注册全局快捷键：⌘, 打开设置页、⌘⇧A 打开账号管理。
// 每帧无条件注册（既有教训）；已在对应模块时不重复入栈。
func (a *App) appShortcuts(c *ui.Context) {
	if c.Shortcut(ui.Cmd, ui.KeyComma) && moduleOf(a.router.Path()) != moduleSettings {
		a.router.Push(pathSettings)
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyA) && moduleOf(a.router.Path()) != moduleAccounts {
		path := a.modulePaths[moduleAccounts] // 回到上次停留的账号页，没有记忆时用落地页
		if path == "" {
			path = a.defaultModulePath(moduleAccounts)
		}
		a.router.Push(path)
	}
}

// pageShortcuts 注册项目页共有的快捷键：⌘1–⌘6 切换页签。
// 每帧无条件注册、只对动作设条件：注册发生在上一次构建、按键在下一次投递，
// 把注册放进条件会吞掉状态刚变化后的第一次按键（既有教训）。
func (a *App) pageShortcuts(c *ui.Context, p *store.Project, tab string) {
	for i, key := range tabShortcutKeys {
		if c.Shortcut(ui.Cmd, key) && tabNames[i] != tab {
			a.router.Push(projectRoute(p.ID, tabNames[i]))
		}
	}
}

// projectShortcuts 注册项目模块（任一页签）的列表快捷键，作用于当前项目：
// ⌘P 置顶 / 取消置顶、⌘⇧C 复制路径、⌘⇧F / ⌘⇧T / ⌘⇧E 在访达 / 终端 / 编辑器中打开、
// ⌘⌫ 从清单中移除。与项目项的右键菜单一一对应；每帧无条件注册（既有教训）。
func (a *App) projectShortcuts(c *ui.Context, p *store.Project) {
	pin := c.Shortcut(ui.Cmd, ui.KeyP)
	copyPath := c.Shortcut(ui.Cmd|ui.Shift, ui.KeyC)
	finder := c.Shortcut(ui.Cmd|ui.Shift, ui.KeyF)
	terminal := c.Shortcut(ui.Cmd|ui.Shift, ui.KeyT)
	editor := c.Shortcut(ui.Cmd|ui.Shift, ui.KeyE)
	remove := c.Shortcut(ui.Cmd, ui.KeyBackspace)
	switch {
	case pin:
		a.toggleProjectPin(p.ID)
	case copyPath:
		a.copyProjectPath(c, *p)
	case finder:
		a.openIn(core.KindFinder, p.Path)
	case terminal:
		a.openIn(core.KindTerminal, p.Path)
	case editor:
		a.openIn(core.KindEditor, p.Path)
	case remove:
		a.askRemove(p)
	}
}

// shortcutHint 返回页签行右侧的快捷键提示；没有快捷键的页返回空串。
// 有按钮承载的键（⌘N/⌘E/⌘R/⌘K/⌘D/⌘S/Esc）已直接标在按钮文案里，
// 这里只显示没有按钮可挂的键；提示文案与各页注册的键位保持一致。
func shortcutHint(tab string) string {
	switch tab {
	case tabNames[2]:
		return "⌘F 搜索"
	case tabNames[docTabIndex]:
		return "⌘E 编辑 / 预览"
	}
	return ""
}

// taskShortcuts 注册任务页快捷键：⌘N 新建、⌘E 编辑、⌘R 运行 / 停止、
// ⌘K 清空输出、Esc 取消编辑。编辑态忽略除取消外的动作。
func (a *App) taskShortcuts(c *ui.Context, p *store.Project, s *tasksState) {
	newTask := c.Shortcut(ui.Cmd, ui.KeyN)
	editTask := c.Shortcut(ui.Cmd, ui.KeyE)
	runKey := c.Shortcut(ui.Cmd, ui.KeyR)
	clearKey := c.Shortcut(ui.Cmd, ui.KeyK)
	cancel := c.Shortcut(0, ui.KeyEscape)
	if !newTask && !editTask && !runKey && !clearKey && !cancel {
		return
	}

	task, hasTask := taskByID(p, s.selected)
	switch {
	case s.edit != nil && cancel:
		a.cancelTaskEdit(p.ID)
	case s.edit != nil: // 编辑态忽略其余动作
	case newTask:
		a.beginCreateTask(p.ID)
	case editTask && hasTask:
		a.beginEditTask(p.ID, task.ID)
	case runKey && hasTask:
		if run := s.runs[task.ID]; run != nil && run.status == statusRunning {
			a.stopTask(p.ID, task.ID)
		} else if strings.TrimSpace(task.Command) != "" {
			a.startTask(p.ID, task.ID)
		}
	case clearKey && hasTask:
		a.clearTaskOutput(p.ID, task.ID)
	}
}

// gitShortcuts 注册 Git 页快捷键：⌘R 刷新、⌘F 聚焦提交搜索框。
// 搜索框元素由 gitToolbar 传入；为空（尚未构建）时忽略聚焦。
func (a *App) gitShortcuts(c *ui.Context, id string, s *gitState, search *ui.Element) {
	refresh := c.Shortcut(ui.Cmd, ui.KeyR)
	searchKey := c.Shortcut(ui.Cmd, ui.KeyF)
	switch {
	case refresh:
		a.refreshGit(id)
	case searchKey && search != nil:
		search.Focus()
	}
}

// docShortcuts 注册文档页快捷键：⌘E 切换编辑 / 预览、⌘R 重新加载（脏时仍先确认）。
func (a *App) docShortcuts(c *ui.Context, id string, s *docsState) {
	edit := c.Shortcut(ui.Cmd, ui.KeyE)
	reload := c.Shortcut(ui.Cmd, ui.KeyR)
	switch {
	case edit:
		if s.mode == docModeEdit {
			s.mode = docModePreview
		} else {
			s.mode = docModeEdit
		}
	case reload:
		a.askReloadDocs(id)
	}
}

// serverTabShortcuts 注册服务器页快捷键：⌘R 运行 / 停止远端命令、
// ⌘D 一键部署 / 停止部署。没有选中引用或命令为空时忽略（与按钮禁用一致）。
func (a *App) serverTabShortcuts(c *ui.Context, p *store.Project, s *remoteState) {
	runKey := c.Shortcut(ui.Cmd, ui.KeyR)
	deployKey := c.Shortcut(ui.Cmd, ui.KeyD)
	if !runKey && !deployKey {
		return
	}
	ref, ok := projectRefOf(p, s.selected)
	if !ok {
		return
	}
	serverID := ref.ServerID
	switch {
	case runKey:
		if run := s.runs[serverID]; run != nil && run.status == statusRunning {
			a.stopRemote(p.ID, serverID)
		} else if strings.TrimSpace(s.cmd) != "" {
			a.runRemote(p.ID, serverID)
		}
	case deployKey:
		if run := s.deploys[serverID]; run != nil && run.status == statusRunning {
			a.stopDeploy(p.ID, serverID)
		} else {
			a.startDeploy(p.ID, serverID)
		}
	}
}
