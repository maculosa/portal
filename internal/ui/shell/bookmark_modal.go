// 文件：internal/ui/shell/bookmark_modal.go
// 功能：书签模块的弹层：新建 / 编辑书签、限时分享、海报预览与导出。
//       表单校验与持久化在 bookmark.go，这里只负责绘制与收集动作。
// 作者：Portal
// 日期：2026-12-31

package shell

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/bookmarkstate"
	"cc.banmao.portal/portal/internal/ui/design"
)

// bookmarkTTLOptions 是分享有效期下拉的显示名与对应分钟数（0 表示永久有效）。
var bookmarkTTLOptions = []struct {
	label   string
	minutes int
}{
	{"15 分钟", 15},
	{"1 小时", 60},
	{"24 小时", 1440},
	{"7 天", 10080},
	{"永久有效", 0},
}

// bookmarkVisitOptions 是分享访问次数上限下拉的显示名与对应次数（0 表示不限）。
var bookmarkVisitOptions = []struct {
	label  string
	visits int
}{
	{"不限次数", 0},
	{"1 次", 1},
	{"3 次", 3},
	{"5 次", 5},
	{"10 次", 10},
}

// bookmarkEditorModal 渲染新建 / 编辑书签弹层：地址、标题、摘要、分类下拉与
// 新建分类输入、常用 / 收藏 / 隐藏三个开关；回车提交，Esc 或点「取消」关闭。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) bookmarkEditorModal(c *ui.Context) {
	ed := &a.bookmarkCtl.Editor
	if !ed.Open {
		return
	}
	t := c.Theme()
	open := true
	submit, cancel := false, false
	title := "新建书签"
	if ed.ID != "" {
		title = "编辑书签"
	}
	ui.Modal(c, &open, func() {
		ui.Text(c, title).FontSize(design.FontHeading).FontWeight(600)
		ui.Text(c, "书签按分类整理；勾选「常用」「收藏」会进入对应视图，勾选「隐藏」后地址与标题会加密保存，必须用电脑密码解锁才能查看。").
			FontSize(design.FontSmall).TextColor(t.TextMuted).Wrap().MaxWidth(420)

		reEnrich := false
		ui.Row(c).Width(420).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
			urlInput := ui.TextInput(c, &ed.URL).
				Placeholder("https://example.com").Label("书签地址").Grow(1).MinWidth(0).AutoFocus()
			if urlInput.Changed() {
				ed.Err = ""
				ed.MarkURLChanged(c.Now())
			}
			if urlInput.Submitted() {
				submit = true
			}
			if a.iconButton(c, buttonSpec{
				icon: refreshIcon, text: "重新识别", label: "重新识别书签信息",
				meaning: "重新抓取网页标题与摘要并生成分类建议",
			}).Disabled(ed.Enriching).Clicked() {
				reEnrich = true
			}
		})
		switch {
		case ed.Enriching:
			ui.Text(c, "正在识别书签信息…").FontSize(design.FontCaption).TextColor(t.TextMuted)
		case ed.EnrichNote != "":
			color := t.TextMuted
			if ed.EnrichWarn {
				color = t.Warning
			}
			ui.Text(c, ed.EnrichNote).FontSize(design.FontCaption).TextColor(color).Wrap().MaxWidth(420)
		}
		if reEnrich {
			a.startBookmarkEnrich(true)
		}
		ui.TextInput(c, &ed.Title).
			Placeholder("留空则使用域名").Label("书签标题").Width(420)
		ui.TextArea(c, &ed.Summary).
			Placeholder("一句话说明这个网站").Label("书签摘要").Width(420).Height(64)

		names, values := a.bookmarkCategoryOptions()
		sel := names[0]
		for i, v := range values {
			if v == ed.Category {
				sel = names[i]
				break
			}
		}
		catSelect := ui.Select(c, &sel, names).Label("书签分类").FillWidth()
		ui.TextInput(c, &ed.NewCategory).
			Placeholder("没有合适的分类？输入新分类名").Label("新分类名").Width(420)
		ui.Row(c).Gap(design.SpaceMD).AlignItems(ui.Center).Children(func() {
			if ui.Checkbox(c, &ed.Frequent, "常用").Label("标记为常用").Changed() {
				ed.Err = ""
			}
			if ui.Checkbox(c, &ed.Favorite, "收藏").Label("标记为收藏").Changed() {
				ed.Err = ""
			}
			ui.Checkbox(c, &ed.Hidden, "隐藏（需电脑密码）").Label("隐藏书签")
		})
		if ed.Hidden {
			ui.Text(c, "隐藏书签的地址、标题与摘要以密文保存进密码库；保存前需要先创建或解锁密码库。").
				FontSize(design.FontCaption).TextColor(t.TextMuted).Wrap().MaxWidth(420)
		}
		if ed.Err != "" {
			ui.Text(c, ed.Err).FontSize(design.FontSmall).TextColor(t.Danger)
		}
		ui.Row(c).Gap(design.SpaceSM).Justify(ui.End).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: closeIcon, text: "取消", label: "取消编辑书签",
				meaning: "关闭书签编辑窗口",
			}).Clicked() {
				cancel = true
			}
			action := "保存"
			if ed.ID == "" {
				action = "添加"
			}
			if a.iconButton(c, buttonSpec{
				icon: saveIcon, text: action, label: "保存书签",
				meaning: "保存书签草稿", primary: true,
			}).Clicked() {
				submit = true
			}
		})
		// 下拉选中变化后反查分类值（必须在控件构建之后判断 Changed）。
		if catSelect.Changed() {
			for i, name := range names {
				if name == sel {
					ed.Category = values[i]
					break
				}
			}
		}
	})
	// 网址停止输入满防抖时长后自动识别（在弹层构建之后检查，避免提交 / 取消当帧触发）。
	a.trackBookmarkEnrich(c)
	switch {
	case cancel || !open:
		a.closeBookmarkEditor()
	case submit:
		a.submitBookmarkEditor()
	}
}

