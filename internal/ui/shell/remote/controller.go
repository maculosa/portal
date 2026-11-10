// 文件：controller.go
// 功能：项目「服务器」页签的全部处理器：远端执行、引用增删、部署流水线、
//       批量部署与部署历史操作。宿主（App）通过 Host 接口提供存储与运行时能力。
// 作者：Portal
// 日期：2026-11-09

package remote

import (
	"cc.banmao.portal/portal/internal/domain"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	execpkg "cc.banmao.portal/portal/internal/platform/exec"
	"cc.banmao.portal/portal/internal/platform/gitx"
	"cc.banmao.portal/portal/internal/platform/remote"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/shell/exec"
)

// Host 是控制器需要的宿主能力：执行运行时、存储读写与界面回调。
type Host interface {
	AsyncRun(work func() error, apply func(error))
	PostMain(fn func())
	Invalidate()
	NotifySuccess(msg string)
	NotifyWarn(msg string)
	NotifyError(msg string)
	AskConfirm(title, message, okLabel string, onOK func())

	Persist() bool
	ProjectByID(id string) (*domain.Project, bool)
	UpdateProject(id string, fn func(*domain.Project)) bool
	ServerByID(id string) (*domain.Server, bool)
	Servers() []domain.Server

	Runner() execpkg.Runner
	Remote() remote.RemoteRunner
	Sync() remote.SyncEngine
	Git() gitx.GitReader
	StartRun(run *exec.Run, command string, meta exec.RecordMeta, finish exec.Finish,
		start func(onLine func(string), onExit func(int, bool)) (execpkg.Session, error)) error

	DeployRunByID(projectID, serverID, id string) (domain.DeployRecord, bool)
	DeleteDeployRun(projectID, serverID, id string) bool
	AppendDeploy(rec domain.DeployRecord)
	RemoveRefDeploys(projectID, serverID string) int
	SaveDeployHistory()
}

// Controller 持有各项目的服务器页状态并实现全部处理器。
type Controller struct {
	host   Host
	states map[string]*State
}

// NewController 创建控制器。
//
// 参数：host 是宿主能力实现（通常是 App）。
// 返回：可用的控制器。
func NewController(host Host) *Controller {
	return &Controller{host: host, states: map[string]*State{}}
}

// StateOf 返回项目的服务器页状态，必要时创建。
func (c *Controller) StateOf(id string) *State {
	if s := c.states[id]; s != nil {
		return s
	}
	s := &State{
		History: map[string][]string{},
		Runs:    map[string]*exec.Run{},
		Deploys: map[string]*DeployRun{},

		DeployHistRow: -1, // 历史列表初始不选中，点哪条看哪条
	}
	c.states[id] = s
	return s
}

// Reset 清空全部项目的状态（数据重载时使用）。
func (c *Controller) Reset() { c.states = map[string]*State{} }

// Forget 丢弃某个项目的状态（项目被删除时使用）。
func (c *Controller) Forget(projectID string) { delete(c.states, projectID) }

// RunRemote 在项目引用的某台服务器上执行命令：
// 危险命令先二次确认，同一台服务器重复运行被忽略，并发上限 MaxConcurrent。
func (c *Controller) RunRemote(projectID, serverID string) {
	s := c.StateOf(projectID)
	command := strings.TrimSpace(s.Cmd)
	if command == "" {
		return // 空命令：按钮禁用，回车也走这里
	}
	if run := s.Runs[serverID]; run != nil && run.Status == exec.StatusRunning {
		return // 同一台服务器已在运行
	}
	target, ok := c.RemoteTargetFor(projectID, serverID)
	if !ok || strings.TrimSpace(target.Host) == "" {
		return // 未引用、服务器已删除或目标为空
	}
	if s.RunningCount() >= MaxConcurrent {
		c.host.NotifyError(fmt.Sprintf("同时执行的远端命令已达上限 %d", MaxConcurrent))
		return
	}
	if isDangerousCommand(command) {
		c.askRunRemote(projectID, serverID, command)
		return
	}
	c.startRemoteRun(projectID, serverID, command)
}

// RemoteTargetFor 返回项目在某台服务器上的执行目标；
// 服务器已删除或项目未引用时返回 false。
func (c *Controller) RemoteTargetFor(projectID, serverID string) (remote.RemoteTarget, bool) {
	p, ok := c.host.ProjectByID(projectID)
	if !ok {
		return remote.RemoteTarget{}, false
	}
	ref, ok := ProjectRefOf(p, serverID)
	if !ok {
		return remote.RemoteTarget{}, false
	}
	srv, ok := c.host.ServerByID(serverID)
	if !ok {
		return remote.RemoteTarget{}, false
	}
	return TargetOf(srv, ref.Dir), true
}

// askRunRemote 弹出危险命令的二次确认，确认后执行、取消则既不执行也不写入历史。
func (c *Controller) askRunRemote(projectID, serverID, command string) {
	name := serverID
	if srv, ok := c.host.ServerByID(serverID); ok {
		name = srv.Name
	}
	title := "在 " + name + " 上执行危险命令？"
	message := "命令：" + command + "\n\n这条命令可能造成破坏，确认执行吗？"
	c.host.AskConfirm(title, message, "执行", func() {
		c.startRemoteRun(projectID, serverID, command)
	})
}

