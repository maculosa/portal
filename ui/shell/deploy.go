package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"portal/core"
)

// deployStep 是部署流水线的阶段。
type deployStep int

const (
	deployIdle    deployStep = iota // 未开始
	deployBuild                     // 本地构建（命令为空则跳过）
	deployPrepare                   // 远端建部署目录（顺便验证连接与权限）
	deploySync                      // rsync 上传
	deployPost                      // 远端发布后命令（命令为空则跳过）
	deployDone                      // 全部阶段完成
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
	case deployPost:
		return "发布"
	default:
		return ""
	}
}

// deployRun 是一次部署的状态（一个「项目 × 服务器」同一时刻只允许一次）。
type deployRun struct {
	step       deployStep   // 当前阶段
	out        outputBuffer // 全部阶段的输出（阶段标题分隔）
	list       ui.ListState // 输出列表（跟随末尾）
	status     runStatus    // 复用共用的运行状态
	code       int          // 结束阶段的退出码
	started    time.Time    // 开始时刻
	ended      time.Time    // 结束时刻；进行中为零值
	runErr     string       // 启动失败等非退出码原因
	session    core.Session // 当前阶段的会话（用于停止）
	showHidden bool         // 是否已展开被折叠的更早输出
}

// elapsed 返回部署耗时：进行中算到此刻，结束后算到结束时刻。
func (r *deployRun) elapsed() time.Duration { return elapsedOf(r.started, r.ended) }