// bookmarkShareModal 渲染限时分享弹层：有效期与次数上限选择、生成分享链接、
// 本机 / 局域网链接复制，以及该书的已有分享列表（状态与提前失效）。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) bookmarkShareModal(c *ui.Context) {
	sh := a.shareCtl()
	if !sh.Open {
		return
	}
	b, ok := a.store.BookmarkByID(sh.BookmarkID)
	if !ok {
		*sh = bookmarkstate.ShareState{}
		return
	}
	t := c.Theme()
	open := true
	closeFlag, submit := false, false
	ui.Modal(c, &open, func() {
		ui.Text(c, "限时分享").FontSize(design.FontHeading).FontWeight(600)
		ui.Text(c, "「"+b.DisplayTitle()+"」").FontSize(design.FontBody).TextColor(t.TextMuted).SingleLine().Ellipsis("…")

		// 表单使用局部变量，下拉 Changed 后把选择反查回分钟 / 次数。
		ttlLabel := bookmarkTTLOptionLabel(sh.TTLMinutes)
		ttlSel := ui.Select(c, &ttlLabel, bookmarkTTLLabels()).Label("分享有效期").FillWidth()
		visitsLabel := bookmarkVisitOptionLabel(sh.MaxVisits)
		visitsSel := ui.Select(c, &visitsLabel, bookmarkVisitLabels()).Label("访问次数上限").FillWidth()
		sh.TTLMinutes = bookmarkTTLMinutesOf(ttlLabel)
		sh.MaxVisits = bookmarkVisitCountOf(visitsLabel)
		_ = ttlSel
		_ = visitsSel
		ui.Text(c, "有效期从生成时开始计算；到期、次数用完或点「提前失效」后，链接会立即返回失效页面。").
			FontSize(design.FontCaption).TextColor(t.TextMuted).Wrap().MaxWidth(420)

		if sh.Err != "" {
			ui.Text(c, sh.Err).FontSize(design.FontSmall).TextColor(t.Danger)
		}
		ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: shareIcon, text: "生成分享链接", label: "生成分享链接",
				meaning: "按所选有效期与次数生成一条新的分享链接", primary: true,
			}).Clicked() {
				submit = true
			}
		})

		if urls := a.shareURLs(sh.Token); len(urls) > 0 {
			ui.Text(c, "刚刚生成的链接：").FontSize(design.FontSmall).TextColor(t.TextMuted)
			for i, link := range urls {
				link := link
				name := "复制本机链接"
				if i > 0 {
					name = "复制局域网链接"
				}
				ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
					ui.Text(c, link).FontSize(design.FontSmall).TextColor(t.Text).SingleLine().
						Ellipsis("…").Grow(1).MinWidth(0)
					if a.iconButton(c, buttonSpec{
						icon: copyIcon, text: "复制", label: name,
						meaning: "复制分享链接到剪贴板",
					}).Clicked() {
						c.WriteClipboard(link)
						a.notifySuccess("分享链接已复制到剪贴板")
					}
				})
			}
		}

		shares := a.store.SharesOfBookmark(sh.BookmarkID)
		if len(shares) > 0 {
			ui.Text(c, "已有分享").FontSize(design.FontSmall).FontWeight(600)
			now := time.Now()
			for _, saved := range shares {
				saved := saved
				state := bookmarkShareStateText(saved, now)
				meta := domain.FormatShareExpiry(saved) + " · 已访问 " + strconvItoa(saved.Visits) + " 次"
				ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
					ui.Text(c, meta).FontSize(design.FontCaption).TextColor(t.TextMuted).
						SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
					ui.Text(c, state).FontSize(design.FontCaption).
						TextColor(bookmarkShareStateColor(t, state)).Shrink(0)
					if saved.Active(now) {
						if a.iconButton(c, buttonSpec{
							icon: closeIcon, text: "提前失效", label: "使分享提前失效",
							meaning: "让这条分享链接立即失效",
						}).Clicked() {
							a.revokeBookmarkShare(saved.Token)
						}
					}
				})
			}
		}

		ui.Row(c).Gap(design.SpaceSM).Justify(ui.End).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: closeIcon, text: "关闭", label: "关闭分享窗口",
				meaning: "关闭限时分享窗口",
			}).Clicked() {
				closeFlag = true
			}
		})
	})
	switch {
	case closeFlag || !open:
		*sh = bookmarkstate.ShareState{}
		a.invalidate()
	case submit:
		a.createBookmarkShare()
	}
}

