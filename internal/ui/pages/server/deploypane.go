// 文件：deploypane.go
// 功能：服务器页右侧部署面板：部署状态四宫格、阶段进度、健康检查、操作入口与最近部署。
//       只读取传入的状态与部署历史，不持有会话状态。
// 作者：Portal
// 日期：2026-11-25

package server

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/exec"
	"cc.banmao.portal/portal/internal/ui/pages/runview"
	"cc.banmao.portal/portal/internal/ui/remotestate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// deployPane 构建右侧部署面板：状态、进度、参数入口与最近部署。
func deployPane(c *ui.Context, h Host, p *domain.Project, s *remotestate.State) {
	t := c.Theme()
	srv, ok := selectedServer(h, p, s)
	panel := ui.Column(c).Width(design.GitDetailWidth).Shrink(1).MinWidth(180).FillHeight()
	widget.Panel(panel, t).Children(func() {
		ui.Column(c).Fill().MinHeight(0).Clip().Children(func() {
			if !ok {
				ui.Column(c).Grow(1).Center().Children(func() {
					ui.Text(c, "选中服务器后显示部署状态").FontSize(design.FontSmall).
						TextColor(design.GraphiteText3())
				})
				return
			}
			run := s.Deploys[srv.ID]
			records := h.DeployRuns(p.ID, srv.ID)
			var latest *domain.DeployRecord
			if len(records) > 0 {
				latest = &records[0]
			}
			widget.PanelHead(c, "部署状态", DeployStatusText(run), func() {
				ui.Text(c, deployStateBadgeText(run)).FontSize(design.FontMicro).
					TextColor(deployStatusColor(t, run)).Shrink(0)
			})
			ui.Scroll(c).Grow(1).MinHeight(0).Padding(design.PanelPadY, design.PanelPadX,
				design.PanelPadX, design.PanelPadX).Children(func() {
				deployFacts(c, run, latest)
				stageTrack(c, run, latest)
				healthRow(c, h, p, srv)
				recentDeploys(c, h, p, s, srv, records)
			})
		})
	})
}

// selectedServer 返回当前选中的服务器。
//
// 参数：
//   - h：宿主能力；
//   - p：当前项目；
//   - s：远端状态。
//
// 返回：服务器与其是否存在。
func selectedServer(h Host, p *domain.Project, s *remotestate.State) (*domain.Server, bool) {
	ref, ok := remotestate.ProjectRefOf(p, s.Selected)
	if !ok {
		return nil, false
	}
	return h.ServerByID(ref.ServerID)
}

// deployStateBadgeText 返回部署状态徽标的短文案。
//
// 参数：
//   - run：部署状态，nil 表示未部署。
//
// 返回：徽标文案。
func deployStateBadgeText(run *remotestate.DeployRun) string {
	if run == nil {
		return "无记录"
	}
	switch run.Status {
	case exec.StatusRunning:
		return "进行中"
	case exec.StatusExited:
		return "成功"
	case exec.StatusStopped:
		return "已停止"
	default:
		return "失败"
	}
}

// deployFacts 构建四宫格：版本、提交、阶段与耗时。
func deployFacts(c *ui.Context, run *remotestate.DeployRun, rec *domain.DeployRecord) {
	release, commit, stage, elapsed := "—", "—", "—", "—"
	if rec != nil {
		release = rec.Release
		if commit = rec.Commit; commit == "" {
			commit = "—"
		}
		if rec.Stage != "" {
			stage = deployStepLabel(rec.Stage)
		}
		if !rec.EndedAt.IsZero() {
			elapsed = runview.ElapsedText(rec.EndedAt.Sub(rec.StartedAt))
		}
	}
	if run != nil {
		if run.Status == exec.StatusRunning {
			stage = deployStepName(run.Step)
		}
		elapsed = runview.ElapsedText(run.Elapsed())
	}
	grid := ui.Row(c).FillWidth().Gap(design.SpaceMD).Children(func() {
		deployFact(c, "Release", release)
		deployFact(c, "Commit", commit)
	})
	_ = grid
	ui.Row(c).FillWidth().Gap(design.SpaceMD).Children(func() {
		deployFact(c, "阶段", stage)
		deployFact(c, "耗时", elapsed)
	})
}

// deployFact 构建四宫格中的一项：小标签 + 等宽值。
func deployFact(c *ui.Context, label, value string) {
	ui.Column(c).Grow(1).MinWidth(0).Gap(1).Padding(0, 0, design.SpaceSM, 0).Children(func() {
		ui.Text(c, label).FontSize(design.FontMicro).TextColor(design.GraphiteText3())
		ui.Text(c, value).Font("monospace").FontSize(design.FontMicro).
			TextColor(design.GraphiteText2()).SingleLine().Ellipsis("…")
	})
}

