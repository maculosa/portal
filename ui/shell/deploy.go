// 文件：deploy.go
// 功能：部署流水线的状态、计划构建与阶段推进。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
	"portal/ui/shell/exec"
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
	out        exec.Buffer         // 全部阶段的输出（阶段标题分隔）
	list       ui.ListState        // 输出列表（跟随末尾）
	status     exec.Status         // 复用共用的运行状态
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
func (r *deployRun) elapsed() time.Duration { return exec.ElapsedOf(r.started, r.ended) }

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
	case exec.StatusRunning:
		return "部署中：" + deployStepName(run.step) + "…"
	case exec.StatusExited:
		return "部署成功 · " + elapsedText(run.elapsed())
	case exec.StatusStopped:
		return "已停止 · " + elapsedText(run.elapsed())
	case exec.StatusFailed:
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
	case exec.StatusRunning:
		return t.Accent
	case exec.StatusExited:
		return t.Success
	case exec.StatusStopped:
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
	lines := run.out.LinesSnapshot()
	if run.showHidden {
		lines = run.out.FullSnapshot()
	}
	if len(lines) == 0 {
		outputHintPanel(c, deployOutputHint(run))
		return
	}
	outputTextPanel(c, &run.out, &run.list, &run.showHidden, lines, "部署输出")
}

// deployOutputHint 返回部署输出面板的空态提示。
func deployOutputHint(run *deployRun) string {
	if run.status == exec.StatusRunning {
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
	if run := s.deploys[serverID]; run != nil && run.status == exec.StatusRunning {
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
	run.step, run.status, run.ended = step, exec.StatusFailed, time.Now()
	run.runErr = reason
	a.recordDeploy(plan, run)
	a.notifyError("部署失败：" + reason)
}

// deployStart 是阶段启动函数：接线输出与退出回调，返回可停止的会话。
type deployStart func(onLine func(line string), onExit func(code int, stopped bool)) (platform.Session, error)