// bookmarkPosterModal 渲染海报预览弹层：渲染中 / 失败提示 / 位图预览 / 导出 PNG / 关闭。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) bookmarkPosterModal(c *ui.Context) {
	p := &a.bookmarkCtl.Poster
	if !p.Open {
		return
	}
	t := c.Theme()
	open := true
	closeFlag, export := false, false
	title := "海报分享卡片"
	if b, ok := a.store.BookmarkByID(p.BookmarkID); ok {
		title = "海报分享卡片 · " + b.DisplayTitle()
	}
	ui.Modal(c, &open, func() {
		ui.Text(c, title).FontSize(design.FontHeading).FontWeight(600).SingleLine().Ellipsis("…")
		if p.Rendering {
			ui.Text(c, "正在生成海报…").FontSize(design.FontSmall).TextColor(t.TextMuted)
		}
		if p.Err != "" {
			ui.Text(c, p.Err).FontSize(design.FontSmall).TextColor(t.Danger)
		}
		if p.Bitmap != nil {
			ui.Box(c).Radius(design.RadiusLG).Clip().Border(1, t.Border).Children(func() {
				ui.Image(c, p.Bitmap).Size(270, 405).Fit(ui.Contain)
			})
		}
		ui.Row(c).Gap(design.SpaceSM).Justify(ui.End).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: closeIcon, text: "关闭", label: "关闭海报预览",
				meaning: "关闭海报预览窗口",
			}).Clicked() {
				closeFlag = true
			}
			if a.iconButton(c, buttonSpec{
				icon: downloadIcon, text: "导出 PNG", label: "导出海报 PNG",
				meaning: "把海报另存为 PNG 图片", primary: true,
			}).Disabled(p.Rendering || len(p.Data) == 0).Clicked() {
				export = true
			}
		})
	})
	switch {
	case closeFlag || !open:
		a.closePosterModal()
	case export:
		a.exportBookmarkPoster()
	}
}

// bookmarkTTLLabels 返回分享有效期下拉的全部显示名。
func bookmarkTTLLabels() []string {
	out := make([]string, 0, len(bookmarkTTLOptions))
	for _, o := range bookmarkTTLOptions {
		out = append(out, o.label)
	}
	return out
}

// bookmarkTTLOptionLabel 把分钟数映射成有效期下拉的显示名；未知值按最近的时间单位兜底。
//
// 参数：
//   - minutes：有效期分钟数；≤0 视为永久有效。
func bookmarkTTLOptionLabel(minutes int) string {
	if minutes <= 0 {
		return bookmarkTTLOptions[len(bookmarkTTLOptions)-1].label
	}
	for _, o := range bookmarkTTLOptions {
		if o.minutes == minutes {
			return o.label
		}
	}
	return bookmarkTTLOptions[1].label // 默认 1 小时
}

// bookmarkTTLMinutesOf 把有效期下拉的显示名反解成分钟数。
func bookmarkTTLMinutesOf(label string) int {
	for _, o := range bookmarkTTLOptions {
		if o.label == label {
			return o.minutes
		}
	}
	return domain.DefaultShareTTLMinutes
}

// bookmarkVisitLabels 返回访问次数上限下拉的全部显示名。
func bookmarkVisitLabels() []string {
	out := make([]string, 0, len(bookmarkVisitOptions))
	for _, o := range bookmarkVisitOptions {
		out = append(out, o.label)
	}
	return out
}

// bookmarkVisitOptionLabel 把次数上限映射成下拉显示名。
func bookmarkVisitOptionLabel(visits int) string {
	for _, o := range bookmarkVisitOptions {
		if o.visits == visits {
			return o.label
		}
	}
	return bookmarkVisitOptions[0].label // 不限次数
}

// bookmarkVisitCountOf 把访问次数下拉的显示名反解成次数（0 表示不限）。
func bookmarkVisitCountOf(label string) int {
	for _, o := range bookmarkVisitOptions {
		if o.label == label {
			return o.visits
		}
	}
	return 0
}

// bookmarkShareStateColor 返回分享状态文案对应的语义色。
//
// 参数：
//   - t：主题；
//   - state：状态文案。
func bookmarkShareStateColor(t *ui.Theme, state string) ui.Color {
	switch state {
	case "有效":
		return t.Success
	case "次数已用完":
		return t.Warning
	default:
		return design.GraphiteText3()
	}
}

// bookmarkTitleOr 返回书签标题，空时返回兜底文案。
func bookmarkTitleOr(b *domain.Bookmark, fallback string) string {
	if b == nil {
		return fallback
	}
	if strings.TrimSpace(b.DisplayTitle()) == "" {
		return fallback
	}
	return b.DisplayTitle()
}
