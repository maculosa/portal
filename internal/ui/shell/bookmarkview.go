// 文件：internal/ui/shell/bookmarkview.go
// 功能：书签列表页（/b/{view} 与 /b/item/<id>）：页头、动作区、隐藏视图的电脑密码门禁、
//       书签行卡片（打开 / 复制 / 编辑 / 常用 / 收藏 / 分享 / 海报 / 删除）与空态。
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
	"cc.banmao.portal/portal/internal/ui/workstate"
)

// bookmarkPage 构建书签列表页：页头 + 隐藏视图门禁或书签列表。
//
// 参数：
//   - c：当前帧上下文；
//   - r：当前路由（/b/{view} 或 /b/item/<id>）。
func (a *App) bookmarkPage(c *ui.Context, r *ui.Route) {
	a.syncBookmarkView()
	ctl := a.bookmarkCtl
	view := ctl.List.View
	hiddenOpen := ctl.Gate.Status == bookmarkstate.GateOpen

	title := bookmarkstate.ViewLabel(view)
	subtitle := a.bookmarkSubtitle(view, hiddenOpen)
	hiddenView := view == domain.BookmarkViewHidden

	a.wbPageHead(c, r, title, subtitle, func() {
		if hiddenView && hiddenOpen {
			if a.iconButton(c, buttonSpec{
				icon: lockIcon, text: "重新上锁", label: "重新上锁隐藏书签",
				meaning: "立即清空内存里的隐藏书签明文并重新上锁",
			}).Clicked() {
				a.lockBookmarkGate("已手动重新上锁")
				a.invalidate()
			}
		}
		if hiddenView {
			if a.iconButton(c, buttonSpec{
				icon: plusIcon, text: "新建隐藏书签", meaning: "新建一条需要电脑密码才能查看的隐藏书签",
				primary: true,
			}).Clicked() {
				a.openBookmarkCreate(true)
			}
			return
		}
		if a.iconButton(c, buttonSpec{
			icon: plusIcon, text: "新建书签", meaning: "新建一条书签", primary: true,
		}).Clicked() {
			a.openBookmarkCreate(false)
		}
	})

	if hiddenView && !hiddenOpen {
		a.bookmarkGate(c)
		return
	}
	items := a.bookmarkBookmarksForView(hiddenOpen)
	if len(items) == 0 {
		a.bookmarkEmpty(c, view, hiddenOpen)
		return
	}
	ui.Scroll(c).Grow(1).MinHeight(0).Padding(design.ContentPadTop, design.ContentPadX, design.ContentPadBot, design.ContentPadX).
		Children(func() {
			ui.Column(c).FillWidth().Gap(design.SpaceXS).Children(func() {
				for _, b := range items {
					a.bookmarkRow(c, b, hiddenOpen)
				}
			})
		})
}

// bookmarkSubtitle 返回书签页头右侧的副信息：计数与当前的分类 / 搜索筛选说明。
//
// 参数：
//   - view：当前视图；
//   - hiddenOpen：隐藏视图门禁是否已通过。
//
// 返回：副标题文本（不含标题本身）。
func (a *App) bookmarkSubtitle(view string, hiddenOpen bool) string {
	ctl := a.bookmarkCtl
	items := a.bookmarkBookmarksForView(hiddenOpen)
	parts := []string{"共 " + strconvItoa(len(items)) + " 条"}
	if cat := ctl.List.Category; cat != "" {
		parts = append(parts, "分类："+cat)
	}
	if q := strings.TrimSpace(ctl.List.Query); q != "" {
		parts = append(parts, "搜索："+q)
	}
	return strings.Join(parts, " · ")
}

