// 文件：internal/ui/shell/bookmark_today.go
// 功能：今日页的书签每日推荐卡片：展示一个已添加书签与一个未添加过的新书签，
//       各配一段推荐文案；大模型不可用 / 失败时显示「离线推荐」标注，可手动换一批、
//       直接添加新书签或跳到书签模块。
// 作者：Portal
// 日期：2026-12-31

package shell

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/workstate"
)

// bookmarkRecommendLabel 返回推荐来源的界面标注：大模型生成标「AI 推荐」，其余标「离线推荐」。
//
// 参数：
//   - source：domain.RecommendSourceLLM / RecommendSourceOffline。
//
// 返回：界面标注文案。
func bookmarkRecommendLabel(source string) string {
	if source == domain.RecommendSourceLLM {
		return "AI 推荐"
	}
	return "离线推荐"
}

// todayBookmarkCard 构建今日页的书签每日推荐卡片：标题行（含来源标注与换一批）+
// 已添加书签推荐 + 新书签推荐；当天推荐尚未生成时显示占位并触发后台生成。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) todayBookmarkCard(c *ui.Context) {
	if a.bookmarkCtl == nil {
		return
	}
	t := c.Theme()
	rec, ok := a.todayBookmarkRecommend()
	date := workstate.TodayStr()
	st := &a.bookmarkCtl.Recommend
	generating := st.Generating && st.Date == date

	card := ui.Column(c).FillWidth().Shrink(0).Padding(design.SpaceMD, design.SpaceLG).
		Radius(design.RadiusLG).Gap(design.SpaceSM).Background(design.CardSurface(t)).Border(1, t.Border)
	card.Children(func() {
		// 标题行：图标 + 标题 + 来源标注 + 换一批。
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceXS).Children(func() {
			ui.Icon(c, bookmarkIcon).FontSize(design.IconInline).TextColor(design.GraphiteText3()).Shrink(0)
			ui.Text(c, "每日书签推荐").FontSize(design.FontTitle).FontWeight(600).SingleLine()
			if ok {
				src := bookmarkRecommendLabel(rec.Source)
				color := design.GraphiteText3()
				if rec.Source == domain.RecommendSourceLLM {
					color = t.Accent
				}
				ui.Row(c).Shrink(0).Height(design.WBItemBadgeHeight).Padding(0, 6).
					Radius(design.RadiusSM).AlignItems(ui.Center).
					Background(design.GraphiteRaised()).Border(1, t.Border).Children(func() {
					ui.Text(c, src).FontSize(design.FontCaption).TextColor(color).SingleLine()
				})
			}
			ui.Spacer(c)
			a.todaySmallButton(c, "换一批", "刷新今日书签推荐", func() {
				a.refreshTodayRecommend()
			})
		})

		if st.Error != "" {
			ui.Text(c, st.Error).FontSize(design.FontCaption).TextColor(t.Danger).Wrap()
		}
		if !ok {
			text := "正在生成今日推荐…"
			if !generating && st.Error != "" {
				text = "今日推荐生成失败，可点「换一批」重试。"
			}
			ui.Text(c, text).FontSize(design.FontBody).TextColor(t.TextMuted).SingleLine()
			return
		}

		// 没有任何可推荐的自有书签（只剩未解锁的隐藏占位或完全为空）时给出引导。
		if rec.AddedID == "" && rec.AddedURL == "" && rec.NewURL == "" {
			ui.Text(c, "先添加几条书签，这里每天会推荐一条常逛的和一条值得尝试的新网站。").
				FontSize(design.FontBody).TextColor(t.TextMuted).Wrap()
			if a.iconButton(c, buttonSpec{
				icon: bookmarkIcon, text: "去添加书签", label: "去书签模块添加书签",
				meaning: "打开书签模块", primary: true,
			}).Clicked() {
				a.switchModule(moduleBookmarks)
			}
			return
		}

		a.todayRecommendAdded(c, rec)
		a.todayRecommendNew(c, rec)

		// 离线推荐时提示如何接入大模型。
		if rec.Source != domain.RecommendSourceLLM {
			ui.Text(c, "未配置或未启用大模型，当前为本地规则离线推荐；可在设置「书签推荐」中配置大模型与 API Key。").
				FontSize(design.FontCaption).TextColor(design.GraphiteText3()).Wrap()
		}
	})
}

