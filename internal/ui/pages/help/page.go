// 文件：page.go
// 功能：使用帮助页的展示层：搜索框、快速入口卡、常用快捷键、故障排查，右栏是
//       版本与更新、文档与支持、关于 Portal。只描述界面，状态由外壳的 help 控制器持有。
// 作者：Portal
// 日期：2026-11-25

package help

import (
	"strings"

	"fmt"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/helpstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// Info 是帮助页展示的应用信息。
type Info struct {
	Version       string // 应用版本，如 v1.7.3
	DataVersion   int    // 数据结构版本
	BackupVersion int    // 备份格式版本
	DataDir       string // 数据目录的展示路径
	LastChecked   string // 最近一次检查更新的时间文案
}

// Host 是帮助页依赖的宿主能力。
type Host interface {
	// HelpInfo 返回版本与数据目录信息。
	HelpInfo() Info
	// HelpState 返回帮助页的会话状态（搜索词与当前条目）。
	HelpState() *helpstate.State
	// HelpOpenDocs 打开本地 Code Wiki。
	HelpOpenDocs()
	// HelpReportIssue 打开问题反馈页面。
	HelpReportIssue()
	// HelpCheckUpdate 触发一次更新检查。
	HelpCheckUpdate()
}

// Page 构建使用帮助页。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
func Page(c *ui.Context, h Host) {
	s := h.HelpState()
	info := h.HelpInfo()
	ui.Column(c).FillWidth().Shrink(0).Children(func() {
		header(c, h, info, s)
	})
	body(c, h, s)
}

// body 构建帮助页主体：左栏内容与右栏 310 宽的侧卡。
func body(c *ui.Context, h Host, s *helpstate.State) {
	ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().
		Padding(design.SpaceLG, design.ContentPadX, design.ContentPadBot, design.ContentPadX).Children(func() {
		ui.Row(c).Grow(1).FillWidth().AlignItems(ui.Start).Gap(design.ColumnGap).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(design.CardGap).Children(func() {
				searchCard(c, h, s)
				quickCards(c, s)
				shortcutCard(c, s)
				troubleCard(c, s)
			})
			ui.Column(c).Width(310).Shrink(0).Gap(design.CardGap).Children(func() {
				versionCard(c, h, infoOf(h))
				docsCard(c, h)
				aboutCard(c, infoOf(h))
			})
		})
	})
}

// infoOf 读取宿主提供的应用信息。
func infoOf(h Host) Info { return h.HelpInfo() }

// header 构建帮助页页头：面包屑、标题与芯片、右侧动作，逐行加入父列。
// 不另起一层 Column：外层列按行高度直接排布，页头与内容不会互相覆盖。
func header(c *ui.Context, h Host, info Info, s *helpstate.State) {
	ui.Row(c).FillWidth().Height(22).AlignItems(ui.Center).Gap(design.SpaceXS).
		Padding(design.PageHeadPadTop, design.ContentPadX, 0, design.ContentPadX).Children(func() {
		for i, crumb := range []string{"支持", "使用帮助", "离线可用"} {
			if i > 0 {
				ui.Text(c, "/").FontSize(design.FontEyebrow).TextColor(design.GraphiteDisabled())
			}
			ui.Text(c, crumb).FontSize(design.FontEyebrow).LetterSpacing(0.6).
				TextColor(design.GraphiteText3())
		}
	})
	ui.Row(c).FillWidth().Height(32).AlignItems(ui.Center).Gap(design.SpaceSM).
		Padding(0, design.ContentPadX, 0, design.ContentPadX).Children(func() {
		ui.Text(c, "使用帮助").FontSize(design.FontPageTitle).FontWeight(600).
			LetterSpacing(-0.3).TextColor(design.GraphiteText())
		versionChip(c, info.Version)
		chip(c, fmt.Sprintf("%d 个主题", len(sections)), false)
		chip(c, "⌘?", false)
		ui.Spacer(c)
		if button(c, "打开文档", folderOpenIcon, false).Clicked() {
			h.HelpOpenDocs()
		}
		if button(c, "报告问题", helpIcon, true).Clicked() {
			h.HelpReportIssue()
		}
	})
	ui.Row(c).FillWidth().Height(24).AlignItems(ui.Center).
		Padding(0, design.ContentPadX, 0, design.ContentPadX).Children(func() {
		ui.Text(c, "按主题浏览，或直接搜索功能与报错信息").
			FontSize(design.FontCaption).TextColor(design.GraphiteText3())
	})
}

