package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/ui/docstate"
	"cc.banmao.portal/portal/internal/ui/exec"
	"cc.banmao.portal/portal/internal/ui/gitstate"
	remotepkg "cc.banmao.portal/portal/internal/ui/remotestate"
	taskpkg "cc.banmao.portal/portal/internal/ui/taskstate"
)

// appShortcuts 注册全局快捷键：命令面板、聚焦当前列表过滤框、打开设置窗口、打开账号管理
// （键位见 keymap.go，可自定义）。每帧无条件注册（既有教训）；已在对应模块时不重复入栈。
func (a *App) appShortcuts(c *ui.Context) {
	if a.shortcut(c, actAppPalette) {
		a.paletteCtl.Open() // 面板打开时窗口快捷键被 Modal 屏蔽，这里不用处理「再按一次收起」
	}
	// ⌘F 在 Git 页属于「搜索提交」（groupGit）：同一个键位先请求者先得，
	// 这里不在 Git 页注册，避免抢走提交搜索。
	if a.currentTab() != tabNames[2] {
		if a.shortcut(c, actAppSearch) {
			a.navCtl.RequestSearchFocus()
		}
	}
	if a.shortcut(c, actAppSettings) {
		a.openSettingsWindow() // 已在打开时只把它带到前台，无副作用
	}
	if a.shortcut(c, actAppAccounts) && moduleOf(a.router.Path()) != moduleAccounts {
		path := a.navCtl.Path(moduleAccounts) // 回到上次停留的账号页，没有记忆时用落地页
		if path == "" {
			path = a.defaultModulePath(moduleAccounts)
		}
		a.router.Push(path)
	}
}

// pageShortcuts 注册项目页共有的快捷键：切换页签（默认 ⌘1–⌘7，可自定义）。
// 每帧无条件注册、只对动作设条件：注册发生在上一次构建、按键在下一次投递，
// 把注册放进条件会吞掉状态刚变化后的第一次按键（既有教训）。
func (a *App) pageShortcuts(c *ui.Context, p *domain.Project, tab string) {
	for i, name := range tabNames {
		if a.shortcut(c, navActionIDs[i]) && name != tab {
			a.router.Push(projectRoute(p.ID, name))
		}
	}
}

// projectShortcuts 注册项目模块（任一页签）的列表快捷键，作用于当前项目
// （置顶 / 复制路径 / 在访达 / 终端 / 编辑器中打开 / 从清单中移除，键位见 keymap.go）。
// 「从清单中移除」只在概览页签生效：其它页签的焦点在任务、提交、引用列表上，
// 此时按 ⌘⌫ 多半是想删列表里的条目，不该弹出删项目的确认框。
// 与项目项的右键菜单一一对应；每帧无条件注册（既有教训）。
func (a *App) projectShortcuts(c *ui.Context, p *domain.Project, tab string) {
	// ⌘E 在概览页签切换备注卡片的编辑 / 预览（与笔记页同一个动作，两页不在一帧共存）。
	// 其它页签各有自己的 ⌘E（任务编辑 / 账号编辑 / 文档预览 / 编辑器打开），不注册。
	if tab == tabNames[0] && a.shortcut(c, actWbNoteToggle) {
		a.notesCtl.Sync(p)
		a.notesCtl.SetPreview(!a.notesCtl.Preview())
		a.invalidate()
	}
	pin := a.shortcut(c, actProjectPin)
	copyPath := a.shortcut(c, actProjectCopyPath)
	finder := a.shortcut(c, actProjectFinder)
	terminal := a.shortcut(c, actProjectTerminal)
	editor := a.shortcut(c, actProjectEditor)
	remove := a.shortcut(c, actProjectRemove)
	switch {
	case pin:
		a.toggleProjectPin(p.ID)
	case copyPath:
		a.copyProjectPath(c, *p)
	case finder:
		a.openIn(dock.KindFinder, p.Path)
	case terminal:
		a.openIn(dock.KindTerminal, p.Path)
	case editor:
		a.openIn(dock.KindEditor, p.Path)
	case remove && tab == tabNames[0]:
		a.askRemove(p)
	case remove:
		a.notify("在「" + tabLabel(tabNames[0]) + "」页签可按 " + bindingLabel(ui.Cmd, ui.KeyBackspace) + " 移除项目")
	}
}