// stageTrack 构建部署阶段进度：构建 → 上传 → 切换 → 健康。
func stageTrack(c *ui.Context, run *remotestate.DeployRun, rec *domain.DeployRecord) {
	steps := []string{"构建", "上传", "切换", "健康"}
	reached := -1
	if rec != nil {
		for _, st := range rec.Stages {
			for i, name := range steps {
				if deployStepLabel(st.Step) == name && i > reached {
					reached = i
				}
			}
		}
		if rec.Status == domain.DeployStatusSucceeded {
			reached = len(steps) - 1
		}
	}
	if run != nil {
		switch run.Step {
		case remotestate.StepBuild, remotestate.StepPrepare:
			reached = 0
		case remotestate.StepSync:
			reached = 1
		case remotestate.StepSwitch, remotestate.StepPost:
			reached = 2
		case remotestate.StepHealth, remotestate.StepPrune:
			reached = 3
		}
	}
	ui.Row(c).FillWidth().Padding(design.SpaceSM, 0, design.SpaceMD, 0).Gap(design.SpaceXS).
		AlignItems(ui.Center).Children(func() {
		for i, name := range steps {
			color := design.GraphiteDisabled()
			if i <= reached {
				color = design.GraphiteSuccess()
			}
			ui.Box(c).Width(5).Height(5).Radius(3).Background(color).Shrink(0)
			ui.Text(c, name).FontSize(design.FontMicro).
				TextColor(color).Shrink(0)
			if i < len(steps)-1 {
				line := design.GraphiteLine()
				if i < reached {
					line = design.GraphiteAccentLine()
				}
				ui.Box(c).Height(1).Grow(1).Background(line)
			}
		}
	})
}

// healthRow 构建健康检查行：命令与最近结果。
func healthRow(c *ui.Context, h Host, p *domain.Project, srv *domain.Server) {
	t := c.Theme()
	i := remotestate.RefIndex(p, srv.ID)
	if i < 0 {
		return
	}
	cmd := p.Servers[i].Health
	if cmd == "" {
		cmd = "未配置健康检查"
	}
	ui.Row(c).FillWidth().Gap(design.SpaceSM).AlignItems(ui.Center).
		Padding(design.SpaceSM, design.SpaceXS).Radius(design.RadiusSM).
		Background(design.GraphiteInset()).Border(1, t.Border).Children(func() {
		ui.Icon(c, plugIcon).FontSize(design.FontMicro).TextColor(design.GraphiteText3()).
			Shrink(0)
		ui.Text(c, cmd).Font("monospace").FontSize(design.FontMicro).
			TextColor(design.GraphiteText2()).SingleLine().Ellipsis("…").Grow(1)
	})
}

// recentDeploys 构建「最近部署」小节：最近三条记录与查看全部入口。
func recentDeploys(c *ui.Context, h Host, p *domain.Project, s *remotestate.State,
	srv *domain.Server, records []domain.DeployRecord) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(design.SpaceSM).AlignItems(ui.Center).
		Padding(design.SpaceMD, 0, design.SpaceXS, 0).Children(func() {
		ui.Text(c, "最近部署").FontSize(design.FontCaption).FontWeight(600).
			TextColor(t.Text).Grow(1)
		if len(records) > 0 {
			if ui.Button(c, "查看全部").Label("查看全部").FontSize(design.FontMicro).
				Padding(design.SpaceXXS, design.SpaceSM).Radius(design.RadiusSM).Clicked() {
				s.OutView = remotestate.OutViewDeployHistory
			}
		}
	})
	if len(records) == 0 {
		ui.Text(c, "还没有部署记录，部署一次就会保留在这里").
			FontSize(design.FontMicro).TextColor(design.GraphiteText3())
		return
	}
	for i, rec := range records {
		if i >= 3 {
			break
		}
		ui.Row(c).FillWidth().Gap(design.SpaceXS).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(5).Height(5).Radius(3).
				Background(deployRecordColor(c, rec)).Shrink(0)
			ui.Text(c, rec.Release).Font("monospace").FontSize(design.FontMicro).
				TextColor(design.GraphiteText2()).SingleLine().Ellipsis("…").Grow(1)
			ui.Text(c, rec.StartedAt.Format("01-02 15:04")).FontSize(design.FontMicro).
				TextColor(design.GraphiteText3()).Shrink(0)
		})
	}
	ui.Row(c).FillWidth().Padding(design.SpaceXS, 0, 0, 0).Children(func() {
		ui.Text(c, fmt.Sprintf("共 %d 次，保留最近 %d 次", len(records), h.DeployHistoryLimit())).
			FontSize(design.FontMicro).TextColor(design.GraphiteText3())
	})
}

// deployRecordColor 返回部署记录状态对应的颜色。
func deployRecordColor(c *ui.Context, rec domain.DeployRecord) ui.Color {
	switch rec.Status {
	case domain.DeployStatusSucceeded:
		return design.GraphiteSuccess()
	case "":
		return design.GraphiteAccent()
	case domain.DeployStatusStopped:
		return design.GraphiteWarning()
	default:
		return design.GraphiteDanger()
	}
}
