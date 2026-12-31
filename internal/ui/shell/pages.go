package shell

import (
	"sort"
	"strings"

	"cc.banmao.portal/portal/internal/domain"
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/dock"
	"cc.banmao.portal/portal/internal/ui/design"
	accountspage "cc.banmao.portal/portal/internal/ui/pages/accounts"
	docpage "cc.banmao.portal/portal/internal/ui/pages/doc"
	gitpage "cc.banmao.portal/portal/internal/ui/pages/git"
	overviewpage "cc.banmao.portal/portal/internal/ui/pages/overview"
	projsettingspage "cc.banmao.portal/portal/internal/ui/pages/projsettings"
	serverpage "cc.banmao.portal/portal/internal/ui/pages/server"
	taskspage "cc.banmao.portal/portal/internal/ui/pages/tasks"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// View 构建窗口界面：不设独立标题栏，由模块图标栏与「侧栏 + 页面」合并卡片构成。
// 液态玻璃布局：极光背景上浮着图标栏这一块玻璃，侧栏与内容区同处一张卡片，
// 中间的分栏线可拖动；卡片与图标栏之间留缝，让背景的光透上来。
func (a *App) View(c *ui.Context) {
	a.applyAppearanceTheme(c)
	a.mainSize[0], a.mainSize[1] = c.Size()
	a.flushPending(c)
	a.rememberModulePath()
	// 书签：每帧同步路由里的视图 / 选中项，并检查隐藏门禁是否闲置超时。
	a.syncBookmarkView()
	a.checkBookmarkGate()
	a.appShortcuts(c)
	a.workbenchShortcuts(c)
	widget.GlassBackdropWith(c, a.backdrop()).Children(func() {
		// 内容区域：图标栏贴住窗口左缘，与合并卡片之间留 8 DIP 缝。
		ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Padding(8, 8, 8, 0).Children(func() {
			// 模块图标栏
			a.moduleRail(c)
			ui.Box(c).FillWidth().Radius(design.RadiusLG).Clip().Children(func() {
				// 侧栏 + 页面卡片
				a.shellCard(c)
				// 底部状态栏横跨整窗，压在图标栏与卡片之下。
				a.statusBar(c)
			})
		})
	})
	// 提示落在顶部，不压住页面底部的动作条。
	widget.GlassToastViewport(c)
	// 命令面板（⌘K）盖在页面之上、解锁弹层之下。
	a.commandPalette(c)
	// 账号分组的新建 / 重命名输入弹层。
	a.accountGroupPrompt(c)
	// 书签的编辑 / 限时分享 / 海报预览弹层盖在页面之上、解锁弹层之下。
	a.bookmarkEditorModal(c)
	a.bookmarkShareModal(c)
	a.bookmarkPosterModal(c)
	// 敏感操作（复制 / 保存 / 清除）在锁定态触发的解锁弹层挂在主窗口最上层。
	a.vaultUnlockModal(c, vaultOriginMain)
	// 设置是独立窗口（图标栏「设置」与快捷键打开），主窗口只显示入口高亮。
	// 概览页已不在前台时，立刻把备注草稿落盘。
	a.notesCtl.FlushIfHidden()
	// 工作台笔记编辑器不在前台（离开笔记页或整个模块）时立刻把草稿落盘。
	a.flushNotesIfHidden()
}

// shellCard 把模块侧栏与内容区合进同一张卡片：外框只有一次圆角、底色与描边，
// 中间是一条可按住拖动的分栏线。
func (a *App) shellCard(c *ui.Context) {
	widget.ContentPaneWithOpacity(
		ui.Column(c).Grow(1).MinWidth(0).MinHeight(0), c.Theme(), a.contentOpacity(),
	).Children(func() {
		a.sideSplit(c, func() { a.sidebar(c) }, func() { a.contentPage(c) })
	})
}

// contentPage 构建卡片右栏：按当前路由渲染一页。键取完整路由，
// 换项目、切页签、进设置都按新页面淡入；系统开启「减弱动态效果」时自动不动。
func (a *App) contentPage(c *ui.Context) {
	a.router.View(c, func(r *ui.Route) {
		ui.Box(c).Key(r.Path()).Fill().Transition(pageEnter).Children(func() {
			switch {
			case r.Match("/p/{id}/{tab}"):
				a.projectPage(c, r, r.Param("id"), r.Param("tab"))
			case r.Match("/p/{id}"):
				a.projectPage(c, r, r.Param("id"), tabNames[0])
			case r.Match("/s/{id}"):
				a.serverPage(c, r, r.Param("id")) // 含 /s/new：id 为 "new" 时是新建；页签状态在 App 内存里
			case r.Match("/accounts/{id}"):
				a.accountLibPage(c, r, r.Param("id")) // 含 /accounts/new：id 为 "new" 时是新建
			case r.Path() == pathToday, r.Path() == pathInbox, r.Path() == pathNotes, r.Path() == pathReview:
				a.workbenchPage(c, r)
			case r.Path() == pathHelp:
				a.helpPage(c, r)
			case strings.HasPrefix(r.Path(), "/b/"):
				a.bookmarkPage(c, r) // 书签模块：/b/{view} 列表与 /b/item/<id> 详情都落在这里
			default:
				a.welcome(c, r)
			}
		})
	})
}

// projectPage 构建项目内的一页：页签栏 + 页面内容。
func (a *App) projectPage(c *ui.Context, r *ui.Route, id, tab string) {
	p, ok := a.store.ByID(id)
	if !ok {
		a.missingProject(c, r)
		return
	}
	a.setPageTitle(r, p.Name+" · "+tabLabel(tab))
	a.pageShortcuts(c, p, tab)
	a.projectShortcuts(c, p, tab)
	a.pageHeader(c, p, tab)
	switch tab {
	case tabNames[1]:
		taskspage.Page(c, a, p) // 任务页自己管理滚动：任务列表与输出面板各自滚动
	case tabNames[2]:
		gitpage.Page(c, a, p) // Git 页自己管理滚动：分支面板与提交表各自滚动
	case tabNames[docTabIndex]:
		docpage.Page(c, a, p) // 文档页自己管理滚动：文件列表与预览各自滚动
	case tabNames[4]:
		serverpage.Page(c, a, p) // 服务器页自己管理滚动：引用列表与输出面板各自滚动
	case tabNames[accountTabIndex]:
		accountspage.ProjectPage(c, a, p) // 账号页自己管理滚动：账号列表与详情各自滚动
	case tabNames[projectSettingsTabIndex]:
		projsettingspage.Page(c, a, p) // 设置页自己管理右侧滚动：左子导航 + 右内容
	default:
		ui.Scroll(c).Grow(1).Padding(design.ContentPadTop, design.ContentPadX, design.ContentPadBot, design.ContentPadX).
			Gap(design.CardGap).Children(func() { a.overview(c, p) })
	}
}

// missingProject 构建「项目不存在」页，用于路由指向已移除项目的情况。
func (a *App) missingProject(c *ui.Context, r *ui.Route) {
	a.setPageTitle(r, "项目不存在")
	ui.Column(c).Grow(1).Center().Gap(12).Children(func() {
		ui.Text(c, "项目不存在或已被移除").FontSize(18).Bold()
		if a.iconButton(c, buttonSpec{
			icon: arrowLeftIcon, text: "返回首页", meaning: "回到项目欢迎页",
		}).Clicked() {
			a.router.Replace(pathWelcome)
		}
	})
}

// pageHeader 构建项目页头部：项目面包屑、大标题与归属 / 技术栈芯片、
// 路径与分支行、右侧项目动作，以及底部的页签行。结构对齐 Graphite 原型。
//
// 参数：
//   - c：当前帧上下文；
//   - p：当前项目；
//   - tab：当前页签名。
func (a *App) pageHeader(c *ui.Context, p *domain.Project, tab string) {
	t := c.Theme()
	probe := a.OverviewProbe(p)
	owner := strings.TrimSpace(p.Owner)

	ui.Column(c).FillWidth().Shrink(0).Padding(design.SpaceSM, design.SpaceLG, 0, design.SpaceLG).
		Children(func() {
			// 面包屑：项目 / 归属 / 本地。
			ui.Row(c).Height(22).AlignItems(ui.Center).Gap(design.SpaceXS).Children(func() {
				crumbs := []string{"项目", owner, "本地"}
				if owner == "" {
					crumbs[1] = "未归属"
				}
				for i, crumb := range crumbs {
					if i > 0 {
						ui.Text(c, "/").FontSize(design.FontEyebrow).TextColor(design.GraphiteDisabled())
					}
					ui.Text(c, crumb).FontSize(design.FontEyebrow).LetterSpacing(0.6).
						TextColor(design.GraphiteText3()).SingleLine().Ellipsis("…")
				}
			})
			// 标题行：项目名 + 芯片，右侧是项目级动作。
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceSM).
				Padding(0, 0, design.SpaceXS, 0).Children(func() {
				ui.Text(c, p.Name).FontSize(design.FontPageTitle).FontWeight(600).
					SingleLine().Ellipsis("…").MaxWidth(360).MinWidth(80).Shrink(1).Tooltip(p.Name)
				if owner != "" {
					headerChip(c, owner, true)
				}
				if probe.Found {
					for _, stack := range headerStacks(probe.Info, 2) {
						label := stack
						if stack == "Go" {
							label = a.OverviewGoLabel()
						}
						headerChip(c, label, false)
					}
				}
				ui.Spacer(c)
				a.projectActions(c, p, tab)
			})
			// 路径与分支行。
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
				if pathBtn := a.pathCopyButton(c, p); pathBtn.Clicked() {
					a.copyProjectPath(c, *p)
				}
				if probe.Found && probe.Info.IsGit {
					ui.Row(c).Gap(design.SpaceXXS).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, branchIcon).FontSize(design.FontCaption).TextColor(t.TextMuted)
						ui.Text(c, dashText(probe.Info.Branch)).FontSize(design.FontCaption).TextColor(t.TextMuted)
						if probe.Info.Dirty {
							ui.Text(c, "●").FontSize(7).TextColor(t.Warning).Tooltip("有未提交变更")
						}
					})
				}
				ui.Spacer(c)
			})
		})
	a.pageTabs(c, p, tab)
}

