// 文件：gitpage.go
// 功能：Git 页的分支面板、提交日志与详情。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/gitx"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/shell/git"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// Git 页的固定尺寸（DIP）。
const (
	defaultGitBranchWidth = 280 // 分支面板的默认宽度，可拖拽调整并记住
	detailHeight          = 280 // 提交详情面板高度

	gitPageSize   = git.PageSize   // 每次加载的提交条数
	gitMaxCommits = git.MaxCommits // 单个项目最多保留的提交数
)

// gitPaneWidth 返回设置里保存的分支面板宽度，未设置时用默认值。
func gitPaneWidth(s *storage.Store) float32 {
	if w := s.Settings().GitBranchWidth; w > 0 {
		return w
	}
	return defaultGitBranchWidth
}

// gitPage 构建 Git 页：左侧分支面板与右侧内容之间的分隔条可拖拽调整宽度。
func (a *App) gitPage(c *ui.Context, p *domain.Project) {
	a.gitCtl.EnsureLoaded(p.ID)
	s := a.gitCtl.StateOf(p.ID)

	if s.NotRepo {
		gitNotice(c, "该目录不在 git 仓库中", "可以在终端里执行 git init 把它变成仓库")
		return
	}
	if s.Empty {
		gitNotice(c, "仓库还没有提交", "做出第一次提交后，这里会显示日志与分支")
		return
	}

	ui.Split(c, &a.layoutCtl.GitBranch,
		func() { a.gitBranches(c, p.ID, s) },
		func() {
			ui.Column(c).Fill().Gap(10).Children(func() {
				search := a.gitToolbar(c, p.ID, s)
				a.gitShortcuts(c, p.ID, s, search)
				if s.Err != "" {
					ui.Text(c, s.Err).TextColor(c.Theme().Danger).FontSize(12)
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
func (a *App) gitBranches(c *ui.Context, id string, s *git.State) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Text(c, "分支").FontSize(12).TextColor(t.TextMuted)
		if len(s.Branches) == 0 {
			ui.Text(c, "没有分支").FontSize(12).TextColor(t.TextMuted)
			return
		}
		ui.TextInput(c, &s.BranchFilter).Placeholder("过滤分支").Label("过滤分支")

		items := git.BranchItemsFiltered(s.Branches, s.BranchFilter, s.CollapsedSections)
		if len(items) == 0 {
			ui.Text(c, "没有匹配的分支").FontSize(12).TextColor(t.TextMuted)
			return
		}
		s.BranchRow = git.BranchItemIndex(items, s.Branch)
		s.BranchList.Selected = &s.BranchRow
		s.BranchList.Header = func(i int) bool { return items[i].Title != "" }
		s.BranchList.Key = func(i int) any {
			if items[i].Title != "" {
				return "header:" + items[i].Title
			}
			return items[i].Branch.Name
		}
		s.BranchList.Label = func(i int) string {
			if items[i].Title != "" {
				return items[i].Title
			}
			return items[i].Branch.Name
		}

		var list *ui.Element
		widget.WithNeutralSelection(c, func() {
			list = ui.List(c, &s.BranchList, len(items), func(i int) {
				if items[i].Title != "" { // 分节标题行，点击折叠 / 展开，随列表滚动并吸顶
					gitSectionHeader(c, s, items[i].Title)
					return
				}
				a.gitBranchRow(c, items[i].Branch)
			})
		})
		list.Grow(1).Label("分支列表")
		if list.Changed() && s.BranchRow >= 0 && items[s.BranchRow].Title == "" {
			a.gitCtl.ShowBranch(id, items[s.BranchRow].Branch.Name)
		}
	})
}

// gitSectionHeader 构建分支面板的分节标题行：点击切换折叠，三角指示状态；
// 行底色与列表背景一致，作为吸顶标题遮住滚动上来的分支行。
func gitSectionHeader(c *ui.Context, s *git.State, title string) {
	t := c.Theme()
	arrow := chevronDownIcon
	if s.CollapsedSections[title] {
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
		s.ToggleSection(title)
	}
}

// gitBranchRow 构建分支列表里的一行：名字占满整行，第二行是上游状态与最后提交时间。
func (a *App) gitBranchRow(c *ui.Context, b gitx.Branch) {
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
func branchMeta(b gitx.Branch) string {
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
func (a *App) gitToolbar(c *ui.Context, id string, s *git.State) *ui.Element {
	t := c.Theme()
	var input *ui.Element
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		input = ui.TextInput(c, &s.Query).
			Placeholder("搜索提交或作者").
			Label("搜索提交").Width(320)
		ui.Text(c, currentBranchLabel(s)).FontSize(12).TextColor(t.TextMuted).Grow(1)
		if s.Loading || s.LoadingMore {
			ui.Text(c, "读取中…").FontSize(12).TextColor(t.TextMuted)
		}
		if len(s.Commits) >= gitMaxCommits {
			ui.Text(c, fmt.Sprintf("已加载 %d 条，达到上限", gitMaxCommits)).FontSize(12).TextColor(t.TextMuted)
		}
		if a.iconOnlyButton(c, refreshIcon, actGitRefresh, "刷新", "重新读取 Git 状态与提交").Clicked() {
			a.gitCtl.Refresh(id)
		}
	})
	return input
}

// gitLogTable 构建提交表：短哈希、提交信息、作者与时间；滚到末尾时加载更早的提交。
func (a *App) gitLogTable(c *ui.Context, id string, s *git.State) {
	t := c.Theme()
	commits := s.VisibleCommits()

	// 用上一帧的可见范围判断是否接近末尾，避免在构建中重复触发加载。
	if len(commits) > 0 && s.More && !s.LoadingMore && !s.Loading {
		if _, last := s.LogList.Visible(); last >= len(commits)-3 {
			a.gitCtl.LoadMore(id)
		}
	}

	columns := []ui.TableColumn{
		{Title: "提交", Width: 80},
		{Title: "提交信息"},
		{Title: "作者", Width: 110},
		{Title: "时间", Width: 110, Align: ui.End},
	}
	s.LogRow = git.CommitRowIndex(commits, s.Selected)
	s.LogList.Selected = &s.LogRow
	s.LogList.Key = func(i int) any { return commits[i].Hash }
	s.LogList.Label = func(i int) string { return commits[i].Subject }

	var table *ui.Element
	widget.WithNeutralSelection(c, func() {
		table = ui.Table(c, &s.LogList, columns, len(commits), func(row, col int) {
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
	if table.Changed() && s.LogRow >= 0 && s.LogRow < len(commits) {
		a.gitCtl.SelectCommit(id, commits[s.LogRow].Hash)
	}
}

// gitDetail 构建提交详情面板。
func (a *App) gitDetail(c *ui.Context, s *git.State) {
	t := c.Theme()
	widget.Card(ui.Column(c).Height(detailHeight).Padding(12), t).Children(func() {
		switch {
		case s.Selected == "":
			ui.Text(c, "选择一条提交查看详情").TextColor(t.TextMuted)
			return
		case s.DetailErr != "":
			ui.Text(c, s.DetailErr).TextColor(t.Danger)
			return
		}
		detail, ok := s.Details[s.Selected]
		if !ok {
			ui.Text(c, "读取提交详情…").TextColor(t.TextMuted)
			return
		}
		ui.Scroll(c).Grow(1).Gap(8).Children(func() { a.gitDetailBody(c, detail) })
	})
}

// gitDetailBody 渲染详情内容：元信息、正文、变更文件表与汇总。
func (a *App) gitDetailBody(c *ui.Context, d gitx.CommitDetail) {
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
