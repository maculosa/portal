package shell

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"portal/internal/platform"
	"portal/internal/ui/design"
	"portal/internal/ui/widget"
)

// appAutoLabel 是设置页里「自动」选项的显示文本：按识别顺序取第一项。
const appAutoLabel = "自动"

// settingsNavWidth 是设置窗口左侧分类列表的宽度（DIP）。
const settingsNavWidth = 190

// settingsSub 是分类里的一个小节：可选的小标题 + 说明 + 控件。
// 单小节的分类（个人偏好、资产归属）通常不给小标题，避免与分类名重复；
// 需要表达二级层级时（通用设置 · 基础设置）仍给标题。
// action 挂在小标题右侧，承载该小节里常驻会碍事的破坏性动作（如删除密码库）。
type settingsSub struct {
	title  string            // 小节标题；空则不占一行
	hint   string            // 小节说明
	body   func(*ui.Context) // 小节的控件
	action func(*ui.Context) // 小标题右侧的动作（可选）
}

// settingsSection 是设置窗口里的一个分类：左侧列表项 + 右侧内容（若干小节）。
type settingsSection struct {
	id     string            // 分类标识（会话态记住选中项）
	label  string            // 分类名（左侧列表与右侧标题共用）
	icon   *ui.SVG           // 左侧列表项前的图标（装饰）
	hint   string            // 右侧标题下的一句说明
	action func(*ui.Context) // 标题右侧的动作（可选，如「全部恢复默认」）
	subs   []settingsSub     // 右侧的小节，按顺序排列
}

// settingsSections 返回设置分类表：新增设置项 = 这里加一项（或加一个小节）+ 内容构建函数。
func (a *App) settingsSections() []settingsSection {
	return []settingsSection{
		{
			id: "prefs", label: "个人偏好", icon: prefsIcon,
			hint: "本机使用习惯：打开项目目录时用哪个外部应用，以及任务结束是否发系统通知。",
			subs: []settingsSub{
				{
					title: "默认应用",
					hint:  "「在终端中打开」与「在编辑器中打开」使用的应用；候选来自本机自动识别，默认按优先级自动选择。",
					body:  a.appSettingBody,
				},
				{
					title: "任务通知",
					hint: "任务运行结束时发系统通知，内容含任务名、耗时与退出码；" +
						"正看着该任务的输出且窗口在前台时不打扰。",
					body: a.notifySettingBody,
				},
			},
		},
		{
			id: "general", label: "通用设置", icon: slidersIcon,
			hint: "界面外观等通用选项；改动立即生效，不需要重启。",
			subs: []settingsSub{
				{
					title: "基础设置",
					hint:  "主题决定 Portal 的配色；「跟随系统」会随 macOS 的浅色 / 深色外观切换。",
					body:  a.themeSettingBody,
				},
			},
		},
		{
			id: "owners", label: "资产归属", icon: ownersIcon,
			hint: "项目「所属」与服务器「所属公司」共用的清单；只在这里维护，两处只能从中选择。",
			subs: []settingsSub{{body: a.ownerSettingBody}},
		},
		{
			id: "vault", label: "密码库", icon: lockIcon,
			hint: "密码只在本机以密文保存；解锁状态决定能否读取。",
			subs: []settingsSub{
				{title: "状态", body: a.vaultStatusBody},
				{title: "主密码", body: a.vaultMasterBody},
				{title: "闲置自动锁定", body: a.vaultAutoLockBody},
				{title: "危险动作", body: a.vaultDangerBody, action: a.vaultDangerAction},
			},
		},
		{
			id: "backup", label: "备份与导出", icon: backupIcon,
			hint: "把数据带出去：导出为本地 JSON 文件，或整库备份到坚果云。",
			subs: []settingsSub{
				{
					title: "导出到本地文件",
					hint: "保存位置在系统「另存为」对话框中选。密码只在系统钥匙串里，默认不导出；" +
						"勾选「包含密码」会以明文写入文件，导出前会再确认。",
					body: a.exportSettingBody,
				},
				{
					title: "坚果云备份（WebDAV）",
					hint: "账号填坚果云注册邮箱；密码填在坚果云" +
						"「账户信息 → 安全选项 → 第三方应用管理」里生成的应用密码（不是登录密码）。" +
						"备份由元数据与加密密码库两个文件组成，云端无法读取密码。",
					body:   a.nutstoreSettingBody,
					action: a.nutstorePasswordAction,
				},
			},
		},
		{
			id: "keys", label: "快捷键", icon: keyboardIcon,
			hint:   "改动即时生效，各处的键位提示会自动跟随；Esc 是「取消」语义，不参与自定义。",
			action: a.shortcutHead,
			subs:   a.shortcutSubs(),
		},
		{
			id: "about", label: "关于 Portal", icon: aboutIcon,
			hint: "版本、数据位置、密码库位置与本机统计。",
			subs: []settingsSub{{body: a.aboutSettingBody}},
		},
	}
}

