// 文件：taskform.go
// 功能：任务详情、工具行与编辑表单。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"portal/internal/storage"
)

// taskDetailPane 构建右侧面板：编辑态显示表单，否则显示工具行与实时输出；
// 没有选中任务时给出引导。
func (a *App) taskDetailPane(c *ui.Context, p *storage.Project, s *tasksState) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(10).Padding(4, 10).Children(func() {
		if s.edit != nil {
			a.taskEditForm(c, p, s)
			return
		}
		task, ok := taskByID(p, s.selected)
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
		if s.histOpen {
			a.taskHistoryPane(c, p, task, s)
			return
		}
		outputPanel(c, s.runs[task.ID], "任务输出")
	})
}

// taskToolbar 构建工具行：任务名、状态与耗时，以及运行/停止/清空/复制/历史。
func (a *App) taskToolbar(c *ui.Context, p *storage.Project, task storage.Task, s *tasksState) {
	t := c.Theme()
	run := s.runs[task.ID]
	running := run != nil && run.status == statusRunning
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, task.Name).FontSize(15).Bold().SingleLine()
		ui.Text(c, statusText(run)).FontSize(12).TextColor(statusColor(t, run)).Grow(1)
		if running {
			// 停止是破坏性动作：用危险色和其余次级图标区分开，避免误点成「运行」。
			if a.iconOnlyButton(c, stopIcon, actTaskRun, "停止", "停止运行这个任务").
				TextColor(t.Danger).Clicked() {
				a.stopTask(p.ID, task.ID)
			}
		} else if a.primaryIconOnlyButton(c, playIcon, actTaskRun, "运行", "运行这个任务").
			Disabled(strings.TrimSpace(task.Command) == "").Clicked() {
			a.startTask(p.ID, task.ID)
		}
		if a.iconOnlyButton(c, eraserIcon, actTaskClear, "清空", "清空任务的输出").Clicked() {
			a.clearTaskOutput(p.ID, task.ID)
		}
		histLabel := "历史"
		histIcon := historyIcon
		if s.histOpen {
			histLabel = "实时输出"
			histIcon = clockIcon
		}
		if a.iconOnlyButton(c, histIcon, "", histLabel, "在实时输出与运行历史之间切换").Clicked() {
			s.toggleHistory()
		}
		if a.iconOnlyButton(c, copyIcon, "", "复制", "复制当前输出到剪贴板").Clicked() {
			a.copyTaskOutput(c, run)
		}
		if a.iconOnlyButton(c, editIcon, actTaskEdit, "编辑", "编辑这个任务").Clicked() {
			a.beginEditTask(p.ID, task.ID)
		}
	})
}

// taskEditForm 构建编辑表单：名称、命令、工作目录与环境变量，
// 以及保存 / 取消；删除任务收进标题行右侧的 ⋯（新建的草稿没有删除）。
func (a *App) taskEditForm(c *ui.Context, p *storage.Project, s *tasksState) {
	draft := s.edit
	_, editing := taskByID(p, draft.ID)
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
						a.askDeleteTask(p.ID, draft.ID)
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
					label := scheduleModeLabel(draft.ScheduleMode)
					if ui.Select(c, &label, taskScheduleOptions).Width(150).Changed() {
						draft.ScheduleMode = scheduleModeValue(label)
						if draft.ScheduleMode == storage.ScheduleInterval && strings.TrimSpace(s.everyDraft) == "" {
							s.everyDraft = "30"
						}
					}
					switch draft.ScheduleMode {
					case storage.ScheduleInterval:
						ui.TextInput(c, &s.everyDraft).Placeholder("分钟，如 30").Width(130)
					case storage.ScheduleDaily:
						ui.TextInput(c, &draft.ScheduleDailyAt).Placeholder("HH:MM，如 09:30").Width(130)
					}
				})
				ui.Text(c, "仅应用运行期间生效，任务正在运行时会跳过本次").FontSize(12).TextColor(c.Theme().TextMuted)
			})
			ui.Field(c, "失败重试", func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c, &s.retryDraft).Placeholder("次数，如 2").Width(110)
					ui.TextInput(c, &s.delayDraft).Placeholder("间隔秒，如 30").Width(120)
				})
				ui.Text(c, "非零退出后按间隔自动重试，每次尝试都会写入历史；停止运行会取消后续重试").
					FontSize(12).TextColor(c.Theme().TextMuted)
			})
			ui.Field(c, "环境变量", func() {
				ui.TextArea(c, &s.envDraft).Placeholder("每行一条 KEY=VALUE").Font("monospace").Width(420).Height(90)
			})
		})
		ui.Row(c).Gap(8).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: saveIcon, text: "保存", meaning: "保存这个任务", primary: true,
			}).Clicked() {
				a.saveTask(p.ID)
			}
			if a.iconButton(c, buttonSpec{
				icon: closeIcon, text: "取消", meaning: "放弃修改并关闭表单（Esc）",
			}).Clicked() {
				a.cancelTaskEdit(p.ID)
			}
		})
	})
}

// copyTaskOutput 把任务的整段输出复制到剪贴板；没有输出时提示。
func (a *App) copyTaskOutput(c *ui.Context, run *execRun) {
	text := ""
	if run != nil {
		text = run.out.text()
	}
	if text == "" {
		a.notify("没有可复制的输出")
		return
	}
	c.WriteClipboard(text)
	a.notifySuccess("已复制输出到剪贴板")
}