// startRemoteRun 真正启动一次远端执行并写入历史。
func (c *Controller) startRemoteRun(projectID, serverID, command string) {
	target, ok := c.RemoteTargetFor(projectID, serverID)
	if !ok {
		return
	}
	s := c.StateOf(projectID)
	run := s.RunFor(serverID)
	err := c.host.StartRun(run, command, exec.RecordMeta{}, exec.Finish{Notify: true},
		func(onLine func(string), onExit func(int, bool)) (execpkg.Session, error) {
			return c.host.Remote().Start(target, command, onLine, func(code int, stopped bool) {
				// ssh 自己失败（无密钥、主机不可达等）时退出码是 255，给出可读提示。
				if code == 255 && !stopped {
					c.host.NotifyError("连接失败：确认 ssh 免密可用，或用「在终端中打开」输密码")
				}
				onExit(code, stopped)
			})
		})
	if err != nil {
		c.host.NotifyError("启动远端命令失败：" + err.Error())
		return
	}
	s.Selected = serverID
	s.PushHistory(serverID, command)
}

// StopRemote 断开某台服务器上的执行；未在运行时是空操作。
func (c *Controller) StopRemote(projectID, serverID string) {
	if run := c.StateOf(projectID).Runs[serverID]; run != nil && run.Session != nil {
		run.Session.Stop()
		c.host.NotifyWarn("已断开连接，远端进程可能仍在运行")
	}
}

// ClearRemoteOutput 清空某台服务器的输出缓冲。
func (c *Controller) ClearRemoteOutput(projectID, serverID string) {
	c.StateOf(projectID).RunFor(serverID).Out.Reset()
}

// StopRemotes 断开指定项目里正在执行的远端命令。
func (c *Controller) StopRemotes(projectID string) {
	s := c.states[projectID]
	if s == nil {
		return
	}
	for _, run := range s.Runs {
		if run.Session != nil {
			run.Session.Stop()
		}
	}
}

// StopAllRemotes 断开所有项目里正在执行的远端命令（退出应用前调用）。
func (c *Controller) StopAllRemotes() {
	for id := range c.states {
		c.StopRemotes(id)
	}
}

// AskRemoveRemoteRef 移除项目对服务器的引用：引用上没有配置时直接移除；
// 已有远端目录或部署参数时先二次确认——这些配置会随引用一并丢弃。
func (c *Controller) AskRemoveRemoteRef(p *domain.Project, srv *domain.Server) {
	i := RefIndex(p, srv.ID)
	if i < 0 {
		return
	}
	if !projectRefHasConfig(p.Servers[i]) {
		c.RemoveRemoteRef(p.ID, srv.ID)
		return
	}
	c.host.AskConfirm("移除引用", "移除后，这台服务器在本项目的远端目录与部署参数会一并删除。", "移除", func() {
		c.RemoveRemoteRef(p.ID, srv.ID)
	})
}

// projectRefHasConfig 报告项目引用上是否有远端目录或部署参数（决定移除引用是否需要确认）。
func projectRefHasConfig(ref domain.ProjectServer) bool {
	return strings.TrimSpace(ref.Dir) != "" || strings.TrimSpace(ref.Build) != "" ||
		strings.TrimSpace(ref.Source) != "" || len(ref.Excludes) > 0 ||
		ref.DeleteExtraneous || strings.TrimSpace(ref.Post) != ""
}

// RemoveRemoteRef 从项目里移除对某台服务器的引用，并断开它的连接。
func (c *Controller) RemoveRemoteRef(projectID, serverID string) {
	if run := c.StateOf(projectID).Runs[serverID]; run != nil && run.Session != nil {
		run.Session.Stop()
	}
	if run := c.StateOf(projectID).Deploys[serverID]; run != nil && run.Session != nil {
		run.Session.Stop() // 正在部署时一并中断，避免继续写远端
	}
	removed := c.host.UpdateProject(projectID, func(p *domain.Project) {
		p.Servers = slices.DeleteFunc(p.Servers, func(r domain.ProjectServer) bool {
			return r.ServerID == serverID
		})
	})
	if !removed {
		return
	}
	c.host.Persist()
	s := c.StateOf(projectID)
	delete(s.Runs, serverID)
	delete(s.Deploys, serverID)
	s.DeployHistID = ""
	if c.host.RemoveRefDeploys(projectID, serverID) > 0 {
		c.host.SaveDeployHistory() // 引用没了，历史也无法再从界面进入，一并清理
	}
	if s.Selected == serverID {
		s.Selected = ""
	}
	c.host.NotifySuccess("已移除引用")
}

// AddRemoteRef 把一台服务器加入项目的引用并选中它。
func (c *Controller) AddRemoteRef(projectID, serverID string) {
	name := serverID
	if srv, ok := c.host.ServerByID(serverID); ok {
		name = srv.Name
	}
	added := c.host.UpdateProject(projectID, func(p *domain.Project) {
		p.Servers = append(p.Servers, domain.ProjectServer{ServerID: serverID})
	})
	if !added {
		return
	}
	c.host.Persist()
	s := c.StateOf(projectID)
	s.Adding, s.Selected = false, serverID
	c.host.NotifySuccess("已引用服务器：" + name)
}

// UnreferencedServers 返回全局库里还没有被项目引用的服务器。
func (c *Controller) UnreferencedServers(p *domain.Project) []domain.Server {
	var out []domain.Server
	for _, srv := range c.host.Servers() {
		if _, ok := ProjectRefOf(p, srv.ID); !ok {
			out = append(out, srv)
		}
	}
	return out
}

// HasDanglingRefs 报告项目是否引用了已删除的服务器。
func (c *Controller) HasDanglingRefs(p *domain.Project) bool {
	for _, ref := range p.Servers {
		if _, ok := c.host.ServerByID(ref.ServerID); !ok {
			return true
		}
	}
	return false
}

