// 文件：statusbar.go
// 功能：底部状态栏：保存时间、当前分支、运行时版本，以及运行任务、
//       备份、密码库、命令面板与版本号等全局状态。
// 作者：Portal
// 日期：2026-11-23

package shell

import (
	"fmt"
	"strconv"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/workstate"
)

// statusBarHeight 是底部状态栏的高度（DIP），含顶部 1px 分界线。
const statusBarHeight float32 = 30

// statusBar 构建窗口底部的状态栏：左侧是本地状态（保存时间、分支、运行时），
// 右侧是全局指示（运行任务、备份、密码库、命令面板、版本号）。
// 只展示真实存在的状态：未配置备份 / 未创建密码库时不放空图标。
func (a *App) statusBar(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).FillWidth().Height(statusBarHeight).Shrink(0).AlignItems(ui.Center).
		Padding(0, design.SpaceMD).Gap(6).
		Background(design.GraphiteInset()).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).
		Label("应用状态栏").Children(func() {
		statusDot(c)
		statusText(c, a.savedLabel())
		statusSeparator(c, t)
		// 工作台两项：收件箱待整理数（仅 N>0 时占位）与今日进度（仅工作台模块）。
		if n := len(workstate.InboxItems(a.store.Items(), false)); n > 0 {
			a.statusInbox(c, n)
			statusSeparator(c, t)
		}
		if moduleOf(a.router.Path()) == moduleWorkbench {
			a.statusTodayProgress(c)
			statusSeparator(c, t)
		}
		if branch := a.statusBranch(); branch != "" {
			statusIcon(c, branchIcon, "当前分支")
			statusText(c, branch)
			statusSeparator(c, t)
		}
		statusIcon(c, checkIcon, "运行时版本")
		statusText(c, goVersionLabel())
		ui.Spacer(c)
		if n := a.taskCtl.RunningTotal(); n > 0 {
			a.statusRunningTasks(c, n)
		}
		a.statusBackup(c)
		a.statusVault(c)
		a.statusHealth(c)
		a.statusSettings(c)
		a.statusPalette(c)
		statusText(c, a.statusVersion())
	})
}

// statusVersion 返回状态栏的版本文案；本地开发未注入版本时直接显示 dev。
func (a *App) statusVersion() string {
	if v := appVersion(); v != "dev" {
		return "v" + v
	}
	return "dev"
}

// savedLabel 返回状态栏左侧的保存状态：启动后与每次成功落盘都会更新时间。
func (a *App) savedLabel() string {
	if a.lastSave.IsZero() {
		return "已就绪"
	}
	return "已保存 " + a.lastSave.Format("15:04")
}

// statusBranch 返回当前项目的 Git 分支；未打开过 Git 页、或不在仓库中时返回空串。
// 分支只在 Git 页加载过之后才展示，避免状态栏为它触发磁盘探测。
func (a *App) statusBranch() string {
	id := a.currentProjectID()
	if id == "" {
		return ""
	}
	st := a.gitCtl.LoadedState(id)
	if st == nil {
		return ""
	}
	for _, b := range st.Branches {
		if b.Current {
			return b.Name
		}
	}
	return st.Branch
}

// statusRunningTasks 构建「运行中的任务」指示：有任务在跑时才出现，点击跳到任务页。
func (a *App) statusRunningTasks(c *ui.Context, n int) {
	b := ui.ButtonBase(c).Height(22).Radius(design.RadiusXS).Padding(0, 5).Gap(4).
		Label("运行中的任务").Tooltip(fmt.Sprintf("运行中的任务 · %d", n))
	b.Children(func() {
		ui.Icon(c, terminalIcon).FontSize(12).TextColor(design.GraphiteText3())
		statusText(c, strconv.Itoa(n))
	})
	if b.Clicked() {
		if id := a.currentProjectID(); id != "" {
			a.router.Push(projectRoute(id, tabNames[1]))
			a.invalidate()
		}
	}
}

// statusSettings 构建状态栏里的设置入口，与图标栏底部的设置按钮同源。
func (a *App) statusSettings(c *ui.Context) {
	b := ui.ButtonBase(c).Height(22).Width(22).Radius(design.RadiusXS).
		Label("打开设置").Tooltip("设置 · " + a.buttonTip(actAppSettings, "打开设置"))
	b.Children(func() {
		ui.Icon(c, slidersIcon).FontSize(12).TextColor(design.GraphiteText3())
	})
	if b.Clicked() {
		a.openSettingsWindow()
	}
}

// statusBackup 在配置了坚果云备份时显示备份状态；悬停给出最近一次备份结果。
func (a *App) statusBackup(c *ui.Context) {
	if !a.backupCtl.NutstoreReady() {
		return
	}
	color := design.GraphiteText3()
	if st := a.backupCtl.State(); st.Running || st.Restoring {
		color = design.GraphiteAccent()
	}
	ui.Icon(c, backupIcon).FontSize(12).TextColor(color).Tooltip(a.backupCtl.StatusText())
}

// statusVault 在已创建密码库时显示其锁定状态；未创建时不占位。
func (a *App) statusVault(c *ui.Context) {
	if a.vault == nil {
		return
	}
	if a.vault.Locked() {
		ui.Icon(c, keyIcon).FontSize(12).TextColor(design.GraphiteText3()).Tooltip("密码库已锁定")
		return
	}
	ui.Icon(c, keyIcon).FontSize(12).TextColor(design.GraphiteAccent()).Tooltip("密码库已解锁")
}

