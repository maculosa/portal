// 文件：page.go
// 功能：Git 页的展示层结构：左侧分支面板，右侧搜索工具行、提交表与详情。
//       只读取传入的状态，不持有会话状态、不读写存储；宿主能力通过 Host 接口注入。
// 作者：Portal
// 日期：2026-11-15

package git

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/gitx"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/gitstate"
	"cc.banmao.portal/portal/internal/ui/icon"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// Git 页的固定尺寸（DIP）。
const detailHeight = 280 // 提交详情面板高度

// 分节标题的折叠指示图标。
var (
	chevronDownIcon = icon.Must("chevron-down") // 展开态（可折叠）
	arrowRightIcon  = icon.Must("arrow-right")  // 折叠态
)

// Host 是 Git 页视图依赖的宿主能力，由应用外壳（*App）实现。
type Host interface {
	// GitController 返回 Git 页的状态控制器。
	GitController() *gitstate.Controller
	// GitPaneWidth 返回分支面板宽度的可写指针，拖拽结果由外壳持久化。
	GitPaneWidth() *float32
	// GitShortcuts 注册 Git 页快捷键；search 为搜索框元素（尚未构建时为空）。
	GitShortcuts(c *ui.Context, projectID string, s *gitstate.State, search *ui.Element)
	// GitRefreshButton 构建工具行上的「刷新」按钮。
	GitRefreshButton(c *ui.Context) *ui.Element
	// GitCopyHashButton 构建详情里的「复制哈希」按钮。
	GitCopyHashButton(c *ui.Context) *ui.Element
	// NotifySuccess 以成功样式提示一条消息。
	NotifySuccess(msg string)
	// GitRelativeTime 把时间格式化为相对时间文案。
	GitRelativeTime(t time.Time) string
	// GitAbsoluteTime 把时间格式化为绝对时间文案。
	GitAbsoluteTime(t time.Time) string
}

// Page 构建 Git 页：左侧分支面板与右侧内容之间的分隔条可拖拽调整宽度。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现；
//   - p：当前项目。
func Page(c *ui.Context, h Host, p *domain.Project) {
	ctl := h.GitController()
	ctl.EnsureLoaded(p.ID)
	s := ctl.StateOf(p.ID)

	if s.NotRepo {
		Notice(c, "该目录不在 git 仓库中", "可以在终端里执行 git init 把它变成仓库")
		return
	}
	if s.Empty {
		Notice(c, "仓库还没有提交", "做出第一次提交后，这里会显示日志与分支")
		return
	}

	ui.Split(c, h.GitPaneWidth(),
		func() { branches(c, h, p.ID, s) },
		func() {
			ui.Column(c).Fill().Gap(10).Children(func() {
				search := toolbar(c, h, p.ID, s)
				h.GitShortcuts(c, p.ID, s, search)
				if s.Err != "" {
					ui.Text(c, s.Err).TextColor(c.Theme().Danger).FontSize(12)
				}
				logTable(c, h, p.ID, s)
				detail(c, h, s)
			})
		},
	).Fill()
}

// Notice 构建整页提示（非仓库、空仓库）。
//
// 参数：
//   - c：绘制上下文；
//   - title：标题；
//   - hint：补充说明。
func Notice(c *ui.Context, title, hint string) {
	t := c.Theme()
	ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
		ui.Text(c, title).FontSize(16).Bold()
		ui.Text(c, hint).FontSize(12).TextColor(t.TextMuted)
	})
}

// branches 构建分支面板：可按名称过滤，本地与远程分节（分节标题可点击折叠），
// 点击分支即查看该分支的日志（只读查询）。
func branches(c *ui.Context, h Host, id string, s *gitstate.State) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Text(c, "分支").FontSize(12).TextColor(t.TextMuted)
		if len(s.Branches) == 0 {
			ui.Text(c, "没有分支").FontSize(12).TextColor(t.TextMuted)
			return
		}
		ui.TextInput(c, &s.BranchFilter).Placeholder("过滤分支").Label("过滤分支")

		items := gitstate.BranchItemsFiltered(s.Branches, s.BranchFilter, s.CollapsedSections)
		if len(items) == 0 {
			ui.Text(c, "没有匹配的分支").FontSize(12).TextColor(t.TextMuted)
			return
		}
		s.BranchRow = gitstate.BranchItemIndex(items, s.Branch)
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
					sectionHeader(c, s, items[i].Title)
					return
				}
				branchRow(c, h, items[i].Branch)
			})
		})
		list.Grow(1).Label("分支列表")
		if list.Changed() && s.BranchRow >= 0 && items[s.BranchRow].Title == "" {
			h.GitController().ShowBranch(id, items[s.BranchRow].Branch.Name)
		}
	})
}

