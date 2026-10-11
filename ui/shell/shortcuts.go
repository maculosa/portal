package shell

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"portal/store"
)

// tabShortcutKeys 是页签切换的 ⌘1–⌘6；显式列出，不依赖枚举算术。
var tabShortcutKeys = []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6}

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

// shortcutHint 返回页签行右侧的快捷键提示；没有快捷键的页返回空串。
// 这里是提示文案的唯一来源，与各页注册的键位保持一致。
func shortcutHint(tab string) string {
	switch tab {
	case tabNames[1]:
		return "⌘N 新建 · ⌘R 运行 · ⌘E 编辑 · ⌘K 清空"
	case tabNames[2]:
		return "⌘R 刷新 · ⌘F 搜索"
	case tabNames[docTabIndex]:
		return "⌘E 编辑 / 预览 · ⌘R 重新加载"
	case tabNames[4]:
		return "⌘R 运行 · ⌘D 部署"
	case tabNames[accountTabIndex]:
		return "⌘N 新建 · ⌘E 编辑 · ⌘S 保存 · Esc 取消"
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