// headerChip 构建标题行上的一枚芯片：归属用强调色，技术栈用中性面。
func headerChip(c *ui.Context, text string, accent bool) {
	t := c.Theme()
	chip := ui.Text(c, text).FontSize(design.FontCaption).Shrink(0).
		Padding(2, design.SpaceSM).Radius(design.RadiusFull)
	if accent {
		chip.Background(design.GraphiteAccentSoft()).Border(1, design.GraphiteAccentLine()).
			TextColor(t.Accent)
		return
	}
	chip.Background(design.GraphiteRaised()).Border(1, t.Border).TextColor(t.TextMuted)
}

// headerStacks 返回标题行展示的技术栈（最多 n 个，去重并保留探测顺序）。
func headerStacks(info overviewpage.Info, n int) []string {
	seen := map[string]bool{}
	var out []string
	for _, stack := range info.Stacks {
		if stack == "" || seen[stack] {
			continue
		}
		seen[stack] = true
		out = append(out, stack)
		if len(out) >= n {
			break
		}
	}
	return out
}

// dashText 把空分支等值显示成破折号。
func dashText(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

// pathCopyButton 构建路径行左侧的可点击路径：整段可点，复制到剪贴板。
func (a *App) pathCopyButton(c *ui.Context, p *domain.Project) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Label("复制项目路径").Tooltip("复制项目路径").
		Justify(ui.Start).AlignItems(ui.Center).Gap(design.SpaceXS).
		Padding(2, design.SpaceXS).Radius(design.RadiusSM)
	if b.Hovered() {
		b.Background(design.GraphiteRaised())
	}
	b.Children(func() {
		ui.Text(c, p.Path).FontSize(design.FontCaption).TextColor(t.TextMuted).
			SingleLine().Ellipsis("…").Tooltip(p.Path)
		ui.Icon(c, copyIcon).FontSize(design.FontCaption).TextColor(design.GraphiteText3())
	})
	return b
}

