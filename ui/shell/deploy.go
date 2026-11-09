package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
	"portal/internal/storage"
)

// deployStep 是部署流水线的阶段。
type deployStep int

const (
	deployIdle    deployStep = iota // 未开始
	deployBuild                     // 本地构建（命令为空则跳过）
	deployPrepare                   // 远端建发布目录（顺便验证连接与权限）
	deploySync                      // rsync 上传到发布目录
	deploySwitch                    // 把 current 软链切到本次发布
	deployPost                      // 远端发布后命令（命令为空则跳过）
	deployHealth                    // 远端健康检查（命令为空则跳过）
	deployPrune                     // 清理远端旧版本目录（未配置保留数则跳过）
	deployDone                      // 全部阶段完成

	deployRollback // 单独的回滚：把 current 切回上一个发布版本
)

// deployStepName 返回阶段在界面上的名字；未开始时为空串。
func deployStepName(step deployStep) string {
	switch step {
	case deployBuild:
		return "构建"
	case deployPrepare:
		return "准备远端目录"
	case deploySync:
		return "上传"
	case deploySwitch:
		return "切换版本"
	case deployPost:
		return "发布"
	case deployHealth:
		return "健康检查"
	case deployPrune:
		return "清理旧版本"
	case deployRollback:
		return "回滚"
	default:
		return ""
	}
}

// deployRun 是一次部署的状态（一个「项目 × 服务器」同一时刻只允许一次）。
type deployRun struct {
	step       deployStep          // 当前阶段
	out        outputBuffer        // 全部阶段的输出（阶段标题分隔）
	list       ui.ListState        // 输出列表（跟随末尾）
	status     runStatus           // 复用共用的运行状态
	code       int                 // 结束阶段的退出码
	started    time.Time           // 开始时刻
	ended      time.Time           // 结束时刻；进行中为零值
	runErr     string              // 启动失败等非退出码原因
	session    platform.Session    // 当前阶段的会话（用于停止）
	showHidden bool                // 是否已展开被折叠的更早输出
	stages     []deployStageTiming // 已结束阶段的耗时，结束后写入部署历史
	stageAt    time.Time           // 当前阶段的开始时刻；零值表示没有阶段在计时
	recorded   bool                // 本次部署是否已写入部署历史（避免重复记录）
}

// deployStageTiming 记录一个阶段的耗时与退出码，供结束后写入部署历史。
type deployStageTiming struct {
	step deployStep    // 阶段
	dur  time.Duration // 耗时
	code int           // 退出码
}

// finishStage 记下当前阶段的耗时并停止计时；没有阶段在计时时忽略。
func (r *deployRun) finishStage(code int) {
	if r.stageAt.IsZero() {
		return
	}
	r.stages = append(r.stages, deployStageTiming{step: r.step, dur: time.Since(r.stageAt), code: code})
	r.stageAt = time.Time{}
}

// elapsed 返回部署耗时：进行中算到此刻，结束后算到结束时刻。
func (r *deployRun) elapsed() time.Duration { return elapsedOf(r.started, r.ended) }

// deployPlan 是一次部署的执行计划：校验通过后组装，流水线各阶段只读它。
type deployPlan struct {
	projectID  string
	serverID   string
	serverName string
	projectDir string                // 本地项目根（构建的工作目录）
	source     string                // 上传内容在项目内的相对目录（历史快照用）
	local      string                // 上传内容的本地绝对目录
	target     platform.RemoteTarget // 远端目标（Dir 为基目录）
	build      string                // 本地构建命令（可空）
	excludes   []string              // 上传排除规则
	delete     bool                  // 上传时删除远端多余文件
	post       string                // 远端发布后命令（可空）
	health     string                // 远端健康检查命令（可空）
	autoRoll   bool                  // 健康检查失败时是否自动回滚
	keep       int                   // 远端保留的发布版本数；0 表示不清理
	commit     string                // 部署时本地 HEAD 的短哈希（非 git 仓库为空）
	commitMsg  string                // 部署时 HEAD 提交的标题
	releaseID  string                // 本次发布的版本号（releases 下的目录名；回滚为空）
	releaseDir string                // 远端发布目录：<基目录>/releases/<版本号>
	currentDir string                // 远端 current 软链：<基目录>/current
	batch      string                // 批量部署的批次号；单独部署为空
	batchIndex int                   // 本台在批次里的台号（1 起始）；0 表示不在批次里
	batchTotal int                   // 批次的目标服务器数；0 表示不在批次里
}

