// 文件：settingspage.go
// 功能：设置窗口的骨架、导航、分区骨架与窗口生命周期。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/pages"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// appAutoLabel 是设置页里「自动」选项的显示文本：按识别顺序取第一项。
const appAutoLabel = "自动"

// settingsNavWidth 是设置窗口左侧分类列表的宽度（DIP）。
const settingsNavWidth = 190

// settingsSections 返回设置分类表：新增设置项 = 这里加一项（或加一个小节）+ 内容构建函数。
// 结构本身（分类 / 小节 / 排版）由 pages 包定义，这里只负责把状态与动作填进去。
func (a *App) settingsSections() []pages.Section {
	return []pages.Section{
		{
			ID: "prefs", Label: "个人偏好", Icon: prefsIcon,
			Hint: "本机使用习惯：打开项目目录时用哪个外部应用，以及任务结束是否发系统通知。",
			Subs: []pages.Sub{
				{
					Title: "默认应用",
					Hint:  "「在终端中打开」与「在编辑器中打开」使用的应用；候选来自本机自动识别，默认按优先级自动选择。",
					Body:  a.appSettingBody,
				},
				{
					Title: "任务通知",
					Hint: "任务运行结束时发系统通知，内容含任务名、耗时与退出码；" +
						"正看着该任务的输出且窗口在前台时不打扰。",
					Body: a.notifySettingBody,
				},
			},
		},
		{
			ID: "general", Label: "通用设置", Icon: slidersIcon,
			Hint: "界面外观等通用选项；改动立即生效，不需要重启。",
			Subs: []pages.Sub{
				{
					Title: "基础设置",
					Hint:  "主题决定 Portal 的配色；「跟随系统」会随 macOS 的浅色 / 深色外观切换。",
					Body:  a.themeSettingBody,
				},
			},
		},
		{
			ID: "owners", Label: "资产归属", Icon: ownersIcon,
			Hint: "项目「所属」与服务器「所属公司」共用的清单；只在这里维护，两处只能从中选择。",
			Subs: []pages.Sub{{Body: a.ownerSettingBody}},
		},
		{
			ID: "vault", Label: "密码库", Icon: lockIcon,
			Hint: "密码只在本机以密文保存；解锁状态决定能否读取。",
			Subs: []pages.Sub{
				{Title: "状态", Body: a.vaultStatusBody},
				{Title: "主密码", Body: a.vaultMasterBody},
				{Title: "闲置自动锁定", Body: a.vaultAutoLockBody},
				{Title: "危险动作", Body: a.vaultDangerBody, Action: a.vaultDangerAction},
			},
		},
		{
			ID: "backup", Label: "备份与导出", Icon: backupIcon,
			Hint: "把数据带出去：导出为本地 JSON 文件，或整库备份到坚果云。",
			Subs: []pages.Sub{
				{
					Title: "导出到本地文件",
					Hint: "保存位置在系统「另存为」对话框中选。密码只在系统钥匙串里，默认不导出；" +
						"勾选「包含密码」会以明文写入文件，导出前会再确认。",
					Body: a.exportSettingBody,
				},
				{
					Title: "坚果云备份（WebDAV）",
					Hint: "账号填坚果云注册邮箱；密码填在坚果云" +
						"「账户信息 → 安全选项 → 第三方应用管理」里生成的应用密码（不是登录密码）。" +
						"备份由元数据与加密密码库两个文件组成，云端无法读取密码。",
					Body:   a.nutstoreSettingBody,
					Action: a.nutstorePasswordAction,
				},
			},
		},
		{
			ID: "keys", Label: "快捷键", Icon: keyboardIcon,
			Hint:   "改动即时生效，各处的键位提示会自动跟随；Esc 是「取消」语义，不参与自定义。",
			Action: a.shortcutHead,
			Subs:   a.shortcutSubs(),
		},
		{
			ID: "about", Label: "关于 Portal", Icon: aboutIcon,
			Hint: "版本、数据位置、密码库位置与本机统计。",
			Subs: []pages.Sub{{Body: a.aboutSettingBody}},
		},
	}
}

// settingsSectionOf 返回指定分类；不存在（或还没选过）时返回 nil。
func (a *App) settingsSectionOf(id string) *pages.Section {
	sections := a.settingsSections()
	for i := range sections {
		if sections[i].ID == id {
			return &sections[i]
		}
	}
	return nil
}

