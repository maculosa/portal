package shell

import (
	"fmt"
	"strings"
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

// taskHistoryPane 渲染运行历史：正在查看某条记录时显示它的输出，否则显示记录列表。
// 记录被清理（如任务删除）后自动退回列表。
func (a *App) taskHistoryPane(c *ui.Context, p *storage.Project, task storage.Task, s *tasksState) {
	if s.histRunID != "" {
		if rec, ok := a.store.RunByID(p.ID, task.ID, s.histRunID); ok {
			a.taskHistoryRun(c, rec, s)
			return
		}
		s.histRunID = ""
	}
	a.taskHistoryList(c, p, task, s)
}

// taskHistoryList 构建历史列表：按开始时间倒序，可过滤命令与输出，
// 点选一条即查看它的输出；也提供清空该任务全部历史的入口。
func (a *App) taskHistoryList(c *ui.Context, p *storage.Project, task storage.Task, s *tasksState) {
	t := c.Theme()
	all := a.store.TaskRuns(p.ID, task.ID)
	records := filterRunRecords(all, s.histQuery)
	widget.Card(ui.Column(c).Grow(1).Gap(6).Padding(10), t).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "运行历史").FontSize(12).FontWeight(600)
			ui.Spacer(c)
			ui.Text(c, historyCountText(len(all), len(records), s.histQuery)).
				FontSize(11).TextColor(t.TextMuted)
		})
		if len(all) == 0 {
			ui.Text(c, "还没有运行记录，运行一次就会保留在这里").FontSize(12).TextColor(t.TextMuted)
			return
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			input := ui.TextInput(c, &s.histQuery).Placeholder("按命令或输出过滤").
				Label("过滤历史").Grow(1)
			if input.Changed() {
				s.histRow = -1 // 结果集变了，旧的选中行不再有意义
			}
			if a.iconButton(c, buttonSpec{
				icon: eraserIcon, text: "清空全部", meaning: "清空这个任务的全部运行记录",
			}).Clicked() {
				a.askClearTaskHistory(p.ID, task.ID, task.Name, len(all))
			}
		})
		if len(records) == 0 {
			ui.Text(c, "没有匹配的运行记录").FontSize(12).TextColor(t.TextMuted)
			return
		}
		if s.histRow >= len(records) {
			s.histRow = -1 // 记录被清理后回到未选中，等待用户重新点选
		}
		s.histList.Selected = &s.histRow
		s.histList.Key = func(i int) any { return records[i].ID }
		s.histList.Label = func(i int) string { return historyRowText(records[i]) }
		var list *ui.Element
		widget.WithNeutralSelection(c, func() {
			list = ui.List(c, &s.histList, len(records), func(i int) {
				a.taskHistoryRow(c, records[i])
			})
		})
		list.Grow(1).Label("运行历史列表")
		if list.Changed() && s.histRow >= 0 && s.histRow < len(records) {
			s.histRunID = records[s.histRow].ID
		}
	})
}

// taskHistoryRow 构建历史列表的一行：状态标记、开始时间与结果，第二行是命令与行数。
func (a *App) taskHistoryRow(c *ui.Context, rec storage.RunRecord) {
	t := c.Theme()
	marker, color := historyMarker(t, rec)
	ui.Column(c).Gap(2).Padding(6, 8).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, marker).FontSize(12).TextColor(color).Width(14)
			ui.Text(c, rec.StartedAt.Local().Format("01-02 15:04:05")).Font("monospace").Grow(1).SingleLine()
			if attempt := attemptText(rec); attempt != "" {
				ui.Text(c, attempt).FontSize(11).TextColor(t.Warning).SingleLine()
			}
			ui.Text(c, historyOutcomeText(rec)).FontSize(11).TextColor(color).SingleLine()
		})
		meta := rec.Command
		if rec.Dropped > 0 {
			meta = fmt.Sprintf("%s · 已省略更早 %d 行", meta, rec.Dropped)
		}
		ui.Text(c, meta).FontSize(11).TextColor(t.TextMuted).SingleLine()
	})
}

