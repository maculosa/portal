// 文件：page.go
// 功能：任务页的展示层结构：左侧任务列表与新建 / 建议入口，右侧工具行与实时输出。
//       这里只描述「长什么样」并读取传入的状态，不持有会话状态、不读写存储；
//       宿主能力（按钮、快捷键、运行历史、提示）通过 Host 接口注入。
// 作者：Portal
// 日期：2026-11-15

package tasks

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"strings"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/text"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/exec"
	"cc.banmao.portal/portal/internal/ui/icon"
	"cc.banmao.portal/portal/internal/ui/pages/runview"
	"cc.banmao.portal/portal/internal/ui/taskstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// 任务页的固定尺寸（DIP）。
const (
	suggestHeight      = 150 // 建议区的高度（超出可在区内滚动）
	suggestVisibleRows = 5   // 建议区一屏大约可见的条数，用于「可滚动查看」提示
)

// 任务页用到的图标（随二进制发布的静态资源，包初始化时解析一次）。
var (
	plusIcon        = icon.Must("plus")
	playIcon        = icon.Must("play")
	stopIcon        = icon.Must("stop")
	closeIcon       = icon.Must("close")
	listChecksIcon  = icon.Must("list-checks")
	squareCheckIcon = icon.Must("square-check")
	arrowLeftIcon   = icon.Must("arrow-left")
	searchIcon      = icon.Must("search")
	eraserIcon      = icon.Must("eraser")
	historyIcon     = icon.Must("history")
	clockIcon       = icon.Must("clock")
	copyIcon        = icon.Must("copy")
	editIcon        = icon.Must("edit")
	saveIcon        = icon.Must("save")
	trashIcon       = icon.Must("trash")
)

// Button 描述任务页上的一个「图标 + 文字」按钮。
type Button struct {
	Icon    *ui.SVG // 左侧图标，必填
	Action  string  // 快捷键动作 ID，空字符串表示没有快捷键
	Text    string  // 可见文字（不含快捷键）
	Label   string  // 无障碍名，空时用 Text
	Meaning string  // 气泡里的含义说明，空时用 Text
	Primary bool    // 是否主色按钮
}

// Host 是任务页视图依赖的宿主能力，由应用外壳（*App）实现。
type Host interface {
	// TaskController 返回任务页的状态控制器，负责运行、编辑草稿与批量队列。
	TaskController() *taskstate.Controller
	// TaskPaneWidth 返回任务列表宽度的可写指针，拖拽结果由外壳持久化。
	TaskPaneWidth() *float32
	// TaskShortcuts 注册任务页快捷键（新建 / 编辑 / 运行 / 清空、Esc 取消）。
	TaskShortcuts(c *ui.Context, p *domain.Project, s *taskstate.State)
	// TaskButton 构建「图标 + 文字」按钮（含快捷键与气泡）。
	TaskButton(c *ui.Context, b Button) ui.Element
	// TaskIconButton 构建纯图标按钮，用于紧凑的页内工具栏。
	TaskIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) ui.Element
	// TaskPrimaryIconButton 构建主色纯图标按钮（工具栏里唯一的主操作）。
	TaskPrimaryIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) ui.Element
	// TaskOverflowMenu 构建编辑表单标题行右侧的「⋯」溢出菜单。
	TaskOverflowMenu(c *ui.Context, label, tooltip string, build func(m *ui.Menu))
	// TaskRuns 返回某任务的运行历史（最新在前）。
	TaskRuns(projectID, taskID string) []domain.RunRecord
	// TaskRunByID 返回一条运行历史；记录已被清理时 ok 为 false。
	TaskRunByID(projectID, taskID, runID string) (domain.RunRecord, bool)
	// TaskHistoryLimit 返回每个任务保留的运行记录条数上限（用于列表说明）。
	TaskHistoryLimit() int
	// Notify 提示一条普通消息。
	Notify(msg string)
	// NotifySuccess 以成功样式提示一条消息。
	NotifySuccess(msg string)
}