// searchCard 构建搜索框卡片。
func searchCard(c *ui.Context, h Host, s *helpstate.State) {
	widget.Card(ui.Box(c).FillWidth().Padding(design.SpaceLG), c.Theme()).Children(func() {
		row := ui.Row(c).FillWidth().Height(40).AlignItems(ui.Center).Gap(design.SpaceSM).
			Padding(0, design.SpaceMD).Radius(design.RadiusLG).
			Background(design.GraphiteInset()).Border(1, design.GraphiteLine())
		row.Children(func() {
			ui.Icon(c, searchIcon).FontSize(14).TextColor(design.GraphiteText3())
			ui.TextInputBase(c, &s.Query).Placeholder("搜索功能、快捷键或报错信息").
				Label("搜索帮助").Grow(1)
			ui.Text(c, "⌘F").FontSize(design.FontMicro).TextColor(design.GraphiteDisabled())
		})
	})
}

// quickCards 构建四个快速入口卡（2×2）。
func quickCards(c *ui.Context, s *helpstate.State) {
	// 原型只放四条最常走的入口，其余主题仍在左侧栏里浏览。
	quick := make([]Section, 0, 4)
	for _, want := range []string{"快速开始", "快捷键", "服务器与部署", "账号与密码库"} {
		for _, sec := range sections {
			if sec.Title == want && sectionMatches(sec, s.Query) {
				quick = append(quick, sec)
			}
		}
	}
	ui.Column(c).FillWidth().Gap(design.SpaceSM).Children(func() {
		for i := 0; i < len(quick); i += 2 {
			ui.Row(c).FillWidth().Gap(design.SpaceSM).Children(func() {
				for j := i; j < i+2 && j < len(quick); j++ {
					topicCard(c, s, quick[j])
				}
			})
		}
	})
}

// sectionMatches 报告主题是否匹配搜索词；空搜索词视为全部匹配。
//
// 参数：
//   - sec：待检查的主题；
//   - query：搜索词（忽略大小写）。
//
// 返回：匹配时为 true。
func sectionMatches(sec Section, query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	hay := strings.ToLower(sec.Title + " " + sec.Desc + " " + sec.Detail)
	return strings.Contains(hay, q)
}

// topicCard 构建一张主题入口卡：图标方块 + 标题 + 说明。
func topicCard(c *ui.Context, s *helpstate.State, sec Section) {
	t := c.Theme()
	card := widget.Card(ui.ButtonBase(c).Grow(1).MinWidth(0).AlignItems(ui.Center).
		Gap(design.SpaceMD).Padding(design.SpaceMD, design.SpaceLG).
		Label(sec.Title), t)
	if card.Hovered() {
		card.Background(design.GraphiteRaised())
	}
	card.Children(func() {
		ui.Box(c).Size(30, 30).Radius(design.RadiusMD).Shrink(0).
			Background(design.GraphiteAccentSoft()).Center().Children(func() {
			ui.Icon(c, sec.Icon).FontSize(15).TextColor(design.GraphiteAccent())
		})
		ui.Column(c).Gap(2).MinWidth(0).Children(func() {
			ui.Text(c, sec.Title).FontSize(design.FontSmall).FontWeight(500).
				TextColor(design.GraphiteText()).SingleLine()
			ui.Text(c, sec.Desc).FontSize(design.FontMicro).TextColor(design.GraphiteText3()).
				SingleLine().Ellipsis("…")
		})
	})
	if card.Clicked() {
		s.Selected = sec.Title
	}
}

// shortcutCard 构建常用快捷键面板。
func shortcutCard(c *ui.Context, s *helpstate.State) {
	panel := widget.Panel(ui.Column(c).FillWidth(), c.Theme())
	panel.Background(design.GraphitePanel())
	panel.Children(func() {
		widget.PanelHead(c, "常用快捷键", "同时适配 Windows / Linux 的 Ctrl", nil)
		ui.Column(c).FillWidth().Padding(0, design.PanelPadX, design.SpaceSM, design.PanelPadX).
			Children(func() {
				for _, row := range filteredShortcuts(s.Query) {
					ui.Row(c).FillWidth().Height(30).AlignItems(ui.Center).Children(func() {
						ui.Text(c, row.Label).FontSize(design.FontSmall).TextColor(design.GraphiteText2())
						ui.Spacer(c)
						for _, key := range row.Keys {
							keyCap(c, key)
						}
					})
				}
			})
	})
}