// deployPlan 是一次部署的执行计划：校验通过后组装，流水线各阶段只读它。
type deployPlan struct {
	projectID  string
	serverID   string
	serverName string
	projectDir string            // 本地项目根（构建的工作目录）
	local      string            // 上传内容的本地绝对目录
	target     core.RemoteTarget // 远端目标（含远端目录）
	build      string            // 本地构建命令（可空）
	excludes   []string          // 上传排除规则
	delete     bool              // 上传时删除远端多余文件
	post       string            // 远端发布后命令（可空）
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
// 同一「项目 × 服务器」已在部署时忽略。
func (a *App) startDeploy(projectID, serverID string) {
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
	// 本地内容的检查放在上传之前（见 advanceDeploy）：构建命令常见的作用就是生成它。
	return &deployPlan{
		projectID: projectID, serverID: serverID, serverName: srv.Name,
		projectDir: p.Path, local: filepath.Join(p.Path, strings.TrimSpace(ref.Source)), target: target,
		build: strings.TrimSpace(ref.Build), excludes: ref.Excludes,
		delete: ref.DeleteExtraneous, post: strings.TrimSpace(ref.Post),
	}, nil
}

// checkDeploySource 在上传前检查本地内容目录（构建阶段可能才把它生成出来）。
func checkDeploySource(plan *deployPlan) error {
	fi, err := os.Stat(plan.local)
	if err != nil || !fi.IsDir() {
		return fmt.Errorf("本地内容必须是存在的目录：%s", plan.local)
	}
	return nil
}

// failDeployAt 把部署标记为在某个阶段失败（本地检查等非退出码原因）。
func (a *App) failDeployAt(run *deployRun, step deployStep, reason string) {
	run.step, run.status, run.ended = step, statusFailed, time.Now()
	run.runErr = reason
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
func (a *App) beginDeploy(plan *deployPlan) {
	s := a.remoteStateOf(plan.projectID)
	run := s.deployRunFor(plan.serverID)
	run.out.reset()
	run.status, run.code, run.runErr = statusRunning, 0, ""
	run.started, run.ended = time.Now(), time.Time{}
	run.list.FollowEnd = true // 新一次部署从末尾开始跟随输出
	run.showHidden = false    // 新一次部署的折叠状态重新开始
	s.outView = 1             // 输出区切到部署输出
	a.advanceDeploy(plan, run, deployBuild)
}

// advanceDeploy 从 step 起找到下一个要执行的阶段并启动；都执行完则标记成功。
func (a *App) advanceDeploy(plan *deployPlan, run *deployRun, step deployStep) {
	for {
		switch {
		case step == deployBuild && plan.build == "":
			step = deployPrepare // 没有构建命令，跳过
		case step == deployPost && plan.post == "":
			step = deployDone // 没有发布后命令，跳过
		case step == deployDone:
			run.step, run.status, run.code, run.ended = deployDone, statusExited, 0, time.Now()
			a.notifySuccess("部署完成：" + plan.serverName)
			return
		case step == deployBuild:
			a.runDeployBuild(plan, run)
			return
		case step == deployPrepare:
			a.runDeployPrepare(plan, run)
			return
		case step == deploySync:
			if err := checkDeploySource(plan); err != nil {
				a.failDeployAt(run, deploySync, err.Error())
				return
			}
			a.runDeploySync(plan, run)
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
		func(onLine func(string), onExit func(int, bool)) (core.Session, error) {
			return a.runner.Start(plan.projectDir, plan.build, nil, onLine, onExit)
		})
}

// runDeployPrepare 在远端建好部署目录（顺便验证连接与权限，避免依赖 rsync 建目录）。
func (a *App) runDeployPrepare(plan *deployPlan, run *deployRun) {
	command := "mkdir -p " + core.QuoteRemotePath(plan.target.Dir)
	a.deployStage(plan, run, deployPrepare, command, deploySync,
		func(onLine func(string), onExit func(int, bool)) (core.Session, error) {
			return a.remote.Start(plan.target, command, onLine, onExit)
		})
}

// runDeploySync 执行上传阶段。
func (a *App) runDeploySync(plan *deployPlan, run *deployRun) {
	opts := core.SyncOptions{Excludes: plan.excludes, DeleteExtraneous: plan.delete}
	a.deployStage(plan, run, deploySync, deployEcho(plan), deployPost,
		func(onLine func(string), onExit func(int, bool)) (core.Session, error) {
			return a.sync.Start(plan.target, plan.local, opts, onLine, onExit)
		})
}

// runDeployPost 执行远端发布后命令（在远端目录内）。
func (a *App) runDeployPost(plan *deployPlan, run *deployRun) {
	a.deployStage(plan, run, deployPost, plan.post, deployDone,
		func(onLine func(string), onExit func(int, bool)) (core.Session, error) {
			return a.remote.Start(plan.target, plan.post, onLine, onExit)
		})
}

// deployEcho 返回上传阶段回显用的命令摘要（真正执行的 argv 在 core 里构造）。
func deployEcho(plan *deployPlan) string {
	dest := plan.target.Host
	if plan.target.User != "" {
		dest = plan.target.User + "@" + dest
	}
	echo := fmt.Sprintf("rsync -avz %s/ → %s:%s/", plan.local, dest, plan.target.Dir)
	if plan.delete {
		echo += "（--delete）"
	}
	if n := len(plan.excludes); n > 0 {
		echo += fmt.Sprintf("，排除 %d 条", n)
	}
	return echo
}

// deployStage 启动一个阶段的执行：写阶段标题与命令回显、接线输出与退出回调，
// 结束后回主线程推进到 next 阶段；退出码非 0 或启动失败即停并记下失败阶段。
func (a *App) deployStage(plan *deployPlan, run *deployRun, step deployStep, command string, next deployStep,
	start func(onLine func(line string), onExit func(code int, stopped bool)) (core.Session, error)) {

	run.step = step
	run.out.append("== " + deployStepName(step) + " ==")
	run.out.append("$ " + command)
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
				switch {
				case stopped:
					run.status, run.ended = statusStopped, time.Now()
				case code != 0:
					run.status, run.code, run.ended = statusFailed, code, time.Now()
					a.notifyError("部署失败：" + deployStepName(step) + "（退出码 " + strconv.Itoa(code) + "）")
				default:
					a.advanceDeploy(plan, run, next)
				}
			})
		})
	if err != nil {
		run.status, run.ended = statusFailed, time.Now()
		run.runErr = "启动失败：" + err.Error()
		a.notifyError("部署失败：" + run.runErr)
		return
	}
	// 只有本阶段仍是当前阶段、且尚未被停止时才记下会话：
	// 测试里的假件会同步回调，此时外层阶段收尾时不该覆盖内层（新阶段）的会话。
	if run.step == step && run.status == statusRunning && run.session == nil {
		run.session = session
	}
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