// CleanDanglingRefs 清理项目里指向已删除服务器的引用。
func (c *Controller) CleanDanglingRefs(projectID string) {
	cleaned := c.host.UpdateProject(projectID, func(p *domain.Project) {
		var kept []domain.ProjectServer
		for _, r := range p.Servers {
			if _, ok := c.host.ServerByID(r.ServerID); ok {
				kept = append(kept, r)
			}
		}
		p.Servers = kept
	})
	if !cleaned {
		return
	}
	c.host.Persist()
	s := c.StateOf(projectID)
	if _, ok := c.host.ServerByID(s.Selected); !ok {
		s.Selected = ""
	}
	c.host.NotifySuccess("已清理已移除服务器的引用")
}

// refName 返回引用列表里显示的名称；服务器已删除时返回占位名。
func (c *Controller) refName(ref domain.ProjectServer) string {
	if srv, ok := c.host.ServerByID(ref.ServerID); ok {
		return srv.Name
	}
	return "已移除的服务器"
}

// deployStart 是阶段启动函数：接线输出与退出回调，返回可停止的会话。
type deployStart func(onLine func(line string), onExit func(code int, stopped bool)) (execpkg.Session, error)

// StartDeploy 启动一次部署：先校验参数，需要时二次确认，然后进入第一阶段。
// 同一「项目 × 服务器」已在部署、或项目正在批量部署时忽略。
func (c *Controller) StartDeploy(projectID, serverID string) {
	if c.BatchRunning(projectID) {
		c.host.NotifyError("批量部署进行中，先停止批量再单独部署")
		return
	}
	s := c.StateOf(projectID)
	if run := s.Deploys[serverID]; run != nil && run.Status == exec.StatusRunning {
		return // 已在部署
	}
	plan, err := c.deployPlan(projectID, serverID)
	if err != nil {
		c.host.NotifyError(err.Error())
		return
	}
	if plan.delete {
		c.askDeploy(plan) // 删除远端多余文件不可逆，先确认
		return
	}
	c.beginDeploy(plan)
}

// deployPlan 校验并组装一次部署的执行计划；校验失败返回可读错误。
func (c *Controller) deployPlan(projectID, serverID string) (*Plan, error) {
	p, ok := c.host.ProjectByID(projectID)
	if !ok {
		return nil, fmt.Errorf("项目不存在")
	}
	ref, ok := ProjectRefOf(p, serverID)
	if !ok {
		return nil, fmt.Errorf("项目没有引用这台服务器")
	}
	srv, ok := c.host.ServerByID(serverID)
	if !ok {
		return nil, fmt.Errorf("服务器已被删除，先清理引用")
	}
	if strings.TrimSpace(srv.Host) == "" {
		return nil, fmt.Errorf("服务器目标不能为空")
	}
	target := TargetOf(srv, ref.Dir)
	if target.Dir == "" {
		return nil, fmt.Errorf("先在「远端目录」里设置部署目标目录")
	}
	commit, commitMsg := c.deployHeadCommit(p.Path)
	// 本地内容的检查放在上传之前（见 advanceDeploy）：构建命令常见的作用就是生成它。
	plan := &Plan{
		projectID: projectID, serverID: serverID, serverName: srv.Name,
		projectDir: p.Path, source: strings.TrimSpace(ref.Source),
		local: filepath.Join(p.Path, strings.TrimSpace(ref.Source)), target: target,
		build: strings.TrimSpace(ref.Build), excludes: ref.Excludes,
		delete: ref.DeleteExtraneous, post: strings.TrimSpace(ref.Post),
		health: strings.TrimSpace(ref.Health), autoRoll: ref.AutoRollback,
		keep:   ref.KeepReleases,
		commit: commit, commitMsg: commitMsg,
	}
	plan.SetReleaseAt(time.Now()) // 每个版本一个独立目录，current 软链只在切换阶段更新
	return plan, nil
}

// deployHeadCommit 返回项目当前 HEAD 的短哈希与提交标题，供部署历史关联发布内容。
// 目录不是 git 仓库、没有提交或读取失败时返回空串，部署照常进行。
func (c *Controller) deployHeadCommit(dir string) (hash, subject string) {
	commits, err := c.host.Git().Log(dir, "", 0, 1)
	if err != nil || len(commits) == 0 {
		return "", ""
	}
	return commits[0].Short, commits[0].Subject
}

// failDeployAt 把部署标记为在某个阶段失败（本地检查等非退出码原因）并写入部署历史。
func (c *Controller) failDeployAt(plan *Plan, run *DeployRun, step Step, reason string) {
	run.Step, run.Status, run.Ended = step, exec.StatusFailed, time.Now()
	run.Err = reason
	c.recordDeploy(plan, run)
	c.host.NotifyError("部署失败：" + reason)
}

// askDeploy 弹出「删除远端多余文件」的二次确认，确认后开始部署。
func (c *Controller) askDeploy(plan *Plan) {
	title := "部署到 " + plan.serverName + "？"
	message := "远端目录：" + plan.target.Dir + "\n\n已勾选「删除远端多余文件」，远端目录里不在本地内容中的文件会被删除，确认部署吗？"
	c.host.AskConfirm(title, message, "部署", func() { c.beginDeploy(plan) })
}

// beginDeploy 记录一次部署的开始状态并进入第一个阶段。
func (c *Controller) beginDeploy(plan *Plan) { c.beginDeployAt(plan, StepBuild) }

