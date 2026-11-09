// 文件：deployrecord.go
// 功能：部署记录写入与运行停止。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"slices"

	"portal/internal/storage"
	"portal/ui/shell/exec"
)

// deployStepKey 返回阶段的稳定标识（写入部署历史用），与界面文案解耦。
func deployStepKey(step deployStep) string {
	switch step {
	case deployBuild:
		return "build"
	case deployPrepare:
		return "prepare"
	case deploySync:
		return "sync"
	case deploySwitch:
		return "switch"
	case deployPost:
		return "post"
	case deployHealth:
		return "health"
	case deployPrune:
		return "prune"
	case deployRollback:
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
func (a *App) recordDeploy(plan *deployPlan, run *deployRun) {
	if plan == nil || run == nil || run.recorded {
		return
	}
	run.recorded = true
	defer a.afterBatchRun(plan, run) // 批量部署：本台结束后推进下一台
	// 项目或引用在部署期间被移除时不再写历史，避免留下无法再从界面进入的孤儿记录。
	p, ok := a.store.ByID(plan.projectID)
	if !ok {
		return
	}
	if _, ok := projectRefOf(p, plan.serverID); !ok {
		return
	}
	status, stage := storage.DeployStatusSucceeded, ""
	switch run.status {
	case exec.StatusStopped:
		status = storage.DeployStatusStopped
	case exec.StatusFailed:
		status, stage = storage.DeployStatusFailed, deployStepKey(run.step)
	}
	stages := make([]storage.DeployStageRecord, 0, len(run.stages))
	for _, st := range run.stages {
		stages = append(stages, storage.DeployStageRecord{
			Step: deployStepKey(st.step), DurationMS: st.dur.Milliseconds(), Code: st.code,
		})
	}
	a.store.AppendDeploy(storage.DeployRecord{
		ID: storage.NewID(), ProjectID: plan.projectID, ServerID: plan.serverID,
		ServerName: plan.serverName,
		StartedAt:  run.started, EndedAt: run.ended,
		Status: status, Stage: stage, Code: run.code, Message: run.runErr,
		Release: plan.releaseID, Stages: stages,
		Commit: plan.commit, CommitSubject: plan.commitMsg,
		Batch: plan.batch, BatchIndex: plan.batchIndex, BatchTotal: plan.batchTotal,
		Config: storage.DeployConfig{
			Dir: plan.target.Dir, Source: plan.source, Build: plan.build,
			Post: plan.post, Excludes: slices.Clone(plan.excludes), Delete: plan.delete,
			Health: plan.health, AutoRollback: plan.autoRoll, KeepReleases: plan.keep,
		},
		Lines: run.out.FullSnapshot(),
	})
	a.saveDeployHistory()
}

// stopDeploy 停止某台服务器上正在进行的部署；未在部署时是空操作。
func (a *App) stopDeploy(projectID, serverID string) {
	run := a.remoteStateOf(projectID).deploys[serverID]
	if run == nil || run.session == nil {
		return
	}
	run.session.Stop()
	a.notifyWarn("已停止部署，已上传的文件不会回滚")
}

// stopDeploys 停止指定项目里正在进行的部署。
func (a *App) stopDeploys(projectID string) {
	s := a.remoteStates[projectID]
	if s == nil {
		return
	}
	for _, run := range s.deploys {
		if run.session != nil {
			run.session.Stop()
		}
	}
}

// stopAllDeploys 停止所有项目里正在进行的部署（退出应用前调用）。
func (a *App) stopAllDeploys() {
	for id := range a.remoteStates {
		a.stopDeploys(id)
	}
}
