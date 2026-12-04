// 文件：internal/ui/pages/overview/deploy.go
// 功能：概览页右栏的「部署状态」与「快速操作」两张卡。
//       部署状态只展示真实的最近一次部署记录；没有记录时说明入口在哪。
// 作者：Portal
// 日期：2026-11-23

package overview

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// 部署阶段的检查结果。
const (
	stageOK = iota
	stageFail
	stageSkip
)

// deployCard 构建「部署状态」卡：服务器、版本 / 提交 / 环境 / 耗时、
// 四个阶段检查、健康检查结果与「查看部署记录」入口。
//
// 参数：
//   - c：当前帧上下文；
//   - h：宿主能力；
//   - p：当前项目。
func deployCard(c *ui.Context, h Host, p *domain.Project) {
	t := c.Theme()
	d := h.OverviewDeploy(p)
	widget.Card(ui.Column(c).Gap(design.SpaceMD).Padding(design.SpaceLG), t).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
			ui.Text(c, "部署状态").FontSize(design.FontBody).FontWeight(600).TextColor(t.Text)
			ui.Spacer(c)
			statusPill(c, deployStateLabel(d), deployStateColor(t, d.State, d.Found))
		})
		if !d.Found {
			ui.Text(c, "这个项目还没有部署记录。").
				FontSize(design.FontCaption).TextColor(t.TextMuted)
			ui.Text(c, "在服务器页配置并执行一次部署后，这里会显示最近一次的结果。").
				FontSize(design.FontCaption).TextColor(t.TextMuted).Wrap()
			if h.OverviewButton(c, Button{
				Icon: rocketIcon, Text: "前往服务器页", Label: "前往服务器页部署",
				Meaning: "切到服务器页配置与执行部署",
			}).FillWidth().Clicked() {
				h.OverviewOpenServers(p)
			}
			return
		}

		deployServerRow(c, h, d)

		ui.Row(c).Gap(design.SpaceMD).Children(func() {
			deployField(c, "Release", dash(d.Release)).Grow(1).MinWidth(0)
			deployField(c, "Commit", dash(d.Commit)).Grow(1).MinWidth(0)
		})
		ui.Row(c).Gap(design.SpaceMD).Children(func() {
			deployField(c, "环境", dash(d.Env)).Grow(1).MinWidth(0)
			deployField(c, "耗时", formatDuration(d.Duration)).Grow(1).MinWidth(0)
		})

		deployStages(c, d)
		deployHealth(c, d)

		label := "查看部署记录"
		if h.OverviewButton(c, Button{
			Icon: arrowRightIcon, Text: label, Label: label,
			Meaning: "打开部署目标服务器的详情页",
		}).FillWidth().Clicked() {
			if d.ServerID != "" {
				h.OverviewOpenServer(d.ServerID)
				return
			}
			h.OverviewOpenServers(p)
		}
	})
}

// deployServerRow 构建部署目标服务器一行：图标、名称、地址与进入箭头。
func deployServerRow(c *ui.Context, h Host, d Deploy) {
	t := c.Theme()
	btn := ui.ButtonBase(c).Label("打开部署服务器 "+d.ServerName).
		FillWidth().Justify(ui.Start).AlignItems(ui.Center).
		Padding(design.SpaceSM, design.SpaceMD).Radius(design.RadiusMD).
		Background(design.GraphiteInset()).Border(1, t.Border).Gap(design.SpaceSM)
	btn.Children(func() {
		ui.Icon(c, serverIcon).FontSize(design.FontTitle).TextColor(t.TextMuted).Shrink(0)
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).AlignItems(ui.Start).Children(func() {
			ui.Text(c, d.ServerName).FontSize(design.FontSmall).FontWeight(600).TextColor(t.Text).
				SingleLine().Ellipsis("…")
			if host := strings.TrimSpace(d.Host); host != "" {
				ui.Text(c, host).FontSize(design.FontCaption).TextColor(t.TextMuted).SingleLine()
			}
		})
		ui.Icon(c, arrowRightIcon).FontSize(design.IconInline).TextColor(t.TextMuted).Shrink(0)
	})
	if btn.Clicked() && d.ServerID != "" {
		h.OverviewOpenServer(d.ServerID)
	}
}

// deployField 构建一个「标签 + 值」的部署字段。
func deployField(c *ui.Context, label, value string) ui.Element {
	t := c.Theme()
	return ui.Column(c).Gap(1).Children(func() {
		ui.Text(c, label).FontSize(design.FontCaption).TextColor(t.TextMuted)
		ui.Text(c, value).FontSize(design.FontSmall).TextColor(t.Text).
			SingleLine().Ellipsis("…").Tooltip(value)
	})
}

// deployStages 构建四个阶段检查：构建、上传、切换、健康。
func deployStages(c *ui.Context, d Deploy) {
	t := c.Theme()
	labels := []string{"构建", "上传", "切换", "健康"}
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		for i, label := range labels {
			if i > 0 {
				ui.Box(c).Height(1).Grow(1).Background(t.Border)
			}
			state := stageState(d, i)
			color := t.Success
			glyph := "✓"
			switch state {
			case stageFail:
				color, glyph = t.Danger, "✕"
			case stageSkip:
				color, glyph = design.TextDisabled(t), "—"
			}
			ui.Row(c).Gap(design.SpaceXXS).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Text(c, glyph).FontSize(design.FontCaption).TextColor(color)
				ui.Text(c, label).FontSize(design.FontCaption).TextColor(t.TextMuted)
			})
		}
	})
}