// bookmarkEmpty 构建书签列表的空态：按视图与筛选条件给出不同的引导文案。
//
// 参数：
//   - c：当前帧上下文；
//   - view：当前视图；
//   - hiddenOpen：隐藏视图门禁是否已通过。
func (a *App) bookmarkEmpty(c *ui.Context, view string, hiddenOpen bool) {
	ctl := a.bookmarkCtl
	if strings.TrimSpace(ctl.List.Query) != "" || ctl.List.Category != "" {
		desc := "换个关键词或分类试试。"
		if hiddenOpen && view == domain.BookmarkViewHidden {
			desc = "未解锁的隐藏书签里没有匹配项，或换个关键词试试。"
		}
		wbEmpty(c, searchIcon, "没有匹配的书签", desc, func() {
			if a.iconButton(c, buttonSpec{
				icon: eraserIcon, text: "清空筛选", meaning: "清除搜索词与分类筛选",
			}).Clicked() {
				ctl.List.Query = ""
				ctl.List.Category = ""
				a.invalidate()
			}
		})
		return
	}
	switch view {
	case domain.BookmarkViewFrequent:
		wbEmpty(c, flameIcon, "还没有常用书签", "在书签行上点「常用」，把每天都要打开的网站标出来。", nil)
	case domain.BookmarkViewFavorite:
		wbEmpty(c, starIcon, "还没有收藏书签", "在书签行上点「收藏」，把值得反复回看的内容收在这里。", nil)
	case domain.BookmarkViewHidden:
		wbEmpty(c, eyeOffIcon, "还没有隐藏书签", "新建书签时勾选「隐藏」，地址与标题会加密保存，磁盘上不会留下明文。", func() {
			if a.iconButton(c, buttonSpec{
				icon: plusIcon, text: "新建隐藏书签", meaning: "新建一条需要电脑密码才能查看的隐藏书签",
				primary: true,
			}).Clicked() {
				a.openBookmarkCreate(true)
			}
		})
	default:
		wbEmpty(c, bookmarkIcon, "还没有书签", "把常逛的网站收进来，按分类整理。支持标记常用 / 收藏，也可以隐藏起来。", func() {
			if a.iconButton(c, buttonSpec{
				icon: plusIcon, text: "新建书签", meaning: "新建一条书签", primary: true,
			}).Clicked() {
				a.openBookmarkCreate(false)
			}
		})
	}
}

// bookmarkGate 构建隐藏视图未解锁时的门禁区：输入电脑密码验证后展示隐藏书签；
// 密码只在内存里，校验后立即清空，输入框用密码掩码显示。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) bookmarkGate(c *ui.Context) {
	t := c.Theme()
	g := &a.bookmarkCtl.Gate
	checking := g.Status == bookmarkstate.GateChecking
	ui.Column(c).Grow(1).AlignItems(ui.Center).PaddingTop(design.WBEmptyPadTop).
		Gap(design.SpaceMD).PaddingLeft(design.Space2XL).PaddingRight(design.Space2XL).
		Children(func() {
			ui.Icon(c, lockIcon).FontSize(design.WBEmptyIconSize).TextColor(design.GraphiteDisabled())
			ui.Text(c, "隐藏书签需要电脑密码").FontSize(design.FontTitle).FontWeight(600)
			ui.Text(c, "使用当前电脑的登录密码解锁查看；解锁后闲置 5 分钟自动重新上锁。").
				FontSize(design.FontBody).TextColor(t.TextMuted).
				Wrap().MaxWidth(380).TextAlign(ui.Center)
			input := ui.TextInput(c, &g.Password).Password().
				Placeholder("输入电脑密码").Label("电脑密码").Width(280).AutoFocus()
			if input.Changed() {
				g.Err = ""
			}
			if input.Submitted() && !checking {
				a.submitBookmarkGate()
			}
			if g.Err != "" {
				ui.Text(c, g.Err).FontSize(design.FontSmall).TextColor(t.Danger)
			}
			if checking {
				ui.Text(c, "正在校验电脑密码…").FontSize(design.FontSmall).TextColor(t.TextMuted)
			}
			if a.iconButton(c, buttonSpec{
				icon: lockOpenIcon, text: "解锁", label: "解锁隐藏书签",
				meaning: "验证电脑密码后查看隐藏书签", primary: true,
			}).Disabled(checking).Clicked() {
				a.submitBookmarkGate()
			}
		})
}