// troubleCard 构建故障排查面板。
func troubleCard(c *ui.Context, s *helpstate.State) {
	panel := widget.Panel(ui.Column(c).FillWidth(), c.Theme())
	panel.Background(design.GraphitePanel())
	panel.Children(func() {
		widget.PanelHead(c, "故障排查", "按出现频率排序", nil)
		ui.Column(c).FillWidth().Padding(0, design.PanelPadX, design.SpaceMD, design.PanelPadX).
			Children(func() {
				items := filteredTroubles(s.Query)
				if len(items) == 0 {
					ui.Text(c, "没有匹配的帮助条目").FontSize(design.FontSmall).
						TextColor(design.GraphiteText3()).Padding(design.SpaceSM, 0)
					return
				}
				for _, it := range items {
					ui.Column(c).FillWidth().Gap(2).Padding(design.SpaceSM, 0).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
							ui.Icon(c, it.Icon).FontSize(13).TextColor(design.GraphiteText3())
							ui.Text(c, it.Title).FontSize(design.FontSmall).FontWeight(500).
								TextColor(design.GraphiteText2())
						})
						ui.Text(c, it.Detail).FontSize(design.FontMicro).
							TextColor(design.GraphiteText3()).Wrap().Padding(0, 0, 0, 0)
					})
				}
			})
	})
}

// versionCard 构建右栏的「版本与更新」卡。
func versionCard(c *ui.Context, h Host, info Info) {
	panel := widget.Panel(ui.Column(c).FillWidth(), c.Theme())
	panel.Background(design.GraphitePanel())
	panel.Children(func() {
		widget.PanelHead(c, "版本与更新", "当前安全版本", func() {
			badge(c, "最新", design.GraphiteSuccess())
		})
		ui.Column(c).FillWidth().Padding(0, design.PanelPadX, design.SpaceMD, design.PanelPadX).
			Gap(design.SpaceXS).Children(func() {
			kv(c, "Portal", info.Version)
			kv(c, "数据结构", fmt.Sprintf("Version %d", info.DataVersion))
			kv(c, "备份格式", fmt.Sprintf("BackupVersion %d", info.BackupVersion))
			kv(c, "检查时间", info.LastChecked)
		})
		ui.Row(c).FillWidth().Padding(0, design.PanelPadX, design.SpaceMD, design.PanelPadX).Children(func() {
			if wideButton(c, "检查更新").Clicked() {
				h.HelpCheckUpdate()
			}
		})
	})
}

// docsCard 构建右栏的「文档与支持」卡。
func docsCard(c *ui.Context, h Host) {
	panel := widget.Panel(ui.Column(c).FillWidth(), c.Theme())
	panel.Background(design.GraphitePanel())
	panel.Children(func() {
		widget.PanelHead(c, "文档与支持", "离线文档与在线入口", nil)
		ui.Column(c).FillWidth().Padding(0, design.PanelPadX, design.SpaceSM, design.PanelPadX).
			Children(func() {
				linkRow(c, "Code Wiki", "本地", true, h.HelpOpenDocs)
				linkRow(c, "UI 设计规范", "v2.0", true, h.HelpOpenDocs)
				linkRow(c, "问题反馈", "GitCode", true, h.HelpReportIssue)
			})
	})
}

// aboutCard 构建右栏的「关于 Portal」卡。
func aboutCard(c *ui.Context, info Info) {
	panel := widget.Panel(ui.Column(c).FillWidth(), c.Theme())
	panel.Background(design.GraphitePanel())
	panel.Children(func() {
		widget.PanelHead(c, "关于 Portal", "本地优先的开发者工作台", nil)
		ui.Column(c).FillWidth().Padding(0, design.PanelPadX, design.SpaceMD, design.PanelPadX).
			Gap(design.SpaceSM).Children(func() {
			ui.Row(c).FillWidth().Padding(design.SpaceSM, design.SpaceMD).Radius(design.RadiusMD).
				Background(design.GraphiteInset()).Gap(design.SpaceSM).AlignItems(ui.Start).Children(func() {
				ui.Icon(c, helpIcon).FontSize(13).TextColor(design.GraphiteText3())
				ui.Text(c, "Portal 把项目、任务、Git、文档、服务器与账号收拢到一个窗口，数据默认保存在本机。").
					FontSize(design.FontMicro).TextColor(design.GraphiteText3()).Wrap().Grow(1)
			})
			kv(c, "数据目录", info.DataDir)
			kv(c, "许可证", "MIT")
		})
	})
}

// chip 构建页头芯片。
func chip(c *ui.Context, text string, accent bool) {
	t := c.Theme()
	el := ui.Text(c, text).FontSize(design.FontChip).Shrink(0).
		Padding(2, design.SpaceSM).Radius(design.RadiusFull)
	if accent {
		el.Background(design.GraphiteAccentSoft()).Border(1, design.GraphiteAccentLine()).
			TextColor(t.Accent)
		return
	}
	el.Background(design.GraphiteRaised()).Border(1, t.Border).TextColor(t.TextMuted)
}