// settingsView 构建设置窗口：顶部窗口条（隐藏标题栏时）+ 左侧分类列表 + 右侧该分类的内容。
// 窗口与主窗口一样隐藏标题栏、由界面自绘窗口条；Esc 关闭窗口；右侧内容区随窗口高度滚动。
func (a *App) settingsView(c *ui.Context) {
	applyGlassTheme(c)
	// 录制快捷键时 Esc 归录制用（取消录制），不关窗口；
	// 解锁弹层打开时 Esc 交给弹层取消，同样不关窗口。
	if a.shortcutCtl.Recording() == "" && !a.vaultUnlockOpenFor(vaultOriginSettings) &&
		c.Shortcut(0, ui.KeyEscape) {
		a.closeSettingsWindow()
	}
	widget.GlassBackdrop(c).Children(func() {
		ui.Column(c).Grow(1).MinHeight(0).Children(func() {
			a.settingsTitleBarStrip(c)
			ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Padding(10, 12, 12).Gap(10).Children(func() {
				a.settingsNav(c)
				widget.ContentPane(ui.Scroll(c).Grow(1).MinWidth(0).Padding(24, 28).Clip(), c.Theme()).
					Children(func() {
						a.settingsSectionBody(c)
					})
			})
		})
	})
	widget.GlassToastViewport(c)
	// 设置窗口里发起的敏感操作在锁定态会弹出解锁层（盖在内容之上）。
	a.vaultUnlockModal(c, vaultOriginSettings)
	// 设置里的动作（切换应用、增删归属、导出、备份、打开数据目录）产生的提示显示在本窗口。
	a.flushSettingsPending(c)
}

// settingsTitleBarStrip 在隐藏标题栏的设置窗口顶部留一条与窗口控件同高的透明窗口条：
// 红绿灯浮在极光背景上，整条都可以拖动窗口。
// 平台不上报标题栏高度（c.TitleBar() 为零）时不占位。
func (a *App) settingsTitleBarStrip(c *ui.Context) {
	pages.TitleBarStrip(c)
}

// settingsNavWidthFor 返回左栏宽度：至少 settingsNavWidth；隐藏标题栏的窗口里还要放得下
// 窗口控件（红绿灯固定在窗口左上角，只有加宽左栏才能把它们包在栏内）。
func settingsNavWidthFor(c *ui.Context) float32 {
	w := float32(settingsNavWidth)
	if left := c.TitleBar().Left; left+12 > w {
		w = left + 12
	}
	return w
}

// settingsNav 构建左侧分类列表：选中项即右侧显示的分类。
func (a *App) settingsNav(c *ui.Context) {
	sections := a.settingsSections()
	if a.settingsSectionOf(a.formsCtl.SettingsSection) == nil {
		a.formsCtl.SettingsSection = sections[0].ID // 首次打开落在第一个分类
	}
	var sb *ui.Element
	widget.WithNeutralSelection(c, func() {
		sb = ui.Sidebar(c, &a.formsCtl.SettingsSection, func() {
			for _, sec := range sections {
				// 文本是分类名；无障碍名加前缀，避免与右侧内容里的同名文字混淆。
				item := ui.SidebarItem(c, sec.ID, sec.Icon, sec.Label).Label("设置分类：" + sec.Label)
				item.MinHeight(design.RowComfortable)
				widget.FocusRing(item, design.RadiusMD)
			}
			// 首次引导：独立入口，点击直接打开引导窗口。
			onboard := ui.SidebarItem(c, "onboard", aboutIcon, "首次引导").Label("设置分类：首次引导")
			onboard.MinHeight(design.RowComfortable)
			widget.FocusRing(onboard, design.RadiusMD)
		})
	})
	sb.Width(settingsNavWidthFor(c)).Label("设置分类")
	widget.GlassPane(sb, widget.GlassPaneRadius).Border(1, widget.GlassHairline(c.Theme()))
	// 点击「首次引导」时关闭设置窗口并打开引导窗口。
	if sb.Changed() && a.formsCtl.SettingsSection == "onboard" {
		a.postMain(func() {
			a.store.SetOnboarded()
			_ = a.store.Save()
			a.replayOnboard()
		})
	}
	// 离开「快捷键」分类时结束录制：录制态会抑制全部快捷键，留着会让人莫名其妙。
	if a.formsCtl.SettingsSection != "keys" {
		a.shortcutCtl.StopRecord()
	}
}

