// 文件：batch.go
// 功能：批量部署的状态条与入口行；批次推进逻辑在 ui/remotestate。
// 作者：Portal
// 日期：2026-11-15

package server

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/remotestate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// batchStatusColor 返回批次状态条的颜色，与批次结果语义一致。
//
// 参数：
//   - t：当前主题；
//   - b：批次状态，可为 nil。
//
// 返回：状态条颜色。
func batchStatusColor(t *ui.Theme, b *remotestate.Batch) ui.Color {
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
func deployBatchRow(c *ui.Context, h Host, p *domain.Project, s *remotestate.State) {
	t := c.Theme()
	ctl := h.RemoteController()
	b := s.Batch
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		switch {
		case b != nil && !b.Done:
			ui.Text(c, remotestate.BatchStatusText(b)).FontSize(12).
				TextColor(batchStatusColor(t, b)).SingleLine()
			ui.Spacer(c)
			if h.ServerIconButton(c, stopIcon, "", "停止批量", "停止批量部署").Clicked() {
				ctl.StopDeployBatch(p.ID)
			}
			return
		case b != nil && b.Done:
			ui.Text(c, remotestate.BatchStatusText(b)).FontSize(12).
				TextColor(batchStatusColor(t, b)).SingleLine()
			ui.Spacer(c)
		}
		if remotestate.DeployBusy(s) {
			return // 有部署在运行时先不显示批量入口
		}
		ui.Checkbox(c, &s.BatchContinue, "失败后继续下一台")
		if h.ServerButton(c, Button{
			Icon: rocketIcon, Text: "批量部署", Meaning: "按顺序部署到选中的服务器", Primary: true,
		}).Clicked() {
			ctl.StartDeployBatch(p.ID)
		}
		if b == nil {
			widget.FieldHint(c, "按引用顺序依次部署全部服务器")
		}
	})
}