// taskHistoryRun 渲染一条历史记录的完整输出：返回历史、状态、复制与逐行输出。
func (a *App) taskHistoryRun(c *ui.Context, rec storage.RunRecord, s *tasksState) {
	t := c.Theme()
	widget.Card(ui.Column(c).Grow(1).Gap(6).Padding(10), t).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: arrowLeftIcon, text: "返回历史", meaning: "回到运行记录列表",
			}).Clicked() {
				s.histRunID = ""
			}
			marker, color := historyMarker(t, rec)
			ui.Text(c, marker+" "+historyOutcomeText(rec)).FontSize(12).TextColor(color)
			if attempt := attemptText(rec); attempt != "" {
				ui.Text(c, attempt).FontSize(11).TextColor(t.Warning)
			}
			ui.Spacer(c)
			if a.iconButton(c, buttonSpec{
				icon: copyIcon, text: "复制历史输出", label: "复制输出",
				meaning: "复制这次运行的完整输出",
			}).Clicked() {
				a.copyHistoryOutput(c, rec)
			}
			if a.iconButton(c, buttonSpec{
				icon: trashIcon, text: "删除这条", meaning: "删除这条运行记录",
			}).Clicked() {
				a.askDeleteRun(rec.ProjectID, rec.TaskID, rec.ID)
			}
		})
		if rec.Dropped > 0 {
			ui.Textf(c, "输出过长，已省略更早 %d 行", rec.Dropped).FontSize(11).TextColor(t.Warning)
		}
		if len(rec.Lines) == 0 {
			ui.Text(c, "这条记录没有输出").FontSize(12).TextColor(t.TextMuted)
			return
		}
		ui.List(c, &s.histOut, len(rec.Lines), func(i int) {
			ui.Text(c, rec.Lines[i]).Font("monospace").FontSize(12).SingleLine().Padding(1, 6)
		}).Grow(1).Label("历史输出")
	})
}

// copyHistoryOutput 把一条历史记录的输出复制到剪贴板；没有输出时提示。
func (a *App) copyHistoryOutput(c *ui.Context, rec storage.RunRecord) {
	text := strings.Join(rec.Lines, "\n")
	if text == "" {
		a.notify("这条记录没有可复制的输出")
		return
	}
	c.WriteClipboard(text)
	a.notifySuccess("已复制历史输出到剪贴板")
}

// historyCountText 返回历史列表的条数说明；有过滤时同时给出匹配数与总数。
//
// 参数：
//   - total：该任务的历史记录总数
//   - matched：过滤后命中的记录数
//   - query：过滤关键词
func historyCountText(total, matched int, query string) string {
	if strings.TrimSpace(query) == "" {
		return fmt.Sprintf("共 %d 条，保留最近 %d 次", total, storage.TaskHistoryLimit)
	}
	return fmt.Sprintf("匹配 %d / 共 %d 条", matched, total)
}

// filterRunRecords 按关键词过滤历史记录，忽略大小写匹配任务名、命令或任一输出行。
//
// 参数：
//   - records：待过滤的记录（最新在前）
//   - query：过滤关键词；为空时原样返回
//
// 返回：命中的记录，保持原有顺序。
func filterRunRecords(records []storage.RunRecord, query string) []storage.RunRecord {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return records
	}
	out := make([]storage.RunRecord, 0, len(records))
	for _, rec := range records {
		if runMatchesQuery(rec, q) {
			out = append(out, rec)
		}
	}
	return out
}

// runMatchesQuery 报告一条历史记录是否命中关键词；query 需已转为小写。
func runMatchesQuery(rec storage.RunRecord, query string) bool {
	if strings.Contains(strings.ToLower(rec.TaskName), query) ||
		strings.Contains(strings.ToLower(rec.Command), query) {
		return true
	}
	for _, line := range rec.Lines {
		if strings.Contains(strings.ToLower(line), query) {
			return true
		}
	}
	return false
}

// historyMarker 返回历史记录的状态标记与颜色：✓ 成功、✗ 非零退出、■ 已停止。
func historyMarker(t *ui.Theme, rec storage.RunRecord) (string, ui.Color) {
	switch {
	case rec.Status == storage.RunStatusStopped:
		return "■", t.Warning
	case rec.Code == 0:
		return "✓", t.Success
	default:
		return "✗", t.Danger
	}
}

// historyOutcomeText 返回历史记录的结束文案：退出码（或已停止）加耗时。
func historyOutcomeText(rec storage.RunRecord) string {
	text := fmt.Sprintf("退出 %d", rec.Code)
	if rec.Status == storage.RunStatusStopped {
		text = "已停止"
	}
	return text + " · " + elapsedText(elapsedOf(rec.StartedAt, rec.EndedAt))
}

// attemptText 返回重试序号的显示文案；首次运行返回空串（不额外占位）。
func attemptText(rec storage.RunRecord) string {
	if rec.Attempt <= 1 {
		return ""
	}
	return fmt.Sprintf("第 %d 次尝试", rec.Attempt)
}

// historyRowText 返回历史列表行的无障碍标签（时间与结果）。
func historyRowText(rec storage.RunRecord) string {
	return rec.StartedAt.Local().Format("01-02 15:04:05") + " " + historyOutcomeText(rec)
}
