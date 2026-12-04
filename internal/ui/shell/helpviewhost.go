// 文件：helpviewhost.go
// 功能：使用帮助页的宿主实现：帮助页壳层、侧栏、版本信息与文档 / 反馈 / 更新入口。
// 作者：Portal
// 日期：2026-11-25

package shell

import (
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/pages/help"
)

// helpPage 渲染使用帮助页：帮助是独立模块，不显示项目页签。
//
// 参数：
//   - c：当前帧上下文；
//   - r：当前路由。
func (a *App) helpPage(c *ui.Context, r *ui.Route) {
	a.setPageTitle(r, "使用帮助")
	help.Page(c, a)
}

// HelpInfo 返回帮助页展示的版本与数据目录信息。
//
// 返回：填充好的 Info；版本来自打包注入的 mygo 版本。
func (a *App) HelpInfo() help.Info {
	dataDir := ""
	if a.store != nil {
		dataDir = shortenProjectPath(filepath.Dir(a.store.Path()))
	}
	return help.Info{
		Version:       "v" + appVersion(),
		DataVersion:   domain.Version,
		BackupVersion: 4,
		DataDir:       dataDir,
		LastChecked:   "今天 " + time.Now().Format("15:04"),
	}
}

// HelpState 返回帮助页的会话状态（搜索词与选中主题）。
//
// 返回：应用持有的帮助状态指针。
func (a *App) HelpState() *help.State { return &a.helpState }

// HelpOpenDocs 打开本地 Code Wiki：优先用编辑器打开仓库里的 docs/code-wiki.md，
// 找不到时退回到访达里的数据目录并给出提示。
func (a *App) HelpOpenDocs() {
	for _, base := range []string{".", filepath.Dir(os.Args[0])} {
		path := filepath.Join(base, "docs", "code-wiki.md")
		if _, err := os.Stat(path); err == nil {
			a.openIn(dock.KindEditor, path)
			return
		}
	}
	a.notify("本地 Code Wiki 随仓库发布：docs/code-wiki.md")
}

// HelpReportIssue 打开问题反馈页面。
func (a *App) HelpReportIssue() {
	a.openIn(dock.KindURL, "https://gitcode.com/banmao/portal/issues")
}

// HelpCheckUpdate 触发一次更新检查。
func (a *App) HelpCheckUpdate() { a.svc.CheckForUpdate() }

// helpSidebar 构建帮助模块的侧栏：标题、搜索、三个主题分组与版本脚注。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) helpSidebar(c *ui.Context) {
	s := &a.helpState
	topics := help.Sections()
	sidebarShell(c).Children(func() {
		sidebarHeader(c, "帮助", len(topics), func() {
			if a.iconOnlyButton(c, externalIcon, "", "打开文档", "打开本地 Code Wiki").Clicked() {
				a.HelpOpenDocs()
			}
		})
		a.sidebarSearchField(c, &s.Query, "搜索帮助", "⌘F")
		ui.Scroll(c).Grow(1).Gap(2).Children(func() {
			for _, group := range []string{"入门", "使用", "维护"} {
				items := make([]help.Section, 0, 3)
				for _, t := range topics {
					if t.Group == group {
						items = append(items, t)
					}
				}
				if len(items) == 0 {
					continue
				}
				sidebarSectionHeader(c, group, len(items), nil)
				for _, item := range items {
					a.helpSidebarItem(c, s, item)
				}
			}
		})
		ui.Box(c).FillWidth().Height(1).Shrink(0).Background(design.GraphiteLine())
		ui.Row(c).FillWidth().Height(design.SidebarFootHeight).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "内容随版本内置").FontSize(design.FontMicro).TextColor(design.GraphiteText3())
			ui.Spacer(c)
			ui.Text(c, "v"+appVersion()).FontSize(design.FontMicro).TextColor(design.GraphiteDisabled())
		})
	})
}

// helpSidebarItem 构建帮助侧栏的一条主题：图标 + 标题 + 说明。
//
// 参数：
//   - c：当前帧上下文；
//   - s：帮助状态（记录选中项）；
//   - item：主题数据。
func (a *App) helpSidebarItem(c *ui.Context, s *help.State, item help.Section) {
	chosen := s.Selected == item.Title
	el := ui.SidebarItem(c, item.Title, nil, "").Label(item.Title).
		MinHeight(design.SidebarRowHeight).Wrap().GapY(1).Padding(6, 8).
		Radius(design.RadiusMD).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
			ui.Icon(c, item.Icon).FontSize(15).TextColor(design.GraphiteText3()).Shrink(0)
			ui.Column(c).Gap(0).MinWidth(0).Children(func() {
				ui.Text(c, item.Title).FontSize(12.5).FontWeight(500).
					TextColor(design.GraphiteText2()).SingleLine()
				ui.Text(c, item.Desc).FontSize(design.FontMicro).TextColor(design.GraphiteText3()).
					SingleLine().Ellipsis("…")
			})
		})
	})
	if chosen {
		el.Background(design.GraphiteAccentSoft()).BorderWidth(0, 0, 0, 2).
			BorderColor(c.Theme().Accent)
	}
	if el.Clicked() {
		s.Selected = item.Title
	}
}