// projectActions 构建标题行右侧的项目动作：终端、打开目录、运行任务与 ⋯ 菜单。
func (a *App) projectActions(c *ui.Context, p *domain.Project, tab string) {
	if a.iconOnlyButton(c, terminalIcon, actProjectTerminal, "在终端中打开项目",
		"在终端中打开 "+p.Path).Clicked() {
		a.openIn(dock.KindTerminal, p.Path)
	}
	if a.iconButton(c, buttonSpec{
		icon: folderOpenIcon, text: "打开目录", meaning: "在文件管理器中显示 " + p.Path,
	}).Clicked() {
		a.openIn(dock.KindFinder, p.Path)
	}
	// 页头动作跟随页签：任务页给新建，Git 页给刷新，文档页给重载，账号页给新建账号；
	// 概览与其它页保持「运行任务」。
	switch tab {
	case tabNames[1]:
		if a.iconButton(c, buttonSpec{
			icon: plusIcon, text: "新建任务", action: actTaskNew, primary: true,
			meaning: "为当前项目新建一个任务",
		}).Clicked() {
			a.taskCtl.BeginCreate(p.ID)
		}
	case tabNames[2]:
		if a.iconButton(c, buttonSpec{
			icon: refreshIcon, text: "刷新", action: actGitRefresh,
			meaning: "重新读取提交记录与分支信息",
		}).Clicked() {
			a.gitCtl.Refresh(p.ID)
		}
	case tabNames[3]:
		if a.iconButton(c, buttonSpec{
			icon: refreshIcon, text: "重新加载", action: actDocReload,
			meaning: "重新索引这个项目的 Markdown 文档",
		}).Clicked() {
			a.docCtl.AskReload(p.ID)
		}
	case tabNames[4]:
		st := a.remoteCtl.StateOf(p.ID)
		test := a.iconButton(c, buttonSpec{
			icon: plugIcon, text: "连接测试", action: actServerTest,
			meaning: "测试选中服务器的 SSH 连接",
		})
		test.Disabled(st.Selected == "")
		if test.Clicked() && st.Selected != "" {
			a.serverCtl.TestConnection(st.Selected)
		}
		deploy := a.iconOnlyButton(c, rocketIcon, actServerDeploy, "一键部署",
			"对选中服务器执行一键部署")
		deploy.Disabled(st.Selected == "")
		if deploy.Clicked() && st.Selected != "" {
			a.remoteCtl.StartDeploy(p.ID, st.Selected)
		}
	case tabNames[5]:
		if a.iconButton(c, buttonSpec{
			icon: plusIcon, text: "新建账号", action: actAccountNew, primary: true,
			meaning: "为当前项目新建一个账号条目",
		}).Clicked() {
			a.accountCtl.BeginCreate(p.ID)
		}
	case tabNames[projectSettingsTabIndex]:
		// 设置页不追加页签专属主按钮，保留终端/打开目录图标按钮与 ⋯ 菜单。
	default:
		run := a.iconButton(c, buttonSpec{
			icon: playIcon, text: "运行任务", meaning: "运行项目里的第一个任务并打开任务页", primary: true,
		})
		run.Disabled(len(p.Tasks) == 0)
		if run.Clicked() && len(p.Tasks) > 0 {
			a.OverviewRunTask(p, p.Tasks[0].ID)
		}
	}
	a.projectOverflow(c, p)
}

