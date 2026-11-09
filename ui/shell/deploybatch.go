// 文件：ui/shell/deploybatch.go
// 功能：多服务器批量部署（串行版）：按项目引用顺序逐台执行部署流水线，
// 支持失败即停 / 失败继续、开始前全量预检、一次性删除确认与批次进度条。
// 作者：Portal
// 日期：2026-11-08

package shell

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"portal/internal/storage"
	"portal/internal/ui/widget"
	"portal/ui/shell/exec"
)

// deployBatch 是一次批量部署的批次状态（一个项目同一时刻只允许一个批次）。
type deployBatch struct {
	id          string        // 批次号：开始时刻的时间戳，写入每条部署记录
	projectID   string        // 所属项目 ID
	plans       []*deployPlan // 全部目标的执行计划，按项目引用的先后排列
	total       int           // 目标服务器数（开始时确定，停止后不变）
	index       int           // 已开始执行的台数，也是当前台号的 1 基下标
	current     string        // 当前正在部署的服务器 ID；空表示没有在执行
	currentName string        // 当前服务器名，供批次状态条显示
	succeeded   int           // 已成功台数
	failed      int           // 已失败台数
	stopOnFail  bool          // 失败即停；false 表示失败后继续下一台
	stopping    bool          // 已请求停止：当前这台结束后不再开始下一台
	stopped     bool          // 是否由用户主动停止（用于区分「失败即停」）
	done        bool          // 批次是否已结束（结束后仍保留汇总）
	follow      bool          // 是否跟随当前服务器；用户手动切换后置 false
}

// finish 把批次标记为结束并清空当前目标。
func (b *deployBatch) finish() {
	b.done = true
	b.current, b.currentName = "", ""
}

// batchStatusText 返回批次状态条的文案：进行中给出进度与策略，结束后给出汇总。
//
// 参数：b 是批次状态，可为 nil。
// 返回：空串表示没有批次可显示。
func batchStatusText(b *deployBatch) string {
	if b == nil {
		return ""
	}
	if b.done {
		switch {
		case b.stopped:
			return fmt.Sprintf("批量部署已停止 · 成功 %d/%d", b.succeeded, b.total)
		case b.failed > 0:
			return fmt.Sprintf("批量部署结束 · 成功 %d/%d，失败 %d 台", b.succeeded, b.total, b.failed)
		default:
			return fmt.Sprintf("批量部署完成 · 成功 %d/%d", b.succeeded, b.total)
		}
	}
	policy := "失败即停"
	if !b.stopOnFail {
		policy = "继续下一台"
	}
	return fmt.Sprintf("批量部署 %d/%d · 当前：%s · %s", b.index, b.total, b.currentName, policy)
}

// batchStatusColor 返回批次状态条的颜色，与批次结果语义一致。
func batchStatusColor(t *ui.Theme, b *deployBatch) ui.Color {
	switch {
	case b == nil:
		return t.TextMuted
	case !b.done:
		return t.Accent
	case b.failed > 0:
		return t.Danger
	case b.stopped:
		return t.Warning
	default:
		return t.Success
	}
}

// deployBatchRow 构建批量部署行：空闲时是策略勾选与启动按钮，
// 进行中显示批次进度与「停止批量」，结束后保留一行汇总。
func (a *App) deployBatchRow(c *ui.Context, p *storage.Project, s *remoteState) {
	t := c.Theme()
	b := s.batch
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		switch {
		case b != nil && !b.done:
			ui.Text(c, batchStatusText(b)).FontSize(12).TextColor(batchStatusColor(t, b)).SingleLine()
			ui.Spacer(c)
			if a.iconOnlyButton(c, stopIcon, "", "停止批量", "停止批量部署").Clicked() {
				a.stopDeployBatch(p.ID)
			}
			return
		case b != nil && b.done:
			ui.Text(c, batchStatusText(b)).FontSize(12).TextColor(batchStatusColor(t, b)).SingleLine()
			ui.Spacer(c)
		}
		if deployBusy(s) {
			return // 有部署在运行时先不显示批量入口
		}
		ui.Checkbox(c, &s.batchContinue, "失败后继续下一台")
		if a.iconButton(c, buttonSpec{
			icon: rocketIcon, text: "批量部署", meaning: "按顺序部署到选中的服务器", primary: true,
		}).Clicked() {
			a.startDeployBatch(p.ID)
		}
		if b == nil {
			widget.FieldHint(c, "按引用顺序依次部署全部服务器")
		}
	})
}

