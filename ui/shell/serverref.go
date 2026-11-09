// 文件：serverref.go
// 功能：项目服务器引用的增删与悬空引用清理。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"slices"
	"strings"

	"portal/internal/storage"
)

// askRemoveRemoteRef 移除项目对服务器的引用：引用上没有配置时直接移除；
// 已有远端目录或部署参数时先二次确认——这些配置会随引用一并丢弃。
func (a *App) askRemoveRemoteRef(p *storage.Project, srv *storage.Server) {
	i := projectRefIndex(p, srv.ID)
	if i < 0 {
		return
	}
	if !projectRefHasConfig(p.Servers[i]) {
		a.removeRemoteRef(p.ID, srv.ID)
		return
	}
	a.askConfirm("移除引用", "移除后，这台服务器在本项目的远端目录与部署参数会一并删除。", "移除", func() {
		a.removeRemoteRef(p.ID, srv.ID)
	})
}

// projectRefHasConfig 报告项目引用上是否有远端目录或部署参数（决定移除引用是否需要确认）。
func projectRefHasConfig(ref storage.ProjectServer) bool {
	return strings.TrimSpace(ref.Dir) != "" || strings.TrimSpace(ref.Build) != "" ||
		strings.TrimSpace(ref.Source) != "" || len(ref.Excludes) > 0 ||
		ref.DeleteExtraneous || strings.TrimSpace(ref.Post) != ""
}

// removeRemoteRef 从项目里移除对某台服务器的引用，并断开它的连接。
func (a *App) removeRemoteRef(projectID, serverID string) {
	if run := a.remoteStateOf(projectID).runs[serverID]; run != nil && run.session != nil {
		run.session.Stop()
	}
	if run := a.remoteStateOf(projectID).deploys[serverID]; run != nil && run.session != nil {
		run.session.Stop() // 正在部署时一并中断，避免继续写远端
	}
	removed := a.store.Update(projectID, func(p *storage.Project) {
		p.Servers = slices.DeleteFunc(p.Servers, func(r storage.ProjectServer) bool {
			return r.ServerID == serverID
		})
	})
	if !removed {
		return
	}
	a.persist()
	s := a.remoteStateOf(projectID)
	delete(s.runs, serverID)
	delete(s.deploys, serverID)
	s.deployHistID = ""
	if a.store.RemoveRefDeploys(projectID, serverID) > 0 {
		a.saveDeployHistory() // 引用没了，历史也无法再从界面进入，一并清理
	}
	if s.selected == serverID {
		s.selected = ""
	}
	a.notifySuccess("已移除引用")
}

// addRemoteRef 把一台服务器加入项目的引用并选中它。
func (a *App) addRemoteRef(projectID, serverID string) {
	name := serverID
	if srv, ok := a.store.ServerByID(serverID); ok {
		name = srv.Name
	}
	added := a.store.Update(projectID, func(p *storage.Project) {
		p.Servers = append(p.Servers, storage.ProjectServer{ServerID: serverID})
	})
	if !added {
		return
	}
	a.persist()
	s := a.remoteStateOf(projectID)
	s.adding, s.selected = false, serverID
	a.notifySuccess("已引用服务器：" + name)
}

// unreferencedServers 返回全局库里还没有被项目引用的服务器。
func (a *App) unreferencedServers(p *storage.Project) []storage.Server {
	var out []storage.Server
	for _, srv := range a.store.Servers() {
		if _, ok := projectRefOf(p, srv.ID); !ok {
			out = append(out, srv)
		}
	}
	return out
}

// hasDanglingRefs 报告项目是否引用了已删除的服务器。
func (a *App) hasDanglingRefs(p *storage.Project) bool {
	for _, ref := range p.Servers {
		if _, ok := a.store.ServerByID(ref.ServerID); !ok {
			return true
		}
	}
	return false
}

// cleanDanglingRefs 清理项目里指向已删除服务器的引用。
func (a *App) cleanDanglingRefs(projectID string) {
	cleaned := a.store.Update(projectID, func(p *storage.Project) {
		p.Servers = slices.DeleteFunc(p.Servers, func(r storage.ProjectServer) bool {
			_, ok := a.store.ServerByID(r.ServerID)
			return !ok
		})
	})
	if !cleaned {
		return
	}
	a.persist()
	s := a.remoteStateOf(projectID)
	if _, ok := a.store.ServerByID(s.selected); !ok {
		s.selected = ""
	}
	a.notifySuccess("已清理已移除服务器的引用")
}
