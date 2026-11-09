// 文件：deploystage.go
// 功能：部署各阶段命令的拼装与执行。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"portal/internal/platform"
	"portal/ui/shell/exec"
)

// runDeployBuild 执行本地构建阶段（在项目根）。
func (a *App) runDeployBuild(plan *deployPlan, run *deployRun) {
	a.deployStage(plan, run, deployBuild, plan.build, deployPrepare,
		func(onLine func(string), onExit func(int, bool)) (platform.Session, error) {
			return a.runner.Start(plan.projectDir, plan.build, nil, onLine, onExit)
		})
}

// runDeployPrepare 在远端建好本次发布目录（顺便验证连接与权限，避免依赖 rsync 建目录）。
func (a *App) runDeployPrepare(plan *deployPlan, run *deployRun) {
	command := "mkdir -p " + platform.QuoteRemotePath(plan.releaseDir)
	a.deployStage(plan, run, deployPrepare, command, deploySync,
		func(onLine func(string), onExit func(int, bool)) (platform.Session, error) {
			return a.remote.Start(plan.target, command, onLine, onExit)
		})
}

// runDeploySync 执行上传阶段：内容先进新版本目录，此时 current 仍指向旧版本。
func (a *App) runDeploySync(plan *deployPlan, run *deployRun) {
	opts := platform.SyncOptions{Excludes: plan.excludes, DeleteExtraneous: plan.delete}
	target := plan.target
	target.Dir = plan.releaseDir
	a.deployStage(plan, run, deploySync, deployEcho(plan), deploySwitch,
		func(onLine func(string), onExit func(int, bool)) (platform.Session, error) {
			return a.sync.Start(target, plan.local, opts, onLine, onExit)
		})
}

// runDeploySwitch 把 current 软链切到本次发布目录；上传完整后才切换，失败时线上仍是旧版本。
func (a *App) runDeploySwitch(plan *deployPlan, run *deployRun) {
	command := "ln -sfn " + platform.QuoteRemotePath(plan.releaseDir) + " " + platform.QuoteRemotePath(plan.currentDir)
	a.deployStage(plan, run, deploySwitch, command, deployPost,
		func(onLine func(string), onExit func(int, bool)) (platform.Session, error) {
			return a.remote.Start(plan.target, command, onLine, onExit)
		})
}

// runDeployPost 执行远端发布后命令（在 current 目录内，即刚切过去的版本）。
func (a *App) runDeployPost(plan *deployPlan, run *deployRun) {
	target := plan.target
	target.Dir = plan.currentDir
	a.deployStage(plan, run, deployPost, plan.post, deployHealth,
		func(onLine func(string), onExit func(int, bool)) (platform.Session, error) {
			return a.remote.Start(target, plan.post, onLine, onExit)
		})
}

// runDeployHealth 在 current 目录执行健康检查；失败时按配置自动回滚到上一版本。
func (a *App) runDeployHealth(plan *deployPlan, run *deployRun) {
	target := plan.target
	target.Dir = plan.currentDir
	a.runDeployStage(plan, run, deployHealth, plan.health,
		func(onLine func(string), onExit func(int, bool)) (platform.Session, error) {
			return a.remote.Start(target, plan.health, onLine, onExit)
		},
		func(code int, stopped bool) {
			switch {
			case stopped:
				run.status, run.ended = exec.StatusStopped, time.Now()
				a.recordDeploy(plan, run)
			case code == 0:
				a.advanceDeploy(plan, run, deployPrune)
			case plan.autoRoll && plan.releaseID != "":
				a.rollbackAfterHealth(plan, run, code)
			default:
				run.status, run.code, run.ended = exec.StatusFailed, code, time.Now()
				a.recordDeploy(plan, run)
				a.notifyError("部署失败：健康检查（退出码 " + strconv.Itoa(code) + "）")
			}
		})
}

// rollbackAfterHealth 在健康检查失败后自动把 current 切回上一版本，
// 本次部署仍记为失败，原因里说明自动回滚是否成功。
func (a *App) rollbackAfterHealth(plan *deployPlan, run *deployRun, code int) {
	script := deployRollbackScript(plan.target.Dir)
	target := plan.target
	target.Dir = "" // 基目录由脚本自己 cd，避免前置 cd 让 set -e 失效
	reason := fmt.Sprintf("健康检查失败（退出码 %d），已自动回滚到上一版本", code)
	a.runDeployStage(plan, run, deployRollback, "自动回滚：切换 current 到上一个发布版本",
		func(onLine func(string), onExit func(int, bool)) (platform.Session, error) {
			return a.remote.Start(target, script, onLine, onExit)
		},
		func(rollbackCode int, stopped bool) {
			if stopped || rollbackCode != 0 {
				reason = fmt.Sprintf("健康检查失败（退出码 %d），自动回滚也失败（退出码 %d）", code, rollbackCode)
			}
			run.step = deployHealth // 失败阶段记为健康检查，回滚只作为补救措施
			run.status, run.code, run.ended = exec.StatusFailed, code, time.Now()
			run.runErr = reason
			a.recordDeploy(plan, run)
			a.notifyError("部署失败：" + reason)
		})
}