// batchRunning 报告项目是否正在批量部署（含等待确认阶段）。
func (a *App) batchRunning(projectID string) bool {
	b := a.remoteStateOf(projectID).batch
	return b != nil && !b.done
}

// deployBusy 报告项目里是否有单台部署正在运行。
func deployBusy(s *remoteState) bool {
	for _, run := range s.deploys {
		if run != nil && run.status == exec.StatusRunning {
			return true
		}
	}
	return false
}

// startDeployBatch 启动一次批量部署：先检查互斥与全部目标，任一目标不合法则整批不开始。
//
// 参数：projectID 是项目 ID。
// 返回：无。拒绝启动的原因通过提示给出。
func (a *App) startDeployBatch(projectID string) {
	s := a.remoteStateOf(projectID)
	if b := s.batch; b != nil && !b.done {
		return // 已有批次在进行
	}
	p, ok := a.store.ByID(projectID)
	if !ok {
		return
	}
	if len(p.Servers) < 2 {
		a.notifyError("批量部署至少需要引用两台服务器")
		return
	}
	if deployBusy(s) {
		a.notifyError("有部署正在进行，等它结束再批量部署")
		return
	}
	// 全量预检：任一目标的参数不合法都不开始，避免部署到一半才失败。
	plans := make([]*deployPlan, 0, len(p.Servers))
	for _, ref := range p.Servers {
		plan, err := a.deployPlan(projectID, ref.ServerID)
		if err != nil {
			a.notifyError("批量部署未开始：" + a.remoteRefName(ref) + "：" + err.Error())
			return
		}
		plans = append(plans, plan)
	}
	b := &deployBatch{
		id: time.Now().Format("20060102-150405"), projectID: projectID,
		plans: plans, total: len(plans),
		stopOnFail: !s.batchContinue, follow: true,
	}
	for i, plan := range plans {
		plan.batch, plan.batchIndex, plan.batchTotal = b.id, i+1, b.total
	}
	if batchNeedsDelete(b) {
		a.askBatch(b) // 删除远端多余文件不可逆，整批只确认一次
		return
	}
	a.launchBatch(b)
}

// batchNeedsDelete 报告批次里是否有目标勾选了「删除远端多余文件」。
func batchNeedsDelete(b *deployBatch) bool {
	for _, plan := range b.plans {
		if plan.delete {
			return true
		}
	}
	return false
}

// askBatch 弹出批量部署的删除确认，确认后开始批次。
// 系统对话框会阻塞到用户作答，因此在后台协程里弹出；测试可注入 confirm 同步替换。
func (a *App) askBatch(b *deployBatch) {
	title := fmt.Sprintf("批量部署到 %d 台服务器？", b.total)
	message := "按引用顺序依次部署：\n" + batchTargetLines(b) +
		"\n\n其中勾选了「删除远端多余文件」的目标，远端目录里不在本地内容中的文件会被删除，确认开始批量部署吗？"
	if a.confirm != nil {
		if a.confirm(title, message) {
			a.launchBatch(b)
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
			Buttons:       []string{"开始部署", "取消"},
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
			a.launchBatch(b)
		}
	})
}