// Page 构建任务页：左侧任务列表与新建 / 建议入口，右侧工具行与实时输出。
// 与 Git 页一样自管滚动，外层不再套 Scroll。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现；
//   - p：当前项目。
func Page(c *ui.Context, h Host, p *domain.Project) {
	ctl := h.TaskController()
	ctl.EnsureLoaded(p.ID)
	s := ctl.StateOf(p.ID)
	h.TaskShortcuts(c, p, s)
	if s.Selected == "" && len(p.Tasks) > 0 {
		s.Selected = p.Tasks[0].ID // 首次进入时选中第一个任务，右侧工具行直接可用
	}
	if s.RunningCount() > 0 {
		c.After(time.Second) // 有任务在运行时每秒重绘一次，让耗时持续走动
	}
	ui.Row(c).Grow(1).MinHeight(0).Gap(design.ColumnGap).Padding(design.ContentPadTop, design.ContentPadX,
		design.ContentPadBot, design.ContentPadX).Children(func() {
		listPane(c, h, p, s)
		detailPane(c, h, p, s)
	})
}

// batchProgressText 返回批量运行时的进度说明，如「批量运行 2/3 · 构建」。
//
// 参数：
//   - p：所属项目，用于取任务名；
//   - s：任务页状态。
//
// 返回：进度文案；不在批量运行或队列为空时返回空串。
func batchProgressText(p *domain.Project, s *taskstate.State) string {
	if !s.BatchRunning || s.BatchIndex <= 0 || s.BatchIndex > len(s.BatchQueue) {
		return ""
	}
	id := s.BatchQueue[s.BatchIndex-1]
	for _, task := range p.Tasks {
		if task.ID == id {
			return fmt.Sprintf("批量运行 %d/%d · %s", s.BatchIndex, len(s.BatchQueue), task.Name)
		}
	}
	return ""
}

// listPane 构建左侧面板：标题与计数、搜索框、分组任务列表、建议区与底部说明。
// 宽度取外壳保存的任务列表宽度；面板自身不滚动，只有任务列表滚动。
func listPane(c *ui.Context, h Host, p *domain.Project, s *taskstate.State) {
	t := c.Theme()
	ctl := h.TaskController()
	width := *h.TaskPaneWidth()
	if width <= 0 {
		width = taskstate.DefaultPaneWidth
	}
	panel := ui.Column(c).Width(width).Shrink(0).FillHeight()
	widget.Panel(panel, t).Children(func() {
		ui.Column(c).Fill().Children(func() {
			widget.PanelHead(c, "任务",
				fmt.Sprintf("%d 个任务 · %d 个运行中", len(p.Tasks), s.RunningCount()), func() {
					if h.TaskButton(c, Button{
						Icon: plusIcon, Action: taskstate.ActionNew, Text: "新建任务", Meaning: "新建一个任务",
					}).Clicked() {
						ctl.BeginCreate(p.ID)
					}
				})
			ui.Row(c).FillWidth().Shrink(0).Padding(0, design.SpaceMD, design.SpaceSM, design.SpaceMD).
				Children(func() { searchField(c, &s.Query, "搜索任务", "⌘F") })
			batchBar(c, h, p, s)
			taskList(c, h, p, s)
			if len(s.Sugg) > 0 || s.SuggErr != "" {
				ui.Row(c).Shrink(0).Padding(0, design.SpaceMD, design.SpaceSM, design.SpaceMD).
					Children(func() { suggestionCard(c, h, p.ID, s) })
			}
			widget.PanelFoot(c, "按分组展示 · 批量运行按当前顺序执行", nil)
		})
	})
}

// searchField 构建面板内的搜索框：放大镜、输入框与快捷键提示，inset 底 + 发丝描边。
//
// 参数：
//   - c：绘制上下文；
//   - value：绑定到输入框的字符串指针；
//   - placeholder：占位文字，同时作为无障碍标签；
//   - keyHint：右侧的快捷键提示，空字符串表示不显示。
func searchField(c *ui.Context, value *string, placeholder, keyHint string) {
	ui.Row(c).FillWidth().Height(32).Radius(design.RadiusMD).Clip().
		Background(design.GraphiteInset()).Border(1, design.GraphiteLine()).
		AlignItems(ui.Center).Gap(design.SpaceSM).Padding(0, design.SpaceSM).Children(func() {
		ui.Icon(c, searchIcon).FontSize(design.FontSmall).TextColor(design.GraphiteText3()).Shrink(0)
		ui.TextInputBase(c, value).Placeholder(placeholder).Label(placeholder).Grow(1).
			FontSize(design.FontSmall).Border(0, ui.Transparent).Background(ui.Transparent)
		if keyHint != "" {
			ui.Text(c, keyHint).FontSize(design.FontMicro).TextColor(design.GraphiteDisabled()).Shrink(0)
		}
	})
}