// beginDeployAt 记录一次操作的开始状态并从 step 起执行；回滚从 StepRollback 起。
func (c *Controller) beginDeployAt(plan *Plan, step Step) {
	s := c.StateOf(plan.projectID)
	run := s.DeployRunFor(plan.serverID)
	run.Out.Reset()
	run.Status, run.Code, run.Err = exec.StatusRunning, 0, ""
	run.Started, run.Ended = time.Now(), time.Time{}
	run.List.FollowEnd = true // 新一次部署从末尾开始跟随输出
	run.ShowHidden = false    // 新一次部署的折叠状态重新开始
	run.Stages, run.StageAt = nil, time.Time{}
	run.Recorded = false      // 新一次部署重新写历史
	s.OutView = OutViewDeploy // 输出区切到部署输出
	c.advanceDeploy(plan, run, step)
}

// advanceDeploy 从 step 起找到下一个要执行的阶段并启动；都执行完则标记成功。
func (c *Controller) advanceDeploy(plan *Plan, run *DeployRun, step Step) {
	for {
		switch {
		case step == StepBuild && plan.build == "":
			step = StepPrepare // 没有构建命令，跳过
		case step == StepPost && plan.post == "":
			step = StepHealth // 没有发布后命令，跳过
		case step == StepHealth && plan.health == "":
			step = StepPrune // 没有健康检查命令，跳过
		case step == StepPrune && plan.keep <= 0:
			step = StepDone // 未配置保留数，不清理旧版本
		case step == StepDone:
			run.Step, run.Status, run.Code, run.Ended = StepDone, exec.StatusExited, 0, time.Now()
			// 先提示本台结果，再写历史：写历史会推进批量部署的下一台，
			// 批次结束的汇总提示才能落在最后。
			c.host.NotifySuccess("部署完成：" + plan.serverName)
			c.recordDeploy(plan, run)
			return
		case step == StepBuild:
			c.runDeployBuild(plan, run)
			return
		case step == StepPrepare:
			c.runDeployPrepare(plan, run)
			return
		case step == StepSync:
			if err := CheckSource(plan); err != nil {
				c.failDeployAt(plan, run, StepSync, err.Error())
				return
			}
			c.runDeploySync(plan, run)
			return
		case step == StepSwitch:
			c.runDeploySwitch(plan, run)
			return
		case step == StepHealth:
			c.runDeployHealth(plan, run)
			return
		case step == StepPrune:
			c.runDeployPrune(plan, run)
			return
		case step == StepRollback:
			c.runDeployRollback(plan, run)
			return
		default: // StepPost
			c.runDeployPost(plan, run)
			return
		}
	}
}

// AskRollback 回滚会立刻改变线上版本，先确认再从回滚阶段开始。
func (c *Controller) AskRollback(projectID, serverID string) {
	c.host.AskConfirm("回滚到上一版本？", "会把 current 切回上一个发布版本，并执行发布后命令（如有）。", "回滚", func() {
		c.StartRollback(projectID, serverID)
	})
}

// StartRollback 回滚到上一个发布版本：把 current 软链切回更早的最新版本，
// 成功后执行发布后命令。没有更早的版本时由脚本失败并在输出里说明。
func (c *Controller) StartRollback(projectID, serverID string) {
	if c.BatchRunning(projectID) {
		c.host.NotifyError("批量部署进行中，先停止批量再回滚")
		return
	}
	plan, err := c.deployPlan(projectID, serverID)
	if err != nil {
		c.host.NotifyError(err.Error())
		return
	}
	if run := c.StateOf(projectID).Deploys[serverID]; run != nil && run.Status == exec.StatusRunning {
		return // 部署或回滚进行中
	}
	plan.releaseID, plan.releaseDir = "", "" // 回滚不产生新版本
	plan.commit, plan.commitMsg = "", ""     // 回滚不是一次新的发布
	plan.autoRoll = false                    // 回滚后健康检查再失败时不自动回滚，避免来回切
	c.beginDeployAt(plan, StepRollback)
}

// runDeployBuild 执行本地构建阶段（在项目根）。
func (c *Controller) runDeployBuild(plan *Plan, run *DeployRun) {
	c.deployStage(plan, run, StepBuild, plan.build, StepPrepare,
		func(onLine func(string), onExit func(int, bool)) (execpkg.Session, error) {
			return c.host.Runner().Start(plan.projectDir, plan.build, nil, onLine, onExit)
		})
}

// runDeployPrepare 在远端建好本次发布目录（顺便验证连接与权限，避免依赖 rsync 建目录）。
func (c *Controller) runDeployPrepare(plan *Plan, run *DeployRun) {
	command := "mkdir -p " + remote.QuoteRemotePath(plan.releaseDir)
	c.deployStage(plan, run, StepPrepare, command, StepSync,
		func(onLine func(string), onExit func(int, bool)) (execpkg.Session, error) {
			return c.host.Remote().Start(plan.target, command, onLine, onExit)
		})
}

// runDeploySync 执行上传阶段：内容先进新版本目录，此时 current 仍指向旧版本。
func (c *Controller) runDeploySync(plan *Plan, run *DeployRun) {
	opts := remote.SyncOptions{Excludes: plan.excludes, DeleteExtraneous: plan.delete}
	target := plan.target
	target.Dir = plan.releaseDir
	c.deployStage(plan, run, StepSync, Echo(plan), StepSwitch,
		func(onLine func(string), onExit func(int, bool)) (execpkg.Session, error) {
			return c.host.Sync().Start(target, plan.local, opts, onLine, onExit)
		})
}