// projectOverflow 构建标题行右侧的 ⋯ 菜单。
func (a *App) projectOverflow(c *ui.Context, p *domain.Project) {
	overflowMenu(c, "更多项目操作", "更多项目操作", func(m *ui.Menu) {
		if m.Item("编辑项目信息").Chosen() {
			a.formsCtl.MetaEditing = p.ID
		}
		if m.Item("重新探测目录").Chosen() {
			a.probeCtl.Start(p.ID)
		}
		if m.Item("复制项目路径").Chosen() {
			c.WriteClipboard(p.Path)
			a.notifySuccess("路径已复制到剪贴板")
		}
		m.Separator()
		for _, action := range overviewpage.OpenActions {
			action := action
			if m.Item(action.Label).Chosen() {
				a.openIn(dockOpenKind(action.Kind), p.Path)
			}
		}
		// 破坏性动作固定放在最后一段：平台菜单没有颜色，只用分隔线区隔；
		// 标出快捷键，让页头里唯一看不到的入口（⌘⌫）在菜单上可见。
		m.Separator()
		if m.Item("从清单中移除").Shortcut(a.menuShortcut(actProjectRemove)).Chosen() {
			a.askRemove(p)
		}
	})
}

// overflowMenu 构建一处统一的「⋯」溢出菜单按钮：外观与项目页头的 ⋯ 一致，
// 条目由 build 填入（危险动作放在最后，并用 Separator 与普通条目隔开）。
//
// 参数：
//   - c：当前帧上下文；
//   - label：无障碍名（菜单按钮必须有可朗读的名字，测试也按它定位）；
//   - tooltip：悬浮提示；
//   - build：向菜单里添加条目。
func overflowMenu(c *ui.Context, label, tooltip string, build func(m *ui.Menu)) {
	t := c.Theme()
	more := ui.ButtonBase(c).Label(label).Tooltip(tooltip).
		Padding(design.SpaceXS, design.SpaceSM).Radius(design.RadiusMD)
	more.Children(func() {
		ui.Icon(c, ellipsisIcon).FontSize(design.FontTitle).TextColor(t.TextMuted)
	})
	more.Menu(build)
}

// welcome 构建欢迎页：空库时展示引导介绍与功能卡片，已有项目时提示从左侧选择。
func (a *App) welcome(c *ui.Context, r *ui.Route) {
	t := c.Theme()
	a.setPageTitle(r, "Portal")
	n := len(a.store.Projects())
	if n == 0 {
		a.welcomeEmpty(c, t)
		return
	}
	a.welcomeWithProjects(c, t, n)
}

