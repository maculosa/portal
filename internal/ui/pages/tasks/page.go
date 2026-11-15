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
	arrowUpIcon     = icon.Must("arrow-up")
	arrowDownIcon   = icon.Must("arrow-down")
	arrowLeftIcon   = icon.Must("arrow-left")
	arrowRightIcon  = icon.Must("arrow-right")
	chevronDownIcon = icon.Must("chevron-down")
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
	TaskButton(c *ui.Context, b Button) *ui.Element
	// TaskIconButton 构建纯图标按钮，用于紧凑的页内工具栏。
	TaskIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) *ui.Element
	// TaskPrimaryIconButton 构建主色纯图标按钮（工具栏里唯一的主操作）。
	TaskPrimaryIconButton(c *ui.Context, ic *ui.SVG, action, label, meaning string) *ui.Element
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
	ui.Split(c, h.TaskPaneWidth(),
		func() { listPane(c, h, p, s) },
		func() { detailPane(c, h, p, s) },
	).Fill()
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

// listPane 构建左侧面板：任务列表、新建入口与建议区。
func listPane(c *ui.Context, h Host, p *domain.Project, s *taskstate.State) {
	t := c.Theme()
	ctl := h.TaskController()
	ui.Column(c).Fill().Gap(8).Padding(4, 10).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "任务").FontSize(12).TextColor(t.TextMuted)
			ui.Spacer(c)
			switch {
			case s.BatchRunning:
				ui.Text(c, batchProgressText(p, s)).FontSize(11).TextColor(t.TextMuted).SingleLine()
				if h.TaskIconButton(c, stopIcon, "", "停止批量", "停止批量运行").Clicked() {
					ctl.StopBatch(p.ID)
				}
			case s.BatchMode:
				if h.TaskIconButton(c, squareCheckIcon, "", "全选", "全选任务").Clicked() {
					if s.BatchSel == nil {
						s.BatchSel = map[string]bool{}
					}
					for _, task := range p.Tasks {
						s.BatchSel[task.ID] = true
					}
				}
				if h.TaskIconButton(c, closeIcon, "", "全不选", "取消全部勾选").Clicked() {
					s.BatchSel = map[string]bool{}
				}
			default:
				if h.TaskIconButton(c, listChecksIcon, "", "批量", "进入批量运行模式").Clicked() {
					s.BatchMode = true
					s.BatchSel = map[string]bool{}
				}
			}
		})
		if s.BatchMode && !s.BatchRunning {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				label := fmt.Sprintf("运行选中（%d）", s.BatchSelectedCount())
				if h.TaskPrimaryIconButton(c, playIcon, "", label, label).
					Disabled(s.BatchSelectedCount() == 0).Clicked() {
					ctl.StartBatch(p.ID)
				}
				if h.TaskIconButton(c, closeIcon, "", "取消", "退出批量模式").Clicked() {
					s.BatchMode = false
					s.BatchSel = map[string]bool{}
				}
				ui.Text(c, "点任务行勾选，按列表顺序依次运行").FontSize(11).TextColor(t.TextMuted).
					Grow(1).SingleLine()
			})
		}
		taskList(c, h, p, s)
		if !s.BatchMode && len(p.Tasks) > 1 {
			if task, ok := domain.ByID(p, s.Selected); ok {
				hasPrev, hasNext := domain.Neighbors(p.Tasks, task.ID)
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if h.TaskIconButton(c, arrowUpIcon, "", "上移", "在本组内上移一位").
						Disabled(!hasPrev).Clicked() {
						ctl.Move(p.ID, task.ID, -1)
					}
					if h.TaskIconButton(c, arrowDownIcon, "", "下移", "在本组内下移一位").
						Disabled(!hasNext).Clicked() {
						ctl.Move(p.ID, task.ID, 1)
					}
					ui.Text(c, "调整组内顺序").FontSize(11).TextColor(t.TextMuted).SingleLine()
				})
			}
		}
		ui.Row(c).Children(func() {
			if h.TaskButton(c, Button{
				Icon: plusIcon, Action: taskstate.ActionNew, Text: "新建任务", Meaning: "新建一个任务",
			}).Clicked() {
				ctl.BeginCreate(p.ID)
			}
		})
		if len(s.Sugg) > 0 || s.SuggErr != "" {
			suggestionCard(c, h, p.ID, s)
		}
	})
}

// taskList 构建任务列表：按分组分段显示（标题行可折叠），任务行是状态标记 + 任务名，
// 点选查看，双击即运行。
func taskList(c *ui.Context, h Host, p *domain.Project, s *taskstate.State) {
	t := c.Theme()
	entries := domain.GroupEntries(p.Tasks, s.Collapsed)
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

	var list *ui.Element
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
			taskRow(c, task, s.Runs[task.ID], s)
		})
	})
	list.Grow(1).Label("任务列表")
	list.Children(func() {
		if len(p.Tasks) == 0 {
			ui.Text(c, "还没有任务，点「新建任务」添加").FontSize(12).TextColor(t.TextMuted).Padding(10)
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

// taskGroupHeader 构建任务列表的分组标题行：折叠箭头、分组名与任务数，
// 点击切换折叠状态（状态只存在内存里，不写入 portal.json）。
func taskGroupHeader(c *ui.Context, s *taskstate.State, entry domain.Entry) {
	t := c.Theme()
	arrow := chevronDownIcon
	if s.Collapsed[entry.Group] {
		arrow = arrowRightIcon
	}
	item := ui.ButtonBase(c).FillWidth().Justify(ui.Start).AlignItems(ui.Center).
		Padding(4, 8).Label("折叠或展开" + entry.Title)
	widget.GlassBar(item, t)
	item.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, arrow).FontSize(design.FontMicro).TextColor(t.TextMuted).Shrink(0)
			ui.Text(c, entry.Title).FontSize(11).TextColor(t.TextMuted).Grow(1)
			ui.Text(c, fmt.Sprintf("%d", entry.Count)).FontSize(11).TextColor(t.TextMuted)
		})
	})
	if item.Clicked() {
		s.ToggleGroup(entry.Group)
	}
}

// taskRow 构建任务列表里的一行：状态标记与任务名，第二行是状态说明。
// 勾选模式下左侧标记换成复选框字形，点行切换是否加入批量队列。
//
// 参数：
//   - c：绘制上下文；
//   - task：任务定义；
//   - run：该任务的运行状态（未运行过时为 nil）；
//   - s：任务页状态。
func taskRow(c *ui.Context, task domain.Task, run *exec.Run, s *taskstate.State) {
	t := c.Theme()
	marker, color := runview.StatusMarker(t, run)
	if s.BatchMode {
		marker, color = "☐", t.TextMuted
		if s.BatchSel[task.ID] {
			marker, color = "☑", t.Accent
		}
	}
	ui.Column(c).Gap(2).Padding(6, 8).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, marker).FontSize(12).TextColor(color).Width(14)
			ui.Text(c, task.Name).SingleLine().Grow(1)
		})
		meta := runview.ListStatusText(run)
		if sched := domain.ScheduleSummary(task); sched != "" {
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
func suggestionCard(c *ui.Context, h Host, projectID string, s *taskstate.State) {
	t := c.Theme()
	widget.Card(ui.Column(c).Gap(8).Padding(12), t).Children(func() {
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
		ui.Scroll(c).Height(suggestHeight).Gap(2).Children(func() {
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
