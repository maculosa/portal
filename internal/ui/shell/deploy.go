// 文件：deploy.go
// 功能：部署输出与状态的展示：阶段名、状态文案与部署输出面板。
//       状态模型与流水线处理器在 ui/shell/remote。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/shell/exec"
	remotepkg "cc.banmao.portal/portal/internal/ui/shell/remote"
)

// 输出区分段控件的取值（与 remote 包保持一致）。
const (
	outViewCommand       = remotepkg.OutViewCommand
	outViewDeploy        = remotepkg.OutViewDeploy
	outViewDeployHistory = remotepkg.OutViewDeployHistory
)

// 部署阶段常量（视图与测试沿用短名）。
const (
	deployIdle     = remotepkg.StepIdle
	deployBuild    = remotepkg.StepBuild
	deployPrepare  = remotepkg.StepPrepare
	deploySync     = remotepkg.StepSync
	deploySwitch   = remotepkg.StepSwitch
	deployPost     = remotepkg.StepPost
	deployHealth   = remotepkg.StepHealth
	deployPrune    = remotepkg.StepPrune
	deployDone     = remotepkg.StepDone
	deployRollback = remotepkg.StepRollback
)

// deployStepName 返回阶段在界面上的名字；未开始时为空串。
func deployStepName(step remotepkg.Step) string { return remotepkg.StepName(step) }

// deployStatusText 返回部署状态的说明文案。
func deployStatusText(run *remotepkg.DeployRun) string {
	if run == nil {
		return "未部署"
	}
	switch run.Status {
	case exec.StatusRunning:
		return "部署中：" + deployStepName(run.Step) + "…"
	case exec.StatusExited:
		return "部署成功 · " + elapsedText(run.Elapsed())
	case exec.StatusStopped:
		return "已停止 · " + elapsedText(run.Elapsed())
	case exec.StatusFailed:
		if run.Err != "" {
			return "部署失败：" + run.Err
		}
		return fmt.Sprintf("部署失败：%s（退出码 %d）· %s", deployStepName(run.Step), run.Code, elapsedText(run.Elapsed()))
	default:
		return "未部署"
	}
}

// deployStatusColor 返回部署状态文案的颜色，与状态语义一致。
func deployStatusColor(t *ui.Theme, run *remotepkg.DeployRun) ui.Color {
	if run == nil {
		return t.TextMuted
	}
	switch run.Status {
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
func deployOutputPanel(c *ui.Context, run *remotepkg.DeployRun) {
	if run == nil {
		outputHintPanel(c, "还没有部署过，点「一键部署」开始")
		return
	}
	lines := run.Out.LinesSnapshot()
	if run.ShowHidden {
		lines = run.Out.FullSnapshot()
	}
	if len(lines) == 0 {
		outputHintPanel(c, deployOutputHint(run))
		return
	}
	outputTextPanel(c, &run.Out, &run.List, &run.ShowHidden, lines, "部署输出")
}

// deployOutputHint 返回部署输出面板的空态提示。
func deployOutputHint(run *remotepkg.DeployRun) string {
	if run.Status == exec.StatusRunning {
		return "部署进行中，等待输出…"
	}
	return "没有部署输出"
}
