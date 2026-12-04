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
	GitShortcuts(c *ui.Context, projectID string, s *gitstate.State, search ui.Element)
	// GitRefreshButton 构建工具行上的「刷新」按钮。
	GitRefreshButton(c *ui.Context) ui.Element
	// GitCopyHashButton 构建详情里的「复制哈希」按钮。
	GitCopyHashButton(c *ui.Context) ui.Element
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

	ui.Row(c).Grow(1).MinHeight(0).Gap(design.ColumnGap).Padding(design.ContentPadTop, design.ContentPadX,
		design.ContentPadBot, design.ContentPadX).Children(func() {
		branchesPane(c, h, p.ID, s)
		commitsPane(c, h, p.ID, s)
		detailPane(c, h, s)
	})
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

// branchesPane 构建左侧分支面板：标题与计数、过滤框、本地 / 远程分节列表与底部提示。
func branchesPane(c *ui.Context, h Host, id string, s *gitstate.State) {
	t := c.Theme()
	width := float32(205)
	if w := h.GitPaneWidth(); w != nil && *w > 0 {
		width = *w
	}
	panel := ui.Column(c).Width(width).Shrink(0).FillHeight()
	widget.Panel(panel, t).Children(func() {
		ui.Column(c).Fill().MinHeight(0).Clip().Children(func() {
			local := 0
			for _, b := range s.Branches {
				if b.Local {
					local++
				}
			}
			widget.PanelHead(c, "分支", fmt.Sprintf("%d 个本地分支", local), func() {
				if h.GitRefreshButton(c).Clicked() {
					h.GitController().Refresh(id)
				}
			})
			if len(s.Branches) == 0 {
				ui.Text(c, "没有分支").FontSize(design.FontSmall).TextColor(design.GraphiteText3()).
					Padding(design.SpaceSM, design.SpaceMD)
				return
			}
			ui.Row(c).FillWidth().Shrink(0).Padding(0, design.SpaceMD, design.SpaceSM, design.SpaceMD).
				Children(func() {
					box := widget.SearchBox(c, &s.BranchFilter, "搜索分支", "")
					box.Children(func() {
						ui.Icon(c, icon.Must("search")).FontSize(design.FontSmall).
							TextColor(design.GraphiteText3()).Shrink(0)
						ui.TextInputBase(c, &s.BranchFilter).Placeholder("搜索分支").
							Label("过滤分支").Grow(1).FontSize(design.FontSmall).
							Border(0, ui.Transparent).Background(ui.Transparent)
					})
				})
			items := gitstate.BranchItemsFiltered(s.Branches, s.BranchFilter, s.CollapsedSections)
			if len(items) == 0 {
				ui.Text(c, "没有匹配的分支").FontSize(design.FontSmall).
					TextColor(design.GraphiteText3()).Padding(design.SpaceSM, design.SpaceMD)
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
			var list ui.Element
			widget.WithNeutralSelection(c, func() {
				list = ui.List(c, &s.BranchList, len(items), func(i int) {
					if items[i].Title != "" {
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
			widget.PanelFoot(c, "点击分支切换提交历史", nil)
		})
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
	row := ui.Row(c).FillWidth().Height(design.RowDefault).Padding(0, design.SpaceSM).
		AlignItems(ui.Center).Gap(design.SpaceXS)
	row.Tooltip(branchMeta(b, h.GitRelativeTime(b.Date)))
	row.Children(func() {
		ui.Icon(c, icon.Must("branch")).FontSize(design.FontSmall).
			TextColor(design.GraphiteText3()).Shrink(0)
		nameColor := design.GraphiteText2()
		if b.Current {
			nameColor = t.Text
		}
		ui.Text(c, b.Name).FontSize(design.FontCaption).FontWeight(500).
			TextColor(nameColor).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		if delta := branchDelta(b); delta != "" {
			ui.Text(c, delta).Font("monospace").FontSize(design.FontMicro).
				TextColor(design.GraphiteText3()).Shrink(0)
		}
	})
}

// branchDelta 返回分支相对上游的领先 / 落后标记（如「↑2 ↓1」），无差异时为空。
func branchDelta(b gitx.Branch) string {
	parts := make([]string, 0, 2)
	if b.Ahead > 0 {
		parts = append(parts, fmt.Sprintf("↑%d", b.Ahead))
	}
	if b.Behind > 0 {
		parts = append(parts, fmt.Sprintf("↓%d", b.Behind))
	}
	return strings.Join(parts, " ")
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

// commitsPane 构建中间的提交面板：标题与当前分支、搜索框、提交表与底部加载说明。
func commitsPane(c *ui.Context, h Host, id string, s *gitstate.State) {
	t := c.Theme()
	panel := ui.Column(c).Grow(1).MinWidth(0).FillHeight()
	widget.Panel(panel, t).Children(func() {
		ui.Column(c).Fill().MinHeight(0).Clip().Children(func() {
			widget.PanelHead(c, "提交历史", currentBranchLabel(s), func() {
				if s.Loading || s.LoadingMore {
					ui.Text(c, "读取中…").FontSize(design.FontMicro).
						TextColor(design.GraphiteText3()).Shrink(0)
				}
				if h.GitRefreshButton(c).Clicked() {
					h.GitController().Refresh(id)
				}
			})
			ui.Row(c).FillWidth().Shrink(0).Padding(0, design.SpaceMD, design.SpaceSM, design.SpaceMD).
				Children(func() {
					box := widget.SearchBox(c, &s.Query, "搜索提交信息或哈希", "")
					var search ui.Element
					box.Children(func() {
						ui.Icon(c, icon.Must("search")).FontSize(design.FontSmall).
							TextColor(design.GraphiteText3()).Shrink(0)
						search = ui.TextInputBase(c, &s.Query).Placeholder("搜索提交信息或哈希").
							Label("搜索提交").Grow(1).FontSize(design.FontSmall).
							Border(0, ui.Transparent).Background(ui.Transparent)
					})
					h.GitShortcuts(c, id, s, search)
				})
			if s.Err != "" {
				ui.Text(c, s.Err).TextColor(t.Danger).FontSize(design.FontSmall).
					Padding(0, design.SpaceMD, design.SpaceSM, design.SpaceMD)
			}
			logTable(c, h, id, s)
			widget.PanelFoot(c, commitFootText(s), nil)
		})
	})
}

// commitFootText 返回提交面板底部的加载说明。
//
// 参数：
//   - s：Git 页状态。
//
// 返回：可直接展示的一行说明。
func commitFootText(s *gitstate.State) string {
	switch {
	case s.LoadingMore:
		return "正在加载更早的提交…"
	case len(s.Commits) >= gitstate.MaxCommits:
		return fmt.Sprintf("已加载最近 %d 条 · 达到上限", gitstate.MaxCommits)
	default:
		return "已加载最近 " + fmt.Sprintf("%d", len(s.Commits)) + " 条 · 滚动加载更多"
	}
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
		{Title: "提交", Width: 72},
		{Title: "提交信息"},
		{Title: "作者", Width: 90},
		{Title: "时间", Width: 84, Align: ui.End},
	}
	s.LogRow = gitstate.CommitRowIndex(commits, s.Selected)
	s.LogList.Selected = &s.LogRow
	s.LogList.Key = func(i int) any { return commits[i].Hash }
	s.LogList.Label = func(i int) string { return commits[i].Subject }

	var table ui.Element
	widget.WithNeutralSelection(c, func() {
		table = ui.Table(c, &s.LogList, columns, len(commits), func(row, col int) {
			commit := commits[row]
			switch col {
			case 0:
				ui.Text(c, commit.Short).Font("monospace").FontSize(design.FontMicro).
					TextColor(t.Accent).SingleLine()
			case 1:
				ui.Text(c, commit.Subject).FontSize(design.FontCaption).SingleLine().Ellipsis("…")
			case 2:
				ui.Text(c, commit.Author).FontSize(design.FontMicro).
					TextColor(design.GraphiteText3()).SingleLine().Ellipsis("…")
			case 3:
				ui.Text(c, h.GitRelativeTime(commit.Date)).FontSize(design.FontMicro).
					TextColor(design.GraphiteText3()).SingleLine()
			}
		})
	})
	table.Grow(1).MinHeight(0).Label("提交日志")
	table.Children(func() {
		if len(commits) == 0 {
			ui.Text(c, logEmptyHint(s)).TextColor(t.TextMuted).Padding(10)
		}
	})
	if table.Changed() && s.LogRow >= 0 && s.LogRow < len(commits) {
		h.GitController().SelectCommit(id, commits[s.LogRow].Hash)
	}
}

// detailPane 构建右侧提交详情面板：标题、元信息、变更文件、差异预览与复制入口。
func detailPane(c *ui.Context, h Host, s *gitstate.State) {
	t := c.Theme()
	panel := ui.Column(c).Width(design.GitDetailWidth).Shrink(0).FillHeight()
	widget.Panel(panel, t).Children(func() {
		ui.Column(c).Fill().MinHeight(0).Clip().Children(func() {
			switch {
			case s.Selected == "":
				widget.PanelHead(c, "提交详情", "", nil)
				ui.Column(c).Grow(1).Center().Children(func() {
					ui.Text(c, "选择一条提交查看详情").FontSize(design.FontSmall).
						TextColor(design.GraphiteText3())
				})
				return
			case s.DetailErr != "":
				widget.PanelHead(c, "提交详情", "读取失败", nil)
				ui.Text(c, s.DetailErr).TextColor(t.Danger).FontSize(design.FontSmall).
					Padding(design.SpaceMD, design.PanelPadX)
				return
			}
			d, ok := s.Details[s.Selected]
			if !ok {
				widget.PanelHead(c, "提交详情", "读取中…", nil)
				return
			}
			widget.PanelHead(c, d.Subject, d.Short+" · "+d.Author, func() {
				if h.GitCopyHashButton(c).Clicked() {
					c.WriteClipboard(d.Hash)
					h.NotifySuccess("已复制提交哈希：" + d.Short)
				}
			})
			ui.Scroll(c).Grow(1).MinHeight(0).Padding(0, design.PanelPadX, design.PanelPadY,
				design.PanelPadX).Gap(design.CardGap).Children(func() {
				detailBody(c, h, d)
			})
		})
	})
}

// detailBody 渲染详情内容：元信息、提交说明、变更文件与差异预览。
func detailBody(c *ui.Context, h Host, d gitx.CommitDetail) {
	t := c.Theme()
	ui.Column(c).Gap(design.SpaceXS).Children(func() {
		ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
			ui.Text(c, d.Short).Font("monospace").FontSize(design.FontMicro).
				TextColor(t.Accent).SingleLine()
			for _, ref := range d.Refs {
				ui.Text(c, ref).FontSize(design.FontMicro).Padding(1, design.SpaceXS).
					Radius(design.RadiusSM).Background(design.GraphiteRaised()).
					TextColor(design.GraphiteText2())
			}
			ui.Spacer(c)
			ui.Text(c, h.GitAbsoluteTime(d.Date)).FontSize(design.FontMicro).
				TextColor(design.GraphiteText3()).SingleLine()
		})
		ui.Text(c, filesSummary(d.Files)).FontSize(design.FontMicro).
			TextColor(design.GraphiteText3()).SingleLine()
	})

	ui.Column(c).Gap(design.SpaceXS).Children(func() {
		ui.Text(c, "变更文件").FontSize(design.FontSmall).FontWeight(600).TextColor(t.Text)
		if len(d.Files) == 0 {
			ui.Text(c, "没有变更文件（合并提交按第一父提交展示）").FontSize(design.FontMicro).
				TextColor(design.GraphiteText3())
			return
		}
		for _, f := range d.Files {
			ui.Row(c).FillWidth().Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
				ui.Text(c, f.Status).Font("monospace").FontSize(design.FontMicro).
					TextColor(fileStatusColor(c, f.Status)).Width(12)
				ui.Text(c, f.Path).FontSize(design.FontMicro).TextColor(design.GraphiteText2()).
					Grow(1).SingleLine().Ellipsis("…")
				ui.Text(c, fileStatText(f)).Font("monospace").FontSize(design.FontMicro).
					TextColor(design.GraphiteText3()).Shrink(0)
			})
		}
	})

	ui.Column(c).Gap(design.SpaceXS).Children(func() {
		ui.Text(c, "差异预览").FontSize(design.FontSmall).FontWeight(600).TextColor(t.Text)
		box := ui.Column(c).FillWidth().Radius(design.RadiusMD).Clip().
			Background(design.GraphiteInset()).Border(1, t.Border).Padding(design.SpaceSM)
		box.Children(func() {
			if len(d.Files) == 0 {
				ui.Text(c, "没有可预览的差异").FontSize(design.FontMicro).
					TextColor(design.GraphiteText3())
				return
			}
			for _, f := range d.Files {
				ui.Text(c, fmt.Sprintf("%s %s  %s", f.Status, f.Path, fileStatText(f))).
					Font("monospace").FontSize(design.FontMicro).
					TextColor(design.GraphiteText2()).SingleLine().Ellipsis("…")
			}
		})
	})

	if strings.TrimSpace(d.Body) != "" {
		ui.Column(c).Gap(design.SpaceXS).Children(func() {
			ui.Text(c, "提交说明").FontSize(design.FontSmall).FontWeight(600).TextColor(t.Text)
			ui.Text(c, d.Body).FontSize(design.FontMicro).TextColor(design.GraphiteText2())
		})
	}
}

// fileStatusColor 返回变更类型字母的颜色：新增成功色、删除危险色、修改信息色。
func fileStatusColor(c *ui.Context, status string) ui.Color {
	switch status {
	case "A":
		return design.GraphiteSuccess()
	case "D":
		return design.GraphiteDanger()
	default:
		return c.Theme().Accent
	}
}
