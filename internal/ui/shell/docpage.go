// 文件：docpage.go
// 功能：文档页的列表、详情、工具行与文档项。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/platform/docs"
	"cc.banmao.portal/portal/internal/storage"
	"cc.banmao.portal/portal/internal/ui/shell/doc"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// 文档页的固定参数。
const (
	docMarkerWidth      = 20  // 列表项标记的固定宽度，便于有序项对齐
	docQuoteBar         = 2   // 引用的左侧竖线宽度
	defaultDocPaneWidth = 280 // 文件列表默认宽度，可拖拽调整
)

// 编辑模式的本地别名，避免页面代码到处写 doc.ModeXxx。
const (
	docModeEdit    = doc.ModeEdit    // 编辑
	docModePreview = doc.ModePreview // 预览
)

// docPage 构建文档页：左侧文件列表，右侧工具行与编辑/预览。
// 与 Git 页、任务页一样自管滚动，外层不再套 Scroll。
func (a *App) docPage(c *ui.Context, p *domain.Project) {
	a.docCtl.EnsureLoaded(p.ID)
	s := a.docCtl.StateOf(p.ID)
	if s.Missing {
		docNotice(c, "该目录不存在", "目录可能已被移动或删除，可在概览页移除这个项目")
		return
	}
	a.docShortcuts(c, p.ID, s)
	ui.Split(c, &a.layoutCtl.Doc,
		func() { a.docListPane(c, p, s) },
		func() { a.docDetailPane(c, p, s) },
	).Fill()
}

// docNotice 构建整页提示（目录不存在等）。
func docNotice(c *ui.Context, title, hint string) {
	t := c.Theme()
	ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
		ui.Text(c, title).FontSize(16).Bold()
		ui.Text(c, hint).FontSize(12).TextColor(t.TextMuted)
	})
}

// docListPane 构建左侧面板：过滤框、按目录分组的文件列表与底部说明。
func (a *App) docListPane(c *ui.Context, p *domain.Project, s *doc.State) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Padding(4, 10).Children(func() {
		ui.TextInput(c, &s.Filter).Placeholder("搜索文档…").Label("搜索文档")
		if s.ListErr != "" {
			ui.Text(c, s.ListErr).FontSize(12).TextColor(t.Warning)
			return
		}
		items := docItems(s.Docs, s.Filter)
		if len(items) == 0 {
			ui.Text(c, docEmptyHint(s)).FontSize(12).TextColor(t.TextMuted).Padding(10)
			return
		}
		s.ListRow = docItemIndex(items, s.Selected)
		s.List.Selected = &s.ListRow
		s.List.Header = func(i int) bool { return items[i].title != "" }
		s.List.Key = func(i int) any {
			if items[i].title != "" {
				return "title:" + items[i].title
			}
			return items[i].doc.Rel
		}
		s.List.Label = func(i int) string {
			if items[i].title != "" {
				return items[i].title
			}
			return items[i].doc.Rel
		}

		var list *ui.Element
		widget.WithNeutralSelection(c, func() {
			list = ui.List(c, &s.List, len(items), func(i int) {
				if items[i].title != "" { // 分节标题行，随列表滚动并吸顶
					widget.GlassBar(ui.Text(c, items[i].title).FontSize(11).TextColor(t.TextMuted).
						Padding(4, 8).FillWidth(), t)
					return
				}
				a.docRow(c, items[i].doc)
			})
		})
		list.Grow(1).Label("文档列表")
		if list.Changed() && s.ListRow >= 0 && items[s.ListRow].title == "" {
			a.docCtl.Pick(p.ID, items[s.ListRow].doc.Rel)
		}
		// 应用选择器集中在设置页；此处只留文件统计。
		ui.Text(c, docListFooter(s)).FontSize(11).TextColor(t.TextMuted).SingleLine()
	})
}

// docRow 构建文件列表里的一行：文件名与「大小 · 修改时间」。
func (a *App) docRow(c *ui.Context, d docs.Doc) {
	t := c.Theme()
	ui.Column(c).Gap(2).Padding(6, 8).Children(func() {
		ui.Text(c, d.Name).SingleLine()
		ui.Text(c, docSizeText(d.Size)+" · "+relativeTime(d.ModTime)).
			FontSize(11).TextColor(t.TextMuted).SingleLine()
	})
}

// docDetailPane 构建右侧面板：工具行、冲突说明与内容区（编辑或预览）。
func (a *App) docDetailPane(c *ui.Context, p *domain.Project, s *doc.State) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(10).Padding(4, 10).Children(func() {
		if s.Selected == "" {
			// 一个文件都没有时不提示「点左侧」，改为说明如何出现文件。
			if len(s.Docs) == 0 {
				ui.Text(c, "项目里有 Markdown 文件后，选中即可阅读").FontSize(12).TextColor(t.TextMuted)
			} else {
				ui.Text(c, "点左侧选择文件，开始阅读").FontSize(12).TextColor(t.TextMuted)
			}
			return
		}
		a.docToolbar(c, p, s)
		if s.Conflict {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Padding(8).Radius(t.Radius).Border(1, t.Warning).Children(func() {
				ui.Text(c, "磁盘上的文件已被外部修改，暂未保存").
					FontSize(12).TextColor(t.Warning).Grow(1)
				if a.iconButton(c, buttonSpec{
					icon: saveIcon, text: "覆盖", meaning: "用当前编辑内容覆盖磁盘上的文件",
				}).Clicked() {
					a.docCtl.Overwrite(p.ID)
				}
			})
		}
		switch {
		case s.Loading:
			ui.Text(c, "读取中…").FontSize(12).TextColor(t.TextMuted)
		case s.OpenErr != "": // 工具行仍可用：可重新加载或在编辑器里打开
			ui.Text(c, s.OpenErr).TextColor(t.Danger)
		case s.Mode == docModeEdit:
			a.docEditor(c, p, s)
		default:
			a.docPreview(c, s)
		}
	})
}

