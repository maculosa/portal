// 文件：detail.go
// 功能：任务详情：工具行、编辑表单与运行输出。
//       只描述界面并读取状态，运行 / 编辑等动作通过控制器执行。
// 作者：Portal
// 日期：2026-11-15

package tasks

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/exec"
	"cc.banmao.portal/portal/internal/ui/pages/runview"
	"cc.banmao.portal/portal/internal/ui/taskstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// detailPane 构建右侧面板：编辑态显示表单，否则显示运行头部、终端输出与底部运行信息；
// 没有选中任务时给出引导。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现；
//   - p：当前项目；
//   - s：任务页状态。
func detailPane(c *ui.Context, h Host, p *domain.Project, s *taskstate.State) {
	t := c.Theme()
	panel := ui.Column(c).Grow(1).MinWidth(0).FillHeight()
	widget.Panel(panel, t).Children(func() {
		if s.Edit != nil {
			ui.Column(c).Fill().Padding(design.PanelPadY, design.PanelPadX).Children(func() {
				editForm(c, h, p, s)
			})
			return
		}
		task, ok := domain.ByID(p, s.Selected)
		if !ok {
			ui.Column(c).Fill().Center().Gap(design.SpaceSM).Children(func() {
				ui.Icon(c, listChecksIcon).FontSize(22).TextColor(design.GraphiteDisabled())
				ui.Text(c, "任务运行后，这里显示输出与退出码").FontSize(design.FontSmall).
					TextColor(design.GraphiteText3())
			})
			return
		}
		run := s.Runs[task.ID]
		// 没有实时运行态时，用最近一次历史记录渲染输出与底部信息（原型默认展示上一次结果）。
		shown := run
		if shown == nil || shown.Status == exec.StatusIdle {
			if runs := h.TaskRuns(p.ID, task.ID); len(runs) > 0 {
				shown = runFromHistory(runs[0])
			}
		}
		runHead(c, h, p, task, run, s)
		if s.HistOpen {
			ui.Column(c).Grow(1).MinHeight(0).Padding(0, design.PanelPadX, 0, design.PanelPadX).
				Children(func() { historyPane(c, h, p, task, s) })
		} else {
			terminal(c, shown)
		}
		runFoot(c, task, shown)
	})
}

// runFromHistory 把一条运行历史还原成可渲染的运行视图（只读，不含会话）。
//
// 参数：
//   - rec：运行记录。
//
// 返回：供终端与底部信息使用的运行快照。
func runFromHistory(rec domain.RunRecord) *exec.Run {
	status := exec.StatusExited
	if rec.Status == domain.RunStatusStopped {
		status = exec.StatusStopped
	}
	run := &exec.Run{
		Status:  status,
		Code:    rec.Code,
		Started: rec.StartedAt,
		Ended:   rec.EndedAt,
	}
	for _, line := range rec.Lines {
		run.Out.Append(line)
	}
	return run
}

// runHead 构建运行面板的头部：任务名、状态徽标、命令与目录，以及停止 / 运行 /
// 清空 / 复制 / 更多操作。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现；
//   - p：当前项目；
//   - task：当前任务；
//   - run：该任务的运行状态，nil 表示未运行过；
//   - s：任务页状态。
func runHead(c *ui.Context, h Host, p *domain.Project, task domain.Task, run *exec.Run, s *taskstate.State) {
	ctl := h.TaskController()
	running := run != nil && run.Status == exec.StatusRunning
	badge := run
	if badge == nil || badge.Status == exec.StatusIdle {
		if runs := h.TaskRuns(p.ID, task.ID); len(runs) > 0 {
			badge = runFromHistory(runs[0])
		}
	}
	ui.Row(c).FillWidth().Shrink(0).AlignItems(ui.Center).Gap(design.SpaceSM).
		Padding(design.PanelPadY, design.PanelPadX, design.SpaceSM, design.PanelPadX).Children(func() {
		ui.Column(c).Gap(1).MinWidth(0).Shrink(1).Children(func() {
			ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
				ui.Text(c, task.Name).FontSize(design.FontBody).FontWeight(600).SingleLine()
				statusBadge(c, badge)
			})
			meta := "$ " + task.Command
			if strings.TrimSpace(task.Dir) != "" {
				meta = task.Dir + " · " + meta
			}
			ui.Text(c, meta).Font("monospace").FontSize(design.FontMicro).
				TextColor(design.GraphiteText3()).SingleLine().Ellipsis("…")
		})
		ui.Spacer(c)
		ui.Row(c).Gap(10).AlignItems(ui.Center).Shrink(0).Children(func() {
			if running {
				if h.TaskButton(c, Button{
					Icon: stopIcon, Action: taskstate.ActionRun, Text: "停止", Meaning: "停止运行这个任务",
				}).Clicked() {
					ctl.Stop(p.ID, task.ID)
				}
			} else if h.TaskButton(c, Button{
				Icon: playIcon, Action: taskstate.ActionRun, Text: "运行", Meaning: "运行这个任务", Primary: true,
			}).Disabled(strings.TrimSpace(task.Command) == "").Clicked() {
				ctl.Start(p.ID, task.ID)
			}
			if h.TaskIconButton(c, eraserIcon, taskstate.ActionClear, "清空", "清空任务的输出").Clicked() {
				ctl.ClearOutput(p.ID, task.ID)
			}
			histLabel := "历史"
			histIcon := historyIcon
			if s.HistOpen {
				histLabel = "实时输出"
				histIcon = clockIcon
			}
			if h.TaskIconButton(c, histIcon, "", histLabel, "在实时输出与运行历史之间切换").Clicked() {
				s.ToggleHistory()
			}
			if h.TaskIconButton(c, editIcon, taskstate.ActionEdit, "编辑", "编辑这个任务").Clicked() {
				ctl.BeginEdit(p.ID, task.ID)
			}
			if h.TaskIconButton(c, copyIcon, "", "复制", "复制当前输出到剪贴板").Clicked() {
				copyTaskOutput(c, h, run)
			}
			h.TaskOverflowMenu(c, "更多任务操作", "更多任务操作", func(m *ui.Menu) {
				hist := "查看运行历史"
				if s.HistOpen {
					hist = "回到实时输出"
				}
				if m.Item(hist).Chosen() {
					s.ToggleHistory()
				}
				if m.Item("编辑任务").Chosen() {
					ctl.BeginEdit(p.ID, task.ID)
				}
			})
		})
	})
}