// statusHealth 构建当前项目的部署健康入口：最近一次部署的结果用颜色区分，
// 点击跳到该项目的服务器页签。没有项目或没有部署记录时只显示中性图标。
func (a *App) statusHealth(c *ui.Context) {
	color := design.GraphiteText3()
	tip := "部署健康 · 还没有部署记录"
	if id := a.currentProjectID(); id != "" {
		if p, ok := a.ProjectByID(id); ok {
			for _, srv := range p.Servers {
				runs := a.store.DeployRuns(p.ID, srv.ServerID)
				if len(runs) == 0 {
					continue
				}
				latest := runs[0]
				switch latest.Status {
				case domain.DeployStatusSucceeded:
					color = design.GraphiteSuccess()
					tip = "部署健康 · 最近一次部署成功"
				case domain.DeployStatusFailed:
					color = design.GraphiteDanger()
					tip = "部署健康 · 最近一次部署失败"
				default:
					color = design.GraphiteWarning()
					tip = "部署健康 · 部署进行中"
				}
				break
			}
		}
	}
	b := ui.ButtonBase(c).Height(22).Width(22).Radius(design.RadiusXS).
		Label("部署健康").Tooltip(tip)
	b.Children(func() {
		ui.Icon(c, plugIcon).FontSize(12).TextColor(color)
	})
	if b.Clicked() {
		if id := a.currentProjectID(); id != "" {
			a.router.Push(projectRoute(id, "servers"))
		}
	}
}

// statusPalette 构建命令面板入口：与 ⌘K 快捷键一致，点击直接打开面板。
func (a *App) statusPalette(c *ui.Context) {
	b := ui.ButtonBase(c).Height(22).Radius(design.RadiusXS).Padding(0, 6).
		Label("命令面板快捷键").Tooltip("命令面板 · ⌘K")
	b.Children(func() { statusText(c, "⌘K") })
	if b.Clicked() {
		a.paletteCtl.Open()
	}
}

// statusText 构建状态栏里的一段小字。
func statusText(c *ui.Context, s string) {
	ui.Text(c, s).FontSize(design.FontCaption).TextColor(design.GraphiteText3()).
		LetterSpacing(0.3).SingleLine().Shrink(0)
}

// statusIcon 构建状态栏里的 12px 小图标。
func statusIcon(c *ui.Context, icon *ui.SVG, tip string) {
	e := ui.Icon(c, icon).FontSize(12).TextColor(design.GraphiteText3())
	if tip != "" {
		e.Tooltip(tip)
	}
}

// statusDot 构建状态栏左侧的小圆点，表示本地数据已落盘。
func statusDot(c *ui.Context) {
	ui.Box(c).Size(5, 5).Radius(2.5).Shrink(0).Background(design.GraphiteAccent())
}

// statusSeparator 构建状态栏条目之间的 1px 竖线。
func statusSeparator(c *ui.Context, t *ui.Theme) {
	ui.Box(c).Width(1).Height(10).Shrink(0).Background(t.Border)
}

// statusInbox 构建「收件箱 N」指示：只有存在待整理条目时才占位，点击跳到收件箱。
//
// 参数：
//   - c：当前帧上下文；
//   - n：待整理条数（>0）。
func (a *App) statusInbox(c *ui.Context, n int) {
	tip := "收件箱待整理 · " + strconv.Itoa(n)
	b := ui.ButtonBase(c).Height(22).Radius(design.RadiusXS).Padding(0, 6).Gap(4).
		Label("收件箱待整理 · " + strconv.Itoa(n)).Tooltip(tip)
	if b.Hovered() {
		b.Background(design.GraphiteRaised())
	}
	b.Children(func() {
		ui.Icon(c, inboxIcon).FontSize(12).TextColor(design.GraphiteText3())
		statusText(c, "收件箱 "+strconv.Itoa(n))
	})
	if b.Clicked() {
		a.openWorkbench(pathInbox)
	}
}

// statusTodayProgress 构建今日进度指示（「今日 x / y」）：只在工作台模块渲染，点击跳到今日页。
//
// 参数：
//   - c：当前帧上下文。
func (a *App) statusTodayProgress(c *ui.Context) {
	today := workstate.TodayStr()
	a.workCtl.Ensure(today)
	date := a.workCtl.Today.Date
	if date == "" {
		date = today
	}
	done, total := 0, 0
	for _, e := range workstate.TodayEntries(a.store.Items(), date, today) {
		if e.Header || e.Section != workstate.SectionToday {
			continue
		}
		total++
		if e.Item.Status == domain.ItemDone {
			done++
		}
	}
	tip := "今日进度 · 已完成 " + strconv.Itoa(done) + " 共 " + strconv.Itoa(total)
	b := ui.ButtonBase(c).Height(22).Radius(design.RadiusXS).Padding(0, 6).
		Label("今日进度 · 已完成 " + strconv.Itoa(done) + " 共 " + strconv.Itoa(total)).Tooltip(tip)
	if b.Hovered() {
		b.Background(design.GraphiteRaised())
	}
	b.Children(func() {
		statusText(c, "今日 "+strconv.Itoa(done)+" / "+strconv.Itoa(total))
	})
	if b.Clicked() {
		a.openWorkbench(pathToday)
	}
}