// settingsSectionOf 返回指定分类；不存在（或还没选过）时返回 nil。
func (a *App) settingsSectionOf(id string) *settingsSection {
	sections := a.settingsSections()
	for i := range sections {
		if sections[i].id == id {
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
	if a.shortcutRecord == "" && !a.vaultUnlockOpenFor(vaultOriginSettings) &&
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
	bar := c.TitleBar()
	if bar.Height <= 0 {
		return
	}
	ui.Row(c).FillWidth().Height(bar.Height).Shrink(0).DragWindow()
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
	if a.settingsSectionOf(a.settingsSection) == nil {
		a.settingsSection = sections[0].id // 首次打开落在第一个分类
	}
	var sb *ui.Element
	widget.WithNeutralSelection(c, func() {
		sb = ui.Sidebar(c, &a.settingsSection, func() {
			for _, sec := range sections {
				// 文本是分类名；无障碍名加前缀，避免与右侧内容里的同名文字混淆。
				item := ui.SidebarItem(c, sec.id, sec.icon, sec.label).Label("设置分类：" + sec.label)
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
	if sb.Changed() && a.settingsSection == "onboard" {
		a.postMain(func() {
			a.store.SetOnboarded()
			_ = a.store.Save()
			a.replayOnboard()
		})
	}
	// 离开「快捷键」分类时结束录制：录制态会抑制全部快捷键，留着会让人莫名其妙。
	if a.settingsSection != "keys" {
		a.shortcutRecord = ""
	}
}

// settingsSectionBody 构建右侧内容：分类名 + 说明 + 该分类的各小节，
// 底部是该分类的动作（如「全部恢复默认」），与微信设置的底部按钮位置一致。
func (a *App) settingsSectionBody(c *ui.Context) {
	t := c.Theme()
	sec := a.settingsSectionOf(a.settingsSection)
	if sec == nil {
		return
	}
	ui.Column(c).Gap(20).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, sec.label).FontSize(18).Bold()
			ui.Text(c, sec.hint).FontSize(12).TextColor(t.TextMuted)
		})
		for _, sub := range sec.subs {
			ui.Column(c).Gap(12).Children(func() {
				if sub.title != "" {
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						ui.Text(c, sub.title).FontSize(13).Bold()
						ui.Spacer(c)
						if sub.action != nil {
							sub.action(c)
						}
					})
				}
				if sub.hint != "" {
					ui.Text(c, sub.hint).FontSize(12).TextColor(t.TextMuted)
				}
				sub.body(c)
			})
		}
		// 分类动作放在底部（如快捷键页的「全部恢复默认」）。
		if sec.action != nil {
			sec.action(c)
		}
	})
}

// appSettingBody 构建「个人偏好 · 默认应用」的控件：终端与编辑器各占半行。
func (a *App) appSettingBody(c *ui.Context) {
	widget.FormGrid(c, a.appSettingField(c, platform.AppTerminal), a.appSettingField(c, platform.AppEditor))
}

// notifySettingBody 构建「个人偏好 · 任务通知」的开关：默认开启，改动即时落盘。
func (a *App) notifySettingBody(c *ui.Context) {
	on := !a.store.Settings().TaskNotifyOff
	if ui.Checkbox(c, &on, "任务结束时发送系统通知").Label("任务结束时发送系统通知").Changed() {
		a.setTaskNotify(on)
	}
}

// themeSettingBody 构建「通用设置 · 基础设置 · 主题」的下拉：
// 显示值每帧由已存设置推导，选择后立即应用并落盘。
func (a *App) themeSettingBody(c *ui.Context) {
	value := themeLabel(themeChoice(a.store.Settings().Theme))
	widget.FormGrid(c, widget.FormField{Label: "主题", Span: 6, Input: true, Build: func() {
		if ui.Select(c, &value, themeOptions).Label("主题").FillWidth().Changed() {
			a.setTheme(themeChoiceOfLabel(value))
		}
	}})
}

