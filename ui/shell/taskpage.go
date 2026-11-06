package shell

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"portal/core"
	"portal/store"
)

// 任务页的固定尺寸（DIP）。
const (
	suggestHeight      = 150 // 建议区的高度（超出可在区内滚动）
	suggestVisibleRows = 5   // 建议区一屏大约可见的条数，用于「可滚动查看」提示
)

// taskPage 构建任务页：左侧任务列表与新建/建议入口，右侧工具行与实时输出。
// 与 Git 页一样自管滚动，外层不再套 Scroll。
func (a *App) taskPage(c *ui.Context, p *store.Project) {
	a.ensureTasksLoaded(p.ID)
	s := a.taskStateOf(p.ID)
	a.taskShortcuts(c, p, s)
	if s.selected == "" && len(p.Tasks) > 0 {
		s.selected = p.Tasks[0].ID // 首次进入时选中第一个任务，右侧工具行直接可用
	}
	if s.runningCount() > 0 {
		c.After(time.Second) // 有任务在运行时每秒重绘一次，让耗时持续走动
	}
	ui.Split(c, &a.taskPaneW,
		func() { a.taskListPane(c, p, s) },
		func() { a.taskDetailPane(c, p, s) },
	).Fill()
}

// taskListPane 构建左侧面板：任务列表、新建入口与建议区。
func (a *App) taskListPane(c *ui.Context, p *store.Project, s *tasksState) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Padding(4, 10).Children(func() {
		ui.Text(c, "任务").FontSize(12).TextColor(t.TextMuted)
		a.taskList(c, p, s)
		ui.Row(c).Children(func() {
			if ui.Button(c, a.withKey(actTaskNew, "＋ 新建任务")).Label("＋ 新建任务").Clicked() {
				a.beginCreateTask(p.ID)
			}
		})
		if len(s.sugg) > 0 || s.suggErr != "" {
			a.suggestionCard(c, p.ID, s)
		}
	})
}

// taskList 构建任务列表：状态标记 + 任务名，点选查看，双击即运行。
func (a *App) taskList(c *ui.Context, p *store.Project, s *tasksState) {
	t := c.Theme()
	s.listRow = taskRowIndex(p.Tasks, s.selected)
	s.list.Selected = &s.listRow
	s.list.Key = func(i int) any { return p.Tasks[i].ID }
	s.list.Label = func(i int) string { return p.Tasks[i].Name }

	var list *ui.Element
	withNeutralSelection(c, func() {
		list = ui.List(c, &s.list, len(p.Tasks), func(i int) {
			a.taskRow(c, p.Tasks[i], s.runs[p.Tasks[i].ID])
		})
	})
	list.Grow(1).Label("任务列表")
	list.Children(func() {
		if len(p.Tasks) == 0 {
			ui.Text(c, "还没有任务，点「＋ 新建任务」添加").FontSize(12).TextColor(t.TextMuted).Padding(10)
		}
	})
	if list.Changed() && s.listRow >= 0 && s.listRow < len(p.Tasks) {
		s.selected = p.Tasks[s.listRow].ID
	}
	if list.Submitted() && s.listRow >= 0 && s.listRow < len(p.Tasks) {
		a.startTask(p.ID, p.Tasks[s.listRow].ID)
	}
}

// taskRow 构建任务列表里的一行：状态标记与任务名，第二行是状态说明。
func (a *App) taskRow(c *ui.Context, task store.Task, run *execRun) {
	t := c.Theme()
	marker, color := statusMarker(t, run)
	ui.Column(c).Gap(2).Padding(6, 8).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, marker).FontSize(12).TextColor(color).Width(14)
			ui.Text(c, task.Name).SingleLine().Grow(1)
		})
		if meta := listStatusText(run); meta != "" {
			ui.Text(c, meta).FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
	})
}

