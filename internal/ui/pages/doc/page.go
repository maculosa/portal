// 文件：page.go
// 功能：文档页的展示层结构：左侧文件列表、右侧工具行与编辑 / 预览区域。
//       这里只描述「长什么样」并读取传入的状态，不持有会话状态、不读写存储；
//       宿主能力（按钮、快捷键、外部编辑器、面板宽度）通过 Host 接口注入。
// 作者：Portal
// 日期：2026-11-15

package doc

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/docs"
	"cc.banmao.portal/portal/internal/ui/docstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// 文档页的固定参数。
const (
	markerWidth = 20 // 列表项标记的固定宽度，便于有序项对齐
	quoteBar    = 2  // 引用的左侧竖线宽度
)

// Host 是文档页视图依赖的宿主能力，由应用外壳（*App）实现。
type Host interface {
	// DocController 返回文档页的状态控制器，负责扫描、打开与保存。
	DocController() *docstate.Controller
	// DocPaneWidth 返回文件列表宽度的可写指针，拖拽结果由外壳持久化。
	DocPaneWidth() *float32
	// DocShortcuts 注册文档页快捷键（编辑 / 预览切换、重新加载）。
	DocShortcuts(c *ui.Context, projectID string, s *docstate.State)
	// DocOverwriteButton 构建冲突提示里的「覆盖」按钮。
	DocOverwriteButton(c *ui.Context) *ui.Element
	// DocReloadButton 构建工具行上的「重新加载」纯图标按钮。
	DocReloadButton(c *ui.Context) *ui.Element
	// DocEditorButton 构建工具行上的「在编辑器中打开」纯图标按钮。
	DocEditorButton(c *ui.Context) *ui.Element
	// DocOpenInEditor 用系统默认编辑器打开指定文档。
	DocOpenInEditor(p *domain.Project, rel string)
	// DocRelativeTime 把修改时间格式化为相对时间文案。
	DocRelativeTime(t time.Time) string
}

// Page 构建文档页：左侧文件列表，右侧工具行与编辑 / 预览。
// 与 Git 页、任务页一样自管滚动，外层不再套 Scroll。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力实现；
//   - p：当前项目。
func Page(c *ui.Context, h Host, p *domain.Project) {
	ctl := h.DocController()
	ctl.EnsureLoaded(p.ID)
	s := ctl.StateOf(p.ID)
	if s.Missing {
		notice(c, "该目录不存在", "目录可能已被移动或删除，可在概览页移除这个项目")
		return
	}
	h.DocShortcuts(c, p.ID, s)
	ui.Split(c, h.DocPaneWidth(),
		func() { listPane(c, h, p, s) },
		func() { detailPane(c, h, p, s) },
	).Fill()
}

// notice 构建整页提示（目录不存在等）。
//
// 参数：
//   - c：绘制上下文；
//   - title：标题；
//   - hint：补充说明。
func notice(c *ui.Context, title, hint string) {
	t := c.Theme()
	ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
		ui.Text(c, title).FontSize(16).Bold()
		ui.Text(c, hint).FontSize(12).TextColor(t.TextMuted)
	})
}

// listPane 构建左侧面板：过滤框、按目录分组的文件列表与底部说明。
func listPane(c *ui.Context, h Host, p *domain.Project, s *docstate.State) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Padding(4, 10).Children(func() {
		ui.TextInput(c, &s.Filter).Placeholder("搜索文档…").Label("搜索文档")
		if s.ListErr != "" {
			ui.Text(c, s.ListErr).FontSize(12).TextColor(t.Warning)
			return
		}
		items := listItems(s.Docs, s.Filter)
		if len(items) == 0 {
			ui.Text(c, emptyHint(s)).FontSize(12).TextColor(t.TextMuted).Padding(10)
			return
		}
		s.ListRow = itemIndex(items, s.Selected)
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
				row(c, h, items[i].doc)
			})
		})
		list.Grow(1).Label("文档列表")
		if list.Changed() && s.ListRow >= 0 && items[s.ListRow].title == "" {
			h.DocController().Pick(p.ID, items[s.ListRow].doc.Rel)
		}
		// 应用选择器集中在设置页；此处只留文件统计。
		ui.Text(c, listFooter(s)).FontSize(11).TextColor(t.TextMuted).SingleLine()
	})
}

// row 构建文件列表里的一行：文件名与「大小 · 修改时间」。
func row(c *ui.Context, h Host, d docs.Doc) {
	t := c.Theme()
	ui.Column(c).Gap(2).Padding(6, 8).Children(func() {
		ui.Text(c, d.Name).SingleLine()
		ui.Text(c, sizeText(d.Size)+" · "+h.DocRelativeTime(d.ModTime)).
			FontSize(11).TextColor(t.TextMuted).SingleLine()
	})
}

