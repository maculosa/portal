// 文件：taskform.go
// 功能：任务详情、工具行与编辑表单。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/shell/exec"
	taskpkg "cc.banmao.portal/portal/internal/ui/shell/tasks"
)

// taskDetailPane 构建右侧面板：编辑态显示表单，否则显示工具行与实时输出；
// 没有选中任务时给出引导。
func (a *App) taskDetailPane(c *ui.Context, p *domain.Project, s *taskpkg.State) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(10).Padding(4, 10).Children(func() {
		if s.Edit != nil {
			a.taskEditForm(c, p, s)
			return
		}
		task, ok := domain.ByID(p, s.Selected)
		if !ok {
			// 空列表与未选中是两回事：没有任务时只给创建入口，不再让人去点左侧。
			if len(p.Tasks) == 0 {
				ui.Text(c, "任务运行后，这里显示输出与退出码").FontSize(12).TextColor(t.TextMuted)
			} else {
				ui.Text(c, "点左侧选择任务，查看输出；双击即运行").FontSize(12).TextColor(t.TextMuted)
			}
			return
		}
		a.taskToolbar(c, p, task, s)
		if s.HistOpen {
			a.taskHistoryPane(c, p, task, s)
			return
		}
		outputPanel(c, s.Runs[task.ID], "任务输出")
	})
}

// taskToolbar 构建工具行：任务名、状态与耗时，以及运行/停止/清空/复制/历史。
func (a *App) taskToolbar(c *ui.Context, p *domain.Project, task domain.Task, s *taskpkg.State) {
	t := c.Theme()
	run := s.Runs[task.ID]
	running := run != nil && run.Status == exec.StatusRunning
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, task.Name).FontSize(15).Bold().SingleLine()
		ui.Text(c, statusText(run)).FontSize(12).TextColor(statusColor(t, run)).Grow(1)
		if running {
			// 停止是破坏性动作：用危险色和其余次级图标区分开，避免误点成「运行」。
			if a.iconOnlyButton(c, stopIcon, actTaskRun, "停止", "停止运行这个任务").
				TextColor(t.Danger).Clicked() {
				a.taskCtl.Stop(p.ID, task.ID)
			}
		} else if a.primaryIconOnlyButton(c, playIcon, actTaskRun, "运行", "运行这个任务").
			Disabled(strings.TrimSpace(task.Command) == "").Clicked() {
			a.taskCtl.Start(p.ID, task.ID)
		}
		if a.iconOnlyButton(c, eraserIcon, actTaskClear, "清空", "清空任务的输出").Clicked() {
			a.taskCtl.ClearOutput(p.ID, task.ID)
		}
		histLabel := "历史"
		histIcon := historyIcon
		if s.HistOpen {
			histLabel = "实时输出"
			histIcon = clockIcon
		}
		if a.iconOnlyButton(c, histIcon, "", histLabel, "在实时输出与运行历史之间切换").Clicked() {
			s.ToggleHistory()
		}
		if a.iconOnlyButton(c, copyIcon, "", "复制", "复制当前输出到剪贴板").Clicked() {
			a.copyTaskOutput(c, run)
		}
		if a.iconOnlyButton(c, editIcon, actTaskEdit, "编辑", "编辑这个任务").Clicked() {
			a.taskCtl.BeginEdit(p.ID, task.ID)
		}
	})
}

// taskEditForm 构建编辑表单：名称、命令、工作目录与环境变量，
// 以及保存 / 取消；删除任务收进标题行右侧的 ⋯（新建的草稿没有删除）。
func (a *App) taskEditForm(c *ui.Context, p *domain.Project, s *taskpkg.State) {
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
				overflowMenu(c, "更多任务操作", "更多任务操作", func(m *ui.Menu) {
					if m.Item("删除任务").Chosen() {
						a.taskCtl.AskDelete(p.ID, draft.ID)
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
					FontSize(12).TextColor(c.Theme().TextMuted)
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
				ui.Text(c, "仅应用运行期间生效，任务正在运行时会跳过本次").FontSize(12).TextColor(c.Theme().TextMuted)
			})
			ui.Field(c, "失败重试", func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c, &s.RetryDraft).Placeholder("次数，如 2").Width(110)
					ui.TextInput(c, &s.DelayDraft).Placeholder("间隔秒，如 30").Width(120)
				})
				ui.Text(c, "非零退出后按间隔自动重试，每次尝试都会写入历史；停止运行会取消后续重试").
					FontSize(12).TextColor(c.Theme().TextMuted)
			})
			ui.Field(c, "环境变量", func() {
				ui.TextArea(c, &s.EnvDraft).Placeholder("每行一条 KEY=VALUE").Font("monospace").Width(420).Height(90)
			})
		})
		ui.Row(c).Gap(8).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: saveIcon, text: "保存", meaning: "保存这个任务", primary: true,
			}).Clicked() {
				a.taskCtl.Save(p.ID)
			}
			if a.iconButton(c, buttonSpec{
				icon: closeIcon, text: "取消", meaning: "放弃修改并关闭表单（Esc）",
			}).Clicked() {
				a.taskCtl.CancelEdit(p.ID)
			}
		})
	})
}

// copyTaskOutput 把任务的整段输出复制到剪贴板；没有输出时提示。
func (a *App) copyTaskOutput(c *ui.Context, run *exec.Run) {
	text := ""
	if run != nil {
		text = run.Out.Text()
	}
	if text == "" {
		a.notify("没有可复制的输出")
		return
	}
	c.WriteClipboard(text)
	a.notifySuccess("已复制输出到剪贴板")
}
