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

// Git 页的固定尺寸（DIP）。
const (
	defaultGitBranchWidth = 280 // 分支面板的默认宽度，可拖拽调整并记住
	detailHeight          = 280 // 提交详情面板高度
)

// gitPaneWidth 返回设置里保存的分支面板宽度，未设置时用默认值。
func gitPaneWidth(s *storage.Store) float32 {
	if w := s.Settings().GitBranchWidth; w > 0 {
		return w
	}
	return defaultGitBranchWidth
}

// gitPage 构建 Git 页：左侧分支面板与右侧内容之间的分隔条可拖拽调整宽度。
func (a *App) gitPage(c *ui.Context, p *storage.Project) {
	a.ensureGitLoaded(p.ID)
	s := a.gitStateOf(p.ID)

	if s.notRepo {
		gitNotice(c, "该目录不在 git 仓库中", "可以在终端里执行 git init 把它变成仓库")
		return
	}
	if s.empty {
		gitNotice(c, "仓库还没有提交", "做出第一次提交后，这里会显示日志与分支")
		return
	}

	ui.Split(c, &a.gitPaneW,
		func() { a.gitBranches(c, p.ID, s) },
		func() {
			ui.Column(c).Fill().Gap(10).Children(func() {
				search := a.gitToolbar(c, p.ID, s)
				a.gitShortcuts(c, p.ID, s, search)
				if s.err != "" {
					ui.Text(c, s.err).TextColor(c.Theme().Danger).FontSize(12)
				}
				a.gitLogTable(c, p.ID, s)
				a.gitDetail(c, s)
			})
		},
	).Fill()
}

// gitNotice 构建整页提示（非仓库、空仓库）。
func gitNotice(c *ui.Context, title, hint string) {
	t := c.Theme()
	ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
		ui.Text(c, title).FontSize(16).Bold()
		ui.Text(c, hint).FontSize(12).TextColor(t.TextMuted)
	})
}

// gitBranches 构建分支面板：可按名称过滤，本地与远程分节（分节标题可点击折叠），
// 点击分支即查看该分支的日志（只读查询）。
func (a *App) gitBranches(c *ui.Context, id string, s *gitState) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Text(c, "分支").FontSize(12).TextColor(t.TextMuted)
		if len(s.branches) == 0 {
			ui.Text(c, "没有分支").FontSize(12).TextColor(t.TextMuted)
			return
		}
		ui.TextInput(c, &s.branchFilter).Placeholder("过滤分支").Label("过滤分支")

		items := branchItemsFiltered(s.branches, s.branchFilter, s.collapsedSections)
		if len(items) == 0 {
			ui.Text(c, "没有匹配的分支").FontSize(12).TextColor(t.TextMuted)
			return
		}
		s.branchRow = branchItemIndex(items, s.branch)
		s.branchList.Selected = &s.branchRow
		s.branchList.Header = func(i int) bool { return items[i].title != "" }
		s.branchList.Key = func(i int) any {
			if items[i].title != "" {
				return "header:" + items[i].title
			}
			return items[i].branch.Name
		}
		s.branchList.Label = func(i int) string {
			if items[i].title != "" {
				return items[i].title
			}
			return items[i].branch.Name
		}

		var list *ui.Element
		widget.WithNeutralSelection(c, func() {
			list = ui.List(c, &s.branchList, len(items), func(i int) {
				if items[i].title != "" { // 分节标题行，点击折叠 / 展开，随列表滚动并吸顶
					gitSectionHeader(c, s, items[i].title)
					return
				}
				a.gitBranchRow(c, items[i].branch)
			})
		})
		list.Grow(1).Label("分支列表")
		if list.Changed() && s.branchRow >= 0 && items[s.branchRow].title == "" {
			a.showGitBranch(id, items[s.branchRow].branch.Name)
		}
	})
}