// ownerSettingBody 构建「资产归属」的控件。
func (a *App) ownerSettingBody(c *ui.Context) {
	a.ownerSettingRows(c)
}

// exportSettingBody 构建「备份与导出 · 导出到本地文件」的控件。
func (a *App) exportSettingBody(c *ui.Context) {
	kinds := a.exportKinds()
	ui.Column(c).Gap(12).Children(func() {
		for _, kind := range kinds {
			a.exportSettingRow(c, kind)
		}
	})
}

// nutstoreSettingBody 构建「备份与导出 · 坚果云备份」的控件。
func (a *App) nutstoreSettingBody(c *ui.Context) {
	a.nutstoreSettingRows(c)
}

// aboutSettingBody 构建「关于 Portal」的控件：名称与版本、一句话说明、
// 本机统计、数据文件位置与「在访达中显示」。
func (a *App) aboutSettingBody(c *ui.Context) {
	t := c.Theme()
	path := a.store.Path()
	vaultPath := filepath.Join(a.store.Dir(), vaultFileName)
	ui.Column(c).Gap(12).Children(func() {
		a.aboutUpdateRows(c)
		ui.Text(c, "本机的项目、服务器与账号资产管理工具；数据只存在本机，"+
			"需要时可用「备份与导出」带出去。").
			FontSize(12).TextColor(t.TextMuted)
		ui.Textf(c, "当前管理 %d 个项目 / %d 台服务器 / %d 个账号。",
			len(a.store.Projects()), len(a.store.Servers()), len(a.store.Accounts())).
			FontSize(12).TextColor(t.TextMuted)
		ui.Text(c, a.aboutVaultStateText()).FontSize(12).TextColor(t.TextMuted)
		// 路径是只读信息：label 在上、值在下，长路径有整行可省略显示。
		widget.FormGrid(c,
			widget.FormField{Label: "数据位置", Span: 12, Build: func() {
				ui.Text(c, path).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
			}},
			widget.FormField{Label: "密码库", Span: 12, Build: func() {
				ui.Text(c, vaultPath).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
			}},
		)
		// 用 Row + Spacer 让按钮保持自然宽度（列布局里按钮会拉满整宽）。
		ui.Row(c).Children(func() {
			if a.iconButton(c, buttonSpec{
				icon: folderOpenIcon, text: "在访达中显示", label: "在访达中显示数据目录",
				meaning: "在访达中打开 Portal 的数据目录",
			}).Clicked() {
				if err := a.opener.Open(platform.KindFinder, filepath.Dir(path)); err != nil {
					a.notifySettingsError("打开失败：" + err.Error())
				}
			}
			ui.Spacer(c)
		})
	})
}

// aboutVaultStateText 返回关于页密码库一行的状态说明。
func (a *App) aboutVaultStateText() string {
	switch {
	case a.vaultBroken != nil:
		return "已创建，但文件无法读取；请从「备份与导出」恢复，或删除后重新创建。"
	case a.vault == nil:
		return "未创建，密码仍存系统钥匙串。"
	case a.vault.Locked():
		return "已锁定，密码以密文保存。"
	default:
		return "已解锁，密码以密文保存。"
	}
}

// appVersion 返回 mygo 打包注入的应用版本（与 Info.plist、mygo.json 的 version 一致）；
// 本地开发未注入时回落为 "dev"。
func appVersion() string {
	v := mygo.App.Version()
	if v == "" {
		return "dev"
	}
	return v
}

// settingsRowLabelWidth 是设置窗口里仍按行式排布的动作行（导出勾选、备份状态）的行首标签宽度，
// 让同一小节里各行的控件纵向对齐。
const settingsRowLabelWidth = 64