// docToolbar 构建工具行：相对路径、保存状态、编辑/预览切换与两个动作。
func (a *App) docToolbar(c *ui.Context, p *domain.Project, s *doc.State) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, s.Selected).Font("monospace").SingleLine().Grow(1)
		ui.Text(c, docStatusText(s)).FontSize(12).TextColor(docStatusColor(t, s)).SingleLine().Shrink(0)
		ui.Segmented(c, &s.Mode, "编辑", "预览")
		if a.iconOnlyButton(c, refreshIcon, actDocReload, "重新加载", "重新读取磁盘上的文档").Clicked() {
			a.docCtl.AskReload(p.ID)
		}
		if a.iconOnlyButton(c, externalIcon, "", "在编辑器中打开", "用系统默认编辑器打开这份文档").Clicked() {
			a.openDocInEditor(p, s)
		}
	})
}

// docEditor 构建编辑区：等宽多行输入撑满内容区，停止输入或失焦后自动保存。
func (a *App) docEditor(c *ui.Context, p *domain.Project, s *doc.State) {
	area := ui.TextArea(c, &s.Draft).Font("monospace").Fill().Label("文档编辑区")
	a.docCtl.TrackDraft(c, p.ID, area)
}

// docItem 是文件列表里的一行：分节标题（title 非空）或一个文件。
type docItem struct {
	title string
	doc   docs.Doc
}

// docItems 把文件按目录分组为列表行；根目录一组标题为「根」。
// filter 非空时按相对路径子串过滤（大小写不敏感）。
func docItems(docs []docs.Doc, filter string) []docItem {
	needle := strings.ToLower(filter)
	var out []docItem
	lastDir := ""
	started := false
	for _, d := range docs {
		if needle != "" && !strings.Contains(strings.ToLower(d.Rel), needle) {
			continue
		}
		if !started || d.Dir != lastDir {
			title := d.Dir
			if title == "" {
				title = "根"
			}
			out = append(out, docItem{title: title})
			lastDir, started = d.Dir, true
		}
		out = append(out, docItem{doc: d})
	}
	return out
}

// docItemIndex 返回选中文件在列表中的行号；不在列表里（或被过滤掉）时返回 -1。
func docItemIndex(items []docItem, rel string) int {
	if rel == "" {
		return -1
	}
	for i, item := range items {
		if item.title == "" && item.doc.Rel == rel {
			return i
		}
	}
	return -1
}

// docEmptyHint 返回列表的空态文案。
func docEmptyHint(s *doc.State) string {
	if s.Filter != "" {
		return "没有匹配的文档"
	}
	return "这个项目里没有 Markdown 文件（.md / .markdown）"
}

// docListFooter 返回列表底部的说明：文件总数与被截断提示。
func docListFooter(s *doc.State) string {
	text := fmt.Sprintf("共 %d 个文件", len(s.Docs))
	if s.Truncated() {
		text += fmt.Sprintf("（已达上限 %d，仅显示前 %d 个）", docs.DocScanLimit, docs.DocScanLimit)
	}
	return text
}

// docStatusColor 返回保存状态文案的颜色。
func docStatusColor(t *ui.Theme, s *doc.State) ui.Color {
	switch {
	case s.SaveErr != "":
		return t.Danger
	case s.Conflict:
		return t.Warning
	case s.Dirty:
		return t.Warning
	default:
		return t.TextMuted
	}
}

// docStatusText 返回工具行的保存状态文案。
func docStatusText(s *doc.State) string {
	switch {
	case s.Loading:
		return "读取中…"
	case s.SaveErr != "":
		return s.SaveErr
	case s.Conflict:
		return "磁盘已被修改"
	case s.Dirty:
		return "未保存"
	default:
		return "已保存"
	}
}

// docPaneWidth 返回设置里保存的文档列表宽度，未设置时用默认值。
func docPaneWidth(s *storage.Store) float32 {
	if w := s.Settings().DocPaneWidth; w > 0 {
		return w
	}
	return defaultDocPaneWidth
}

// docSizeText 把字节数格式化为紧凑的容量文案。
func docSizeText(size int64) string {
	switch {
	case size < 1024:
		return fmt.Sprintf("%d B", size)
	case size < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(size)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(size)/(1024*1024))
	}
}

// openDocInEditor 在配置的编辑器里打开当前文档。
func (a *App) openDocInEditor(p *domain.Project, s *doc.State) {
	if s.Selected == "" {
		return
	}
	a.openIn(dock.KindEditor, filepath.Join(p.Path, filepath.FromSlash(s.Selected)))
}