// batchTargetLines 返回确认对话框里的目标清单：服务器名 → 远端目录，删除开关单独标注。
func batchTargetLines(b *deployBatch) string {
	lines := make([]string, 0, len(b.plans))
	for _, plan := range b.plans {
		line := plan.serverName + " → " + plan.target.Dir
		if plan.delete {
			line += "（删除远端多余文件）"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// launchBatch 把批次挂到项目状态上并开始第一台；确认期间已有新批次时放弃旧的。
func (a *App) launchBatch(b *deployBatch) {
	s := a.remoteStateOf(b.projectID)
	if existing := s.batch; existing != nil && !existing.done {
		return
	}
	s.batch = b
	a.beginNextBatch(b.projectID)
}

// beginNextBatch 开始队列里的下一台；队列空了则结束批次并给出汇总。
//
// 参数：projectID 是项目 ID。
// 返回：无。
func (a *App) beginNextBatch(projectID string) {
	s := a.remoteStateOf(projectID)
	b := s.batch
	if b == nil || b.done || b.current != "" {
		return
	}
	if b.stopping {
		b.finish()
		return
	}
	if b.index >= len(b.plans) {
		b.finish()
		if b.failed > 0 {
			a.notifyWarn(batchStatusText(b))
		} else {
			a.notifySuccess(batchStatusText(b))
		}
		return
	}
	plan := b.plans[b.index]
	b.index++
	b.current, b.currentName = plan.serverID, plan.serverName
	if b.follow {
		s.selected = plan.serverID // 批次默认跟随当前服务器
	}
	plan.setReleaseAt(time.Now()) // 每台用自己的发布版本号
	a.beginDeployAt(plan, deployBuild)
}

// afterBatchRun 在某个目标结束时推进批次：计数并按策略结束或开始下一台。
// 由 recordDeploy 在写完历史后调用，保证每台只推进一次。
//
// 参数：
//   - plan：结束的部署计划，携带批次号；
//   - run：结束时的部署状态。
func (a *App) afterBatchRun(plan *deployPlan, run *deployRun) {
	if plan == nil || plan.batch == "" || run == nil {
		return
	}
	s := a.remoteStateOf(plan.projectID)
	b := s.batch
	if b == nil || b.done || b.id != plan.batch || plan.serverID != b.current {
		return // 不是当前批次里的这一台（如批次外的重试）
	}
	switch run.status {
	case exec.StatusExited:
		b.succeeded++
	case exec.StatusFailed:
		b.failed++
	}
	b.current, b.currentName = "", ""
	switch {
	case run.status == exec.StatusStopped:
		b.stopped, b.stopping = true, true // 停止当前这台等同结束批次
	case run.status == exec.StatusFailed && b.stopOnFail:
		b.stopping = true // 失败即停
	case run.status == exec.StatusFailed:
		a.notifyWarn("部署失败：" + plan.serverName + "（继续下一台）")
	}
	if b.stopping {
		b.finish()
		return
	}
	a.beginNextBatch(plan.projectID)
}

// stopDeployBatch 停止批量部署：停止当前这台并清空剩余队列。
//
// 参数：projectID 是项目 ID。
// 返回：无。没有进行中的批次时是空操作。
func (a *App) stopDeployBatch(projectID string) {
	s := a.remoteStateOf(projectID)
	b := s.batch
	if b == nil || b.done {
		return
	}
	b.stopping, b.stopped = true, true
	if b.index < len(b.plans) {
		b.plans = b.plans[:b.index] // 清空剩余队列，已开始的这台走完结束流程
	}
	if b.current == "" {
		b.finish()
		a.notifyWarn("已停止批量部署")
		return
	}
	if run := s.deploys[b.current]; run != nil && run.session != nil {
		run.session.Stop()
	}
	a.notifyWarn("已停止批量部署，已上传的文件不会回滚")
}

// followBatchSwitch 在用户手动切换服务器时停止批次跟随。
//
// 参数：
//   - projectID：项目 ID；
//   - serverID：用户新选中的服务器 ID。
func (a *App) followBatchSwitch(projectID, serverID string) {
	b := a.remoteStateOf(projectID).batch
	if b == nil || b.done || !b.follow || serverID == b.current {
		return
	}
	b.follow = false
}