// nutstoreSettingRows 构建「坚果云备份」小节的控件：账号、应用密码、立即备份、
// 每天自动备份与云端备份列表。账号与密码按 12 列栅格半行/整行摆放。
func (a *App) nutstoreSettingRows(c *ui.Context) {
	t := c.Theme()
	widget.FormGrid(c,
		widget.FormField{Label: "账号", Span: 5, Input: true, Build: func() {
			if ui.TextInput(c, &a.nutstoreAccount).Placeholder("坚果云注册邮箱").
				Label("坚果云账号").FillWidth().Changed() {
				a.saveNutstoreAccount() // 改动即落盘（与项目名称等输入同一约定）
			}
		}},
		widget.FormField{Label: "应用密码", Span: 7, Input: true, Build: func() {
			a.nutstorePasswordRow(c)
		}},
	)

	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		if a.iconButton(c, buttonSpec{
			icon: archiveIcon, text: "立即备份", label: "立即备份到坚果云",
			meaning: "现在把数据备份到坚果云",
		}).Disabled(!a.nutstoreReady() || a.backup.running).Clicked() {
			a.backupNow()
		}
		fieldHint(c, a.backupStatusText())
	})
	ui.Text(c, "密码库以密文一并上传，云端无法读取；没创建密码库时只上传元数据。"+
		"旧版备份可能含明文密码，恢复后请删除云端旧文件。").
		FontSize(12).TextColor(t.TextMuted).Wrap()

	autoBackup := a.store.Settings().NutstoreAutoBackup
	if ui.Checkbox(c, &autoBackup, "每天自动备份").Label("每天自动备份到坚果云").Changed() {
		a.setNutstoreAutoBackup(autoBackup)
	}

	// 用 Row + Spacer 让按钮保持自然宽度（列布局里按钮会拉满整宽）。
	ui.Row(c).Children(func() {
		if a.iconButton(c, buttonSpec{
			icon: historyIcon, text: "查看云端备份", label: "查看坚果云上的备份",
			meaning: "列出坚果云上的历史备份",
		}).Disabled(!a.nutstoreReady() || a.backup.listLoading).Clicked() {
			a.loadBackupList()
		}
		ui.Spacer(c)
	})
	a.backupListRows(c)
}

// nutstorePasswordAction 构建「坚果云备份」小节标题右侧的 ⋯：清除应用密码收在这里，
// 没有已保存的密码时不出现按钮（清除前仍会二次确认）。
func (a *App) nutstorePasswordAction(c *ui.Context) {
	if !a.secrets.Available() || !a.hasNutstorePassword() {
		return
	}
	overflowMenu(c, "更多坚果云操作", "更多坚果云操作", func(m *ui.Menu) {
		if m.Item("清除坚果云应用密码").Chosen() {
			a.askConfirm("清除密码", "确定清除坚果云应用密码吗？清除后需重新保存才能恢复。", "清除", func() {
				a.clearNutstorePassword()
			})
		}
	})
}

// nutstorePasswordRow 构建应用密码的输入框与保存 / 复制两个动作（清除收在小节标题的 ⋯ 里）。
// 与服务器密码同一套语义（草稿只在内存，点「保存密码」才进钥匙串），
// 但提示留在设置窗口里；label 由外层的栅格字段提供。
func (a *App) nutstorePasswordRow(c *ui.Context) {
	available := a.secrets.Available()
	has := a.hasNutstorePassword()
	ui.Column(c).Gap(design.SpaceSM).Children(func() {
		ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &a.backup.passwordDraft).Password().
				Placeholder("输入后点「保存密码」").Label("输入坚果云应用密码").
				Font("monospace").Grow(1).MinWidth(0).Disabled(!available)
			if a.iconButton(c, buttonSpec{
				icon: saveIcon, text: "保存密码", label: "保存坚果云应用密码",
				meaning: "保存坚果云应用密码到系统钥匙串",
			}).Disabled(!available || a.backup.passwordDraft == "").Clicked() {
				a.saveNutstorePassword()
			}
			if a.iconButton(c, buttonSpec{
				icon: copyIcon, text: "复制密码", label: "复制坚果云应用密码",
				meaning: "复制已保存的坚果云应用密码",
			}).Disabled(!available || !has).Clicked() {
				a.copyNutstorePassword(c)
			}
		})
		if !available {
			fieldHint(c, "当前平台不支持系统钥匙串，密码请用系统工具管理")
		}
	})
}

// backupListRows 构建云端备份列表：加载中、空列表与每一行（文件名 + 大小时间 + 恢复）。
func (a *App) backupListRows(c *ui.Context) {
	t := c.Theme()
	switch {
	case a.backup.listLoading:
		ui.Text(c, "正在读取云端备份…").FontSize(12).TextColor(t.TextMuted)
		return
	case !a.backup.listLoaded:
		return // 还没点「查看云端备份」
	case len(a.backup.list) == 0:
		ui.Text(c, "云端还没有备份").FontSize(12).TextColor(t.TextMuted)
		return
	}
	for _, e := range a.backup.list {
		f := e.Document
		meta := backupFileMeta(f)
		if e.Vault != nil {
			if meta != "" {
				meta += " · "
			}
			meta += "含加密密码库"
		} else {
			if meta != "" {
				meta += " · "
			}
			meta += "不含密码库"
		}
		ui.Row(c).Key(f.Name).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, f.Name).FontSize(12)
			fieldHint(c, meta)
			ui.Spacer(c)
			if a.iconButton(c, buttonSpec{
				icon: undoIcon, text: "恢复", label: "从 " + f.Name + " 恢复",
				meaning: "用这份云端备份覆盖本地数据",
			}).Disabled(a.backup.restoring).Clicked() {
				a.restoreBackup(f.Name)
			}
		})
	}
}

