package shell

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"portal/core"
)

// appAutoLabel 是设置页里「自动」选项的显示文本：按识别顺序取第一项。
const appAutoLabel = "自动"

// settingsWinTitle 是设置窗口的标题（显示在系统标题栏）。
const settingsWinTitle = "设置"

// settingsNavWidth 是设置窗口左侧分类列表的宽度（DIP）。
const settingsNavWidth = 190

// settingsSection 是设置窗口里的一个分类：左侧列表项 + 右侧内容。
type settingsSection struct {
	id    string            // 分类标识（会话态记住选中项）
	label string            // 分类名（左侧列表与右侧标题共用）
	hint  string            // 右侧标题下的一句说明
	body  func(*ui.Context) // 右侧的控件
}

// settingsSections 返回设置分类表：新增设置项 = 这里加一项 + 一个内容构建函数。
func (a *App) settingsSections() []settingsSection {
	return []settingsSection{
		{
			id: "apps", label: "外部应用", body: a.appSettingBody,
			hint: "「在终端中打开」与「在编辑器中打开」使用的应用；候选来自本机自动识别，默认按优先级自动选择。",
		},
		{
			id: "owners", label: "归属", body: a.ownerSettingBody,
			hint: "项目「所属」与服务器「所属公司」共用的清单；只在这里维护，两处只能从中选择。",
		},
		{
			id: "export", label: "导出", body: a.exportSettingBody,
			hint: "把服务器与账号数据导出为 JSON 文件，保存位置在系统「另存为」对话框中选。" +
				"密码只在系统钥匙串里，默认不导出；勾选「包含密码」会以明文写入文件，导出前会再确认。",
		},
		{
			id: "nutstore", label: "坚果云备份", body: a.nutstoreSettingBody,
			hint: "把整库数据备份到坚果云（WebDAV）。账号填坚果云注册邮箱；密码填在坚果云" +
				"「账户信息 → 安全选项 → 第三方应用管理」里生成的应用密码（不是登录密码）。",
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

// settingsView 构建设置窗口：左侧分类列表 + 右侧该分类的内容。
// 窗口用系统标题栏（设置是被动查看的次要窗口，标准形态就够），Esc 关闭窗口；
// 右侧内容区随窗口高度滚动。
func (a *App) settingsView(c *ui.Context) {
	if c.Shortcut(0, ui.KeyEscape) {
		a.closeSettingsWindow()
	}
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		a.settingsNav(c)
		ui.Scroll(c).Grow(1).MinWidth(0).Padding(24, 28).Children(func() {
			a.settingsSectionBody(c)
		})
	})
	// 设置里的动作（切换应用、增删归属、导出、备份）产生的提示显示在本窗口。
	a.flushSettingsPending(c)
}

// settingsNav 构建左侧分类列表：选中项即右侧显示的分类。
func (a *App) settingsNav(c *ui.Context) {
	sections := a.settingsSections()
	if a.settingsSectionOf(a.settingsSection) == nil {
		a.settingsSection = sections[0].id // 首次打开落在第一个分类
	}
	ui.Sidebar(c, &a.settingsSection, func() {
		for _, sec := range sections {
			// 文本是分类名；无障碍名加前缀，避免与右侧内容里的同名文字混淆。
			ui.SidebarItem(c, sec.id, nil, sec.label).Label("设置分类：" + sec.label)
		}
	}).Width(settingsNavWidth).BorderWidth(0, 1, 0, 0).BorderColor(c.Theme().Border).Label("设置分类")
}

// settingsSectionBody 构建右侧内容：分类名 + 说明 + 该分类的控件。
func (a *App) settingsSectionBody(c *ui.Context) {
	t := c.Theme()
	sec := a.settingsSectionOf(a.settingsSection)
	if sec == nil {
		return
	}
	ui.Column(c).Gap(16).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, sec.label).FontSize(18).Bold()
			ui.Text(c, sec.hint).FontSize(12).TextColor(t.TextMuted)
		})
		sec.body(c)
	})
}

// appSettingBody 构建「外部应用」分类的控件。
func (a *App) appSettingBody(c *ui.Context) {
	ui.Column(c).Gap(12).Children(func() {
		a.appSettingRow(c, core.AppTerminal)
		a.appSettingRow(c, core.AppEditor)
	})
}

// ownerSettingBody 构建「归属」分类的控件。
func (a *App) ownerSettingBody(c *ui.Context) {
	a.ownerSettingRows(c)
}

// exportSettingBody 构建「导出」分类的控件。
func (a *App) exportSettingBody(c *ui.Context) {
	kinds := a.exportKinds()
	ui.Column(c).Gap(12).Children(func() {
		a.exportSettingRow(c, kinds[0], &a.exportServersSecrets)
		a.exportSettingRow(c, kinds[1], &a.exportAccountsSecrets)
	})
}

