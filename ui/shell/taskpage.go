package shell

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"portal/store"
)

// 任务页的固定尺寸（DIP）。
const suggestMaxHeight = 160 // 建议区的最大高度，超出的建议在区内滚动

// taskPage 构建任务页：左侧任务列表与新建/建议入口，右侧工具行与实时输出。
// 与 Git 页一样自管滚动，外层不再套 Scroll。
func (a *App) taskPage(c *ui.Context, p *store.Project) {
	a.ensureTasksLoaded(p.ID)
	s := a.taskStateOf(p.ID)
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
			if ui.Button(c, "＋ 新建任务").Clicked() {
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

	list := ui.List(c, &s.list, len(p.Tasks), func(i int) {
		a.taskRow(c, p.Tasks[i], s.runs[p.Tasks[i].ID])
	}).Grow(1).Label("任务列表")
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
func (a *App) taskRow(c *ui.Context, task store.Task, run *taskRun) {
	t := c.Theme()
	marker, color := taskMarker(t, run)
	ui.Column(c).Gap(2).Padding(6, 8).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, marker).FontSize(12).TextColor(color).Width(14)
			ui.Text(c, task.Name).SingleLine().Grow(1)
		})
		if meta := taskStatusText(run); meta != "" {
			ui.Text(c, meta).FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
	})
}

// suggestionCard 构建建议区：每条建议一个「＋」把它导入为任务；
// 探测失败（文件损坏等）时显示一行说明，不影响任务列表。
func (a *App) suggestionCard(c *ui.Context, projectID string, s *tasksState) {
	t := c.Theme()
	ui.Column(c).Gap(4).Padding(10).Radius(8).Border(1, t.Border).Children(func() {
		ui.Text(c, "建议（探测到）").FontSize(12).TextColor(t.TextMuted)
		if s.suggErr != "" {
			ui.Text(c, s.suggErr).FontSize(11).TextColor(t.Warning)
		}
		ui.Scroll(c).MaxHeight(suggestMaxHeight).Gap(2).Children(func() {
			for _, sg := range s.sugg {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					if ui.Button(c, "＋").Label("导入 " + sg.Name).Clicked() {
						a.importSuggestion(projectID, sg)
					}
					ui.Text(c, sg.Command).Font("monospace").FontSize(12).Grow(1).SingleLine()
				})
			}
		})
	})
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
			ui.Text(c, "还没有选中任务，点左侧的任务查看输出，双击即运行").FontSize(12).TextColor(t.TextMuted)
			return
		}
		a.taskToolbar(c, p, task, s.runs[task.ID])
		a.taskOutput(c, task, s.runs[task.ID])
	})
}

// taskToolbar 构建工具行：任务名、状态与耗时，以及运行/停止/清空/复制。
func (a *App) taskToolbar(c *ui.Context, p *store.Project, task store.Task, run *taskRun) {
	t := c.Theme()
	running := run != nil && run.status == statusRunning
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, task.Name).FontSize(15).Bold().SingleLine()
		ui.Text(c, taskStatusText(run)).FontSize(12).TextColor(statusColor(t, run)).Grow(1)
		if running {
			if ui.Button(c, "停止").Clicked() {
				a.stopTask(p.ID, task.ID)
			}
		} else if ui.PrimaryButton(c, "运行").Disabled(strings.TrimSpace(task.Command) == "").Clicked() {
			a.startTask(p.ID, task.ID)
		}
		if ui.Button(c, "清空").Clicked() {
			a.clearTaskOutput(p.ID, task.ID)
		}
		if ui.Button(c, "复制").Clicked() {
			a.copyTaskOutput(c, run)
		}
		if ui.Button(c, "编辑").Clicked() {
			a.beginEditTask(p.ID, task.ID)
		}
	})
}