// runDeploySwitch 把 current 软链切到本次发布目录；上传完整后才切换，失败时线上仍是旧版本。
func (c *Controller) runDeploySwitch(plan *Plan, run *DeployRun) {
	command := "ln -sfn " + remote.QuoteRemotePath(plan.releaseDir) + " " + remote.QuoteRemotePath(plan.currentDir)
	c.deployStage(plan, run, StepSwitch, command, StepPost,
		func(onLine func(string), onExit func(int, bool)) (execpkg.Session, error) {
			return c.host.Remote().Start(plan.target, command, onLine, onExit)
		})
}

// runDeployPost 执行远端发布后命令（在 current 目录内，即刚切过去的版本）。
func (c *Controller) runDeployPost(plan *Plan, run *DeployRun) {
	target := plan.target
	target.Dir = plan.currentDir
	c.deployStage(plan, run, StepPost, plan.post, StepHealth,
		func(onLine func(string), onExit func(int, bool)) (execpkg.Session, error) {
			return c.host.Remote().Start(target, plan.post, onLine, onExit)
		})
}

// runDeployHealth 在 current 目录执行健康检查；失败时按配置自动回滚到上一版本。
func (c *Controller) runDeployHealth(plan *Plan, run *DeployRun) {
	target := plan.target
	target.Dir = plan.currentDir
	c.runDeployStage(plan, run, StepHealth, plan.health,
		func(onLine func(string), onExit func(int, bool)) (execpkg.Session, error) {
			return c.host.Remote().Start(target, plan.health, onLine, onExit)
		},
		func(code int, stopped bool) {
			switch {
			case stopped:
				run.Status, run.Ended = exec.StatusStopped, time.Now()
				c.recordDeploy(plan, run)
			case code == 0:
				c.advanceDeploy(plan, run, StepPrune)
			case plan.autoRoll && plan.releaseID != "":
				c.rollbackAfterHealth(plan, run, code)
			default:
				run.Status, run.Code, run.Ended = exec.StatusFailed, code, time.Now()
				c.recordDeploy(plan, run)
				c.host.NotifyError("部署失败：健康检查（退出码 " + strconv.Itoa(code) + "）")
			}
		})
}

// rollbackAfterHealth 在健康检查失败后自动把 current 切回上一版本，
// 本次部署仍记为失败，原因里说明自动回滚是否成功。
func (c *Controller) rollbackAfterHealth(plan *Plan, run *DeployRun, code int) {
	script := RollbackScript(plan.target.Dir)
	target := plan.target
	target.Dir = "" // 基目录由脚本自己 cd，避免前置 cd 让 set -e 失效
	reason := fmt.Sprintf("健康检查失败（退出码 %d），已自动回滚到上一版本", code)
	c.runDeployStage(plan, run, StepRollback, "自动回滚：切换 current 到上一个发布版本",
		func(onLine func(string), onExit func(int, bool)) (execpkg.Session, error) {
			return c.host.Remote().Start(target, script, onLine, onExit)
		},
		func(rollbackCode int, stopped bool) {
			if stopped || rollbackCode != 0 {
				reason = fmt.Sprintf("健康检查失败（退出码 %d），自动回滚也失败（退出码 %d）", code, rollbackCode)
			}
			run.Step = StepHealth // 失败阶段记为健康检查，回滚只作为补救措施
			run.Status, run.Code, run.Ended = exec.StatusFailed, code, time.Now()
			run.Err = reason
			c.recordDeploy(plan, run)
			c.host.NotifyError("部署失败：" + reason)
		})
}

// runDeployPrune 清理远端旧版本目录：保留最近 keep 个版本，失败只提示、不影响部署结果。
func (c *Controller) runDeployPrune(plan *Plan, run *DeployRun) {
	command := PruneScript(plan.target.Dir, plan.keep)
	c.runDeployStage(plan, run, StepPrune, command,
		func(onLine func(string), onExit func(int, bool)) (execpkg.Session, error) {
			return c.host.Remote().Start(plan.target, command, onLine, onExit)
		},
		func(code int, stopped bool) {
			switch {
			case stopped:
				run.Status, run.Ended = exec.StatusStopped, time.Now()
				c.recordDeploy(plan, run)
			case code != 0:
				// 部署本身已经成功，清理失败只是磁盘占用问题，不改变结果。
				run.Out.Append(fmt.Sprintf("警告：清理旧版本失败（退出码 %d），线上版本不受影响", code))
				c.advanceDeploy(plan, run, StepDone)
			default:
				c.advanceDeploy(plan, run, StepDone)
			}
		})
}

// runDeployRollback 在远端基目录执行回滚脚本；输出里的切换结果直接进部署输出面板。
func (c *Controller) runDeployRollback(plan *Plan, run *DeployRun) {
	script := RollbackScript(plan.target.Dir)
	target := plan.target
	target.Dir = "" // 基目录由脚本自己 cd，避免前置 cd 让 set -e 失效
	c.deployStage(plan, run, StepRollback, "切换 current 到上一个发布版本", StepPost,
		func(onLine func(string), onExit func(int, bool)) (execpkg.Session, error) {
			return c.host.Remote().Start(target, script, onLine, onExit)
		})
}