// backupFileMeta 返回列表行里的小字：文件大小与云端修改时间。
func backupFileMeta(f platform.RemoteFile) string {
	var parts []string
	if f.Size > 0 {
		parts = append(parts, fmt.Sprintf("%.1f KB", float32(f.Size)/1024))
	}
	if !f.Modified.IsZero() {
		parts = append(parts, f.Modified.Local().Format("2006-01-02 15:04"))
	}
	return strings.Join(parts, " · ")
}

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
	a.shortcutRecord = "" // 关窗即结束录制（录制态会抑制全部快捷键）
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

// ownerSettingRows 构建归属清单：条目 chip（× 移除）、输入框回车添加。
// 移除仍被引用的条目先二次确认；已有数据不清洗（保留原值）。
func (a *App) ownerSettingRows(c *ui.Context) {
	t := c.Theme()
	owners := a.store.Owners()
	if len(owners) == 0 {
		ui.Text(c, "清单为空，先在下方添加").FontSize(12).TextColor(t.TextMuted)
	}
	remove := -1
	ui.Row(c).Gap(6).Children(func() {
		for i, name := range owners {
			ui.Row(c).Key(name).Gap(6).AlignItems(ui.Center).Padding(3, 10).Radius(999).Background(t.Surface).Children(func() {
				ui.Text(c, name).FontSize(12)
				// × 是自绘图标按钮：内边距与圆角让焦点环有可识别的形状，也放大点击区域。
				if a.iconOnlyButton(c, closeIcon, "", "移除归属 "+name, "移除归属 "+name).
					Padding(design.SpaceXXS, design.SpaceXS).MinWidth(18).MinHeight(18).
					Radius(design.RadiusSM).Clicked() {
					remove = i
				}
			})
		}
	})
	if remove >= 0 {
		a.askRemoveOwner(owners[remove])
	}
	if input := ui.TextInput(c, &a.ownerDraft).Placeholder("输入归属名后回车添加").Label("添加归属").Width(220); input.Submitted() {
		a.addOwner(a.ownerDraft)
	}
}

// addOwner 把输入草稿加进归属清单并落盘；空串、重名或占位文本时提示。
func (a *App) addOwner(name string) {
	a.ownerDraft = ""
	name = strings.TrimSpace(name)
	if name == ownerUnsetLabel {
		a.notifySettingsError("「" + ownerUnsetLabel + "」是下拉里的空值占位，不能作为归属名")
		return
	}
	if !a.store.AddOwner(name) {
		a.notifySettingsError("归属名不能为空或在清单中已存在：" + name)
		return
	}
	a.persist()
	a.notifySettingsSuccess("已添加归属：" + name)
}

// askRemoveOwner 从清单移除归属：仍被项目 / 服务器使用时先二次确认
// （已有数据保留原值，重新添加同名条目即可恢复可选）。
func (a *App) askRemoveOwner(name string) {
	projects, servers := a.store.OwnerUsage(name)
	if projects == 0 && servers == 0 {
		a.removeOwner(name)
		return
	}
	msg := "确定从清单移除「" + name + "」吗？"
	if projects > 0 || servers > 0 {
		msg += "已有 " + ownerUsageText(projects, servers) +
			"使用它；移除后它们的归属保留原值（不再出现在清单里），重新添加同名条目即可恢复选择。"
	}
	a.askConfirm("移除归属", msg, "移除", func() { a.removeOwner(name) })
}

// ownerUsageText 返回引用计数的说明，如「2 个项目 / 1 台服务器」。
func ownerUsageText(projects, servers int) string {
	var parts []string
	if projects > 0 {
		parts = append(parts, fmt.Sprintf("%d 个项目", projects))
	}
	if servers > 0 {
		parts = append(parts, fmt.Sprintf("%d 台服务器", servers))
	}
	return strings.Join(parts, " / ")
}