// runDeployPrune 清理远端旧版本目录：保留最近 keep 个版本，失败只提示、不影响部署结果。
func (a *App) runDeployPrune(plan *deployPlan, run *deployRun) {
	command := deployPruneScript(plan.target.Dir, plan.keep)
	a.runDeployStage(plan, run, deployPrune, command,
		func(onLine func(string), onExit func(int, bool)) (platform.Session, error) {
			return a.remote.Start(plan.target, command, onLine, onExit)
		},
		func(code int, stopped bool) {
			switch {
			case stopped:
				run.status, run.ended = exec.StatusStopped, time.Now()
				a.recordDeploy(plan, run)
			case code != 0:
				// 部署本身已经成功，清理失败只是磁盘占用问题，不改变结果。
				run.out.Append(fmt.Sprintf("警告：清理旧版本失败（退出码 %d），线上版本不受影响", code))
				a.advanceDeploy(plan, run, deployDone)
			default:
				a.advanceDeploy(plan, run, deployDone)
			}
		})
}

// deployPruneScript 返回清理旧版本的脚本：按版本号倒序保留最近 keep 个目录，
// 且永不删除 current 指向的版本与它的上一个版本（回滚目标）。
//
// 参数：
//   - base：远端基目录，其下有 releases/<版本号> 与 current 软链；
//   - keep：要保留的版本目录数（调用方保证大于 0）。
//
// 返回：可直接交给远端 shell 执行的多行脚本；删除动作逐条回显。
func deployPruneScript(base string, keep int) string {
	return strings.Join([]string{
		"set -e",
		"cd " + platform.QuoteRemotePath(base),
		`cur=$(basename "$(readlink current 2>/dev/null || true)")`,
		`prev=$(ls -1 releases 2>/dev/null | sort | awk -v c="$cur" '$0 < c' | tail -n 1)`,
		fmt.Sprintf("keep=%d", keep),
		`count=0`,
		`for v in $(ls -1 releases 2>/dev/null | sort -r); do`,
		`  count=$((count + 1))`,
		`  if [ "$count" -le "$keep" ]; then continue; fi`,
		`  if [ "$v" = "$cur" ] || [ "$v" = "$prev" ]; then continue; fi`,
		`  rm -rf "releases/$v"`,
		`  echo "已清理旧版本 $v"`,
		`done`,
	}, "\n")
}

// deployEcho 返回上传阶段回显用的命令摘要（真正执行的 argv 在 core 里构造）。
func deployEcho(plan *deployPlan) string {
	dest := plan.target.Host
	if plan.target.User != "" {
		dest = plan.target.User + "@" + dest
	}
	echo := fmt.Sprintf("rsync -avz %s/ → %s:%s/", plan.local, dest, plan.releaseDir)
	if plan.delete {
		echo += "（--delete）"
	}
	if n := len(plan.excludes); n > 0 {
		echo += fmt.Sprintf("，排除 %d 条", n)
	}
	return echo
}

// deployStage 启动一个阶段的执行，结束后按退出码决定：成功则推进到 next 阶段，
// 非 0 或启动失败即停并记下失败阶段，被停止则记为已停止。
func (a *App) deployStage(plan *deployPlan, run *deployRun, step deployStep, command string, next deployStep,
	start deployStart) {

	a.runDeployStage(plan, run, step, command, start, func(code int, stopped bool) {
		switch {
		case stopped:
			run.status, run.ended = exec.StatusStopped, time.Now()
			a.recordDeploy(plan, run)
		case code != 0:
			run.status, run.code, run.ended = exec.StatusFailed, code, time.Now()
			a.recordDeploy(plan, run)
			a.notifyError("部署失败：" + deployStepName(step) + "（退出码 " + strconv.Itoa(code) + "）")
		default:
			a.advanceDeploy(plan, run, next)
		}
	})
}

// runDeployStage 是阶段执行的公共外壳：写阶段标题与命令回显、计时、接线输出，
// 结束后回主线程调用 done（参数为退出码与是否被用户停止）。
func (a *App) runDeployStage(plan *deployPlan, run *deployRun, step deployStep, command string,
	start deployStart, done func(code int, stopped bool)) {

	run.step = step
	run.out.Append("== " + deployStepName(step) + " ==")
	run.out.Append("$ " + command)
	run.stageAt = time.Now() // 开始为本阶段计时，结束后写入部署历史
	var lastPaint time.Time
	session, err := start(
		func(line string) {
			run.out.Append(line)
			if time.Since(lastPaint) >= exec.PaintInterval {
				lastPaint = time.Now()
				a.invalidate() // 输出由缓冲的互斥保护，这里只请求重绘
			}
		},
		func(code int, stopped bool) {
			a.postMain(func() {
				run.session = nil
				run.finishStage(code)
				done(code, stopped)
			})
		})
	if err != nil {
		run.finishStage(-1)
		run.status, run.ended = exec.StatusFailed, time.Now()
		run.runErr = "启动失败：" + err.Error()
		a.recordDeploy(plan, run)
		a.notifyError("部署失败：" + run.runErr)
		return
	}
	// 只有本阶段仍是当前阶段、且尚未被停止时才记下会话：
	// 测试里的假件会同步回调，此时外层阶段收尾时不该覆盖内层（新阶段）的会话。
	if run.step == step && run.status == exec.StatusRunning && run.session == nil {
		run.session = session
	}
}