// setReleaseAt 按给定时刻生成本次发布的版本号与相关远端目录。
//
// 参数：at 是发布时刻，格式化成精确到秒的版本号。
// 返回：无。就地更新 releaseID、releaseDir 与 currentDir。
//
// 每个版本一个独立目录，current 软链只在切换阶段更新：上传失败时线上仍是旧版本，
// 回滚只需把软链切回去。批量部署在每台开始时重新调用，让每台用自己的发布时刻。
func (p *deployPlan) setReleaseAt(at time.Time) {
	base := strings.TrimRight(p.target.Dir, "/")
	p.releaseID = at.Format("20060102-150405")
	p.releaseDir = base + "/releases/" + p.releaseID
	p.currentDir = base + "/current"
}

// deployRunFor 返回某台服务器的部署状态，必要时创建。
func (s *remoteState) deployRunFor(serverID string) *deployRun {
	if r := s.deploys[serverID]; r != nil {
		return r
	}
	r := &deployRun{}
	s.deploys[serverID] = r
	return r
}

// deployStatusText 返回部署状态的说明文案。
func deployStatusText(run *deployRun) string {
	if run == nil {
		return "未部署"
	}
	switch run.status {
	case statusRunning:
		return "部署中：" + deployStepName(run.step) + "…"
	case statusExited:
		return "部署成功 · " + elapsedText(run.elapsed())
	case statusStopped:
		return "已停止 · " + elapsedText(run.elapsed())
	case statusFailed:
		if run.runErr != "" {
			return "部署失败：" + run.runErr
		}
		return fmt.Sprintf("部署失败：%s（退出码 %d）· %s", deployStepName(run.step), run.code, elapsedText(run.elapsed()))
	default:
		return "未部署"
	}
}

// deployStatusColor 返回部署状态文案的颜色，与状态语义一致。
func deployStatusColor(t *ui.Theme, run *deployRun) ui.Color {
	if run == nil {
		return t.TextMuted
	}
	switch run.status {
	case statusRunning:
		return t.Accent
	case statusExited:
		return t.Success
	case statusStopped:
		return t.Warning
	default:
		return t.Danger
	}
}

// deployOutputPanel 构建部署输出面板（与命令输出同款，空态提示按部署语义给出）。
func deployOutputPanel(c *ui.Context, run *deployRun) {
	if run == nil {
		outputHintPanel(c, "还没有部署过，点「一键部署」开始")
		return
	}
	lines := run.out.linesSnapshot()
	if run.showHidden {
		lines = run.out.fullSnapshot()
	}
	if len(lines) == 0 {
		outputHintPanel(c, deployOutputHint(run))
		return
	}
	outputTextPanel(c, &run.out, &run.list, &run.showHidden, lines, "部署输出")
}

// deployOutputHint 返回部署输出面板的空态提示。
func deployOutputHint(run *deployRun) string {
	if run.status == statusRunning {
		return "部署进行中，等待输出…"
	}
	return "没有部署输出"
}

// startDeploy 启动一次部署：先校验参数，需要时二次确认，然后进入第一阶段。
// 同一「项目 × 服务器」已在部署、或项目正在批量部署时忽略。
func (a *App) startDeploy(projectID, serverID string) {
	if a.batchRunning(projectID) {
		a.notifyError("批量部署进行中，先停止批量再单独部署")
		return
	}
	s := a.remoteStateOf(projectID)
	if run := s.deploys[serverID]; run != nil && run.status == statusRunning {
		return // 已在部署
	}
	plan, err := a.deployPlan(projectID, serverID)
	if err != nil {
		a.notifyError(err.Error())
		return
	}
	if plan.delete {
		a.askDeploy(plan) // 删除远端多余文件不可逆，先确认
		return
	}
	a.beginDeploy(plan)
}

// deployPlan 校验并组装一次部署的执行计划；校验失败返回可读错误。
func (a *App) deployPlan(projectID, serverID string) (*deployPlan, error) {
	p, ok := a.store.ByID(projectID)
	if !ok {
		return nil, fmt.Errorf("项目不存在")
	}
	ref, ok := projectRefOf(p, serverID)
	if !ok {
		return nil, fmt.Errorf("项目没有引用这台服务器")
	}
	srv, ok := a.store.ServerByID(serverID)
	if !ok {
		return nil, fmt.Errorf("服务器已被删除，先清理引用")
	}
	if strings.TrimSpace(srv.Host) == "" {
		return nil, fmt.Errorf("服务器目标不能为空")
	}
	target := remoteTargetOf(srv, ref.Dir)
	if target.Dir == "" {
		return nil, fmt.Errorf("先在「远端目录」里设置部署目标目录")
	}
	commit, commitMsg := a.deployHeadCommit(p.Path)
	// 本地内容的检查放在上传之前（见 advanceDeploy）：构建命令常见的作用就是生成它。
	plan := &deployPlan{
		projectID: projectID, serverID: serverID, serverName: srv.Name,
		projectDir: p.Path, source: strings.TrimSpace(ref.Source),
		local: filepath.Join(p.Path, strings.TrimSpace(ref.Source)), target: target,
		build: strings.TrimSpace(ref.Build), excludes: ref.Excludes,
		delete: ref.DeleteExtraneous, post: strings.TrimSpace(ref.Post),
		health: strings.TrimSpace(ref.Health), autoRoll: ref.AutoRollback,
		keep:   ref.KeepReleases,
		commit: commit, commitMsg: commitMsg,
	}
	plan.setReleaseAt(time.Now()) // 每个版本一个独立目录，current 软链只在切换阶段更新
	return plan, nil
}