// gitSectionHeader 构建分支面板的分节标题行：点击切换折叠，三角指示状态；
// 行底色与列表背景一致，作为吸顶标题遮住滚动上来的分支行。
func gitSectionHeader(c *ui.Context, s *gitState, title string) {
	t := c.Theme()
	arrow := chevronDownIcon
	if s.collapsedSections[title] {
		arrow = arrowRightIcon
	}
	// ButtonBase 默认内容居中，这里显式左对齐（标题靠左，纵向保持居中）。
	item := ui.ButtonBase(c).FillWidth().Justify(ui.Start).AlignItems(ui.Center).
		Padding(4, 8).Label("折叠或展开" + title)
	widget.GlassBar(item, t)
	item.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, arrow).FontSize(design.FontMicro).TextColor(t.TextMuted).Shrink(0)
			ui.Text(c, title).FontSize(11).TextColor(t.TextMuted)
		})
	})
	if item.Clicked() {
		s.toggleSection(title)
	}
}

// gitBranchRow 构建分支列表里的一行：名字占满整行，第二行是上游状态与最后提交时间。
func (a *App) gitBranchRow(c *ui.Context, b platform.Branch) {
	t := c.Theme()
	ui.Column(c).Gap(2).Padding(6, 8).Children(func() {
		name := b.Name
		if b.Current {
			name = "● " + name
		}
		ui.Text(c, name).SingleLine()
		if meta := branchMeta(b); meta != "" {
			ui.Text(c, meta).FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
	})
}

// branchMeta 组合分支的第二行信息：上游状态与最后提交时间。
func branchMeta(b platform.Branch) string {
	parts := make([]string, 0, 2)
	if summary := branchSummary(b); summary != "" {
		parts = append(parts, summary)
	}
	if when := relativeTime(b.Date); when != "" {
		parts = append(parts, when)
	}
	return strings.Join(parts, " · ")
}

// gitToolbar 构建工具行：搜索框、当前查看的分支、加载指示与刷新。
// 返回搜索输入框元素，供搜索快捷键聚焦。
func (a *App) gitToolbar(c *ui.Context, id string, s *gitState) *ui.Element {
	t := c.Theme()
	var input *ui.Element
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		input = ui.TextInput(c, &s.query).
			Placeholder("搜索提交或作者").
			Label("搜索提交").Width(320)
		ui.Text(c, currentBranchLabel(s)).FontSize(12).TextColor(t.TextMuted).Grow(1)
		if s.loading || s.loadingMore {
			ui.Text(c, "读取中…").FontSize(12).TextColor(t.TextMuted)
		}
		if len(s.commits) >= gitMaxCommits {
			ui.Text(c, fmt.Sprintf("已加载 %d 条，达到上限", gitMaxCommits)).FontSize(12).TextColor(t.TextMuted)
		}
		if a.iconOnlyButton(c, refreshIcon, actGitRefresh, "刷新", "重新读取 Git 状态与提交").Clicked() {
			a.refreshGit(id)
		}
	})
	return input
}

// gitLogTable 构建提交表：短哈希、提交信息、作者与时间；滚到末尾时加载更早的提交。
func (a *App) gitLogTable(c *ui.Context, id string, s *gitState) {
	t := c.Theme()
	commits := s.visibleCommits()

	// 用上一帧的可见范围判断是否接近末尾，避免在构建中重复触发加载。
	if len(commits) > 0 && s.more && !s.loadingMore && !s.loading {
		if _, last := s.logList.Visible(); last >= len(commits)-3 {
			a.loadMoreGit(id)
		}
	}

	columns := []ui.TableColumn{
		{Title: "提交", Width: 80},
		{Title: "提交信息"},
		{Title: "作者", Width: 110},
		{Title: "时间", Width: 110, Align: ui.End},
	}
	s.logRow = commitRowIndex(commits, s.selected)
	s.logList.Selected = &s.logRow
	s.logList.Key = func(i int) any { return commits[i].Hash }
	s.logList.Label = func(i int) string { return commits[i].Subject }

	var table *ui.Element
	widget.WithNeutralSelection(c, func() {
		table = ui.Table(c, &s.logList, columns, len(commits), func(row, col int) {
			commit := commits[row]
			switch col {
			case 0:
				ui.Text(c, commit.Short).Font("monospace")
			case 1:
				ui.Text(c, commit.Subject).SingleLine()
			case 2:
				ui.Text(c, commit.Author).SingleLine()
			case 3:
				ui.Text(c, relativeTime(commit.Date)).TextColor(t.TextMuted)
			}
		})
	})
	table.Grow(1).Label("提交日志")
	table.Children(func() {
		if len(commits) == 0 {
			ui.Text(c, logEmptyHint(s)).TextColor(t.TextMuted).Padding(10)
		}
	})
	if table.Changed() && s.logRow >= 0 && s.logRow < len(commits) {
		a.selectGitCommit(id, commits[s.logRow].Hash)
	}
}