// batchBar 构建批量模式下的操作条：运行选中、退出批量、批量进度与提示。
// 不在批量模式时什么都不画。
func batchBar(c *ui.Context, h Host, p *domain.Project, s *taskstate.State) {
	t := c.Theme()
	ctl := h.TaskController()
	if !s.BatchMode && !s.BatchRunning {
		return
	}
	ui.Row(c).FillWidth().Shrink(0).Gap(design.SpaceSM).AlignItems(ui.Center).
		Padding(0, design.SpaceMD, design.SpaceSM, design.SpaceMD).Children(func() {
		switch {
		case s.BatchRunning:
			ui.Text(c, batchProgressText(p, s)).FontSize(design.FontCaption).TextColor(t.TextMuted).Grow(1).SingleLine()
			if h.TaskIconButton(c, stopIcon, "", "停止批量", "停止批量运行").Clicked() {
				ctl.StopBatch(p.ID)
			}
		default:
			label := fmt.Sprintf("运行选中（%d）", s.BatchSelectedCount())
			if h.TaskButton(c, Button{Icon: playIcon, Text: label, Meaning: label, Primary: true}).
				Disabled(s.BatchSelectedCount() == 0).Clicked() {
				ctl.StartBatch(p.ID)
			}
			if h.TaskIconButton(c, squareCheckIcon, "", "全选", "全选任务").Clicked() {
				if s.BatchSel == nil {
					s.BatchSel = map[string]bool{}
				}
				for _, task := range p.Tasks {
					s.BatchSel[task.ID] = true
				}
			}
			if h.TaskIconButton(c, closeIcon, "", "退出批量", "退出批量模式").Clicked() {
				s.BatchMode = false
				s.BatchSel = map[string]bool{}
			}
		}
	})
}

// filterTasks 按搜索关键词过滤任务：名称、命令与分组任一处包含即保留（忽略大小写）。
//
// 参数：
//   - tasks：全部任务；
//   - query：搜索关键词，空串表示不过滤。
//
// 返回：过滤后的任务切片。
func filterTasks(tasks []domain.Task, query string) []domain.Task {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return tasks
	}
	out := make([]domain.Task, 0, len(tasks))
	for _, task := range tasks {
		if strings.Contains(strings.ToLower(task.Name), q) ||
			strings.Contains(strings.ToLower(task.Command), q) ||
			strings.Contains(strings.ToLower(task.Group), q) {
			out = append(out, task)
		}
	}
	return out
}

// taskList 构建任务列表：按分组分段显示（标题行可折叠），任务行是状态标记 + 任务名，
// 点选查看，双击即运行。
func taskList(c *ui.Context, h Host, p *domain.Project, s *taskstate.State) {
	tasks := filterTasks(p.Tasks, s.Query)
	entries := domain.GroupEntries(tasks, s.Collapsed)
	s.ListRow = domain.EntryIndex(entries, s.Selected)
	s.List.Selected = &s.ListRow
	s.List.Header = func(i int) bool { return entries[i].Header }
	s.List.Key = func(i int) any {
		if entries[i].Header {
			return "group:" + entries[i].Group
		}
		return entries[i].TaskID
	}
	s.List.Label = func(i int) string {
		if entries[i].Header {
			return entries[i].Title
		}
		return entries[i].TaskName
	}

	var list ui.Element
	widget.WithNeutralSelection(c, func() {
		list = ui.List(c, &s.List, len(entries), func(i int) {
			if entries[i].Header {
				taskGroupHeader(c, s, entries[i])
				return
			}
			task, ok := domain.ByID(p, entries[i].TaskID)
			if !ok {
				return
			}
			var hist *domain.RunRecord
			if runs := h.TaskRuns(p.ID, task.ID); len(runs) > 0 {
				hist = &runs[0]
			}
			taskRow(c, task, s.Runs[task.ID], hist, s)
		})
	})
	list.Grow(1).Label("任务列表")
	list.Children(func() {
		switch {
		case len(p.Tasks) == 0:
			ui.Text(c, "还没有任务，点「新建任务」添加").FontSize(design.FontSmall).
				TextColor(design.GraphiteText3()).Padding(10)
		case len(tasks) == 0:
			ui.Text(c, "没有匹配的任务").FontSize(design.FontSmall).
				TextColor(design.GraphiteText3()).Padding(10)
		}
	})
	if list.Changed() && s.ListRow >= 0 && s.ListRow < len(entries) && !entries[s.ListRow].Header {
		s.Selected = entries[s.ListRow].TaskID
		if s.BatchMode {
			s.ToggleBatchSel(s.Selected) // 勾选模式下点行即勾选，当前查看项同步跟随
		}
	}
	if list.Submitted() && !s.BatchMode && s.ListRow >= 0 && s.ListRow < len(entries) &&
		!entries[s.ListRow].Header {
		h.TaskController().Start(p.ID, entries[s.ListRow].TaskID)
	}
}