// sectionHeader 构建分支面板的分节标题行：点击切换折叠，三角指示状态；
// 行底色与列表背景一致，作为吸顶标题遮住滚动上来的分支行。
func sectionHeader(c *ui.Context, s *gitstate.State, title string) {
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

// branchRow 构建分支列表里的一行：名字占满整行，第二行是上游状态与最后提交时间。
func branchRow(c *ui.Context, h Host, b gitx.Branch) {
	t := c.Theme()
	ui.Column(c).Gap(2).Padding(6, 8).Children(func() {
		name := b.Name
		if b.Current {
			name = "● " + name
		}
		ui.Text(c, name).SingleLine()
		if meta := branchMeta(b, h.GitRelativeTime(b.Date)); meta != "" {
			ui.Text(c, meta).FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
	})
}

// branchMeta 组合分支的第二行信息：上游状态与最后提交时间。
//
// 参数：
//   - b：分支；
//   - when：已格式化的最后提交时间，空则不占位。
//
// 返回：用「 · 」连接的一行文案。
func branchMeta(b gitx.Branch, when string) string {
	parts := make([]string, 0, 2)
	if summary := branchSummary(b); summary != "" {
		parts = append(parts, summary)
	}
	if when != "" {
		parts = append(parts, when)
	}
	return strings.Join(parts, " · ")
}

// toolbar 构建工具行：搜索框、当前查看的分支、加载指示与刷新。
// 返回搜索输入框元素，供搜索快捷键聚焦。
func toolbar(c *ui.Context, h Host, id string, s *gitstate.State) *ui.Element {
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
		if len(s.Commits) >= gitstate.MaxCommits {
			ui.Text(c, fmt.Sprintf("已加载 %d 条，达到上限", gitstate.MaxCommits)).FontSize(12).TextColor(t.TextMuted)
		}
		if h.GitRefreshButton(c).Clicked() {
			h.GitController().Refresh(id)
		}
	})
	return input
}

// logTable 构建提交表：短哈希、提交信息、作者与时间；滚到末尾时加载更早的提交。
func logTable(c *ui.Context, h Host, id string, s *gitstate.State) {
	t := c.Theme()
	commits := s.VisibleCommits()

	// 用上一帧的可见范围判断是否接近末尾，避免在构建中重复触发加载。
	if len(commits) > 0 && s.More && !s.LoadingMore && !s.Loading {
		if _, last := s.LogList.Visible(); last >= len(commits)-3 {
			h.GitController().LoadMore(id)
		}
	}

	columns := []ui.TableColumn{
		{Title: "提交", Width: 80},
		{Title: "提交信息"},
		{Title: "作者", Width: 110},
		{Title: "时间", Width: 110, Align: ui.End},
	}
	s.LogRow = gitstate.CommitRowIndex(commits, s.Selected)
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
				ui.Text(c, h.GitRelativeTime(commit.Date)).TextColor(t.TextMuted)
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
		h.GitController().SelectCommit(id, commits[s.LogRow].Hash)
	}
}

// detail 构建提交详情面板。
func detail(c *ui.Context, h Host, s *gitstate.State) {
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
		d, ok := s.Details[s.Selected]
		if !ok {
			ui.Text(c, "读取提交详情…").TextColor(t.TextMuted)
			return
		}
		ui.Scroll(c).Grow(1).Gap(8).Children(func() { detailBody(c, h, d) })
	})
}

// detailBody 渲染详情内容：元信息、正文、变更文件表与汇总。
func detailBody(c *ui.Context, h Host, d gitx.CommitDetail) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, d.Short).Font("monospace").Bold()
		if h.GitCopyHashButton(c).Clicked() {
			c.WriteClipboard(d.Hash)
			h.NotifySuccess("已复制提交哈希：" + d.Short)
		}
		ui.Text(c, d.Author).FontSize(12).TextColor(t.TextMuted)
		ui.Text(c, h.GitAbsoluteTime(d.Date)).FontSize(12).TextColor(t.TextMuted)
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
