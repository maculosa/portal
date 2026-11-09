// 文件：taskpage.go
// 功能：任务页的列表、分组、建议入口与任务行渲染。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
	"portal/internal/storage"
	"portal/internal/ui/design"
	"portal/internal/ui/widget"
)

// 任务页的固定尺寸（DIP）。
const (
	suggestHeight      = 150 // 建议区的高度（超出可在区内滚动）
	suggestVisibleRows = 5   // 建议区一屏大约可见的条数，用于「可滚动查看」提示
)

// taskPage 构建任务页：左侧任务列表与新建/建议入口，右侧工具行与实时输出。
// 与 Git 页一样自管滚动，外层不再套 Scroll。
func (a *App) taskPage(c *ui.Context, p *storage.Project) {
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
func (a *App) taskListPane(c *ui.Context, p *storage.Project, s *tasksState) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Padding(4, 10).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "任务").FontSize(12).TextColor(t.TextMuted)
			ui.Spacer(c)
			switch {
			case s.batchRunning:
				ui.Text(c, batchProgressText(p, s)).FontSize(11).TextColor(t.TextMuted).SingleLine()
				if a.iconOnlyButton(c, stopIcon, "", "停止批量", "停止批量运行").Clicked() {
					a.stopBatch(p.ID)
				}
			case s.batchMode:
				if a.iconOnlyButton(c, squareCheckIcon, "", "全选", "全选任务").Clicked() {
					if s.batchSel == nil {
						s.batchSel = map[string]bool{}
					}
					for _, task := range p.Tasks {
						s.batchSel[task.ID] = true
					}
				}
				if a.iconOnlyButton(c, closeIcon, "", "全不选", "取消全部勾选").Clicked() {
					s.batchSel = map[string]bool{}
				}
			default:
				if a.iconOnlyButton(c, listChecksIcon, "", "批量", "进入批量运行模式").Clicked() {
					s.batchMode = true
					s.batchSel = map[string]bool{}
				}
			}
		})
		if s.batchMode && !s.batchRunning {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				label := fmt.Sprintf("运行选中（%d）", s.batchSelectedCount())
				if a.primaryIconOnlyButton(c, playIcon, "", label, label).
					Disabled(s.batchSelectedCount() == 0).Clicked() {
					a.startBatch(p.ID)
				}
				if a.iconOnlyButton(c, closeIcon, "", "取消", "退出批量模式").Clicked() {
					s.batchMode = false
					s.batchSel = map[string]bool{}
				}
				ui.Text(c, "点任务行勾选，按列表顺序依次运行").FontSize(11).TextColor(t.TextMuted).
					Grow(1).SingleLine()
			})
		}
		a.taskList(c, p, s)
		if !s.batchMode && len(p.Tasks) > 1 {
			if task, ok := taskByID(p, s.selected); ok {
				hasPrev, hasNext := taskGroupNeighbors(p.Tasks, task.ID)
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if a.iconOnlyButton(c, arrowUpIcon, "", "上移", "在本组内上移一位").
						Disabled(!hasPrev).Clicked() {
						a.moveTask(p.ID, task.ID, -1)
					}
					if a.iconOnlyButton(c, arrowDownIcon, "", "下移", "在本组内下移一位").
						Disabled(!hasNext).Clicked() {
						a.moveTask(p.ID, task.ID, 1)
					}
					ui.Text(c, "调整组内顺序").FontSize(11).TextColor(t.TextMuted).SingleLine()
				})
			}
		}
		ui.Row(c).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: plusIcon, action: actTaskNew, text: "新建任务", meaning: "新建一个任务",
			}).Clicked() {
				a.beginCreateTask(p.ID)
			}
		})
		if len(s.sugg) > 0 || s.suggErr != "" {
			a.suggestionCard(c, p.ID, s)
		}
	})
}

// taskList 构建任务列表：按分组分段显示（标题行可折叠），任务行是状态标记 + 任务名，
// 点选查看，双击即运行。
func (a *App) taskList(c *ui.Context, p *storage.Project, s *tasksState) {
	t := c.Theme()
	entries := taskGroupEntries(p.Tasks, s.collapsed)
	s.listRow = taskEntryIndex(entries, s.selected)
	s.list.Selected = &s.listRow
	s.list.Header = func(i int) bool { return entries[i].header }
	s.list.Key = func(i int) any {
		if entries[i].header {
			return "group:" + entries[i].group
		}
		return entries[i].taskID
	}
	s.list.Label = func(i int) string {
		if entries[i].header {
			return entries[i].title
		}
		return entries[i].taskName
	}

	var list *ui.Element
	widget.WithNeutralSelection(c, func() {
		list = ui.List(c, &s.list, len(entries), func(i int) {
			if entries[i].header {
				taskGroupHeader(c, s, entries[i])
				return
			}
			task, ok := taskByID(p, entries[i].taskID)
			if !ok {
				return
			}
			a.taskRow(c, task, s.runs[task.ID], s)
		})
	})
	list.Grow(1).Label("任务列表")
	list.Children(func() {
		if len(p.Tasks) == 0 {
			ui.Text(c, "还没有任务，点「新建任务」添加").FontSize(12).TextColor(t.TextMuted).Padding(10)
		}
	})
	if list.Changed() && s.listRow >= 0 && s.listRow < len(entries) && !entries[s.listRow].header {
		s.selected = entries[s.listRow].taskID
		if s.batchMode {
			s.toggleBatchSel(s.selected) // 勾选模式下点行即勾选，当前查看项同步跟随
		}
	}
	if list.Submitted() && !s.batchMode && s.listRow >= 0 && s.listRow < len(entries) &&
		!entries[s.listRow].header {
		a.startTask(p.ID, entries[s.listRow].taskID)
	}
}