// taskEditForm 构建编辑表单：名称、命令、工作目录与环境变量，
// 以及保存 / 删除 / 取消；新建的草稿没有删除。
func (a *App) taskEditForm(c *ui.Context, p *store.Project, s *tasksState) {
	t := c.Theme()
	draft := s.edit
	_, editing := taskByID(p, draft.ID)
	ui.Column(c).Fill().Gap(12).Children(func() {
		title := "新建任务"
		if editing {
			title = "编辑任务"
		}
		ui.Text(c, title).FontSize(15).Bold()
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
			if editing && ui.Button(c, "删除").TextColor(t.Danger).Clicked() {
				a.deleteTask(p.ID, draft.ID)
			}
			if ui.Button(c, "取消").Clicked() {
				a.cancelTaskEdit(p.ID)
			}
		})
	})
}

// copyTaskOutput 把任务的整段输出复制到剪贴板；没有输出时提示。
func (a *App) copyTaskOutput(c *ui.Context, run *taskRun) {
	text := ""
	if run != nil {
		text = run.out.text()
	}
	if text == "" {
		a.notify("没有可复制的输出")
		return
	}
	c.WriteClipboard(text)
	a.notify("已复制输出到剪贴板")
}

// taskOutput 构建输出面板：等宽显示、自动跟随末尾；没有输出时给出提示。
func (a *App) taskOutput(c *ui.Context, task store.Task, run *taskRun) {
	t := c.Theme()
	ui.Column(c).Grow(1).Padding(8).Radius(8).Border(1, t.Border).Children(func() {
		if run == nil {
			ui.Text(c, taskOutputHint(run)).FontSize(12).TextColor(t.TextMuted)
			return
		}
		// 每帧取一份切片头副本（缓冲已克隆），行数与会话追加互不干扰。
		lines := run.out.linesSnapshot()
		if len(lines) == 0 {
			ui.Text(c, taskOutputHint(run)).FontSize(12).TextColor(t.TextMuted)
			return
		}
		ui.List(c, &run.list, len(lines), func(i int) {
			ui.Text(c, lines[i]).Font("monospace").FontSize(12).SingleLine().Padding(1, 6)
		}).Grow(1).Label("任务输出")
	})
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

// taskMarker 返回任务的状态标记与颜色：○ 未运行、● 运行中、✓ 成功退出、
// ✗ 非零退出、■ 已停止、! 启动失败。
func taskMarker(t *ui.Theme, run *taskRun) (string, ui.Color) {
	if run == nil {
		return "○", t.TextMuted
	}
	switch {
	case run.status == statusRunning:
		return "●", t.Accent
	case run.status == statusExited && run.code == 0:
		return "✓", t.Success
	case run.status == statusExited:
		return "✗", t.Danger
	case run.status == statusStopped:
		return "■", t.Warning
	case run.status == statusFailed:
		return "!", t.Danger
	default:
		return "○", t.TextMuted
	}
}

// statusColor 返回状态文案的颜色，与状态标记一致。
func statusColor(t *ui.Theme, run *taskRun) ui.Color {
	_, color := taskMarker(t, run)
	return color
}

// taskStatusText 返回任务的状态说明：运行中与已结束都带耗时，失败带原因。
func taskStatusText(run *taskRun) string {
	if run == nil {
		return "未运行"
	}
	switch run.status {
	case statusRunning:
		return "运行中 " + elapsedText(run.elapsed())
	case statusExited:
		return fmt.Sprintf("退出 %d · %s", run.code, elapsedText(run.elapsed()))
	case statusStopped:
		return "已停止 · " + elapsedText(run.elapsed())
	case statusFailed:
		return "启动失败：" + run.runErr
	default:
		return "未运行"
	}
}

// taskOutputHint 返回输出面板的空态提示。
func taskOutputHint(run *taskRun) string {
	switch {
	case run == nil:
		return "还没有运行过，点「运行」开始"
	case run.status == statusRunning:
		return "等待输出…"
	case run.status == statusFailed:
		return "启动失败：" + run.runErr
	case run.status == statusExited:
		return "运行结束，没有输出"
	case run.status == statusStopped:
		return "已停止，没有输出"
	default:
		return "还没有运行过，点「运行」开始"
	}
}

// elapsedText 把耗时格式化为紧凑文案：0.4s、12s、3m20s。
func elapsedText(d time.Duration) string {
	switch {
	case d < time.Second:
		return fmt.Sprintf("%.1fs", d.Seconds())
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	default:
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
}