// statusBadge 构建运行状态徽标：运行中 / 成功 / 失败 / 已停止 / 未运行；
// 未运行过时不显示，返回空行保持头部高度稳定。
func statusBadge(c *ui.Context, run *exec.Run) {
	label, fg, bg := runview.StatusBadge(run)
	if label == "" {
		return
	}
	ui.Row(c).Height(20).Radius(design.RadiusFull).Padding(0, design.SpaceSM).
		AlignItems(ui.Center).Gap(design.SpaceXS).Shrink(0).
		Background(bg).Children(func() {
		ui.Box(c).Width(5).Height(5).Radius(design.RadiusFull).Background(fg)
		ui.Text(c, label).FontSize(design.FontMicro).FontWeight(500).TextColor(fg)
	})
}

// terminal 构建终端输出区：inset 底、发丝描边、圆角，内部逐行展示输出。
//
// 参数：
//   - c：绘制上下文；
//   - run：运行状态，nil 表示未运行过。
func terminal(c *ui.Context, run *exec.Run) {
	t := c.Theme()
	ui.Column(c).Grow(1).MinHeight(0).Margin(0, design.PanelPadX, design.SpaceSM, design.PanelPadX).
		Radius(design.RadiusMD).Clip().Background(design.GraphiteInset()).Border(1, t.Border).
		Children(func() {
			runview.OutputPanelFlat(c, run, "任务输出")
		})
}

// runFoot 构建底部运行信息条：工作目录、启动于、定时与重试四列。
//
// 参数：
//   - task：当前任务；
//   - run：运行状态，nil 表示未运行过。
func runFoot(c *ui.Context, task domain.Task, run *exec.Run) {
	dir := strings.TrimSpace(task.Dir)
	if dir == "" {
		dir = "."
	}
	started := "—"
	if run != nil && !run.Started.IsZero() {
		started = run.Started.Format("15:04:05")
	}
	schedule := domain.ScheduleSummary(task)
	if schedule == "" {
		schedule = "手动"
	}
	retry := "不重试"
	if task.RetryCount > 0 {
		retry = fmt.Sprintf("%d 次 · %ds", task.RetryCount, task.RetryDelay)
	}
	items := [][2]string{
		{"工作目录", dir},
		{"启动于", started},
		{"定时", schedule},
		{"重试", retry},
	}
	ui.Row(c).FillWidth().Shrink(0).AlignItems(ui.Center).Gap(design.SpaceLG).
		Padding(design.SpaceSM, design.PanelPadX).
		BorderWidth(1, 0, 0, 0).BorderColor(c.Theme().Border).Children(func() {
		for _, item := range items {
			ui.Column(c).Gap(1).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, item[0]).FontSize(design.FontMicro).
					TextColor(design.GraphiteText3()).SingleLine()
				ui.Text(c, item[1]).Font("monospace").FontSize(design.FontMicro).
					TextColor(design.GraphiteText2()).SingleLine().Ellipsis("…")
			})
		}
	})
}