// gitDetail 构建提交详情面板。
func (a *App) gitDetail(c *ui.Context, s *gitState) {
	t := c.Theme()
	widget.Card(ui.Column(c).Height(detailHeight).Padding(12), t).Children(func() {
		switch {
		case s.selected == "":
			ui.Text(c, "选择一条提交查看详情").TextColor(t.TextMuted)
			return
		case s.detailErr != "":
			ui.Text(c, s.detailErr).TextColor(t.Danger)
			return
		}
		detail, ok := s.details[s.selected]
		if !ok {
			ui.Text(c, "读取提交详情…").TextColor(t.TextMuted)
			return
		}
		ui.Scroll(c).Grow(1).Gap(8).Children(func() { a.gitDetailBody(c, detail) })
	})
}

// gitDetailBody 渲染详情内容：元信息、正文、变更文件表与汇总。
func (a *App) gitDetailBody(c *ui.Context, d platform.CommitDetail) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, d.Short).Font("monospace").Bold()
		if a.iconButton(c, buttonSpec{
			icon: copyIcon, text: "复制哈希", meaning: "复制这条提交的完整哈希",
		}).Clicked() {
			c.WriteClipboard(d.Hash)
			a.notifySuccess("已复制提交哈希：" + d.Short)
		}
		ui.Text(c, d.Author).FontSize(12).TextColor(t.TextMuted)
		ui.Text(c, absoluteTime(d.Date)).FontSize(12).TextColor(t.TextMuted)
		for _, ref := range d.Refs {
			ui.Text(c, ref).FontSize(11).Padding(2, 6).Radius(4).Background(t.Surface)
		}
	})
	ui.Text(c, d.Subject).FontSize(15).Bold()
	if d.Body != "" {
		ui.Text(c, d.Body).Font("monospace").FontSize(12).TextColor(t.TextMuted)
	}
	ui.Text(c, filesSummary(d.Files)).FontSize(12).TextColor(t.TextMuted)
	if len(d.Files) == 0 {
		ui.Text(c, "没有变更文件（合并提交按第一父提交展示）").FontSize(12).TextColor(t.TextMuted)
		return
	}
	ui.Column(c).Gap(2).Children(func() {
		for _, f := range d.Files {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, f.Status).Font("monospace").Width(16)
				ui.Text(c, f.Path).Grow(1).SingleLine()
				ui.Text(c, fileStatText(f)).Font("monospace").FontSize(12).TextColor(t.TextMuted)
			})
		}
	})
}

// branchItem 是分支面板中的一行：分节标题（title 非空）或一个分支。
type branchItem struct {
	title  string
	branch platform.Branch
}

// branchItems 生成分支面板的行：本地与远程各自带一个分节标题。
func branchItems(branches []platform.Branch) []branchItem {
	return branchItemsFiltered(branches, "", nil)
}