// bookmarkRow 构建一条书签行卡片：标题、域名、分类与标记、摘要、以及动作按钮行。
//
// 参数：
//   - c：当前帧上下文；
//   - b：书签；
//   - hiddenOpen：隐藏视图门禁是否已通过（未通过时隐藏书签不出现，这里用于标记展示）。
func (a *App) bookmarkRow(c *ui.Context, b domain.Bookmark, hiddenOpen bool) {
	t := c.Theme()
	_ = hiddenOpen
	selected := a.bookmarkCtl.List.Selected == b.ID
	lockedPlaceholder := b.Hidden && b.URL == ""
	title := b.DisplayTitle()
	if lockedPlaceholder {
		title = "隐藏书签（未解锁）"
	}
	host := b.DisplayHost()

	card := ui.Column(c).FillWidth().Shrink(0).
		Padding(design.SpaceMD, design.SpaceLG).
		Radius(design.RadiusLG).Gap(design.SpaceXS).
		Background(design.GraphitePanel())
	if selected {
		card.Border(1, t.Accent).Background(design.GraphiteAccentSoft())
	} else {
		card.Border(1, t.Border)
	}
	card.Children(func() {
		// 第一行：标题 + 域名 + 标记。
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
			ui.Text(c, title).FontSize(design.FontTitle).FontWeight(600).
				TextColor(t.Text).SingleLine().Ellipsis("…").Shrink(1)
			if host != "" {
				ui.Text(c, host).FontSize(design.FontCaption).TextColor(design.GraphiteText3()).
					SingleLine().Shrink(0)
			}
			if b.Category != "" {
				bookmarkChip(c, t, b.Category, design.GraphiteText3())
			}
			if b.Frequent {
				ui.Icon(c, flameIcon).FontSize(design.IconInline).TextColor(t.Warning).Shrink(0)
			}
			if b.Favorite {
				ui.Icon(c, starIcon).FontSize(design.IconInline).TextColor(t.Accent).Shrink(0)
			}
			if b.Hidden {
				ui.Icon(c, eyeOffIcon).FontSize(design.IconInline).TextColor(design.GraphiteText3()).Shrink(0)
			}
			ui.Spacer(c)
		})
		// 第二行：摘要（有则显示）。
		if !lockedPlaceholder && strings.TrimSpace(b.Summary) != "" {
			ui.Text(c, b.Summary).FontSize(design.FontSmall).TextColor(t.TextMuted).
				SingleLine().Ellipsis("…").FillWidth()
		} else if lockedPlaceholder {
			ui.Text(c, "解锁隐藏视图后可查看地址与内容").FontSize(design.FontSmall).
				TextColor(design.GraphiteText3())
		}
		// 第三行：动作按钮。
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceXXS).Children(func() {
			if b.VisitCount > 0 {
				ui.Text(c, "访问 "+strconvItoa(b.VisitCount)+" 次").FontSize(design.FontCaption).
					TextColor(design.GraphiteText3()).Shrink(0)
			}
			ui.Spacer(c)
			openLabel := "打开书签：" + title
			if a.iconButton(c, buttonSpec{
				icon: externalIcon, text: "打开", label: openLabel,
				meaning: "在默认浏览器中打开这条书签",
			}).Disabled(lockedPlaceholder).Clicked() {
				a.bookmarkCtl.List.Selected = b.ID
				a.openBookmark(b.ID)
				a.invalidate()
			}
			if a.iconButton(c, buttonSpec{
				icon: copyIcon, text: "复制", label: "复制书签链接：" + title,
				meaning: "复制书签链接到剪贴板",
			}).Disabled(lockedPlaceholder || b.URL == "").Clicked() {
				c.WriteClipboard(b.URL)
				a.notifySuccess("链接已复制到剪贴板")
			}
			if a.iconButton(c, buttonSpec{
				icon: editIcon, text: "编辑", label: "编辑书签：" + title,
				meaning: "编辑书签的标题、地址、摘要与分类",
			}).Disabled(lockedPlaceholder).Clicked() {
				a.bookmarkCtl.List.Selected = b.ID
				a.openBookmarkEdit(b.ID)
			}
			freqText, freqLabel := "常用", "设为常用："+title
			if b.Frequent {
				freqText, freqLabel = "取消常用", "取消常用："+title
			}
			if a.iconButton(c, buttonSpec{
				icon: flameIcon, text: freqText, label: freqLabel,
				meaning: "切换常用标记",
			}).Disabled(lockedPlaceholder).Clicked() {
				a.toggleBookmarkFlag(b.ID, true)
			}
			favText, favLabel := "收藏", "设为收藏："+title
			if b.Favorite {
				favText, favLabel = "取消收藏", "取消收藏："+title
			}
			if a.iconButton(c, buttonSpec{
				icon: starIcon, text: favText, label: favLabel,
				meaning: "切换收藏标记",
			}).Disabled(lockedPlaceholder).Clicked() {
				a.toggleBookmarkFlag(b.ID, false)
			}
			if a.iconButton(c, buttonSpec{
				icon: shareIcon, text: "分享", label: "分享书签：" + title,
				meaning: "生成限时分享链接",
			}).Disabled(lockedPlaceholder).Clicked() {
				a.bookmarkCtl.List.Selected = b.ID
				a.openShareModal(b.ID)
			}
			if a.iconButton(c, buttonSpec{
				icon: imageIcon, text: "海报", label: "生成海报：" + title,
				meaning: "生成海报分享卡片",
			}).Disabled(lockedPlaceholder).Clicked() {
				a.bookmarkCtl.List.Selected = b.ID
				a.openBookmarkPoster(b.ID)
			}
			if a.iconButton(c, buttonSpec{
				icon: trashIcon, text: "删除", label: "删除书签：" + title,
				meaning: "删除这条书签及其分享链接",
			}).Clicked() {
				a.askRemoveBookmark(b.ID)
			}
		})
	})
}