// nutstoreSettingBody 构建「坚果云备份」分类的控件。
func (a *App) nutstoreSettingBody(c *ui.Context) {
	a.nutstoreSettingRows(c)
}

// nutstoreLabelWidth 是坚果云卡片里行首标签的固定宽度，让各行的控件纵向对齐。
const nutstoreLabelWidth = 64

// nutstoreSettingRows 构建「坚果云备份」分区的控件：账号、应用密码、立即备份、
// 每天自动备份与云端备份列表。行内布局（标签 + 控件同行）比 Form/Field 省一行高度，
// 让四张卡片在默认窗口高度里一屏放得下。
func (a *App) nutstoreSettingRows(c *ui.Context) {
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "账号").Width(nutstoreLabelWidth).Shrink(0)
		if ui.TextInput(c, &a.nutstoreAccount).Placeholder("坚果云注册邮箱").
			Label("坚果云账号").Width(220).Changed() {
			a.saveNutstoreAccount() // 改动即落盘（与项目名称等输入同一约定）
		}
	})
	a.nutstorePasswordRow(c)

	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Checkbox(c, &a.backup.includeSecrets, "包含密码").Label("备份包含密码").Shrink(0)
		if ui.Button(c, "立即备份").Label("立即备份到坚果云").
			Disabled(!a.nutstoreReady() || a.backup.running).Clicked() {
			a.backupNow()
		}
		fieldHint(c, a.backupStatusText())
	})

	autoBackup := a.store.Settings().NutstoreAutoBackup
	if ui.Checkbox(c, &autoBackup, "每天自动备份").Label("每天自动备份到坚果云").Changed() {
		a.setNutstoreAutoBackup(autoBackup)
	}

	// 用 Row + Spacer 让按钮保持自然宽度（列布局里按钮会拉满整宽）。
	ui.Row(c).Children(func() {
		if ui.Button(c, "查看云端备份").Label("查看坚果云上的备份").
			Disabled(!a.nutstoreReady() || a.backup.listLoading).Clicked() {
			a.loadBackupList()
		}
		ui.Spacer(c)
	})
	a.backupListRows(c)
}

// nutstorePasswordRow 构建应用密码一行：标签 + 输入框 + 保存 / 复制 / 清除。
// 与服务器密码同一套语义（草稿只在内存，点「保存密码」才进钥匙串），
// 但提示留在设置窗口里。
func (a *App) nutstorePasswordRow(c *ui.Context) {
	available := a.secrets.Available()
	has := a.hasNutstorePassword()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "应用密码").Width(nutstoreLabelWidth).Shrink(0)
		ui.TextInput(c, &a.backup.passwordDraft).Password().
			Placeholder("输入后点「保存密码」").Label("输入坚果云应用密码").
			Font("monospace").Width(150).Disabled(!available)
		if ui.Button(c, "保存密码").Label("保存坚果云应用密码").
			Disabled(!available || a.backup.passwordDraft == "").Clicked() {
			a.saveNutstorePassword()
		}
		if ui.Button(c, "复制密码").Label("复制坚果云应用密码").
			Disabled(!available || !has).Clicked() {
			a.copyNutstorePassword(c)
		}
		if ui.Button(c, "清除密码").Label("清除坚果云应用密码").
			Disabled(!available || !has).Clicked() {
			a.askConfirm("清除密码", "确定清除坚果云应用密码吗？清除后需重新保存才能恢复。", "清除", func() {
				a.clearNutstorePassword()
			})
		}
	})
	if !available {
		fieldHint(c, "当前平台不支持系统钥匙串，密码请用系统工具管理")
	}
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
	for _, f := range a.backup.list {
		ui.Row(c).Key(f.Name).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, f.Name).FontSize(12)
			fieldHint(c, backupFileMeta(f))
			ui.Spacer(c)
			if ui.Button(c, "恢复").Label("从 " + f.Name + " 恢复").
				Disabled(a.backup.restoring).Clicked() {
				a.restoreBackup(f.Name)
			}
		})
	}
}