// branchItemsFiltered 生成分支面板的行：先按过滤词筛选分支（名称子串，大小写不敏感），
// 再按本地 / 远程分节排布；折叠的分节只保留标题行（点击标题可再展开）。
func branchItemsFiltered(branches []platform.Branch, filter string, collapsed map[string]bool) []branchItem {
	rows := branchRows(filterBranches(branches, filter))
	locals := 0
	for _, b := range rows {
		if b.Local {
			locals++
		}
	}
	var items []branchItem
	if locals > 0 {
		items = append(items, branchItem{title: "本地"})
		if !collapsed["本地"] {
			for _, b := range rows[:locals] {
				items = append(items, branchItem{branch: b})
			}
		}
	}
	if len(rows) > locals {
		items = append(items, branchItem{title: "远程"})
		if !collapsed["远程"] {
			for _, b := range rows[locals:] {
				items = append(items, branchItem{branch: b})
			}
		}
	}
	return items
}

// filterBranches 按名称子串过滤分支（大小写不敏感）；过滤词为空时原样返回。
func filterBranches(branches []platform.Branch, filter string) []platform.Branch {
	needle := strings.ToLower(strings.TrimSpace(filter))
	if needle == "" {
		return branches
	}
	var out []platform.Branch
	for _, b := range branches {
		if strings.Contains(strings.ToLower(b.Name), needle) {
			out = append(out, b)
		}
	}
	return out
}

// branchRows 排布分支面板的展示顺序：本地在前、远程在后，各自保持 git 的时间倒序。
func branchRows(branches []platform.Branch) []platform.Branch {
	rows := make([]platform.Branch, 0, len(branches))
	for _, b := range branches {
		if b.Local {
			rows = append(rows, b)
		}
	}
	for _, b := range branches {
		if !b.Local {
			rows = append(rows, b)
		}
	}
	return rows
}

// branchItemIndex 返回正在查看的分支在面板中的行号；空名字表示跟随当前 HEAD。
func branchItemIndex(items []branchItem, branch string) int {
	for i, item := range items {
		if item.title != "" {
			continue
		}
		if branch == "" && item.branch.Current {
			return i
		}
		if branch != "" && item.branch.Name == branch {
			return i
		}
	}
	return -1
}

// commitRowIndex 返回选中提交在列表中的行号；不在列表里（或被过滤掉）时返回 -1。
func commitRowIndex(commits []platform.Commit, hash string) int {
	if hash == "" {
		return -1
	}
	for i, commit := range commits {
		if commit.Hash == hash {
			return i
		}
	}
	return -1
}

// currentBranchLabel 返回工具行显示的分支文案。
func currentBranchLabel(s *gitState) string {
	if s.branch != "" {
		return "分支：" + s.branch
	}
	for _, b := range s.branches {
		if b.Current {
			return "分支：" + b.Name
		}
	}
	return "分支：HEAD"
}

// logEmptyHint 返回提交表的空态文案。
func logEmptyHint(s *gitState) string {
	switch {
	case s.loading:
		return "正在读取…"
	case s.err != "":
		return "读取失败，可点击刷新重试"
	case s.query != "":
		return "没有匹配的提交（只过滤已加载的提交）"
	default:
		return "没有提交"
	}
}

// filesSummary 汇总变更文件数量与增删行数。
func filesSummary(files []platform.FileChange) string {
	adds, dels, binary := 0, 0, 0
	for _, f := range files {
		adds += f.Adds
		dels += f.Dels
		if f.Binary {
			binary++
		}
	}
	summary := fmt.Sprintf("共 %d 个文件 +%d −%d", len(files), adds, dels)
	if binary > 0 {
		summary += fmt.Sprintf("（其中 %d 个二进制）", binary)
	}
	return summary
}

// fileStatText 返回单个文件的行数文案。
func fileStatText(f platform.FileChange) string {
	if f.Binary {
		return "二进制"
	}
	return fmt.Sprintf("+%d −%d", f.Adds, f.Dels)
}

// relativeTime 把时间显示为相对当前的中文描述；零值返回空串。
func relativeTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	switch d := time.Since(t); {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d 小时前", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%d 天前", int(d.Hours()/24))
	default:
		return t.Format("2006-01-02")
	}
}

// absoluteTime 返回详情面板使用的绝对时间。
func absoluteTime(t time.Time) string {
	if t.IsZero() {
		return "时间未知"
	}
	return t.Format("2006-01-02 15:04:05")
}