// deployStage 启动一个阶段的执行，结束后按退出码决定：成功则推进到 next 阶段，
// 非 0 或启动失败即停并记下失败阶段，被停止则记为已停止。
func (c *Controller) deployStage(plan *Plan, run *DeployRun, step Step, command string, next Step,
	start deployStart) {

	c.runDeployStage(plan, run, step, command, start, func(code int, stopped bool) {
		switch {
		case stopped:
			run.Status, run.Ended = exec.StatusStopped, time.Now()
			c.recordDeploy(plan, run)
		case code != 0:
			run.Status, run.Code, run.Ended = exec.StatusFailed, code, time.Now()
			c.recordDeploy(plan, run)
			c.host.NotifyError("部署失败：" + StepName(step) + "（退出码 " + strconv.Itoa(code) + "）")
		default:
			c.advanceDeploy(plan, run, next)
		}
	})
}

// runDeployStage 是阶段执行的公共外壳：写阶段标题与命令回显、计时、接线输出，
// 结束后回主线程调用 done（参数为退出码与是否被用户停止）。
func (c *Controller) runDeployStage(plan *Plan, run *DeployRun, step Step, command string,
	start deployStart, done func(code int, stopped bool)) {

	run.Step = step
	run.Out.Append("== " + StepName(step) + " ==")
	run.Out.Append("$ " + command)
	run.StageAt = time.Now() // 开始为本阶段计时，结束后写入部署历史
	var lastPaint time.Time
	session, err := start(
		func(line string) {
			run.Out.Append(line)
			if time.Since(lastPaint) >= exec.PaintInterval {
				lastPaint = time.Now()
				c.host.Invalidate() // 输出由缓冲的互斥保护，这里只请求重绘
			}
		},
		func(code int, stopped bool) {
			c.host.PostMain(func() {
				run.Session = nil
				run.FinishStage(code)
				done(code, stopped)
			})
		})
	if err != nil {
		run.FinishStage(-1)
		run.Status, run.Ended = exec.StatusFailed, time.Now()
		run.Err = "启动失败：" + err.Error()
		c.recordDeploy(plan, run)
		c.host.NotifyError("部署失败：" + run.Err)
		return
	}
	// 只有本阶段仍是当前阶段、且尚未被停止时才记下会话：
	// 测试里的假件会同步回调，此时外层阶段收尾时不该覆盖内层（新阶段）的会话。
	if run.Step == step && run.Status == exec.StatusRunning && run.Session == nil {
		run.Session = session
	}
}

// stepKey 返回阶段的稳定标识（写入部署历史用），与界面文案解耦。
func stepKey(step Step) string {
	switch step {
	case StepBuild:
		return "build"
	case StepPrepare:
		return "prepare"
	case StepSync:
		return "sync"
	case StepSwitch:
		return "switch"
	case StepPost:
		return "post"
	case StepHealth:
		return "health"
	case StepPrune:
		return "prune"
	case StepRollback:
		return "rollback"
	default:
		return ""
	}
}

// recordDeploy 把一次结束的部署写入部署历史并立即落盘；每次部署只记录一次。
//
// 参数：
//   - plan：本次部署的执行计划，提供项目、服务器与参数快照；
//   - run：部署状态，此时应已进入成功、失败或停止之一。
func (c *Controller) recordDeploy(plan *Plan, run *DeployRun) {
	if plan == nil || run == nil || run.Recorded {
		return
	}
	run.Recorded = true
	defer c.afterBatchRun(plan, run) // 批量部署：本台结束后推进下一台
	// 项目或引用在部署期间被移除时不再写历史，避免留下无法再从界面进入的孤儿记录。
	p, ok := c.host.ProjectByID(plan.projectID)
	if !ok {
		return
	}
	if _, ok := ProjectRefOf(p, plan.serverID); !ok {
		return
	}
	status, stage := domain.DeployStatusSucceeded, ""
	switch run.Status {
	case exec.StatusStopped:
		status = domain.DeployStatusStopped
	case exec.StatusFailed:
		status, stage = domain.DeployStatusFailed, stepKey(run.Step)
	}
	stages := make([]domain.DeployStageRecord, 0, len(run.Stages))
	for _, st := range run.Stages {
		stages = append(stages, domain.DeployStageRecord{
			Step: stepKey(st.Step), DurationMS: st.Dur.Milliseconds(), Code: st.Code,
		})
	}
	c.host.AppendDeploy(domain.DeployRecord{
		ID: storage.NewID(), ProjectID: plan.projectID, ServerID: plan.serverID,
		ServerName: plan.serverName,
		StartedAt:  run.Started, EndedAt: run.Ended,
		Status: status, Stage: stage, Code: run.Code, Message: run.Err,
		Release: plan.releaseID, Stages: stages,
		Commit: plan.commit, CommitSubject: plan.commitMsg,
		Batch: plan.batch, BatchIndex: plan.batchIndex, BatchTotal: plan.batchTotal,
		Config: domain.DeployConfig{
			Dir: plan.target.Dir, Source: plan.source, Build: plan.build,
			Post: plan.post, Excludes: slices.Clone(plan.excludes), Delete: plan.delete,
			Health: plan.health, AutoRollback: plan.autoRoll, KeepReleases: plan.keep,
		},
		Lines: run.Out.FullSnapshot(),
	})
	c.host.SaveDeployHistory()
}