// backupFileMeta 返回列表行里的小字：文件大小与云端修改时间。
func backupFileMeta(f core.RemoteFile) string {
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
// 宽度要放下左侧分类列表（190）与右侧内容（含坚果云那行的输入框与三个按钮），
// 高度按内容最高的一类（坚果云备份）留出余量；内容区仍是 ui.Scroll。
const (
	settingsWindowWidth  = 760
	settingsWindowHeight = 620
)

// showSettingsWindow 创建并显示设置窗口（生产实现）。窗口是单例：打开期间再点入口
// 只把它带到前台（见 openSettingsWindow）；关闭后引用由 OnClosed 清空。
// 挂在主窗口之上（Parent），主窗口关闭时一并关闭。
func (a *App) showSettingsWindow() {
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:     settingsWinTitle,
		Width:     settingsWindowWidth,
		Height:    settingsWindowHeight,
		MinWidth:  620,
		MinHeight: 420,
		// 记住窗口上次的位置与大小（与主窗口一样按 StateKey 恢复）。
		StateKey: "settings",
		// 挂在主窗口之上，避免被主窗口盖住后找不到。
		Parent:  a.win,
		Content: ui.View(a.settingsView),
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
	if a.settingsWin != nil {
		a.settingsWin.Close() // OnClosed 里清引用并重绘主窗口
		return
	}
	a.invalidate()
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
				if ui.ButtonBase(c).Children(func() {
					ui.Text(c, "×").FontSize(12).TextColor(t.TextMuted)
				}).Clicked() {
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
		a.notifyInSettings("「" + ownerUnsetLabel + "」是下拉里的空值占位，不能作为归属名")
		return
	}
	if !a.store.AddOwner(name) {
		a.notifyInSettings("归属名不能为空或在清单中已存在：" + name)
		return
	}
	a.persist()
	a.notifyInSettings("已添加归属：" + name)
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
	a.notifyInSettings("已移除归属：" + name)
}

// exportSettingRow 构建一项导出设置：标签、包含密码开关、导出按钮与条目数小字；
// 条目数为 0 时按钮禁用并改显示空库提示。secrets 是这一行的会话级开关。
func (a *App) exportSettingRow(c *ui.Context, kind exportKind, secrets *bool) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, kind.rowLabel).Width(64).Shrink(0)
		ui.Checkbox(c, secrets, "包含密码").Label(kind.title + "包含密码")
		if ui.Button(c, "导出").Label(kind.title).Disabled(kind.total == 0).Clicked() {
			a.exportLibrary(kind, *secrets)
		}
		if kind.total == 0 {
			fieldHint(c, kind.emptyMsg)
			return
		}
		ui.Text(c, fmt.Sprintf("共 %d %s", kind.total, kind.countUnit)).FontSize(12).TextColor(t.TextMuted)
	})
}

// appSettingRow 构建一项应用设置：标签、下拉（含「自动」）与当前生效说明。
// 下拉的显示值每帧由设置推导（设置是唯一来源），选择后立即落盘。
func (a *App) appSettingRow(c *ui.Context, kind core.AppKind) {
	label := kindAppLabel(kind)
	options := append([]string{appAutoLabel}, appNames(a.appList(kind))...)
	value := a.appSettingLabel(kind)

	ui.Column(c).Gap(6).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).Width(64).Shrink(0)
			sel := ui.Select(c, &value, options).Label(label + "应用").Width(200)
			if sel.Changed() {
				a.applyAppSetting(kind, value)
			}
		})
		fieldHint(c, a.appSettingHint(kind))
	})
}

// appSettingLabel 返回设置页下拉应显示的文本：
// 设置值为空或不在候选表内时显示「自动（当前生效名）」，让用户看到自动会选谁；
// 否则显示对应应用名。
func (a *App) appSettingLabel(kind core.AppKind) string {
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
func (a *App) appSettingHint(kind core.AppKind) string {
	if kind == core.AppEditor {
		return "用于打开文档与项目目录"
	}
	return "用于远端命令、ssh 会话与新终端窗口"
}

// applyAppSetting 处理设置页的选择：名字反查 ID 落盘；「自动」清空设置。
func (a *App) applyAppSetting(kind core.AppKind, value string) {
	if value == appAutoLabel {
		if a.appSettingID(kind) != "" {
			a.saveAppSetting(kind, "")
			a.notifyInSettings(kindAppLabel(kind) + "已切换为自动选择")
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
		a.notifyInSettings(kindAppLabel(kind) + "已切换：" + choice.Name)
		return
	}
}

// appSettingID 返回某类已保存的应用 ID（空表示自动）。
func (a *App) appSettingID(kind core.AppKind) string {
	if kind == core.AppEditor {
		return a.store.Settings().Editor
	}
	return a.store.Settings().Terminal
}

// saveAppSetting 保存某类的应用选择并落盘。
func (a *App) saveAppSetting(kind core.AppKind, id string) {
	if kind == core.AppEditor {
		a.store.SetEditorApp(id)
	} else {
		a.store.SetTerminalApp(id)
	}
	a.persist()
}