// detailPane 构建右侧面板：工具行、冲突说明与内容区（编辑或预览）。
func detailPane(c *ui.Context, h Host, p *domain.Project, s *docstate.State) {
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
		toolbar(c, h, p, s)
		if s.Conflict {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Padding(8).Radius(t.Radius).Border(1, t.Warning).Children(func() {
				ui.Text(c, "磁盘上的文件已被外部修改，暂未保存").
					FontSize(12).TextColor(t.Warning).Grow(1)
				if h.DocOverwriteButton(c).Clicked() {
					h.DocController().Overwrite(p.ID)
				}
			})
		}
		switch {
		case s.Loading:
			ui.Text(c, "读取中…").FontSize(12).TextColor(t.TextMuted)
		case s.OpenErr != "": // 工具行仍可用：可重新加载或在编辑器里打开
			ui.Text(c, s.OpenErr).TextColor(t.Danger)
		case s.Mode == docstate.ModeEdit:
			editor(c, h, p, s)
		default:
			preview(c, s)
		}
	})
}

// toolbar 构建工具行：相对路径、保存状态、编辑/预览切换与两个动作。
func toolbar(c *ui.Context, h Host, p *domain.Project, s *docstate.State) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, s.Selected).Font("monospace").SingleLine().Grow(1)
		ui.Text(c, statusText(s)).FontSize(12).TextColor(statusColor(t, s)).SingleLine().Shrink(0)
		ui.Segmented(c, &s.Mode, "编辑", "预览")
		if h.DocReloadButton(c).Clicked() {
			h.DocController().AskReload(p.ID)
		}
		if h.DocEditorButton(c).Clicked() {
			h.DocOpenInEditor(p, s.Selected)
		}
	})
}

// editor 构建编辑区：等宽多行输入撑满内容区，停止输入或失焦后自动保存。
func editor(c *ui.Context, h Host, p *domain.Project, s *docstate.State) {
	area := ui.TextArea(c, &s.Draft).Font("monospace").Fill().Label("文档编辑区")
	h.DocController().TrackDraft(c, p.ID, area)
}

// item 是文件列表里的一行：分节标题（title 非空）或一个文件。
type item struct {
	title string
	doc   docs.Doc
}

// listItems 把文件按目录分组为列表行；根目录一组标题为「根」。
// filter 非空时按相对路径子串过滤（大小写不敏感）。
//
// 参数：
//   - list：扫描到的文件；
//   - filter：过滤词。
//
// 返回：带分节标题的列表行。
func listItems(list []docs.Doc, filter string) []item {
	needle := strings.ToLower(filter)
	var out []item
	lastDir := ""
	started := false
	for _, d := range list {
		if needle != "" && !strings.Contains(strings.ToLower(d.Rel), needle) {
			continue
		}
		if !started || d.Dir != lastDir {
			title := d.Dir
			if title == "" {
				title = "根"
			}
			out = append(out, item{title: title})
			lastDir, started = d.Dir, true
		}
		out = append(out, item{doc: d})
	}
	return out
}

// itemIndex 返回选中文件在列表中的行号；不在列表里（或被过滤掉）时返回 -1。
//
// 参数：
//   - items：列表行；
//   - rel：选中文件的相对路径。
//
// 返回：行号；未选中时返回 -1。
func itemIndex(items []item, rel string) int {
	if rel == "" {
		return -1
	}
	for i, it := range items {
		if it.title == "" && it.doc.Rel == rel {
			return i
		}
	}
	return -1
}

// emptyHint 返回列表的空态文案。
func emptyHint(s *docstate.State) string {
	if s.Filter != "" {
		return "没有匹配的文档"
	}
	return "这个项目里没有 Markdown 文件（.md / .markdown）"
}

// listFooter 返回列表底部的说明：文件总数与被截断提示。
func listFooter(s *docstate.State) string {
	text := fmt.Sprintf("共 %d 个文件", len(s.Docs))
	if s.Truncated() {
		text += fmt.Sprintf("（已达上限 %d，仅显示前 %d 个）", docs.DocScanLimit, docs.DocScanLimit)
	}
	return text
}

// statusColor 返回保存状态文案的颜色。
func statusColor(t *ui.Theme, s *docstate.State) ui.Color {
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

// statusText 返回工具行的保存状态文案。
func statusText(s *docstate.State) string {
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

// sizeText 把字节数格式化为紧凑的容量文案。
func sizeText(size int64) string {
	switch {
	case size < 1024:
		return fmt.Sprintf("%d B", size)
	case size < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(size)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(size)/(1024*1024))
	}
}
