// 文件：deployflow.go
// 功能：部署与回滚的确认、启动与阶段推进。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"strings"
	"time"

	"github.com/egoist/mygo"

	"portal/internal/platform"
	"portal/ui/shell/exec"
)

// askDeploy 弹出「删除远端多余文件」的二次确认，确认后开始部署。
// 系统对话框会阻塞到用户作答，因此在后台协程里弹出；测试可注入 confirm 同步替换。
func (a *App) askDeploy(plan *deployPlan) {
	title := "部署到 " + plan.serverName + "？"
	message := "远端目录：" + plan.target.Dir + "\n\n已勾选「删除远端多余文件」，远端目录里不在本地内容中的文件会被删除，确认部署吗？"
	if a.confirm != nil {
		if a.confirm(title, message) {
			a.beginDeploy(plan)
		}
		return
	}
	var confirmed bool
	a.asyncRun(func() error {
		result, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:        a.win,
			Type:          mygo.MessageWarning,
			Title:         title,
			Message:       message,
			Buttons:       []string{"部署", "取消"},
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
			a.beginDeploy(plan)
		}
	})
}

// beginDeploy 记录一次部署的开始状态并进入第一个阶段。
func (a *App) beginDeploy(plan *deployPlan) { a.beginDeployAt(plan, deployBuild) }

// beginDeployAt 记录一次操作的开始状态并从 step 起执行；回滚从 deployRollback 起。
func (a *App) beginDeployAt(plan *deployPlan, step deployStep) {
	s := a.remoteStateOf(plan.projectID)
	run := s.deployRunFor(plan.serverID)
	run.out.Reset()
	run.status, run.code, run.runErr = exec.StatusRunning, 0, ""
	run.started, run.ended = time.Now(), time.Time{}
	run.list.FollowEnd = true // 新一次部署从末尾开始跟随输出
	run.showHidden = false    // 新一次部署的折叠状态重新开始
	run.stages, run.stageAt = nil, time.Time{}
	run.recorded = false      // 新一次部署重新写历史
	s.outView = outViewDeploy // 输出区切到部署输出
	a.advanceDeploy(plan, run, step)
}

// advanceDeploy 从 step 起找到下一个要执行的阶段并启动；都执行完则标记成功。
func (a *App) advanceDeploy(plan *deployPlan, run *deployRun, step deployStep) {
	for {
		switch {
		case step == deployBuild && plan.build == "":
			step = deployPrepare // 没有构建命令，跳过
		case step == deployPost && plan.post == "":
			step = deployHealth // 没有发布后命令，跳过
		case step == deployHealth && plan.health == "":
			step = deployPrune // 没有健康检查命令，跳过
		case step == deployPrune && plan.keep <= 0:
			step = deployDone // 未配置保留数，不清理旧版本
		case step == deployDone:
			run.step, run.status, run.code, run.ended = deployDone, exec.StatusExited, 0, time.Now()
			// 先提示本台结果，再写历史：写历史会推进批量部署的下一台，
			// 批次结束的汇总提示才能落在最后。
			a.notifySuccess("部署完成：" + plan.serverName)
			a.recordDeploy(plan, run)
			return
		case step == deployBuild:
			a.runDeployBuild(plan, run)
			return
		case step == deployPrepare:
			a.runDeployPrepare(plan, run)
			return
		case step == deploySync:
			if err := checkDeploySource(plan); err != nil {
				a.failDeployAt(plan, run, deploySync, err.Error())
				return
			}
			a.runDeploySync(plan, run)
			return
		case step == deploySwitch:
			a.runDeploySwitch(plan, run)
			return
		case step == deployHealth:
			a.runDeployHealth(plan, run)
			return
		case step == deployPrune:
			a.runDeployPrune(plan, run)
			return
		case step == deployRollback:
			a.runDeployRollback(plan, run)
			return
		default: // deployPost
			a.runDeployPost(plan, run)
			return
		}
	}
}

// askRollback 回滚会立刻改变线上版本，先确认再从回滚阶段开始。
func (a *App) askRollback(projectID, serverID string) {
	a.askConfirm("回滚到上一版本？", "会把 current 切回上一个发布版本，并执行发布后命令（如有）。", "回滚", func() {
		a.startRollback(projectID, serverID)
	})
}

// startRollback 回滚到上一个发布版本：把 current 软链切回更早的最新版本，
// 成功后执行发布后命令。没有更早的版本时由脚本失败并在输出里说明。
func (a *App) startRollback(projectID, serverID string) {
	if a.batchRunning(projectID) {
		a.notifyError("批量部署进行中，先停止批量再回滚")
		return
	}
	plan, err := a.deployPlan(projectID, serverID)
	if err != nil {
		a.notifyError(err.Error())
		return
	}
	if run := a.remoteStateOf(projectID).deploys[serverID]; run != nil && run.status == exec.StatusRunning {
		return // 部署或回滚进行中
	}
	plan.releaseID, plan.releaseDir = "", "" // 回滚不产生新版本
	plan.commit, plan.commitMsg = "", ""     // 回滚不是一次新的发布
	plan.autoRoll = false                    // 回滚后健康检查再失败时不自动回滚，避免来回切
	a.beginDeployAt(plan, deployRollback)
}

// runDeployRollback 在远端基目录执行回滚脚本；输出里的切换结果直接进部署输出面板。
func (a *App) runDeployRollback(plan *deployPlan, run *deployRun) {
	script := deployRollbackScript(plan.target.Dir)
	target := plan.target
	target.Dir = "" // 基目录由脚本自己 cd，避免前置 cd 让 set -e 失效
	a.deployStage(plan, run, deployRollback, "切换 current 到上一个发布版本", deployPost,
		func(onLine func(string), onExit func(int, bool)) (platform.Session, error) {
			return a.remote.Start(target, script, onLine, onExit)
		})
}

// deployRollbackScript 返回回滚脚本：版本目录按时间戳命名，排序即发布先后，
// 取严格早于当前版本的最新一个切过去；没有可回滚的版本时以退出码 3 结束。
//
// 参数：base 是远端基目录，其下有 releases/<版本号> 与 current 软链。
// 返回：可直接交给远端 shell 执行的多行脚本。
func deployRollbackScript(base string) string {
	return strings.Join([]string{
		"set -e",
		"cd " + platform.QuoteRemotePath(base),
		`cur=$(basename "$(readlink current 2>/dev/null || true)")`,
		`prev=$(ls -1 releases 2>/dev/null | sort | awk -v c="$cur" '$0 < c' | tail -n 1)`,
		`if [ -z "$prev" ]; then echo "没有更早的发布版本可回滚" >&2; exit 3; fi`,
		`ln -sfn "$PWD/releases/$prev" "$PWD/current"`,
		`echo "已回滚到 $prev"`,
	}, "\n")
}
