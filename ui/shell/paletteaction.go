// 文件：paletteaction.go
// 功能：命令面板的候选内容、动作与执行分派。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"strings"

	"portal/internal/storage"
)

// paletteProjectBody 汇总项目里可被内容搜索命中的文本：描述、标签与备注。
//
// 参数：
//   - p：项目。
//
// 返回：以换行连接的正文；全部为空时返回空串。
func paletteProjectBody(p storage.Project) string {
	return strings.TrimSpace(strings.Join([]string{
		p.Description, strings.Join(p.Tags, " "), p.Notes,
	}, "\n"))
}

// paletteTaskBody 汇总任务里可被内容搜索命中的文本：工作目录与环境变量。
// 命令本身放在 Detail 里，档位更高，这里不重复。
//
// 参数：
//   - task：任务。
//
// 返回：以空格连接的正文；全部为空时返回空串。
func paletteTaskBody(task storage.Task) string {
	return strings.TrimSpace(strings.Join([]string{task.Dir, strings.Join(task.Env, " ")}, " "))
}

// paletteServerBody 汇总服务器里可被内容搜索命中的文本：登录信息、备注、
// 资产字段与面板名称。
//
// 参数：
//   - srv：服务器。
//
// 返回：以换行连接的正文；全部为空时返回空串。
func paletteServerBody(srv storage.Server) string {
	panels := make([]string, 0, len(srv.Panels))
	for _, panel := range srv.Panels {
		panels = append(panels, panel.Label, panel.URL, panel.Account)
	}
	return strings.TrimSpace(strings.Join([]string{
		srv.User, srv.Dir, srv.Notes, srv.Vendor, srv.Region, srv.Company,
		strings.Join(srv.Tags, " "), strings.Join(panels, " "),
	}, "\n"))
}

