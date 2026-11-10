// 文件：taskhistory.go
// 功能：任务运行历史列表、筛选与行文案。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/shell/exec"
	taskpkg "cc.banmao.portal/portal/internal/ui/shell/tasks"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// taskHistoryPane 渲染运行历史：正在查看某条记录时显示它的输出，否则显示记录列表。
// 记录被清理（如任务删除）后自动退回列表。
func (a *App) taskHistoryPane(c *ui.Context, p *domain.Project, task domain.Task, s *taskpkg.State) {
	if s.HistRunID != "" {
		if rec, ok := a.store.RunByID(p.ID, task.ID, s.HistRunID); ok {
			a.taskHistoryRun(c, rec, s)
			return
		}
		s.HistRunID = ""
	}
	a.taskHistoryList(c, p, task, s)
}

// taskHistoryList 构建历史列表：按开始时间倒序，可过滤命令与输出，
// 点选一条即查看它的输出；也提供清空该任务全部历史的入口。
func (a *App) taskHistoryList(c *ui.Context, p *domain.Project, task domain.Task, s *taskpkg.State) {
	t := c.Theme()
	all := a.store.TaskRuns(p.ID, task.ID)
	records := filterRunRecords(all, s.HistQuery)
	widget.Card(ui.Column(c).Grow(1).Gap(6).Padding(10), t).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "运行历史").FontSize(12).FontWeight(600)
			ui.Spacer(c)
			ui.Text(c, historyCountText(len(all), len(records), s.HistQuery)).
				FontSize(11).TextColor(t.TextMuted)
		})
		if len(all) == 0 {
			ui.Text(c, "还没有运行记录，运行一次就会保留在这里").FontSize(12).TextColor(t.TextMuted)
			return
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			input := ui.TextInput(c, &s.HistQuery).Placeholder("按命令或输出过滤").
				Label("过滤历史").Grow(1)
			if input.Changed() {
				s.HistRow = -1 // 结果集变了，旧的选中行不再有意义
			}
			if a.iconButton(c, buttonSpec{
				icon: eraserIcon, text: "清空全部", meaning: "清空这个任务的全部运行记录",
			}).Clicked() {
				a.taskCtl.AskClearHistory(p.ID, task.ID, task.Name, len(all))
			}
		})
		if len(records) == 0 {
			ui.Text(c, "没有匹配的运行记录").FontSize(12).TextColor(t.TextMuted)
			return
		}
		if s.HistRow >= len(records) {
			s.HistRow = -1 // 记录被清理后回到未选中，等待用户重新点选
		}
		s.HistList.Selected = &s.HistRow
		s.HistList.Key = func(i int) any { return records[i].ID }
		s.HistList.Label = func(i int) string { return historyRowText(records[i]) }
		var list *ui.Element
		widget.WithNeutralSelection(c, func() {
			list = ui.List(c, &s.HistList, len(records), func(i int) {
				a.taskHistoryRow(c, records[i])
			})
		})
		list.Grow(1).Label("运行历史列表")
		if list.Changed() && s.HistRow >= 0 && s.HistRow < len(records) {
			s.HistRunID = records[s.HistRow].ID
		}
	})
}

// taskHistoryRow 构建历史列表的一行：状态标记、开始时间与结果，第二行是命令与行数。
func (a *App) taskHistoryRow(c *ui.Context, rec domain.RunRecord) {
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
func (a *App) taskHistoryRun(c *ui.Context, rec domain.RunRecord, s *taskpkg.State) {
	t := c.Theme()
	widget.Card(ui.Column(c).Grow(1).Gap(6).Padding(10), t).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: arrowLeftIcon, text: "返回历史", meaning: "回到运行记录列表",
			}).Clicked() {
				s.HistRunID = ""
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
				a.taskCtl.AskDeleteRun(rec.ProjectID, rec.TaskID, rec.ID)
			}
		})
		if rec.Dropped > 0 {
			ui.Textf(c, "输出过长，已省略更早 %d 行", rec.Dropped).FontSize(11).TextColor(t.Warning)
		}
		if len(rec.Lines) == 0 {
			ui.Text(c, "这条记录没有输出").FontSize(12).TextColor(t.TextMuted)
			return
		}
		ui.List(c, &s.HistOut, len(rec.Lines), func(i int) {
			ui.Text(c, rec.Lines[i]).Font("monospace").FontSize(12).SingleLine().Padding(1, 6)
		}).Grow(1).Label("历史输出")
	})
}

// copyHistoryOutput 把一条历史记录的输出复制到剪贴板；没有输出时提示。
func (a *App) copyHistoryOutput(c *ui.Context, rec domain.RunRecord) {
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
func filterRunRecords(records []domain.RunRecord, query string) []domain.RunRecord {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return records
	}
	out := make([]domain.RunRecord, 0, len(records))
	for _, rec := range records {
		if runMatchesQuery(rec, q) {
			out = append(out, rec)
		}
	}
	return out
}

// runMatchesQuery 报告一条历史记录是否命中关键词；query 需已转为小写。
func runMatchesQuery(rec domain.RunRecord, query string) bool {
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
func historyMarker(t *ui.Theme, rec domain.RunRecord) (string, ui.Color) {
	switch {
	case rec.Status == domain.RunStatusStopped:
		return "■", t.Warning
	case rec.Code == 0:
		return "✓", t.Success
	default:
		return "✗", t.Danger
	}
}

// historyOutcomeText 返回历史记录的结束文案：退出码（或已停止）加耗时。
func historyOutcomeText(rec domain.RunRecord) string {
	text := fmt.Sprintf("退出 %d", rec.Code)
	if rec.Status == domain.RunStatusStopped {
		text = "已停止"
	}
	return text + " · " + elapsedText(exec.ElapsedOf(rec.StartedAt, rec.EndedAt))
}

// attemptText 返回重试序号的显示文案；首次运行返回空串（不额外占位）。
func attemptText(rec domain.RunRecord) string {
	if rec.Attempt <= 1 {
		return ""
	}
	return fmt.Sprintf("第 %d 次尝试", rec.Attempt)
}

// historyRowText 返回历史列表行的无障碍标签（时间与结果）。
func historyRowText(rec domain.RunRecord) string {
	return rec.StartedAt.Local().Format("01-02 15:04:05") + " " + historyOutcomeText(rec)
}
