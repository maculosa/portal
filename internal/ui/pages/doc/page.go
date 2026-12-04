// 文件：page.go
// 功能：文档页的展示层结构：左侧文件列表、右侧工具行与编辑 / 预览区域。
//       这里只描述「长什么样」并读取传入的状态，不持有会话状态、不读写存储；
//       宿主能力（按钮、快捷键、外部编辑器、面板宽度）通过 Host 接口注入。
// 作者：Portal
// 日期：2026-11-15

package doc

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/icon"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/docs"
	"cc.banmao.portal/portal/internal/ui/design"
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
	DocOverwriteButton(c *ui.Context) ui.Element
	// DocReloadButton 构建工具行上的「重新加载」纯图标按钮。
	DocReloadButton(c *ui.Context) ui.Element
	// DocEditorButton 构建工具行上的「在编辑器中打开」纯图标按钮。
	DocEditorButton(c *ui.Context) ui.Element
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
	ui.Row(c).Grow(1).MinHeight(0).Gap(design.ColumnGap).
		Padding(design.ContentPadTop, design.ContentPadX, design.ContentPadBot, design.ContentPadX).
		Children(func() {
			treePane(c, h, p, s)
			codePane(c, h, p, s)
			previewPane(c, h, p, s)
		})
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

// treePane 构建左侧文件面板：标题与文件计数、搜索框、按目录分组的列表与底部说明。
func treePane(c *ui.Context, h Host, p *domain.Project, s *docstate.State) {
	t := c.Theme()
	width := float32(205)
	if w := h.DocPaneWidth(); w != nil && *w > 0 {
		width = *w
	}
	panel := ui.Column(c).Width(width).Shrink(0).FillHeight()
	widget.Panel(panel, t).Children(func() {
		ui.Column(c).Fill().MinHeight(0).Clip().Children(func() {
			widget.PanelHead(c, "文档", fmt.Sprintf("%d 个 Markdown 文件", len(s.Docs)), func() {
				if h.DocReloadButton(c).Clicked() {
					h.DocController().AskReload(p.ID)
				}
			})
			ui.Row(c).FillWidth().Shrink(0).Padding(0, design.SpaceMD, design.SpaceSM, design.SpaceMD).
				Children(func() {
					box := widget.SearchBox(c, &s.Filter, "搜索正文", "⌘F")
					box.Children(func() {
						ui.Icon(c, icon.Must("search")).FontSize(design.FontSmall).
							TextColor(design.GraphiteText3()).Shrink(0)
						ui.TextInputBase(c, &s.Filter).Placeholder("搜索正文").Label("搜索文档").
							Grow(1).FontSize(design.FontSmall).Border(0, ui.Transparent).
							Background(ui.Transparent)
						ui.Text(c, "⌘F").FontSize(design.FontMicro).
							TextColor(design.GraphiteDisabled()).Shrink(0)
					})
				})
			if s.ListErr != "" {
				ui.Text(c, s.ListErr).FontSize(design.FontSmall).TextColor(t.Warning).
					Padding(design.SpaceSM, design.SpaceMD)
				return
			}
			items := listItems(s.Docs, s.Filter)
			if len(items) == 0 {
				ui.Text(c, emptyHint(s)).FontSize(design.FontSmall).TextColor(design.GraphiteText3()).
					Padding(design.SpaceSM, design.SpaceMD)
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
			var list ui.Element
			widget.WithNeutralSelection(c, func() {
				list = ui.List(c, &s.List, len(items), func(i int) {
					if items[i].title != "" {
						widget.GlassBar(ui.Text(c, items[i].title).FontSize(design.FontMicro).
							TextColor(design.GraphiteText3()).Padding(design.SpaceXXS, design.SpaceSM).
							FillWidth(), t)
						return
					}
					row(c, h, items[i].doc)
				})
			})
			list.Grow(1).MinHeight(0).Label("文档列表")
			if list.Changed() && s.ListRow >= 0 && items[s.ListRow].title == "" {
				h.DocController().Pick(p.ID, items[s.ListRow].doc.Rel)
			}
			widget.PanelFoot(c, listFooter(s)+" · 仅索引 Markdown", nil)
		})
	})
}

// row 构建文件列表里的一行：文件名与「大小 · 修改时间」。
func row(c *ui.Context, h Host, d docs.Doc) {
	ui.Column(c).Gap(2).Padding(design.SpaceXXS, design.SpaceSM).Children(func() {
		ui.Row(c).Gap(design.SpaceXXS).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon.Must("file-text")).FontSize(design.FontSmall).
				TextColor(design.GraphiteText3()).Shrink(0)
			ui.Text(c, d.Name).FontSize(design.FontCaption).TextColor(design.GraphiteText2()).
				SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		})
		ui.Text(c, sizeText(d.Size)+" · "+h.DocRelativeTime(d.ModTime)).
			FontSize(design.FontMicro).TextColor(design.GraphiteText3()).SingleLine()
	})
}