// settingsSectionBody 构建右侧内容：分类名 + 说明 + 该分类的各小节，
// 底部是该分类的动作（如「全部恢复默认」），与微信设置的底部按钮位置一致。
func (a *App) settingsSectionBody(c *ui.Context) {
	pages.SectionBody(c, a.settingsSectionOf(a.formsCtl.SettingsSection))
}

// settingsRowLabelWidth 是设置窗口里仍按行式排布的动作行（导出勾选、备份状态）的行首标签宽度，
// 让同一小节里各行的控件纵向对齐。
const settingsRowLabelWidth = 64

// settingsWindowWidth / settingsWindowHeight 是设置窗口的默认尺寸（DIP）：
// 与主窗口（1200×800）同比例（3:2），看起来是一套窗口；宽度要放下左栏与右侧内容，
// 高度按内容最高的一类留余量，装不下时右侧内容区（ui.Scroll）滚动。
const (
	settingsWindowWidth  = 900
	settingsWindowHeight = 600
)

// showSettingsWindow 创建并显示设置窗口（生产实现）。窗口是单例：打开期间再点入口
// 只把它带到前台（见 openSettingsWindow）；关闭后引用由 OnClosed 清空。
// 独立窗口、不挂 Parent：Cocoa 附着子窗口会随主窗口一起被拖动（用户直觉上设置窗
// 不该跟着动）；被主窗口盖住时再点入口 / 快捷键会 Show+Focus 带回前台。
// 主窗口关闭时的关窗联动见 MainWindowClosed。
func (a *App) showSettingsWindow() {
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:     "",
		Width:     settingsWindowWidth,
		Height:    settingsWindowHeight,
		MinWidth:  620,
		MinHeight: 420,
		// 与主窗口一样隐藏标题栏：顶部由 settingsTitleBarStrip 自绘窗口条，
		// 红绿灯落在左侧分类列表那一段内。
		TitleBarStyle: mygo.TitleBarHidden,
		// 记住窗口上次的位置与大小（与主窗口一样按 StateKey 恢复）。
		StateKey: "settings",
		Content:  ui.View(a.settingsView),
	})
	a.settingsWin = w
	a.settingsOpen = true
	// 设置窗口里的确认与「另存为」对话框应挂在这个窗口上。
	a.rebindDialogWindows(w)
	w.OnClosed(func() {
		a.settingsWin = nil
		a.settingsOpen = false
		a.rebindDialogWindows(a.win)
		a.invalidate() // 熄灭图标栏「设置」的高亮
	})
	a.invalidate()
}

// openSettingsWindow 打开设置窗口：已打开时把它带到前台，不重复创建。
// 入口在界面构建（点按）里触发，因此把窗口创建推迟到本帧之后的主线程轮次，
// 不在渲染回调里创建原生窗口（测试里 postMain 同步执行，入口断言不受影响）。
func (a *App) openSettingsWindow() {
	if a.settingsWin != nil && !a.settingsWin.IsDestroyed() {
		a.settingsWin.Show()
		a.settingsWin.Focus()
		return
	}
	a.postMain(a.openSettings)
}

// closeSettingsWindow 关闭设置窗口；没有原生窗口（测试注入打开）时只清状态。
func (a *App) closeSettingsWindow() {
	a.settingsOpen = false
	a.shortcutCtl.StopRecord() // 关窗即结束录制（录制态会抑制全部快捷键）
	if a.vaultUnlockOpenFor(vaultOriginSettings) {
		a.cancelVaultUnlock() // 关窗即丢弃设置窗口里的解锁待办
	}
	if a.settingsWin != nil {
		a.settingsWin.Close() // OnClosed 里清引用并重绘主窗口
		return
	}
	a.invalidate()
}

// MainWindowClosed 是主窗口的关闭回调（main 里 win.OnClosed 挂接）：设置窗口改成
// 独立窗口后不再作为 Cocoa 子窗口随主窗口关闭，这里手动联动——否则关完主窗口
// 应用只剩一个设置窗口悬着（macOS 关完全部窗口也不退出）。
func (a *App) MainWindowClosed() {
	a.lockVault("") // 关主窗口即锁定密码库并清剪贴板
	a.closeSettingsWindow()
}