// editForm 构建编辑表单：名称、命令、工作目录与环境变量，
// 以及保存 / 取消；删除任务收进标题行右侧的 ⋯（新建的草稿没有删除）。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现；
//   - p：当前项目；
//   - s：任务页状态。
func editForm(c *ui.Context, h Host, p *domain.Project, s *taskstate.State) {
	t := c.Theme()
	ctl := h.TaskController()
	draft := s.Edit
	_, editing := domain.ByID(p, draft.ID)
	ui.Column(c).Fill().Gap(12).Children(func() {
		title := "新建任务"
		if editing {
			title = "编辑任务"
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).FontSize(15).Bold()
			ui.Spacer(c)
			if editing {
				h.TaskOverflowMenu(c, "更多任务操作", "更多任务操作", func(m *ui.Menu) {
					if m.Item("删除任务").Chosen() {
						ctl.AskDelete(p.ID, draft.ID)
					}
				})
			}
		})
		ui.Form(c, func() {
			ui.Field(c, "名称", func() {
				// 新建 / 编辑按钮打开表单时把焦点交给名称，用户可直接输入。
				ui.TextInput(c, &draft.Name).Placeholder("留空时用命令作为名称").
					Label("任务名称").Width(360).AutoFocus()
			})
			ui.Field(c, "分组", func() {
				ui.TextInput(c, &draft.Group).Placeholder("如：开发，留空为未分组").Width(360)
				ui.Text(c, "列表按分组名排序，组内顺序用右侧「上移 / 下移」调整").
					FontSize(12).TextColor(t.TextMuted)
				if names := p.TaskGroupNames(); len(names) > 0 {
					ui.Row(c).Wrap().GapX(6).GapY(6).Children(func() {
						for _, name := range names {
							name := name
							chip := ui.ButtonBase(c).Label("使用分组："+name).
								Padding(2, 10).Radius(999).Background(design.GraphiteRaised()).
								Border(1, t.Border).AlignItems(ui.Center)
							chip.Children(func() {
								ui.Text(c, name).FontSize(12).TextColor(t.Text).SingleLine()
							})
							if chip.Clicked() {
								draft.Group = name
							}
						}
					})
				}
			})
			ui.Field(c, "命令", func() {
				ui.TextInput(c, &draft.Command).Placeholder("如 npm run dev").Font("monospace").Width(420)
			})
			ui.Field(c, "工作目录", func() {
				ui.TextInput(c, &draft.Dir).Placeholder("相对项目根，留空为项目根").Width(360)
			})
			ui.Field(c, "定时运行", func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					label := domain.ScheduleModeLabel(draft.ScheduleMode)
					if ui.Select(c, &label, domain.ScheduleOptions).Width(150).Changed() {
						draft.ScheduleMode = domain.ScheduleModeValue(label)
						if draft.ScheduleMode == domain.ScheduleInterval && strings.TrimSpace(s.EveryDraft) == "" {
							s.EveryDraft = "30"
						}
					}
					switch draft.ScheduleMode {
					case domain.ScheduleInterval:
						ui.TextInput(c, &s.EveryDraft).Placeholder("分钟，如 30").Width(130)
					case domain.ScheduleDaily:
						ui.TextInput(c, &draft.ScheduleDailyAt).Placeholder("HH:MM，如 09:30").Width(130)
					}
				})
				ui.Text(c, "仅应用运行期间生效，任务正在运行时会跳过本次").FontSize(12).TextColor(t.TextMuted)
			})
			ui.Field(c, "失败重试", func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c, &s.RetryDraft).Placeholder("次数，如 2").Width(110)
					ui.TextInput(c, &s.DelayDraft).Placeholder("间隔秒，如 30").Width(120)
				})
				ui.Text(c, "非零退出后按间隔自动重试，每次尝试都会写入历史；停止运行会取消后续重试").
					FontSize(12).TextColor(t.TextMuted)
			})
			ui.Field(c, "环境变量", func() {
				ui.TextArea(c, &s.EnvDraft).Placeholder("每行一条 KEY=VALUE").Font("monospace").Width(420).Height(90)
			})
		})
		ui.Row(c).Gap(8).Children(func() {
			if h.TaskButton(c, Button{
				Icon: saveIcon, Text: "保存", Meaning: "保存这个任务", Primary: true,
			}).Clicked() {
				ctl.Save(p.ID)
			}
			if h.TaskButton(c, Button{
				Icon: closeIcon, Text: "取消", Meaning: "放弃修改并关闭表单（Esc）",
			}).Clicked() {
				ctl.CancelEdit(p.ID)
			}
		})
	})
}

// copyTaskOutput 把任务的整段输出复制到剪贴板；没有输出时提示。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现；
//   - run：当前运行状态，nil 表示未运行过。
func copyTaskOutput(c *ui.Context, h Host, run *exec.Run) {
	text := ""
	if run != nil {
		text = run.Out.Text()
	}
	if text == "" {
		h.Notify("没有可复制的输出")
		return
	}
	c.WriteClipboard(text)
	h.NotifySuccess("已复制输出到剪贴板")
}