// bookmarkChip 构建一枚只读的分类徽标（小号文字 + 描边 + 圆角）。
//
// 参数：
//   - c：当前帧上下文；
//   - t：主题；
//   - text：徽标文字；
//   - color：文字色。
func bookmarkChip(c *ui.Context, t *ui.Theme, text string, color ui.Color) {
	ui.Row(c).Shrink(0).Height(design.WBItemBadgeHeight).Padding(0, 6).
		Radius(design.RadiusSM).AlignItems(ui.Center).
		Background(design.GraphiteRaised()).Border(1, t.Border).
		Children(func() {
			ui.Text(c, text).FontSize(design.FontCaption).TextColor(color).
				SingleLine().Ellipsis("…").MaxWidth(120)
		})
}

// openBookmarkPoster 打开海报弹层：引用当天推荐里该书的文案（若有）。
//
// 参数：
//   - id：书签 ID。
func (a *App) openBookmarkPoster(id string) {
	copyText := ""
	if rec, ok := a.recommendByDate(workstate.TodayStr()); ok && rec.AddedID == id {
		copyText = rec.CopyAdded
	}
	a.openPosterModal(id, copyText)
}

// bookmarkShareStateText 返回一条分享记录当前状态的界面文案。
//
// 参数：
//   - sh：分享记录；
//   - now：当前时间。
//
// 返回：有效 / 已提前失效 / 已过期 / 次数已用完。
func bookmarkShareStateText(sh domain.BookmarkShare, now time.Time) string {
	switch {
	case sh.Revoked:
		return "已提前失效"
	case sh.Expired(now):
		return "已过期"
	case sh.Exhausted():
		return "次数已用完"
	default:
		return "有效"
	}
}