// versionChip 构建带状态圆点的版本芯片：与中性芯片同高，前端一枚强调色圆点。
func versionChip(c *ui.Context, text string) {
	t := c.Theme()
	ui.Row(c).Height(design.ChipHeight).AlignItems(ui.Center).Gap(design.SpaceXS).
		Padding(0, design.SpaceSM).Radius(design.RadiusFull).Shrink(0).
		Background(design.GraphiteAccentSoft()).Border(1, design.GraphiteAccentLine()).
		Children(func() {
			ui.Box(c).Width(5).Height(5).Radius(design.RadiusFull).
				Background(t.Accent).Shrink(0)
			ui.Text(c, text).FontSize(design.FontChip).TextColor(t.Accent)
		})
}

// button 构建页头按钮：primary 为强调实底，否则是描边次级按钮。
func button(c *ui.Context, text string, icon *ui.SVG, primary bool) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Height(34).Padding(0, design.SpaceMD).Radius(design.RadiusMD).
		AlignItems(ui.Center).Gap(design.SpaceSM).Label(text)
	if primary {
		b.Background(t.Accent).Border(1, t.Accent)
	} else {
		b.Border(1, design.GraphiteLineStrong())
	}
	b.Children(func() {
		if icon != nil {
			iconColor := design.GraphiteText2()
			if primary {
				iconColor = t.InverseText
			}
			ui.Icon(c, icon).FontSize(design.IconInline).TextColor(iconColor)
		}
		if primary {
			ui.Text(c, text).FontSize(design.FontSmall).FontWeight(600).TextColor(t.InverseText)
		} else {
			ui.Text(c, text).FontSize(design.FontSmall).FontWeight(500).TextColor(design.GraphiteText2())
		}
	})
	if !primary && b.Hovered() {
		b.Background(design.GraphiteRaised())
	}
	return b
}

// wideButton 构建占满整行的次级按钮。
func wideButton(c *ui.Context, text string) ui.Element {
	b := ui.ButtonBase(c).FillWidth().Height(32).Center().Radius(design.RadiusMD).
		Border(1, design.GraphiteLineStrong()).Label(text)
	b.Children(func() {
		ui.Text(c, text).FontSize(design.FontSmall).FontWeight(500).TextColor(design.GraphiteText2())
	})
	if b.Hovered() {
		b.Background(design.GraphiteRaised())
	}
	return b
}

// kv 构建一行「标签 + 值」，标签左、值右。
func kv(c *ui.Context, label, value string) {
	ui.Row(c).FillWidth().Height(26).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(design.FontCaption).TextColor(design.GraphiteText3())
		ui.Spacer(c)
		ui.Text(c, value).FontSize(design.FontCaption).TextColor(design.GraphiteText2()).
			SingleLine().Ellipsis("…")
	})
}

// linkRow 构建一行文档入口，右侧是来源与箭头。
func linkRow(c *ui.Context, label, source string, external bool, run func()) {
	b := ui.ButtonBase(c).FillWidth().Height(32).AlignItems(ui.Center).Gap(design.SpaceSM).
		Padding(0, design.SpaceXS).Label(label)
	b.Children(func() {
		ui.Text(c, label).FontSize(design.FontSmall).TextColor(design.GraphiteText2())
		ui.Spacer(c)
		ui.Text(c, source).FontSize(design.FontMicro).TextColor(design.GraphiteDisabled())
		if external {
			ui.Icon(c, externalIcon).FontSize(11).TextColor(design.GraphiteText3())
		}
	})
	if b.Hovered() {
		b.Background(design.GraphiteRaised())
	}
	if b.Clicked() && run != nil {
		run()
	}
}

// keyCap 构建一枚键帽。
func keyCap(c *ui.Context, key string) {
	ui.Text(c, key).FontSize(design.FontMicro).TextColor(design.GraphiteText3()).
		Padding(1, design.SpaceXS).Radius(design.RadiusSM).
		Background(design.GraphiteRaised()).Border(1, design.GraphiteLine()).Shrink(0)
}

// badge 构建一枚状态徽标：圆点 + 文本。
func badge(c *ui.Context, text string, color ui.Color) {
	ui.Row(c).Height(20).Padding(0, design.SpaceSM).Radius(design.RadiusFull).
		AlignItems(ui.Center).Gap(design.SpaceXS).Border(1, design.GraphiteLine()).
		Children(func() {
			ui.Box(c).Size(5, 5).Radius(3).Background(color)
			ui.Text(c, text).FontSize(design.FontMicro).FontWeight(500).TextColor(color)
		})
}
