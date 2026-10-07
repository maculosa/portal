package shell

import (
	"os"

	"github.com/egoist/mygo"

	"portal/core"
	"portal/store"
)

// AddProjectByPicker 打开目录选择器，把所选目录添加为项目。
func (a *App) AddProjectByPicker() {
	path, err := a.picker.PickFolder()
	if err != nil {
		a.notify("打开目录选择器失败：" + err.Error())
		return
	}
	if path == "" {
		return // 用户取消
	}
	a.AddProject(path)
}

// AddProject 添加路径对应的项目：校验目录、去重、落盘并选中。
// 路径已在清单中时改为选中已有项目并提示，不产生重复条目。
func (a *App) AddProject(path string) {
	fi, err := os.Stat(path)
	if err != nil || !fi.IsDir() {
		a.notify("不是有效的目录：" + path)
		return
	}
	if existing, ok := a.store.ByPath(path); ok {
		a.notify("项目已在清单中：" + existing.Name)
		a.openProject(existing.ID)
		return
	}
	p, err := a.store.Add(path, "")
	if err != nil {
		a.notify("添加项目失败：" + err.Error())
		return
	}
	a.persist()
	a.notify("已添加项目：" + p.Name)
	a.openProject(p.ID)
}

// RemoveProject 移除项目并把页面切回欢迎页。
func (a *App) RemoveProject(id string) {
	if !a.store.Remove(id) {
		return
	}
	if a.notes.id == id {
		a.notes = notesDraft{} // 丢弃被移除项目的备注草稿
	}
	a.stopTasks(id) // 不留该项目运行中的任务
	delete(a.taskStates, id)
	delete(a.gitStates, id) // 释放该项目的 Git 页状态
	a.persist()
	a.router.Replace(pathWelcome)
	a.invalidate()
}

// openProject 选中项目：记录最近打开时间、落盘、跳到概览页并触发探测。
func (a *App) openProject(id string) {
	if _, ok := a.store.ByID(id); !ok {
		return
	}
	a.store.Touch(id)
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
func (a *App) probeState(id string) (info core.Info, found, probing bool) {
	info, found = a.probes[id]
	return info, found, a.probing[id]
}

// askRemove 二次确认后移除项目；确认对话框在生产环境弹出系统对话框。
func (a *App) askRemove(p *store.Project) {
	message := "确定把「" + p.Name + "」从清单中移除吗？本地文件不会被删除。"
	if !a.confirmRemove("移除项目", message) {
		return
	}
	a.RemoveProject(p.ID)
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

	var info core.Info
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
	if err := a.store.Save(); err != nil {
		a.notify("保存失败：" + err.Error())
		return false
	}
	return true
}