// RetryDeploy 用一条历史记录里的参数快照重新部署：
// 构建命令、上传内容与排除规则都取记录里的值，不取当前页面上的配置。
func (c *Controller) RetryDeploy(projectID, serverID, recordID string) {
	if c.BatchRunning(projectID) {
		c.host.NotifyError("批量部署进行中，先停止批量再重试")
		return
	}
	p, ok := c.host.ProjectByID(projectID)
	if !ok {
		c.host.NotifyError("项目不存在")
		return
	}
	if _, ok := ProjectRefOf(p, serverID); !ok {
		c.host.NotifyError("项目已不再引用这台服务器")
		return
	}
	srv, ok := c.host.ServerByID(serverID)
	if !ok {
		c.host.NotifyError("服务器已被删除")
		return
	}
	rec, ok := c.host.DeployRunByID(projectID, serverID, recordID)
	if !ok {
		c.host.NotifyError("部署记录不存在")
		return
	}
	if run := c.StateOf(projectID).Deploys[serverID]; run != nil && run.Status == exec.StatusRunning {
		return // 已在部署
	}
	target := TargetOf(srv, strings.TrimSpace(rec.Config.Dir))
	if target.Dir == "" {
		c.host.NotifyError("先在「远端目录」里设置部署目标目录")
		return
	}
	plan := &Plan{
		projectID: projectID, serverID: serverID, serverName: srv.Name,
		projectDir: p.Path, source: rec.Config.Source,
		local: filepath.Join(p.Path, strings.TrimSpace(rec.Config.Source)), target: target,
		build: rec.Config.Build, excludes: rec.Config.Excludes,
		delete: rec.Config.Delete, post: rec.Config.Post,
		health: rec.Config.Health, autoRoll: rec.Config.AutoRollback,
		keep: rec.Config.KeepReleases,
	}
	plan.commit, plan.commitMsg = c.deployHeadCommit(p.Path)
	plan.SetReleaseAt(time.Now()) // 重试同样生成新的发布版本目录
	if plan.delete {
		c.askDeploy(plan) // 删除远端多余文件不可逆，先确认
		return
	}
	c.beginDeploy(plan)
}

// AskDeleteDeploy 二次确认后删除一条部署记录，删除后回到历史列表。
func (c *Controller) AskDeleteDeploy(rec domain.DeployRecord) {
	at := rec.StartedAt.Local().Format("01-02 15:04:05")
	c.host.AskConfirm("删除部署记录", "删除 "+at+" 的部署记录后不能恢复。", "删除", func() {
		if !c.host.DeleteDeployRun(rec.ProjectID, rec.ServerID, rec.ID) {
			return
		}
		c.host.SaveDeployHistory()
		c.StateOf(rec.ProjectID).DeployHistID = "" // 回到列表
		c.host.NotifySuccess("已删除部署记录")
	})
}

// StopDeploy 停止某台服务器上正在进行的部署；未在部署时是空操作。
func (c *Controller) StopDeploy(projectID, serverID string) {
	run := c.StateOf(projectID).Deploys[serverID]
	if run == nil || run.Session == nil {
		return
	}
	run.Session.Stop()
	c.host.NotifyWarn("已停止部署，已上传的文件不会回滚")
}

// StopDeploys 停止指定项目里正在进行的部署。
func (c *Controller) StopDeploys(projectID string) {
	s := c.states[projectID]
	if s == nil {
		return
	}
	for _, run := range s.Deploys {
		if run.Session != nil {
			run.Session.Stop()
		}
	}
}

// StopAllDeploys 停止所有项目里正在进行的部署（退出应用前调用）。
func (c *Controller) StopAllDeploys() {
	for id := range c.states {
		c.StopDeploys(id)
	}
}

// BatchRunning 报告项目是否正在批量部署（含等待确认阶段）。
func (c *Controller) BatchRunning(projectID string) bool {
	b := c.StateOf(projectID).Batch
	return b != nil && !b.Done
}

// StartDeployBatch 启动一次批量部署：先检查互斥与全部目标，任一目标不合法则整批不开始。
//
// 参数：projectID 是项目 ID。
// 返回：无。拒绝启动的原因通过提示给出。
func (c *Controller) StartDeployBatch(projectID string) {
	s := c.StateOf(projectID)
	if b := s.Batch; b != nil && !b.Done {
		return // 已有批次在进行
	}
	p, ok := c.host.ProjectByID(projectID)
	if !ok {
		return
	}
	if len(p.Servers) < 2 {
		c.host.NotifyError("批量部署至少需要引用两台服务器")
		return
	}
	if DeployBusy(s) {
		c.host.NotifyError("有部署正在进行，等它结束再批量部署")
		return
	}
	// 全量预检：任一目标的参数不合法都不开始，避免部署到一半才失败。
	plans := make([]*Plan, 0, len(p.Servers))
	for _, ref := range p.Servers {
		plan, err := c.deployPlan(projectID, ref.ServerID)
		if err != nil {
			c.host.NotifyError("批量部署未开始：" + c.refName(ref) + "：" + err.Error())
			return
		}
		plans = append(plans, plan)
	}
	b := &Batch{
		ID: time.Now().Format("20060102-150405"), ProjectID: projectID,
		Plans: plans, Total: len(plans),
		StopOnFail: !s.BatchContinue, Follow: true,
	}
	for i, plan := range plans {
		plan.batch, plan.batchIndex, plan.batchTotal = b.ID, i+1, b.Total
	}
	if batchNeedsDelete(b) {
		c.askBatch(b) // 删除远端多余文件不可逆，整批只确认一次
		return
	}
	c.launchBatch(b)
}

// batchNeedsDelete 报告批次里是否有目标勾选了「删除远端多余文件」。
func batchNeedsDelete(b *Batch) bool {
	for _, plan := range b.Plans {
		if plan.delete {
			return true
		}
	}
	return false
}

