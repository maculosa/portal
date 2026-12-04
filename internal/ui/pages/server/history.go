// 文件：history.go
// 功能：服务器页「部署历史」的列表与详情视图；重试、复制与删除由远端控制器处理。
// 作者：Portal
// 日期：2026-11-15

package server

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/exec"
	"cc.banmao.portal/portal/internal/ui/pages/runview"
	"cc.banmao.portal/portal/internal/ui/remotestate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// deployHistoryBlock 构建部署历史：正在查看某条记录时显示它的输出，否则显示记录列表。
// 记录被清理（如引用被移除）后自动退回列表。
func deployHistoryBlock(c *ui.Context, h Host, p *domain.Project, s *remotestate.State, srv *domain.Server) {
	if s.DeployHistID != "" {
		if rec, ok := h.DeployRunByID(p.ID, srv.ID, s.DeployHistID); ok {
			deployHistoryRecord(c, h, rec, s)
			return
		}
		s.DeployHistID = ""
	}
	deployHistoryList(c, h, p, s, srv)
}

// deployHistoryList 构建部署历史列表：按开始时间倒序，点选一条即查看它的输出。
func deployHistoryList(c *ui.Context, h Host, p *domain.Project, s *remotestate.State,
	srv *domain.Server) {

	t := c.Theme()
	records := h.DeployRuns(p.ID, srv.ID)
	widget.Card(ui.Column(c).Grow(1).Gap(6).Padding(10), t).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "部署历史").FontSize(12).FontWeight(600)
			ui.Spacer(c)
			ui.Textf(c, "共 %d 次，保留最近 %d 次", len(records), h.DeployHistoryLimit()).
				FontSize(11).TextColor(t.TextMuted)
		})
		if len(records) == 0 {
			ui.Text(c, "还没有部署记录，部署一次就会保留在这里").FontSize(12).TextColor(t.TextMuted)
			return
		}
		if s.DeployHistRow >= len(records) {
			s.DeployHistRow = -1 // 记录被清理后回到未选中，等待用户重新点选
		}
		s.DeployHistList.Selected = &s.DeployHistRow
		s.DeployHistList.Key = func(i int) any { return records[i].ID }
		s.DeployHistList.Label = func(i int) string { return deployRowText(records[i]) }
		var list ui.Element
		widget.WithNeutralSelection(c, func() {
			list = ui.List(c, &s.DeployHistList, len(records), func(i int) {
				deployHistoryRow(c, records[i])
			})
		})
		list.Grow(1).Label("部署历史列表")
		if list.Changed() && s.DeployHistRow >= 0 && s.DeployHistRow < len(records) {
			s.DeployHistID = records[s.DeployHistRow].ID
		}
	})
}

// deployHistoryRow 构建历史列表的一行：状态标记、开始时间与结果，第二行是各阶段耗时。
func deployHistoryRow(c *ui.Context, rec domain.DeployRecord) {
	t := c.Theme()
	marker, color := deployHistoryMarker(t, rec)
	ui.Column(c).Gap(2).Padding(6, 8).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, marker).FontSize(12).TextColor(color).Width(14)
			ui.Text(c, rec.StartedAt.Local().Format("01-02 15:04:05")).Font("monospace").Grow(1).SingleLine()
			ui.Text(c, deployOutcomeText(rec)).FontSize(11).TextColor(color).SingleLine()
		})
		ui.Text(c, deployStagesText(rec)).FontSize(11).TextColor(t.TextMuted).SingleLine()
	})
}