// deployHeadCommit 返回项目当前 HEAD 的短哈希与提交标题，供部署历史关联发布内容。
// 目录不是 git 仓库、没有提交或读取失败时返回空串，部署照常进行。
func (a *App) deployHeadCommit(dir string) (hash, subject string) {
	commits, err := a.git.Log(dir, "", 0, 1)
	if err != nil || len(commits) == 0 {
		return "", ""
	}
	return commits[0].Short, commits[0].Subject
}

// checkDeploySource 在上传前检查本地内容目录（构建阶段可能才把它生成出来）。
func checkDeploySource(plan *deployPlan) error {
	fi, err := os.Stat(plan.local)
	if err != nil || !fi.IsDir() {
		return fmt.Errorf("本地内容必须是存在的目录：%s", plan.local)
	}
	return nil
}

// failDeployAt 把部署标记为在某个阶段失败（本地检查等非退出码原因）并写入部署历史。
func (a *App) failDeployAt(plan *deployPlan, run *deployRun, step deployStep, reason string) {
	run.step, run.status, run.ended = step, statusFailed, time.Now()
	run.runErr = reason
	a.recordDeploy(plan, run)
	a.notifyError("部署失败：" + reason)
}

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
	run.out.reset()
	run.status, run.code, run.runErr = statusRunning, 0, ""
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
			run.step, run.status, run.code, run.ended = deployDone, statusExited, 0, time.Now()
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
				run.status, run.ended = statusStopped, time.Now()
				a.recordDeploy(plan, run)
			case code == 0:
				a.advanceDeploy(plan, run, deployPrune)
			case plan.autoRoll && plan.releaseID != "":
				a.rollbackAfterHealth(plan, run, code)
			default:
				run.status, run.code, run.ended = statusFailed, code, time.Now()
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
			run.status, run.code, run.ended = statusFailed, code, time.Now()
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
				run.status, run.ended = statusStopped, time.Now()
				a.recordDeploy(plan, run)
			case code != 0:
				// 部署本身已经成功，清理失败只是磁盘占用问题，不改变结果。
				run.out.append(fmt.Sprintf("警告：清理旧版本失败（退出码 %d），线上版本不受影响", code))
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
			run.status, run.ended = statusStopped, time.Now()
			a.recordDeploy(plan, run)
		case code != 0:
			run.status, run.code, run.ended = statusFailed, code, time.Now()
			a.recordDeploy(plan, run)
			a.notifyError("部署失败：" + deployStepName(step) + "（退出码 " + strconv.Itoa(code) + "）")
		default:
			a.advanceDeploy(plan, run, next)
		}
	})
}

// deployStart 是阶段启动函数：接线输出与退出回调，返回可停止的会话。
type deployStart func(onLine func(line string), onExit func(code int, stopped bool)) (platform.Session, error)

// runDeployStage 是阶段执行的公共外壳：写阶段标题与命令回显、计时、接线输出，
// 结束后回主线程调用 done（参数为退出码与是否被用户停止）。
func (a *App) runDeployStage(plan *deployPlan, run *deployRun, step deployStep, command string,
	start deployStart, done func(code int, stopped bool)) {

	run.step = step
	run.out.append("== " + deployStepName(step) + " ==")
	run.out.append("$ " + command)
	run.stageAt = time.Now() // 开始为本阶段计时，结束后写入部署历史
	var lastPaint time.Time
	session, err := start(
		func(line string) {
			run.out.append(line)
			if time.Since(lastPaint) >= outputPaintInterval {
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
		run.status, run.ended = statusFailed, time.Now()
		run.runErr = "启动失败：" + err.Error()
		a.recordDeploy(plan, run)
		a.notifyError("部署失败：" + run.runErr)
		return
	}
	// 只有本阶段仍是当前阶段、且尚未被停止时才记下会话：
	// 测试里的假件会同步回调，此时外层阶段收尾时不该覆盖内层（新阶段）的会话。
	if run.step == step && run.status == statusRunning && run.session == nil {
		run.session = session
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
	if run := a.remoteStateOf(projectID).deploys[serverID]; run != nil && run.status == statusRunning {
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
	case statusStopped:
		status = storage.DeployStatusStopped
	case statusFailed:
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
		Lines: run.out.fullSnapshot(),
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
