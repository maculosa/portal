package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"errors"

	"github.com/egoist/mygo"

	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/service"
	"cc.banmao.portal/portal/internal/storage"
)

// AddProjectByPicker 打开目录选择器，把所选目录添加为项目。
// 系统对话框会阻塞到用户作答，因此在后台协程里弹出，结果回到主线程再添加：
// 直接在点击回调里同步调用会把主线程占住，窗口卡死且对话框不会出现。
func (a *App) AddProjectByPicker() {
	var chosen string
	a.asyncRun(func() error {
		path, err := a.picker.PickFolder()
		if err != nil {
			return err
		}
		chosen = path
		return nil
	}, func(err error) {
		switch {
		case err != nil:
			a.notifyError("打开目录选择器失败：" + err.Error())
		case chosen != "":
			a.AddProject(chosen)
		}
	})
}

// AddProject 添加路径对应的项目：校验目录、去重、落盘并选中。
// 路径已在清单中时改为选中已有项目并提示，不产生重复条目。
func (a *App) AddProject(path string) {
	p, err := a.svc.AddProject(path)
	switch {
	case errors.Is(err, service.ErrNotDirectory):
		a.notifyError("不是有效的目录：" + path)
		return
	case errors.Is(err, storage.ErrDuplicatePath):
		existing, _ := a.store.ByPath(path)
		a.notifyError("项目已在清单中：" + existing.Name)
		a.openProject(existing.ID)
		return
	case err != nil:
		a.notifyError("添加项目失败：" + err.Error())
		return
	}
	a.persist()
	a.notifySuccess("已添加项目：" + p.Name)
	a.openProject(p.ID)
}

// RemoveProject 移除项目并把页面切回欢迎页。
func (a *App) RemoveProject(id string) {
	if !a.svc.RemoveProject(id) {
		return
	}
	if a.notes.id == id {
		a.notes = notesDraft{} // 丢弃被移除项目的备注草稿
	}
	a.taskCtl.StopProject(id)   // 不留该项目运行中的任务
	a.remoteCtl.StopRemotes(id) // 断开该项目运行中的远端连接
	a.remoteCtl.StopDeploys(id) // 中断该项目进行中的部署
	if a.svc.RemoveProjectRuns(id) > 0 {
		a.saveHistory() // 一并清理该项目的运行历史，避免留下孤儿记录
	}
	if a.svc.RemoveProjectDeploys(id) > 0 {
		a.saveDeployHistory() // 部署历史同样清理
	}
	a.taskCtl.Forget(id)   // 释放该项目的任务页状态
	a.docCtl.Forget(id)    // 释放该项目的文档页状态
	a.gitCtl.Forget(id)    // 释放该项目的 Git 页状态
	a.remoteCtl.Forget(id) // 释放该项目的服务器页状态
	a.persist()
	a.router.Replace(pathWelcome)
	a.invalidate()
}

// openProject 选中项目：记录最近打开时间、落盘、跳到概览页并触发探测。
func (a *App) openProject(id string) {
	if !a.svc.TouchProject(id) {
		return
	}
	a.persist()
	a.router.Push(projectRoute(id, tabNames[0]))
	a.startProbe(id)
	a.invalidate()
}

// OnFileDrop 处理从 Finder 拖入的文件夹：逐个尝试添加，非目录会被跳过并提示。
func (a *App) OnFileDrop(e *mygo.FileDropEvent) {
	for _, path := range e.Paths {
		a.AddProject(path)
	}
}

// RefreshProject 重新探测当前选中的项目（视图菜单与概览页刷新按钮共用）。
func (a *App) RefreshProject() {
	if id := a.currentProjectID(); id != "" {
		a.startProbe(id)
	}
}

// probeState 返回项目最近一次的探测结果：found 表示已有结果，probing 表示正在探测。
func (a *App) probeState(id string) (info dock.Info, found, probing bool) {
	info, found = a.probes[id]
	return info, found, a.probing[id]
}

// askConfirm 弹系统确认对话框，用户点确认后执行 onOK。
// 系统对话框会阻塞到用户作答，因此在后台协程里弹出，结果回到主线程再执行；
// 测试可注入 a.confirm 同步替换对话框。okLabel 是确认按钮的文案（如「删除」「移除」），
// 默认按钮固定落在「取消」，避免回车误触危险操作。
func (a *App) askConfirm(title, message, okLabel string, onOK func()) {
	if a.confirm != nil {
		if a.confirm(title, message) {
			onOK()
		}
		return
	}
	var confirmed bool
	a.asyncRun(func() error {
		result, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:        a.dialogParent(), // 设置窗口开着时挂它，用户正在其中操作
			Type:          mygo.MessageWarning,
			Title:         title,
			Message:       message,
			Buttons:       []string{okLabel, "取消"},
			DefaultButton: 1, // Enter 落在「取消」，默认不误删
			CancelButton:  1,
		})
		if err != nil {
			return err
		}
		confirmed = result.Button == 0
		return nil
	}, func(err error) {
		switch {
		case err != nil:
			a.notifyError("无法显示确认对话框：" + err.Error())
		case confirmed:
			onOK()
		}
	})
}

// askRemove 二次确认后移除项目。
func (a *App) askRemove(p *domain.Project) {
	id, name := p.ID, p.Name
	a.askConfirm("移除项目", "确定把「"+name+"」从清单中移除吗？本地文件不会被删除。", "移除", func() {
		a.RemoveProject(id)
	})
}

// startProbe 在后台探测项目信息，结果回主线程写状态后重绘。
// 同一项目重复触发时以最后一次为准，过期结果会被丢弃。
func (a *App) startProbe(id string) {
	p, ok := a.store.ByID(id)
	if !ok {
		return
	}
	a.probeSeq[id]++
	seq, path := a.probeSeq[id], p.Path
	a.probing[id] = true

	var info dock.Info
	a.asyncRun(func() error {
		info = a.prober.Probe(path)
		return nil
	}, func(error) {
		if a.probeSeq[id] != seq {
			return // 已有更新的探测在跑，丢弃本次结果
		}
		a.probes[id] = info
		delete(a.probing, id)
	})
}

// persist 把数据写入磁盘，失败时提示用户并返回 false。
func (a *App) persist() bool {
	if err := a.svc.Persist(); err != nil {
		a.notifyError("保存失败：" + err.Error())
		return false
	}
	return true
}

// saveHistory 把任务运行历史写入磁盘，失败时提示用户。
func (a *App) saveHistory() {
	if err := a.svc.SaveHistory(); err != nil {
		a.notifyError("保存任务历史失败：" + err.Error())
	}
}

// saveDeployHistory 把部署历史写入磁盘，失败时提示用户。
func (a *App) saveDeployHistory() {
	if err := a.svc.SaveDeployHistory(); err != nil {
		a.notifyError("保存部署历史失败：" + err.Error())
	}
}