// todayRecommendAdded 构建「今日推荐 · 已添加」区块：标题、推荐文案、打开按钮。
//
// 参数：
//   - c：当前帧上下文；
//   - rec：当天的推荐缓存。
func (a *App) todayRecommendAdded(c *ui.Context, rec domain.DailyRecommend) {
	if rec.AddedID == "" && rec.AddedURL == "" {
		return
	}
	t := c.Theme()
	title := rec.AddedTitle
	if title == "" {
		title = domain.BookmarkHost(rec.AddedURL)
	}
	if title == "" {
		title = "已添加的书签"
	}
	host := domain.BookmarkHost(rec.AddedURL)
	ui.Column(c).FillWidth().Shrink(0).Padding(design.SpaceSM, design.SpaceMD).
		Radius(design.RadiusMD).Gap(design.SpaceXXS).Background(design.GraphiteRaised()).
		Border(1, t.Border).Children(func() {
		ui.Text(c, "今日推荐 · 已添加").FontSize(design.FontCaption).FontWeight(600).
			TextColor(design.GraphiteText3()).SingleLine()
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceXS).Children(func() {
			ui.Text(c, title).FontSize(design.FontBody).FontWeight(600).SingleLine().Ellipsis("…").
				Shrink(1).Grow(1)
			if host != "" {
				ui.Text(c, host).FontSize(design.FontCaption).TextColor(design.GraphiteText3()).
					SingleLine().Ellipsis("…").Shrink(0).MaxWidth(160)
			}
		})
		if rec.CopyAdded != "" {
			ui.Text(c, rec.CopyAdded).FontSize(design.FontSmall).TextColor(t.TextMuted).Wrap()
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceXS).Children(func() {
			if rec.AddedID == "" {
				ui.Text(c, "这条书签已被移除").FontSize(design.FontCaption).
					TextColor(design.GraphiteText3()).Shrink(1)
				ui.Spacer(c)
				return
			}
			ui.Spacer(c)
			if a.iconButton(c, buttonSpec{
				icon: externalIcon, text: "打开", label: "打开今日推荐书签",
				meaning: "在内置浏览器中打开今天的推荐书签",
			}).Clicked() {
				a.openBookmark(rec.AddedID)
				a.invalidate()
			}
		})
	})
}

// todayRecommendNew 构建「今日推荐 · 新发现」区块：标题、推荐文案、预览与添加按钮。
// 若候选地址已经出现在书签里（当天早些时候添加过），按钮置灰并提示「已添加」。
//
// 参数：
//   - c：当前帧上下文；
//   - rec：当天的推荐缓存。
func (a *App) todayRecommendNew(c *ui.Context, rec domain.DailyRecommend) {
	if rec.NewURL == "" {
		return
	}
	t := c.Theme()
	title := rec.NewTitle
	if title == "" {
		title = domain.BookmarkHost(rec.NewURL)
	}
	if title == "" {
		title = "新书签"
	}
	host := domain.BookmarkHost(rec.NewURL)
	_, exists := a.store.BookmarkByURL(rec.NewURL)
	ui.Column(c).FillWidth().Shrink(0).Padding(design.SpaceSM, design.SpaceMD).
		Radius(design.RadiusMD).Gap(design.SpaceXXS).Background(design.GraphitePanel()).
		Border(1, t.Border).Children(func() {
		ui.Text(c, "今日推荐 · 新发现").FontSize(design.FontCaption).FontWeight(600).
			TextColor(design.GraphiteText3()).SingleLine()
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceXS).Children(func() {
			ui.Text(c, title).FontSize(design.FontBody).FontWeight(600).SingleLine().Ellipsis("…").
				Shrink(1).Grow(1)
			if host != "" {
				ui.Text(c, host).FontSize(design.FontCaption).TextColor(design.GraphiteText3()).
					SingleLine().Ellipsis("…").Shrink(0).MaxWidth(160)
			}
		})
		if rec.NewSummary != "" {
			ui.Text(c, rec.NewSummary).FontSize(design.FontSmall).TextColor(t.TextMuted).Wrap()
		}
		if rec.CopyNew != "" {
			ui.Text(c, rec.CopyNew).FontSize(design.FontSmall).TextColor(t.TextMuted).Wrap()
		}
		ui.Row(c).FillWidth().Gap(design.SpaceXS).AlignItems(ui.Center).Children(func() {
			if exists {
				ui.Text(c, "已添加到书签").FontSize(design.FontCaption).
					TextColor(design.GraphiteText3()).Shrink(0)
				ui.Spacer(c)
				return
			}
			ui.Spacer(c)
			// 先打开看看再决定：直接用默认浏览器打开，不写书签库。
			if a.iconButton(c, buttonSpec{
				icon: externalIcon, text: "预览", label: "打开今日推荐新书签",
				meaning: "在默认浏览器中打开这条新推荐的网站",
			}).Clicked() {
				a.openIn(dock.KindURL, rec.NewURL)
			}
			if a.iconButton(c, buttonSpec{
				icon: plusIcon, text: "添加", label: "添加今日推荐新书签",
				meaning: "把这条新书签加入书签", primary: true,
			}).Clicked() {
				a.addRecommendedBookmark(rec)
			}
		})
	})
}

// addRecommendedBookmark 把今日推荐的新书签写入书签库并落盘。
//
// 参数：
//   - rec：当天的推荐缓存，取其 NewURL / NewTitle / NewSummary。
func (a *App) addRecommendedBookmark(rec domain.DailyRecommend) {
	if rec.NewURL == "" {
		a.notifyWarn("没有可添加的推荐书签")
		return
	}
	_, err := a.store.AddBookmark(domain.Bookmark{
		URL:     rec.NewURL,
		Title:   rec.NewTitle,
		Summary: rec.NewSummary,
	})
	if err != nil {
		if err == domain.ErrBookmarkDuplicate {
			a.notify("这个地址已经在书签里了")
		} else {
			a.notifyError("添加书签失败：" + bookmarkURLErrText(err))
		}
		a.invalidate()
		return
	}
	if a.persistBookmarks() {
		a.notifySuccess("已添加书签：" + rec.NewTitle)
	}
	a.invalidate()
}