// taskGroupHeader 构建任务列表的分组标题行：折叠箭头、分组名与任务数，
// 点击切换折叠状态（状态只存在内存里，不写入 portal.json）。
func taskGroupHeader(c *ui.Context, s *tasksState, entry taskListEntry) {
	t := c.Theme()
	arrow := chevronDownIcon
	if s.collapsed[entry.group] {
		arrow = arrowRightIcon
	}
	item := ui.ButtonBase(c).FillWidth().Justify(ui.Start).AlignItems(ui.Center).
		Padding(4, 8).Label("折叠或展开" + entry.title)
	widget.GlassBar(item, t)
	item.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, arrow).FontSize(design.FontMicro).TextColor(t.TextMuted).Shrink(0)
			ui.Text(c, entry.title).FontSize(11).TextColor(t.TextMuted).Grow(1)
			ui.Text(c, fmt.Sprintf("%d", entry.count)).FontSize(11).TextColor(t.TextMuted)
		})
	})
	if item.Clicked() {
		s.toggleGroup(entry.group)
	}
}

// taskRow 构建任务列表里的一行：状态标记与任务名，第二行是状态说明。
// 勾选模式下左侧标记换成复选框字形，点行切换是否加入批量队列。
func (a *App) taskRow(c *ui.Context, task storage.Task, run *execRun, s *tasksState) {
	t := c.Theme()
	marker, color := statusMarker(t, run)
	if s.batchMode {
		marker, color = "☐", t.TextMuted
		if s.batchSel[task.ID] {
			marker, color = "☑", t.Accent
		}
	}
	ui.Column(c).Gap(2).Padding(6, 8).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, marker).FontSize(12).TextColor(color).Width(14)
			ui.Text(c, task.Name).SingleLine().Grow(1)
		})
		meta := listStatusText(run)
		if sched := scheduleSummary(task); sched != "" {
			if meta != "" {
				meta += " · "
			}
			meta += sched
		}
		if meta != "" {
			ui.Text(c, meta).FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
	})
}

// suggestionCard 构建建议区：每条建议一个「添加」按钮把它导入为任务；
// 标题行右侧显示条数，整行随指针高亮，说明文字在窄侧栏里自然换行。
// 探测失败（文件损坏等）时显示一行说明，不影响任务列表。
func (a *App) suggestionCard(c *ui.Context, projectID string, s *tasksState) {
	t := c.Theme()
	widget.Card(ui.Column(c).Gap(8).Padding(12), t).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "建议（探测到）").FontSize(12).FontWeight(600).SingleLine()
			ui.Spacer(c)
			ui.Text(c, suggestionCountText(s.sugg)).FontSize(11).TextColor(t.TextMuted).SingleLine()
		})
		if s.suggErr != "" {
			ui.Text(c, s.suggErr).FontSize(11).TextColor(t.Warning)
			return
		}
		detail := "从项目配置生成，点右侧「添加」即可成为任务"
		if len(s.sugg) > suggestVisibleRows {
			detail += "，列表可滚动"
		}
		ui.Text(c, detail).FontSize(11).TextColor(t.TextMuted)
		ui.Scroll(c).Height(suggestHeight).Gap(2).Children(func() {
			for _, sg := range s.sugg {
				// 整行作为一个可悬停的目标：指针停在命令文字上时也给出反馈，
				// 让人看出这行和右侧「添加」是同一个操作，而不是两段无关内容。
				row := ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(design.SpaceXXS, design.SpaceSM).Radius(design.RadiusMD)
				if row.Hovered() {
					row.Background(t.SurfaceHover)
				}
				row.Children(func() {
					ui.Text(c, sg.Command).Font("monospace").FontSize(12).TextColor(t.TextMuted).
						Grow(1).SingleLine()
					if a.iconButton(c, buttonSpec{
						icon: plusIcon, text: "添加", label: "导入 " + sg.Name, meaning: "把这条命令加为任务",
					}).Clicked() {
						a.importSuggestion(projectID, sg)
					}
				})
			}
		})
	})
}

// suggestionCountText 返回标题行右侧的条数。滚动提示并入下面的说明文字，
// 否则窄侧栏里「共 N 条，可滚动查看」会被挤成两行断字。
func suggestionCountText(sugg []platform.Suggestion) string {
	return fmt.Sprintf("%d 条", len(sugg))
}