// taskShortcuts 注册任务页快捷键（新建 / 编辑 / 运行 / 停止 / 清空，键位见 keymap.go）；
// Esc 取消编辑。编辑态忽略除取消外的动作。
func (a *App) taskShortcuts(c *ui.Context, p *domain.Project, s *taskpkg.State) {
	newTask := a.shortcut(c, actTaskNew)
	editTask := a.shortcut(c, actTaskEdit)
	runKey := a.shortcut(c, actTaskRun)
	clearKey := a.shortcut(c, actTaskClear)
	cancel := c.Shortcut(0, ui.KeyEscape)
	if !newTask && !editTask && !runKey && !clearKey && !cancel {
		return
	}

	task, hasTask := domain.ByID(p, s.Selected)
	switch {
	case s.Edit != nil && cancel:
		a.taskCtl.CancelEdit(p.ID)
	case s.Edit != nil: // 编辑态忽略其余动作
	case newTask:
		a.taskCtl.BeginCreate(p.ID)
	case editTask && hasTask:
		a.taskCtl.BeginEdit(p.ID, task.ID)
	case runKey && hasTask:
		if run := s.Runs[task.ID]; run != nil && run.Status == exec.StatusRunning {
			a.taskCtl.Stop(p.ID, task.ID)
		} else if strings.TrimSpace(task.Command) != "" {
			a.taskCtl.Start(p.ID, task.ID)
		}
	case clearKey && hasTask:
		a.taskCtl.ClearOutput(p.ID, task.ID)
	}
}

// gitShortcuts 注册 Git 页快捷键：刷新、聚焦提交搜索框（键位见 keymap.go）。
// 搜索框元素由 gitToolbar 传入；为空（尚未构建）时忽略聚焦。
func (a *App) gitShortcuts(c *ui.Context, id string, s *gitstate.State, search ui.Element) {
	refresh := a.shortcut(c, actGitRefresh)
	searchKey := a.shortcut(c, actGitSearch)
	switch {
	case refresh:
		a.gitCtl.Refresh(id)
	case searchKey && search.Valid():
		search.Focus()
	}
}

// docShortcuts 注册文档页快捷键：编辑 / 预览切换、重新加载（脏时仍先确认）。
func (a *App) docShortcuts(c *ui.Context, id string, s *docstate.State) {
	edit := a.shortcut(c, actDocToggle)
	reload := a.shortcut(c, actDocReload)
	switch {
	case edit:
		if s.Mode == docstate.ModeEdit {
			s.Mode = docstate.ModePreview
		} else {
			s.Mode = docstate.ModeEdit
		}
	case reload:
		a.docCtl.AskReload(id)
	}
}

// serverTabShortcuts 注册服务器页快捷键：运行 / 停止远端命令、一键部署 / 停止部署。
// 没有选中引用或命令为空时忽略（与按钮禁用一致）。
func (a *App) serverTabShortcuts(c *ui.Context, p *domain.Project, s *remotepkg.State) {
	runKey := a.shortcut(c, actServerRun)
	deployKey := a.shortcut(c, actServerDeploy)
	if !runKey && !deployKey {
		return
	}
	ref, ok := remotepkg.ProjectRefOf(p, s.Selected)
	if !ok {
		return
	}
	serverID := ref.ServerID
	switch {
	case runKey:
		if run := s.Runs[serverID]; run != nil && run.Status == exec.StatusRunning {
			a.remoteCtl.StopRemote(p.ID, serverID)
		} else if strings.TrimSpace(s.Cmd) != "" {
			a.remoteCtl.RunRemote(p.ID, serverID)
		}
	case deployKey:
		if run := s.Deploys[serverID]; run != nil && run.Status == exec.StatusRunning {
			a.remoteCtl.StopDeploy(p.ID, serverID)
		} else {
			a.remoteCtl.StartDeploy(p.ID, serverID)
		}
	}
}