// taskGroupHeader 构建任务列表的分组标题行：分组名、任务数与折叠指示，
// 点击切换折叠状态（状态只存在内存里，不写入 portal.json）。
func taskGroupHeader(c *ui.Context, s *taskstate.State, entry domain.Entry) {
	item := ui.ButtonBase(c).FillWidth().Justify(ui.Start).AlignItems(ui.Center).Height(26).
		Padding(0, design.SpaceSM).Label("折叠或展开" + entry.Title)
	if item.Hovered() {
		item.Background(design.GraphiteRaised())
	}
	item.Children(func() {
		ui.Text(c, entry.Title).FontSize(design.FontMicro).FontWeight(600).
			LetterSpacing(0.4).TextColor(design.GraphiteText3()).Grow(1).SingleLine()
		ui.Text(c, fmt.Sprintf("%02d", entry.Count)).FontSize(design.FontMicro).
			TextColor(design.GraphiteDisabled()).Shrink(0)
	})
	if item.Clicked() {
		s.ToggleGroup(entry.Group)
	}
}

// taskRow 构建任务列表里的一行：状态圆点、任务名、命令与右侧状态说明。
// 勾选模式下左侧换成复选框字形，点行切换是否加入批量队列。
//
// 参数：
//   - c：绘制上下文；
//   - task：任务定义；
//   - run：该任务的运行状态（未运行过时为 nil）；
//   - s：任务页状态。
func taskRow(c *ui.Context, task domain.Task, run *exec.Run, hist *domain.RunRecord, s *taskstate.State) {
	t := c.Theme()
	selected := s.Selected == task.ID
	nameColor := design.GraphiteText2()
	if selected {
		nameColor = t.Text
	}
	ui.Column(c).FillWidth().Gap(1).Padding(5, design.SpaceSM).Children(func() {
		ui.Row(c).FillWidth().Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
			dot := ui.Box(c).Width(6).Height(6).Radius(design.RadiusFull).Shrink(0)
			switch {
			case s.BatchMode:
				if s.BatchSel[task.ID] {
					ui.Text(c, "☑").FontSize(design.FontSmall).TextColor(t.Accent).Width(12)
				} else {
					ui.Text(c, "☐").FontSize(design.FontSmall).TextColor(design.GraphiteDisabled()).Width(12)
				}
			case run != nil && run.Status == exec.StatusRunning:
				dot.Background(t.Accent)
			case run != nil && run.Status == exec.StatusExited && run.Code != 0:
				dot.Background(t.Danger)
			case run != nil && run.Status == exec.StatusExited:
				dot.Background(t.Success)
			case run != nil && run.Status == exec.StatusStopped:
				dot.Background(t.Warning)
			default:
				dot.Background(design.GraphiteDisabled())
			}
			ui.Text(c, task.Name).FontSize(design.FontCaption).FontWeight(500).
				TextColor(nameColor).Grow(1).SingleLine().Ellipsis("…")
			if meta, color := taskMeta(t, task, run, hist); meta != "" {
				ui.Text(c, meta).FontSize(design.FontMicro).TextColor(color).Shrink(0).SingleLine()
			}
		})
		ui.Text(c, "$ "+task.Command).Font("monospace").FontSize(design.FontMicro).
			TextColor(design.GraphiteText3()).SingleLine().Ellipsis("…")
	})
}