// codePane 构建中间的源码面板：路径栏、保存状态、行号代码与底部文件信息。
func codePane(c *ui.Context, h Host, p *domain.Project, s *docstate.State) {
	t := c.Theme()
	panel := ui.Column(c).Grow(1).MinWidth(300).FillHeight()
	widget.Panel(panel, t).Children(func() {
		ui.Column(c).Fill().MinHeight(0).Clip().Children(func() {
			ui.Row(c).FillWidth().Shrink(0).Height(40).Padding(0, design.PanelPadX).
				BorderWidth(0, 0, 1, 0).BorderColor(t.Border).AlignItems(ui.Center).
				Gap(design.SpaceSM).Children(func() {
				path := s.Selected
				if path == "" {
					path = "未选择文件"
				} else if dir := filepath.Dir(path); dir != "." {
					path = strings.ReplaceAll(dir, "/", " / ") + " / " + filepath.Base(path)
				}
				ui.Text(c, path).Font("monospace").FontSize(design.FontMicro).
					TextColor(design.GraphiteText2()).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
				if s.Selected != "" {
					ui.Text(c, "Markdown").FontSize(design.FontMicro).
						TextColor(design.GraphiteText3()).Shrink(0)
					ui.Text(c, statusText(s)).FontSize(design.FontMicro).
						TextColor(statusColor(t, s)).Shrink(0)
					if h.DocEditorButton(c).Clicked() {
						h.DocOpenInEditor(p, s.Selected)
					}
					label, next := "编辑", docstate.ModeEdit
					if s.Mode == docstate.ModeEdit {
						label, next = "预览", docstate.ModePreview
					}
					if ui.Button(c, label).Label(label).FontSize(design.FontSmall).
						Padding(design.SpaceXXS, design.SpaceSM).Radius(design.RadiusSM).
						MinWidth(46).Height(24).Shrink(0).Clicked() {
						s.Mode = next
					}
				}
			})
			switch {
			case s.Selected == "":
				ui.Column(c).Grow(1).Center().Children(func() {
					ui.Icon(c, icon.Must("file-text")).FontSize(26).
						TextColor(design.GraphiteDisabled())
					if len(s.Docs) == 0 {
						ui.Text(c, "这个项目里没有 Markdown 文件").FontSize(design.FontSmall).
							TextColor(design.GraphiteText3())
					} else {
						ui.Text(c, "点左侧选择文件，开始阅读").FontSize(design.FontSmall).
							TextColor(design.GraphiteText3())
					}
				})
			case s.Conflict:
				ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Shrink(0).
					Padding(design.SpaceSM, design.PanelPadX).
					BorderWidth(0, 0, 1, 0).BorderColor(t.Warning).Children(func() {
					ui.Text(c, "磁盘上的文件已被外部修改，暂未保存").
						FontSize(design.FontSmall).TextColor(t.Warning).Grow(1)
					if h.DocOverwriteButton(c).Clicked() {
						h.DocController().Overwrite(p.ID)
					}
				})
				sourceView(c, s)
			case s.Loading:
				ui.Text(c, "读取中…").FontSize(design.FontSmall).TextColor(design.GraphiteText3()).
					Padding(design.SpaceSM, design.PanelPadX)
			case s.OpenErr != "":
				ui.Text(c, s.OpenErr).TextColor(t.Danger).FontSize(design.FontSmall).
					Padding(design.SpaceSM, design.PanelPadX)
			case s.Mode == docstate.ModeEdit:
				area := ui.TextArea(c, &s.Draft).Font("monospace").Fill().Label("文档编辑区")
				h.DocController().TrackDraft(c, p.ID, area)
			default:
				sourceView(c, s)
			}
			if s.Selected != "" {
				widget.PanelFoot(c, fmt.Sprintf("%d 行 · UTF-8 · 自动保存", lineCount(s.Draft)), nil)
			}
		})
	})
}

