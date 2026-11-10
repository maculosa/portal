// 文件：ui/shell/deploybatch.go
// 功能：批量部署的状态条与入口行；批次推进逻辑在 ui/shell/remote。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"github.com/egoist/mygo/ui"

	remotepkg "cc.banmao.portal/portal/internal/ui/shell/remote"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// batchStatusText 返回批次状态条的文案。
func batchStatusText(b *remotepkg.Batch) string { return remotepkg.BatchStatusText(b) }

// batchStatusColor 返回批次状态条的颜色，与批次结果语义一致。
func batchStatusColor(t *ui.Theme, b *remotepkg.Batch) ui.Color {
	switch {
	case b == nil:
		return t.TextMuted
	case !b.Done:
		return t.Accent
	case b.Failed > 0:
		return t.Danger
	case b.Stopped:
		return t.Warning
	default:
		return t.Success
	}
}

// deployBatchRow 构建批量部署行：空闲时是策略勾选与启动按钮，
// 进行中显示批次进度与「停止批量」，结束后保留一行汇总。
func (a *App) deployBatchRow(c *ui.Context, p *domain.Project, s *remotepkg.State) {
	t := c.Theme()
	b := s.Batch
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		switch {
		case b != nil && !b.Done:
			ui.Text(c, batchStatusText(b)).FontSize(12).TextColor(batchStatusColor(t, b)).SingleLine()
			ui.Spacer(c)
			if a.iconOnlyButton(c, stopIcon, "", "停止批量", "停止批量部署").Clicked() {
				a.remoteCtl.StopDeployBatch(p.ID)
			}
			return
		case b != nil && b.Done:
			ui.Text(c, batchStatusText(b)).FontSize(12).TextColor(batchStatusColor(t, b)).SingleLine()
			ui.Spacer(c)
		}
		if remotepkg.DeployBusy(s) {
			return // 有部署在运行时先不显示批量入口
		}
		ui.Checkbox(c, &s.BatchContinue, "失败后继续下一台")
		if a.iconButton(c, buttonSpec{
			icon: rocketIcon, text: "批量部署", meaning: "按顺序部署到选中的服务器", primary: true,
		}).Clicked() {
			a.remoteCtl.StartDeployBatch(p.ID)
		}
		if b == nil {
			widget.FieldHint(c, "按引用顺序依次部署全部服务器")
		}
	})
}