// welcomeEmpty 构建空库引导页：Logo / 一句话定位 / 四张功能卡片 / CTA 行。
func (a *App) welcomeEmpty(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Grow(1).Center().Padding(24).Gap(24).Children(func() {
		// 顶部：应用名 + 一句话定位。
		ui.Column(c).Gap(6).Center().Children(func() {
			ui.Text(c, "Portal").FontSize(24).Bold()
			ui.Text(c, "项目 · 服务器 · 账号资产管理工具").FontSize(14).TextColor(t.TextMuted)
		})
		// 中间：四张功能卡片，两行两列。
		ui.Column(c).Gap(12).Children(func() {
			ui.Row(c).Gap(12).Children(func() {
				welcomeCard(c, t, folderIcon, "本地项目", "管理代码库、运行任务、查看 Git 历史")
				welcomeCard(c, t, serverIcon, "远端服务器", "SSH 执行命令、一键部署到线上")
			})
			ui.Row(c).Gap(12).Children(func() {
				welcomeCard(c, t, personIcon, "账号凭据", "集中管理域名与登录凭据，密码存本地加密库")
				welcomeCard(c, t, backupIcon, "云端备份", "一键备份数据到坚果云，密码以密文上传")
			})
		})
		// 底部：主 CTA + 次要提示。
		ui.Column(c).Gap(8).Center().Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: sunIcon, text: "进入工作台", meaning: "打开个人工作台的今日页",
				primary: true,
			}).Clicked() {
				a.openWorkbench(pathToday)
			}
			if a.iconButton(c, buttonSpec{
				icon: folderOpenIcon, text: "添加项目", meaning: "选择一个本地文件夹作为项目",
			}).Clicked() {
				a.AddProjectByPicker()
			}
			ui.Text(c, "也可以把"+dock.FileManagerName()+"里的文件夹直接拖进窗口").FontSize(12).TextColor(t.TextMuted)
		})
	})
}

// welcomeCard 构建欢迎页里的一张功能卡片：图标 + 标题 + 描述。
func welcomeCard(c *ui.Context, t *ui.Theme, icon *ui.SVG, title, desc string) {
	widget.Card(ui.Column(c).Width(220).Gap(8).Padding(16), t).Children(func() {
		ui.Icon(c, icon).FontSize(20).TextColor(t.Accent)
		ui.Text(c, title).FontSize(14).Bold()
		ui.Text(c, desc).FontSize(12).TextColor(t.TextMuted).Wrap()
	})
}

// welcomeWithProjects 构建已有项目时的欢迎页：标题 + 最近打开的项目快捷入口 + 提示。
func (a *App) welcomeWithProjects(c *ui.Context, t *ui.Theme, n int) {
	ui.Column(c).Grow(1).Center().Gap(20).Padding(24).Children(func() {
		ui.Column(c).Gap(6).Center().Children(func() {
			ui.Text(c, "Portal").FontSize(24).Bold()
			ui.Textf(c, "共 %d 个项目，从左侧选择一个查看", n).FontSize(13).TextColor(t.TextMuted)
		})
		if a.iconButton(c, buttonSpec{
			icon: sunIcon, text: "进入工作台", meaning: "打开个人工作台的今日页", primary: true,
		}).Clicked() {
			a.openWorkbench(pathToday)
		}
		a.recentProjects(c, t)
	})
}

// recentProjects 构建最近打开的项目快捷入口（最多 5 个），点击直接跳转。
func (a *App) recentProjects(c *ui.Context, t *ui.Theme) {
	recent := a.recentProjectsList(5)
	if len(recent) == 0 {
		return
	}
	ui.Column(c).Gap(10).Center().Children(func() {
		ui.Text(c, "最近打开").FontSize(12).TextColor(t.TextMuted)
		ui.Column(c).Gap(6).Children(func() {
			for _, p := range recent {
				if a.iconButton(c, buttonSpec{
					icon: folderIcon, text: p.Name, label: "打开项目 " + p.Name,
					meaning: "打开项目 " + p.Name,
				}).FillWidth().Padding(8, 12).Clicked() {
					a.openProject(p.ID)
				}
			}
		})
	})
}

// recentProjectsList 返回最近打开的至多 max 个项目（按 LastOpenedAt 降序，跳过零值）。
func (a *App) recentProjectsList(max int) []domain.Project {
	projects := a.store.Projects()
	var opened []domain.Project
	for _, p := range projects {
		if !p.LastOpenedAt.IsZero() {
			opened = append(opened, p)
		}
	}
	sort.Slice(opened, func(i, j int) bool {
		return opened[i].LastOpenedAt.After(opened[j].LastOpenedAt)
	})
	if len(opened) > max {
		opened = opened[:max]
	}
	return opened
}