// sourceView 以只读方式渲染源码：行号 + 等宽文本，标题与代码围栏着色。
func sourceView(c *ui.Context, s *docstate.State) {
	t := c.Theme()
	ui.Scroll(c).Grow(1).MinHeight(0).Padding(design.SpaceSM, design.PanelPadX, design.SpaceSM,
		design.PanelPadX).Children(func() {
		lines := strings.Split(s.Draft, "\n")
		for i, line := range lines {
			ui.Row(c).FillWidth().Gap(design.SpaceSM).AlignItems(ui.Start).Children(func() {
				ui.Text(c, fmt.Sprintf("%d", i+1)).Font("monospace").FontSize(design.FontMicro).
					TextColor(design.GraphiteDisabled()).Width(26).Shrink(0)
				color := design.GraphiteText2()
				weight := 400
				trimmed := strings.TrimSpace(line)
				switch {
				case strings.HasPrefix(trimmed, "#"):
					color = t.Text
					weight = 600
				case strings.HasPrefix(trimmed, "```"):
					color = design.GraphiteText3()
				case trimmed == "":
					color = design.GraphiteText3()
				}
				text := line
				if text == "" {
					text = " "
				}
				ui.Text(c, text).Font("monospace").FontSize(design.FontMicro).LineHeight(1.85).
					TextColor(color).FontWeight(weight).Grow(1).MinWidth(0)
			})
		}
	})
}

// previewPane 构建右侧预览面板：实时渲染的 Markdown。
func previewPane(c *ui.Context, h Host, p *domain.Project, s *docstate.State) {
	t := c.Theme()
	panel := ui.Column(c).Grow(1).MinWidth(260).FillHeight()
	widget.Panel(panel, t).Children(func() {
		ui.Column(c).Fill().MinHeight(0).Clip().Children(func() {
			ui.Row(c).FillWidth().Shrink(0).Height(40).Padding(0, design.PanelPadX).
				BorderWidth(0, 0, 1, 0).BorderColor(t.Border).AlignItems(ui.Center).
				Gap(design.SpaceSM).Children(func() {
				ui.Text(c, "预览").FontSize(design.FontCaption).FontWeight(600).
					TextColor(t.Text).Shrink(0)
				ui.Text(c, "实时渲染").FontSize(design.FontMicro).
					TextColor(design.GraphiteText3()).Grow(1)
				if s.Selected != "" {
					ui.Text(c, "已同步").FontSize(design.FontMicro).
						TextColor(design.GraphiteSuccess()).Shrink(0)
				}
			})
			if s.Selected == "" {
				ui.Column(c).Grow(1).Center().Children(func() {
					ui.Text(c, "选中文件后在这里预览 Markdown").FontSize(design.FontSmall).
						TextColor(design.GraphiteText3())
				})
				return
			}
			ui.Scroll(c).Grow(1).MinHeight(0).Padding(design.SpaceMD, design.PanelPadX,
				design.PanelPadX, design.PanelPadX).Children(func() { preview(c, s) })
		})
	})
}

// lineCount 返回文本行数（空文本视为 0 行）。
func lineCount(text string) int {
	if text == "" {
		return 0
	}
	return strings.Count(text, "\n") + 1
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