// stageState 计算第 group 个阶段的检查结果。
func stageState(d Deploy, group int) int {
	configured := true
	switch group {
	case 0:
		configured = d.Build
	case 3:
		configured = strings.TrimSpace(d.Health) != ""
	}
	if d.State == DeployStopped {
		return stageSkip
	}
	if d.State == DeploySucceeded {
		if !configured {
			return stageSkip
		}
		return stageOK
	}
	failed := failedGroup(d.FailedStage)
	switch {
	case failed < 0:
		return stageSkip
	case group < failed:
		if !configured {
			return stageSkip
		}
		return stageOK
	case group == failed:
		return stageFail
	default:
		return stageSkip
	}
}

// failedGroup 把失败阶段标识映射到四个检查分组：
// 构建 0、上传 1、切换 2、健康 3；未知阶段返回 -1。
func failedGroup(stage string) int {
	switch stage {
	case "build":
		return 0
	case "prepare", "sync":
		return 1
	case "switch", "post", "prune":
		return 2
	case "health", "rollback":
		return 3
	}
	return -1
}

// deployHealth 构建健康检查行：命令、结果与未配置时的说明。
func deployHealth(c *ui.Context, d Deploy) {
	t := c.Theme()
	if strings.TrimSpace(d.Health) == "" {
		ui.Text(c, "未配置健康检查命令").
			FontSize(design.FontCaption).TextColor(t.TextMuted)
		return
	}
	result, color := "未执行", design.TextDisabled(t)
	switch {
	case d.State == DeploySucceeded:
		result, color = "通过", t.Success
	case d.State == DeployFailed && failedGroup(d.FailedStage) == 3:
		result, color = "失败", t.Danger
	}
	ui.Row(c).AlignItems(ui.Center).Gap(design.SpaceSM).
		Padding(design.SpaceXS, design.SpaceSM).Radius(design.RadiusMD).
		Background(design.GraphiteInset()).Border(1, t.Border).Children(func() {
		ui.Icon(c, terminalIcon).FontSize(design.FontCaption).TextColor(t.TextMuted).Shrink(0)
		ui.Text(c, "$ "+d.Health).FontSize(design.FontCaption).TextColor(t.TextMuted).
			Grow(1).MinWidth(0).SingleLine().Ellipsis("…").Tooltip(d.Health)
		statusPill(c, result, color)
	})
}

// deployStateLabel 返回部署状态的显示名。
func deployStateLabel(d Deploy) string {
	switch {
	case !d.Found:
		return "无记录"
	case d.State == DeployFailed:
		return "失败"
	case d.State == DeployStopped:
		return "已停止"
	default:
		return "健康"
	}
}

// deployStateColor 返回部署状态的语义色。
func deployStateColor(t *ui.Theme, state DeployState, found bool) ui.Color {
	switch {
	case !found:
		return t.TextMuted
	case state == DeployFailed:
		return t.Danger
	case state == DeployStopped:
		return t.Warning
	default:
		return t.Success
	}
}

// statusPill 构建一枚小状态标签：柔和底色 + 同色描边。
func statusPill(c *ui.Context, text string, color ui.Color) {
	ui.Text(c, text).FontSize(design.FontCaption).TextColor(color).
		Padding(2, design.SpaceSM).Radius(design.RadiusFull).
		Background(color.Alpha(0.12)).Border(1, color.Alpha(0.35)).Shrink(0)
}

// dash 把空值显示成破折号。
func dash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

// quickActionsCard 构建「快速操作」卡：终端、Git、文档与服务器面板四个入口。
//
// 参数：
//   - c：当前帧上下文；
//   - h：宿主能力；
//   - p：当前项目。
func quickActionsCard(c *ui.Context, h Host, p *domain.Project) {
	t := c.Theme()
	widget.Card(ui.Column(c).Gap(design.SpaceSM).Padding(design.SpaceLG), t).Children(func() {
		ui.Column(c).Gap(2).Children(func() {
			ui.Text(c, "快速操作").FontSize(design.FontBody).FontWeight(600).TextColor(t.Text)
			ui.Text(c, "最近使用的入口").FontSize(design.FontCaption).TextColor(t.TextMuted)
		})
		ui.Row(c).Gap(design.SpaceSM).Children(func() {
			if h.OverviewButton(c, Button{
				Icon: terminalIcon, Text: "终端", Meaning: "在终端中打开 " + p.Path,
			}).Grow(1).Clicked() {
				h.OverviewOpen(OpenTerminal, p.Path)
			}
			if h.OverviewButton(c, Button{
				Icon: branchIcon, Text: "Git 拉取", Meaning: "打开 Git 页查看分支与提交",
			}).Grow(1).Clicked() {
				h.OverviewOpenGit(p)
			}
		})
		ui.Row(c).Gap(design.SpaceSM).Children(func() {
			if h.OverviewButton(c, Button{
				Icon: fileTextIcon, Text: "打开文档", Meaning: "打开项目的文档页",
			}).Grow(1).Clicked() {
				h.OverviewOpenDocs(p)
			}
			if h.OverviewButton(c, Button{
				Icon: serverIcon, Text: "服务器面板", Meaning: "打开项目的服务器页",
			}).Grow(1).Clicked() {
				h.OverviewOpenServers(p)
			}
		})
	})
}