// askBatch 弹出批量部署的删除确认，确认后开始批次。
func (c *Controller) askBatch(b *Batch) {
	title := fmt.Sprintf("批量部署到 %d 台服务器？", b.Total)
	message := "按引用顺序依次部署：\n" + batchTargetLines(b) +
		"\n\n其中勾选了「删除远端多余文件」的目标，远端目录里不在本地内容中的文件会被删除，确认开始批量部署吗？"
	c.host.AskConfirm(title, message, "开始部署", func() { c.launchBatch(b) })
}

// batchTargetLines 返回确认对话框里的目标清单：服务器名 → 远端目录，删除开关单独标注。
func batchTargetLines(b *Batch) string {
	lines := make([]string, 0, len(b.Plans))
	for _, plan := range b.Plans {
		line := plan.serverName + " → " + plan.target.Dir
		if plan.delete {
			line += "（删除远端多余文件）"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// launchBatch 把批次挂到项目状态上并开始第一台；确认期间已有新批次时放弃旧的。
func (c *Controller) launchBatch(b *Batch) {
	s := c.StateOf(b.ProjectID)
	if existing := s.Batch; existing != nil && !existing.Done {
		return
	}
	s.Batch = b
	c.beginNextBatch(b.ProjectID)
}

// beginNextBatch 开始队列里的下一台；队列空了则结束批次并给出汇总。
//
// 参数：projectID 是项目 ID。
// 返回：无。
func (c *Controller) beginNextBatch(projectID string) {
	s := c.StateOf(projectID)
	b := s.Batch
	if b == nil || b.Done || b.Current != "" {
		return
	}
	if b.Stopping {
		b.Finish()
		return
	}
	if b.Index >= len(b.Plans) {
		b.Finish()
		if b.Failed > 0 {
			c.host.NotifyWarn(BatchStatusText(b))
		} else {
			c.host.NotifySuccess(BatchStatusText(b))
		}
		return
	}
	plan := b.Plans[b.Index]
	b.Index++
	b.Current, b.CurrentName = plan.serverID, plan.serverName
	if b.Follow {
		s.Selected = plan.serverID // 批次默认跟随当前服务器
	}
	plan.SetReleaseAt(time.Now()) // 每台用自己的发布版本号
	c.beginDeployAt(plan, StepBuild)
}

// afterBatchRun 在某个目标结束时推进批次：计数并按策略结束或开始下一台。
// 由 recordDeploy 在写完历史后调用，保证每台只推进一次。
//
// 参数：
//   - plan：结束的部署计划，携带批次号；
//   - run：结束时的部署状态。
func (c *Controller) afterBatchRun(plan *Plan, run *DeployRun) {
	if plan == nil || plan.batch == "" || run == nil {
		return
	}
	s := c.StateOf(plan.projectID)
	b := s.Batch
	if b == nil || b.Done || b.ID != plan.batch || plan.serverID != b.Current {
		return // 不是当前批次里的这一台（如批次外的重试）
	}
	switch run.Status {
	case exec.StatusExited:
		b.Succeeded++
	case exec.StatusFailed:
		b.Failed++
	}
	b.Current, b.CurrentName = "", ""
	switch {
	case run.Status == exec.StatusStopped:
		b.Stopped, b.Stopping = true, true // 停止当前这台等同结束批次
	case run.Status == exec.StatusFailed && b.StopOnFail:
		b.Stopping = true // 失败即停
	case run.Status == exec.StatusFailed:
		c.host.NotifyWarn("部署失败：" + plan.serverName + "（继续下一台）")
	}
	if b.Stopping {
		b.Finish()
		return
	}
	c.beginNextBatch(plan.projectID)
}

// StopDeployBatch 停止批量部署：停止当前这台并清空剩余队列。
//
// 参数：projectID 是项目 ID。
// 返回：无。没有进行中的批次时是空操作。
func (c *Controller) StopDeployBatch(projectID string) {
	s := c.StateOf(projectID)
	b := s.Batch
	if b == nil || b.Done {
		return
	}
	b.Stopping, b.Stopped = true, true
	if b.Index < len(b.Plans) {
		b.Plans = b.Plans[:b.Index] // 清空剩余队列，已开始的这台走完结束流程
	}
	if b.Current == "" {
		b.Finish()
		c.host.NotifyWarn("已停止批量部署")
		return
	}
	if run := s.Deploys[b.Current]; run != nil && run.Session != nil {
		run.Session.Stop()
	}
	c.host.NotifyWarn("已停止批量部署，已上传的文件不会回滚")
}

// dangerousPatterns 命中的命令在执行前需要二次确认。
var dangerousPatterns = []*regexp.Regexp{
	regexp.MustCompile(`\brm\s+-[a-z]*[rf]`),     // rm -rf、rm -f、rm -r
	regexp.MustCompile(`\bmkfs(\.[a-z0-9]+)?\b`), // mkfs、mkfs.ext4
	regexp.MustCompile(`\bdd\b`),                 // dd 裸写设备
	regexp.MustCompile(`\btruncate\b`),
	regexp.MustCompile(`\bshutdown\b`),
	regexp.MustCompile(`\breboot\b`),
	regexp.MustCompile(`\bkill\s+-9\b`),
	regexp.MustCompile(`\bsystemctl\s+(stop|restart|disable)\b`),
}

// isDangerousCommand 报告命令是否命中危险模式。
func isDangerousCommand(command string) bool {
	for _, re := range dangerousPatterns {
		if re.MatchString(command) {
			return true
		}
	}
	return false
}