// suggestionCard 构建建议区：每条建议一个「添加」按钮把它导入为任务；
// 标题行右侧显示条数，超出一屏可见数量时提示可滚动。
// 探测失败（文件损坏等）时显示一行说明，不影响任务列表。
func (a *App) suggestionCard(c *ui.Context, projectID string, s *tasksState) {
	t := c.Theme()
	glassCard(ui.Column(c).Gap(8).Padding(12), t).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "建议（探测到）").FontSize(12).FontWeight(600)
			ui.Spacer(c)
			ui.Text(c, suggestionCountText(s.sugg)).FontSize(11).TextColor(t.TextMuted)
		})
		if s.suggErr != "" {
			ui.Text(c, s.suggErr).FontSize(11).TextColor(t.Warning)
			return
		}
		ui.Text(c, "从项目配置生成，点右侧「添加」即可成为任务").FontSize(11).TextColor(t.TextMuted)
		ui.Scroll(c).Height(suggestHeight).Gap(2).Children(func() {
			for _, sg := range s.sugg {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, sg.Command).Font("monospace").FontSize(12).TextColor(t.TextMuted).
						Grow(1).SingleLine()
					if ui.Button(c, "添加").Label("导入 " + sg.Name).Clicked() {
						a.importSuggestion(projectID, sg)
					}
				})
			}
		})
	})
}

// suggestionCountText 返回建议区的条数说明；超过一屏可见数量时提示可滚动查看。
func suggestionCountText(sugg []core.Suggestion) string {
	text := fmt.Sprintf("共 %d 条", len(sugg))
	if len(sugg) > suggestVisibleRows {
		text += "，可滚动查看"
	}
	return text
}

// taskDetailPane 构建右侧面板：编辑态显示表单，否则显示工具行与实时输出；
// 没有选中任务时给出引导。
func (a *App) taskDetailPane(c *ui.Context, p *store.Project, s *tasksState) {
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
		a.taskToolbar(c, p, task, s.runs[task.ID])
		outputPanel(c, s.runs[task.ID], "任务输出")
	})
}

// taskToolbar 构建工具行：任务名、状态与耗时，以及运行/停止/清空/复制。
func (a *App) taskToolbar(c *ui.Context, p *store.Project, task store.Task, run *execRun) {
	t := c.Theme()
	running := run != nil && run.status == statusRunning
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, task.Name).FontSize(15).Bold().SingleLine()
		ui.Text(c, statusText(run)).FontSize(12).TextColor(statusColor(t, run)).Grow(1)
		if running {
			if ui.Button(c, a.withKey(actTaskRun, "停止")).Label("停止").Clicked() {
				a.stopTask(p.ID, task.ID)
			}
		} else if ui.PrimaryButton(c, a.withKey(actTaskRun, "运行")).Label("运行").Disabled(strings.TrimSpace(task.Command) == "").Clicked() {
			a.startTask(p.ID, task.ID)
		}
		if ui.Button(c, a.withKey(actTaskClear, "清空")).Label("清空").Clicked() {
			a.clearTaskOutput(p.ID, task.ID)
		}
		if ui.Button(c, "复制").Clicked() {
			a.copyTaskOutput(c, run)
		}
		if ui.Button(c, a.withKey(actTaskEdit, "编辑")).Label("编辑").Clicked() {
			a.beginEditTask(p.ID, task.ID)
		}
	})
}

// taskEditForm 构建编辑表单：名称、命令、工作目录与环境变量，
// 以及保存 / 取消；删除任务收进标题行右侧的 ⋯（新建的草稿没有删除）。
func (a *App) taskEditForm(c *ui.Context, p *store.Project, s *tasksState) {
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
				ui.TextInput(c, &draft.Name).Placeholder("留空时用命令作为名称").Width(360)
			})
			ui.Field(c, "命令", func() {
				ui.TextInput(c, &draft.Command).Placeholder("如 npm run dev").Font("monospace").Width(420)
			})
			ui.Field(c, "工作目录", func() {
				ui.TextInput(c, &draft.Dir).Placeholder("相对项目根，留空为项目根").Width(360)
			})
			ui.Field(c, "环境变量", func() {
				ui.TextArea(c, &s.envDraft).Placeholder("每行一条 KEY=VALUE").Font("monospace").Width(420).Height(90)
			})
		})
		ui.Row(c).Gap(8).Children(func() {
			if ui.PrimaryButton(c, "保存").Clicked() {
				a.saveTask(p.ID)
			}
			if ui.Button(c, "取消 Esc").Label("取消").Clicked() {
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

// taskRowIndex 返回选中任务在列表中的行号；不在列表里时返回 -1。
func taskRowIndex(tasks []store.Task, id string) int {
	if id == "" {
		return -1
	}
	for i, task := range tasks {
		if task.ID == id {
			return i
		}
	}
	return -1
}