// removeOwner 从清单移除归属并落盘。
func (a *App) removeOwner(name string) {
	if !a.store.RemoveOwner(name) {
		return
	}
	a.persist()
	a.notifySettingsSuccess("已移除归属：" + name)
}

// exportSettingRow 构建一项导出设置：标签（左）、包含密码开关与导出按钮（右）与条目数小字。
// 条目数为 0 时按钮禁用并改显示空库提示。kind.toggle 非空的行才有会话级「包含密码」开关。
func (a *App) exportSettingRow(c *ui.Context, kind exportKind) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, kind.rowLabel).Width(settingsRowLabelWidth).Shrink(0)
		includeSecrets := false
		if kind.toggle != nil {
			ui.Checkbox(c, kind.toggle, "包含密码").Label(kind.title + "包含密码")
			includeSecrets = *kind.toggle
		}
		if a.iconButton(c, buttonSpec{
			icon: downloadIcon, text: "导出", label: kind.title, meaning: kind.title,
		}).Disabled(kind.total == 0).Clicked() {
			a.exportLibrary(kind, includeSecrets)
		}
		if kind.total == 0 {
			fieldHint(c, kind.emptyMsg)
			return
		}
		ui.Text(c, fmt.Sprintf("共 %d %s", kind.total, kind.countUnit)).FontSize(12).TextColor(t.TextMuted)
	})
}

// appSettingField 构建一项应用设置：label 在上、下拉在下，说明垫在控件下方。
// 下拉的显示值每帧由设置推导（设置是唯一来源），选择后立即落盘。
func (a *App) appSettingField(c *ui.Context, kind platform.AppKind) widget.FormField {
	label := kindAppLabel(kind)
	options := append([]string{appAutoLabel}, appNames(a.appList(kind))...)
	value := a.appSettingLabel(kind)

	return widget.FormField{Label: label, Span: 6, Input: true, Build: func() {
		sel := ui.Select(c, &value, options).Label(label + "应用").FillWidth()
		if sel.Changed() {
			a.applyAppSetting(kind, value)
		}
		fieldHint(c, a.appSettingHint(kind))
	}}
}

// appSettingLabel 返回设置页下拉应显示的文本：
// 设置值为空或不在候选表内时显示「自动（当前生效名）」，让用户看到自动会选谁；
// 否则显示对应应用名。
func (a *App) appSettingLabel(kind platform.AppKind) string {
	id := a.appSettingID(kind)
	if id != "" {
		for _, choice := range a.appList(kind) {
			if choice.ID == id {
				return choice.Name
			}
		}
	}
	// 空值或旧的非法值都等同自动（打开时按候选表第一项解析）
	return appAutoLabel + "（" + a.currentAppChoice(kind).Name + "）"
}

// appSettingHint 返回设置项下方的说明：应用用途。
func (a *App) appSettingHint(kind platform.AppKind) string {
	if kind == platform.AppEditor {
		return "用于打开文档与项目目录"
	}
	return "用于远端命令、ssh 会话与新终端窗口"
}

// applyAppSetting 处理设置页的选择：名字反查 ID 落盘；「自动」清空设置。
func (a *App) applyAppSetting(kind platform.AppKind, value string) {
	if value == appAutoLabel {
		if a.appSettingID(kind) != "" {
			a.saveAppSetting(kind, "")
			a.notifySettingsSuccess(kindAppLabel(kind) + "已切换为自动选择")
		}
		return
	}
	for _, choice := range a.appList(kind) {
		if choice.Name != value {
			continue
		}
		// 与当前生效项一致时不写入：未设置时选到「自动生效的那一项」也属于此列。
		if a.currentAppChoice(kind).ID == choice.ID {
			return
		}
		a.saveAppSetting(kind, choice.ID)
		a.notifySettingsSuccess(kindAppLabel(kind) + "已切换：" + choice.Name)
		return
	}
}

// appSettingID 返回某类已保存的应用 ID（空表示自动）。
func (a *App) appSettingID(kind platform.AppKind) string {
	if kind == platform.AppEditor {
		return a.store.Settings().Editor
	}
	return a.store.Settings().Terminal
}

// saveAppSetting 保存某类的应用选择并落盘。
func (a *App) saveAppSetting(kind platform.AppKind, id string) {
	if kind == platform.AppEditor {
		a.store.SetEditorApp(id)
	} else {
		a.store.SetTerminalApp(id)
	}
	a.persist()
}