// paletteAccountBody 汇总账号里可被内容搜索命中的文本：凭据的登录账号与备注。
//
// 参数：
//   - acc：账号。
//
// 返回：以换行连接的正文；全部为空时返回空串。
func paletteAccountBody(acc storage.Account) string {
	var lines []string
	for _, cred := range acc.Credentials {
		if cred.Account != "" {
			lines = append(lines, cred.Account)
		}
		if cred.Notes != "" {
			lines = append(lines, cred.Notes)
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// paletteServerDetail 返回服务器结果行右侧的说明：登录目标，有归属公司时一并带上。
//
// 参数：
//   - srv：服务器。
//
// 返回：说明文本；两者都为空时返回空串。
func paletteServerDetail(srv storage.Server) string {
	var parts []string
	if srv.Host != "" {
		parts = append(parts, srv.Host)
	}
	if srv.Company != "" {
		parts = append(parts, srv.Company)
	}
	return strings.Join(parts, " · ")
}

// paletteActions 返回当前上下文可执行的动作；新建任务与部署依赖当前项目。
//
// 返回：按固定顺序排列的动作。
func (a *App) paletteActions() []paletteAction {
	acts := []paletteAction{
		{
			candidate: paletteCandidate{
				ID: paletteCreateProject, Category: paletteGroupAction, Title: "新建项目…",
				Detail: "选择本地文件夹加入清单",
			},
			run: a.AddProjectByPicker,
		},
		{
			candidate: paletteCandidate{
				ID: "action:settings", Category: paletteGroupAction, Title: "打开设置…",
				Detail: "偏好、归属、密码库、备份与快捷键",
			},
			run: a.openSettingsWindow,
		},
		{
			candidate: paletteCandidate{
				ID: "action:module-projects", Category: paletteGroupAction, Title: "切换到「项目」模块",
			},
			run: func() { a.switchModule(moduleProjects) },
		},
		{
			candidate: paletteCandidate{
				ID: "action:module-servers", Category: paletteGroupAction, Title: "切换到「服务器」模块",
			},
			run: func() { a.switchModule(moduleServers) },
		},
		{
			candidate: paletteCandidate{
				ID: "action:module-accounts", Category: paletteGroupAction, Title: "切换到「账号」模块",
			},
			run: func() { a.switchModule(moduleAccounts) },
		},
	}
	pid := a.currentProjectID()
	if pid == "" {
		return acts
	}
	acts = append(acts, paletteAction{
		candidate: paletteCandidate{
			ID: paletteCreateTask, Category: paletteGroupAction, Title: "新建任务…",
			Detail: "在当前项目里新建一条可执行任务",
		},
		run: func() { a.newTaskWithName("") },
	})
	return append(acts, a.paletteDeployActions(pid)...)
}

// paletteActionCandidates 取出动作的候选部分。
//
// 返回：动作候选（不含实体）。
func (a *App) paletteActionCandidates() []paletteCandidate {
	acts := a.paletteActions()
	out := make([]paletteCandidate, 0, len(acts))
	for _, act := range acts {
		out = append(out, act.candidate)
	}
	return out
}

// paletteDeployActions 为当前项目引用的每台服务器生成一条部署动作。
// 执行时先跳到该项目的服务器页，再二次确认，避免模糊搜索误触。
//
// 参数：
//   - projectID：当前项目 ID。
//
// 返回：部署动作（无引用服务器时为空）。
func (a *App) paletteDeployActions(projectID string) []paletteAction {
	p, ok := a.store.ByID(projectID)
	if !ok {
		return nil
	}
	var acts []paletteAction
	for _, ref := range p.Servers {
		srv, ok := a.store.ServerByID(ref.ServerID)
		if !ok {
			continue
		}
		serverID, serverName, projectName := srv.ID, srv.Name, p.Name
		acts = append(acts, paletteAction{
			candidate: paletteCandidate{
				ID: "action:deploy:" + serverID, Category: paletteGroupAction,
				Title: "部署到「" + serverName + "」", Detail: "同步前会再确认一次",
			},
			run: func() {
				a.router.Push(projectRoute(projectID, tabNames[4]))
				a.invalidate()
				a.askConfirm("部署到「"+serverName+"」",
					"把「"+projectName+"」的最新文件同步到这台服务器。", "开始部署",
					func() { a.remoteCtl.StartDeploy(projectID, serverID) })
			},
		})
	}
	return acts
}

// newTaskWithName 跳到当前项目的任务页并进入新建态。
//
// 参数：
//   - name：预填的任务名；空串表示不预填。
func (a *App) newTaskWithName(name string) {
	pid := a.currentProjectID()
	if pid == "" {
		return
	}
	a.router.Push(projectRoute(pid, tabNames[1]))
	a.taskCtl.BeginCreate(pid)
	if name != "" {
		a.taskCtl.StateOf(pid).Edit.Name = name
	}
	a.invalidate()
}

// paletteCreateHits 在无结果时构造创建入口：任务（有当前项目时）与项目。
//
// 参数：
//   - query：输入内容，用作任务名与项目入口的提示；
//   - hasProject：当前是否在项目页（决定是否提供「新建任务」）。
//
// 返回：可被 ↑↓ 选中的创建入口，顺序固定。
func paletteCreateHits(query string, hasProject bool) []paletteHit {
	var hits []paletteHit
	if hasProject && query != "" {
		hits = append(hits, paletteHit{Candidate: paletteCandidate{
			ID: paletteCreateTask, Category: paletteGroupAction,
			Title: "新建任务：「" + query + "」", Detail: "把输入内容作为任务名",
		}})
	}
	hits = append(hits, paletteHit{Candidate: paletteCandidate{
		ID: paletteCreateProject, Category: paletteGroupAction, Title: "新建项目…",
		Detail: "选择本地文件夹加入清单",
	}})
	return hits
}

// runPaletteHit 执行一条结果：实体直接跳转，动作交给对应的 run。
//
// 参数：
//   - hit：选中的结果；
//   - keepOpen：为真时执行后保留面板并清空查询（⌘↵ 连续操作）。
func (a *App) runPaletteHit(hit paletteHit, keepOpen bool) {
	id := hit.Candidate.ID
	query := strings.TrimSpace(a.palette.query) // 连续执行会清空查询，先留住
	if keepOpen {
		a.palette.query = ""
		a.palette.cursor = 0
		a.palette.focus = true
	} else {
		a.closePalette()
	}
	switch {
	case strings.HasPrefix(id, "doc:"):
		rest := strings.TrimPrefix(id, "doc:")
		if pid, rel, ok := strings.Cut(rest, ":"); ok && pid != "" && rel != "" {
			a.docCtl.EnsureLoaded(pid)
			a.router.Push(projectRoute(pid, tabNames[3]))
			a.docCtl.Open(pid, rel)
			a.invalidate()
		}
	case strings.HasPrefix(id, "task:"):
		rest := strings.TrimPrefix(id, "task:")
		if pid, _, ok := strings.Cut(rest, ":"); ok && pid != "" {
			a.router.Push(projectRoute(pid, tabNames[1]))
			a.invalidate()
		}
	case strings.HasPrefix(id, "project:"):
		a.openProject(strings.TrimPrefix(id, "project:"))
	case strings.HasPrefix(id, "server:"):
		a.router.Push(serverRoute(strings.TrimPrefix(id, "server:")))
		a.invalidate()
	case strings.HasPrefix(id, "account:"):
		a.router.Push(accountRoute(strings.TrimPrefix(id, "account:")))
		a.invalidate()
	case id == paletteCreateTask:
		a.newTaskWithName(query)
	case id == paletteCreateProject:
		a.AddProjectByPicker()
	default:
		for _, act := range a.paletteActions() {
			if act.candidate.ID == id {
				act.run()
				return
			}
		}
	}
}
