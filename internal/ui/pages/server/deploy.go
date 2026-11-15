// 文件：deploy.go
// 功能：部署输出与状态的展示：阶段名、状态文案与部署输出面板。
//       状态模型与流水线处理器在 ui/remotestate。
// 作者：Portal
// 日期：2026-11-15

package server

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/exec"
	"cc.banmao.portal/portal/internal/ui/pages/runview"
	"cc.banmao.portal/portal/internal/ui/remotestate"
)

// DeployStatusText 返回部署状态的说明文案。
//
// 参数：
//   - run：部署状态，nil 表示未部署过。
//
// 返回：可直接展示的状态文案。
func DeployStatusText(run *remotestate.DeployRun) string {
	if run == nil {
		return "未部署"
	}
	switch run.Status {
	case exec.StatusRunning:
		return "部署中：" + deployStepName(run.Step) + "…"
	case exec.StatusExited:
		return "部署成功 · " + runview.ElapsedText(run.Elapsed())
	case exec.StatusStopped:
		return "已停止 · " + runview.ElapsedText(run.Elapsed())
	case exec.StatusFailed:
		if run.Err != "" {
			return "部署失败：" + run.Err
		}
		return fmt.Sprintf("部署失败：%s（退出码 %d）· %s", deployStepName(run.Step), run.Code,
			runview.ElapsedText(run.Elapsed()))
	default:
		return "未部署"
	}
}

// deployStatusColor 返回部署状态文案的颜色，与状态语义一致。
//
// 参数：
//   - t：当前主题；
//   - run：部署状态。
//
// 返回：状态文案颜色。
func deployStatusColor(t *ui.Theme, run *remotestate.DeployRun) ui.Color {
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
func deployOutputPanel(c *ui.Context, run *remotestate.DeployRun) {
	if run == nil {
		runview.HintPanel(c, "还没有部署过，点「一键部署」开始")
		return
	}
	lines := run.Out.LinesSnapshot()
	if run.ShowHidden {
		lines = run.Out.FullSnapshot()
	}
	if len(lines) == 0 {
		runview.HintPanel(c, deployOutputHint(run))
		return
	}
	runview.OutputTextPanel(c, &run.Out, &run.List, &run.ShowHidden, lines, "部署输出")
}

// deployOutputHint 返回部署输出面板的空态提示。
//
// 参数：
//   - run：部署状态。
//
// 返回：空态提示文案。
func deployOutputHint(run *remotestate.DeployRun) string {
	if run.Status == exec.StatusRunning {
		return "部署进行中，等待输出…"
	}
	return "没有部署输出"
}

// deployStepName 返回阶段在界面上的名字；未开始时为空串。
//
// 参数：
//   - step：流水线阶段。
//
// 返回：阶段中文名。
func deployStepName(step remotestate.Step) string { return remotestate.StepName(step) }

// deployStepLabel 把历史里的阶段标识还原成界面文案；未知标识原样返回。
//
// 参数：
//   - key：部署记录里保存的阶段标识。
//
// 返回：阶段中文名或原始标识。
func deployStepLabel(key string) string {
	switch key {
	case "build":
		return deployStepName(remotestate.StepBuild)
	case "prepare":
		return deployStepName(remotestate.StepPrepare)
	case "sync":
		return deployStepName(remotestate.StepSync)
	case "switch":
		return deployStepName(remotestate.StepSwitch)
	case "post":
		return deployStepName(remotestate.StepPost)
	case "health":
		return deployStepName(remotestate.StepHealth)
	case "prune":
		return deployStepName(remotestate.StepPrune)
	case "rollback":
		return deployStepName(remotestate.StepRollback)
	default:
		return key
	}
}