// taskMeta 返回任务行右侧的状态说明与颜色：运行中显示耗时，结束时显示结果与耗时，
// 未运行过时退回定时说明（手动任务不占位）。
//
// 参数：
//   - t：当前主题；
//   - task：任务定义；
//   - run：运行状态，nil 表示未运行过。
//
// 返回：说明文案与文字颜色；没有可显示内容时返回空串。
func taskMeta(t *ui.Theme, task domain.Task, run *exec.Run, hist *domain.RunRecord) (string, ui.Color) {
	if run == nil || run.Status == exec.StatusIdle {
		// 没有实时运行时退回最近一次历史，和原型「成功 · 耗时」的状态说明一致。
		if hist != nil {
			dur := exec.ElapsedOf(hist.StartedAt, hist.EndedAt)
			if hist.Code == 0 {
				return "成功 · " + runview.ElapsedText(dur), design.GraphiteSuccess()
			}
			return "失败 · " + runview.ElapsedText(dur), design.GraphiteDanger()
		}
		if sched := domain.ScheduleSummary(task); sched != "" {
			return sched, design.GraphiteText3()
		}
		return "未运行", design.GraphiteText3()
	}
	text := runview.ListStatusText(run)
	switch {
	case run.Status == exec.StatusRunning:
		return text, t.Accent
	case run.Status == exec.StatusExited && run.Code == 0:
		return "成功 · " + runview.ElapsedText(run.Elapsed()), t.Success
	case run.Status == exec.StatusExited:
		return "失败 · " + runview.ElapsedText(run.Elapsed()), t.Danger
	case run.Status == exec.StatusStopped:
		return "已停止", t.Warning
	case run.Status == exec.StatusFailed:
		return "启动失败", t.Danger
	default:
		return text, design.GraphiteText3()
	}
}

// suggestionCard 构建建议区：每条建议一个「添加」按钮把它导入为任务；
// 标题行右侧显示条数，整行随指针高亮，说明文字在窄侧栏里自然换行。
// 探测失败（文件损坏等）时显示一行说明，不影响任务列表。
func suggestionCard(c *ui.Context, h Host, projectID string, s *taskstate.State) {
	t := c.Theme()
	widget.Card(ui.Column(c).Gap(6).Padding(10), t).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "建议（探测到）").FontSize(12).FontWeight(600).SingleLine()
			ui.Spacer(c)
			ui.Text(c, suggestionCountText(s.Sugg)).FontSize(11).TextColor(t.TextMuted).SingleLine()
		})
		if s.SuggErr != "" {
			ui.Text(c, s.SuggErr).FontSize(11).TextColor(t.Warning)
			return
		}
		detail := "从项目配置生成，点右侧「添加」即可成为任务"
		if len(s.Sugg) > suggestVisibleRows {
			detail += "，列表可滚动"
		}
		ui.Text(c, detail).FontSize(11).TextColor(t.TextMuted)
		ui.Scroll(c).Height(suggestHeight).Gap(1).Children(func() {
			for _, sg := range s.Sugg {
				// 整行作为一个可悬停的目标：指针停在命令文字上时也给出反馈，
				// 让人看出这行和右侧「添加」是同一个操作，而不是两段无关内容。
				row := ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(design.SpaceXXS, design.SpaceSM).
					Radius(design.RadiusMD)
				if row.Hovered() {
					row.Background(t.SurfaceHover)
				}
				row.Children(func() {
					ui.Text(c, sg.Command).Font("monospace").FontSize(12).TextColor(t.TextMuted).
						Grow(1).SingleLine()
					if h.TaskButton(c, Button{
						Icon: plusIcon, Text: "添加", Label: "导入 " + sg.Name, Meaning: "把这条命令加为任务",
					}).Clicked() {
						h.TaskController().ImportSuggestion(projectID, sg)
					}
				})
			}
		})
	})
}

// suggestionCountText 返回标题行右侧的条数。滚动提示并入下面的说明文字，
// 否则窄侧栏里「共 N 条，可滚动查看」会被挤成两行断字。
//
// 参数：
//   - sugg：探测到的建议列表。
//
// 返回：条数文案。
func suggestionCountText(sugg []text.Suggestion) string {
	return fmt.Sprintf("%d 条", len(sugg))
}