// deployHistoryRecord 渲染一条历史记录：返回、重试、复制、删除，以及逐行输出。
func deployHistoryRecord(c *ui.Context, h Host, rec domain.DeployRecord, s *remotestate.State) {
	t := c.Theme()
	ctl := h.RemoteController()
	widget.Card(ui.Column(c).Grow(1).Gap(6).Padding(10), t).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if h.ServerButton(c, Button{
				Icon: arrowLeftIcon, Text: "返回历史", Meaning: "回到部署历史列表",
			}).Clicked() {
				s.DeployHistID = ""
			}
			marker, color := deployHistoryMarker(t, rec)
			ui.Text(c, marker+" "+deployOutcomeText(rec)).FontSize(12).TextColor(color).
				SingleLine().Ellipsis("…").Grow(1)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if h.ServerButton(c, Button{
				Icon: refreshIcon, Text: "重试本次部署", Meaning: "用同样的参数重新部署一次",
			}).Clicked() {
				ctl.RetryDeploy(rec.ProjectID, rec.ServerID, rec.ID)
			}
			if h.ServerButton(c, Button{
				Icon: copyIcon, Text: "复制历史输出", Label: "复制输出",
				Meaning: "复制这次部署的完整输出",
			}).Clicked() {
				h.CopyDeployOutput(c, rec)
			}
			if h.ServerButton(c, Button{
				Icon: trashIcon, Text: "删除这条", Meaning: "删除这条部署历史",
			}).Clicked() {
				ctl.AskDeleteDeploy(rec)
			}
		})
		if rec.Release != "" {
			ui.Textf(c, "发布版本 %s · %s", rec.Release, rec.Config.Dir).
				FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
		if line := DeployCommitText(rec); line != "" {
			ui.Text(c, line).FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
		if line := DeployBatchText(rec); line != "" {
			ui.Text(c, line).FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
		ui.Text(c, deployStagesText(rec)).FontSize(11).TextColor(t.TextMuted).SingleLine()
		if rec.Dropped > 0 {
			ui.Textf(c, "输出过长，已省略更早 %d 行", rec.Dropped).FontSize(11).TextColor(t.Warning)
		}
		if len(rec.Lines) == 0 {
			ui.Text(c, "这条记录没有输出").FontSize(12).TextColor(t.TextMuted)
			return
		}
		ui.List(c, &s.DeployHistOut, len(rec.Lines), func(i int) {
			ui.Text(c, rec.Lines[i]).Font("monospace").FontSize(12).SingleLine().Padding(1, 6)
		}).Grow(1).Label("部署历史输出")
	})
}

// deployHistoryMarker 返回部署记录的状态标记与颜色。
//
// 参数：
//   - t：当前主题；
//   - rec：部署记录。
//
// 返回：状态标记字形与颜色。
func deployHistoryMarker(t *ui.Theme, rec domain.DeployRecord) (string, ui.Color) {
	switch rec.Status {
	case domain.DeployStatusSucceeded:
		return "✓", t.Success
	case domain.DeployStatusStopped:
		return "■", t.Warning
	default:
		return "✗", t.Danger
	}
}

// deployOutcomeText 返回记录的结果文案（含失败阶段或原因），末尾带总耗时。
//
// 参数：
//   - rec：部署记录。
//
// 返回：结果文案。
func deployOutcomeText(rec domain.DeployRecord) string {
	text := "成功"
	switch rec.Status {
	case domain.DeployStatusStopped:
		text = "已停止"
	case domain.DeployStatusFailed:
		stage := deployStepLabel(rec.Stage)
		switch {
		case rec.Message != "":
			text = "失败：" + rec.Message
		case stage != "":
			text = fmt.Sprintf("失败：%s（退出码 %d）", stage, rec.Code)
		default:
			text = "失败"
		}
	}
	return text + " · " + runview.ElapsedText(exec.ElapsedOf(rec.StartedAt, rec.EndedAt))
}

// deployStagesText 返回一条记录的第二行说明：各阶段耗时；没有阶段记录时给出远端目录。
//
// 参数：
//   - rec：部署记录。
//
// 返回：阶段耗时摘要或远端目录。
func deployStagesText(rec domain.DeployRecord) string {
	parts := make([]string, 0, len(rec.Stages))
	for _, st := range rec.Stages {
		label := deployStepLabel(st.Step)
		if label == "" {
			continue
		}
		parts = append(parts, label+" "+runview.ElapsedText(time.Duration(st.DurationMS)*time.Millisecond))
	}
	if len(parts) == 0 {
		return rec.Config.Dir
	}
	return strings.Join(parts, " · ")
}

// deployRowText 返回历史行的无障碍文案（时间 + 结果）。
//
// 参数：
//   - rec：部署记录。
//
// 返回：时间与结果拼成的文案。
func deployRowText(rec domain.DeployRecord) string {
	return rec.StartedAt.Local().Format("01-02 15:04:05") + " " + deployOutcomeText(rec)
}

// DeployCommitText 返回历史记录关联的提交说明；没有关联提交时为空串。
//
// 参数：
//   - rec：部署记录。
//
// 返回：提交摘要或空串。
func DeployCommitText(rec domain.DeployRecord) string {
	if rec.Commit == "" {
		return ""
	}
	if rec.CommitSubject == "" {
		return "提交 " + rec.Commit
	}
	return "提交 " + rec.Commit + " · " + rec.CommitSubject
}

// DeployBatchText 返回历史记录所属批次的说明；单独部署时为空串。
//
// 参数：
//   - rec：部署记录。
//
// 返回：批次摘要或空串。
func DeployBatchText(rec domain.DeployRecord) string {
	if rec.Batch == "" {
		return ""
	}
	if rec.BatchIndex <= 0 || rec.BatchTotal <= 0 {
		return "批次 " + rec.Batch
	}
	return fmt.Sprintf("批次 %s · 第 %d 台（共 %d 台）", rec.Batch, rec.BatchIndex, rec.BatchTotal)
}
