// 文件：internal/ui/pages/settings/prefs.go
// 功能：「通用」分类的控件（默认应用、任务通知、打开链接），以及「密码库」的自动填充开关。
// 作者：Portal
// 日期：2026-11-16

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// 默认应用设置卡的布局常量（DIP）。窗口宽 ≥ appFieldsTwoColumnMin 时终端与编辑器并排，
// 否则上下堆叠；两种形态下卡片都有宽度上限，避免单选下拉被拉成超长横条。
const (
	appFieldsTwoColumnMin float32 = 1000 // 双列并排的窗口宽度阈值
	appFieldColumnMax     float32 = 380  // 双列时单卡最大宽度
	appFieldStackMax      float32 = 520  // 单列堆叠时单卡最大宽度
	appMiniButtonHeight   float32 = 24   // 卡片内小按钮（管理动作 / 面板行内动作）的高度
)

// appSettingBody 构建「通用 · 默认应用」的控件：终端与编辑器各一张同构设置卡。
// 宽窗（≥ appFieldsTwoColumnMin）并排等宽顶对齐，窄窗上下堆叠；管理面板渲染在所属卡片内部。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func appSettingBody(c *ui.Context, h Host, st Status) {
	width, _ := c.Size()
	if float32(width) >= appFieldsTwoColumnMin {
		ui.Row(c).FillWidth().Gap(design.SpaceLG).AlignItems(ui.Start).Children(func() {
			for _, app := range st.Apps {
				appSettingCard(c, h, app).Grow(1).MinWidth(0).MaxWidth(appFieldColumnMax)
			}
		})
		return
	}
	ui.Column(c).FillWidth().Gap(design.SpaceMD).Children(func() {
		for _, app := range st.Apps {
			appSettingCard(c, h, app).FillWidth().MaxWidth(appFieldStackMax)
		}
	})
}

// appSettingCard 构建一项默认应用的设置卡：label 行（字段名 + 右上角管理动作）、
// 下拉主控件、说明；展开管理面板时面板紧跟说明渲染在卡内，并把卡片描边换成强调色。
// 下拉的显示值每帧由设置推导（设置是唯一来源），选择后立即落盘。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - app：该类应用的下拉快照。
//
// 返回：可继续链式设置宽度约束的卡片元素。
func appSettingCard(c *ui.Context, h Host, app AppSetting) ui.Element {
	t := c.Theme()
	expanded := h.SettingsForm().AppManager == string(app.Kind)
	value := app.Value
	card := ui.Column(c).Key("app-card-" + string(app.Kind)).
		Gap(design.SpaceSM).Padding(design.SpaceMD)
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
			ui.Text(c, app.Label).FontSize(design.FontBody).FontWeight(600).TextColor(t.Text).SingleLine()
			ui.Spacer(c)
			appManageAction(c, h, app, expanded)
		})
		if sel := ui.Select(c, &value, app.Options).Label(app.Label + "应用").FillWidth(); sel.Changed() {
			h.SettingsApplyApp(app.Kind, value)
		}
		mutedHint(c, app.Hint)
		if expanded {
			appManager(c, h, app)
		}
	})
	widget.Tile(card, t, design.RadiusXL)
	if expanded {
		card.BorderColor(t.Accent.Alpha(0.35))
	}
	return card
}

// appManageAction 构建字段右上角的「管理终端 / 管理编辑器」动作：只负责打开该项的管理面板，
// 收起由面板内的「收起」按钮完成。常态为次要色文字，展开态改用强调色提示面板归属。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - app：该项应用的下拉快照；
//   - expanded：该项管理面板当前是否展开。
func appManageAction(c *ui.Context, h Host, app AppSetting, expanded bool) {
	t := c.Theme()
	label := "管理" + app.Label
	btn := ui.ButtonBase(c).Label(label).Shrink(0).MinHeight(appMiniButtonHeight).
		Padding(0, design.SpaceSM).Radius(design.RadiusMD).AlignItems(ui.Center)
	btn.Draw(func(p *ui.Painter, r ui.Rect) {
		switch {
		case btn.Pressed():
			p.Fill(r, t.SurfacePressed, design.RadiusMD)
		case btn.Hovered():
			p.Fill(r, t.SurfaceHover, design.RadiusMD)
		}
	})
	btn.Children(func() {
		color := t.TextMuted
		if expanded {
			color = t.Accent
		}
		ui.Text(c, label).FontSize(design.FontSmall).FontWeight(500).TextColor(color).SingleLine()
	})
	widget.FocusRing(btn, design.RadiusMD)
	if btn.Clicked() {
		form := h.SettingsForm()
		if form.AppManager != string(app.Kind) {
			form.AppManager = string(app.Kind)
		}
	}
}

// appManager 构建「管理终端 / 管理编辑器」面板：渲染在所属卡片内部的托盘（内凹底色 + 描边）。
// 面板含标题行（标题 + 收起）、应用列表（设为默认 / 移除）、底部动作行（恢复自动识别列表、
// 选择本机应用）与说明。面板只覆盖当前展开的那一项，其它项不受影响。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - app：该项应用的下拉快照。
func appManager(c *ui.Context, h Host, app AppSetting) {
	t := c.Theme()
	form := h.SettingsForm()
	tray := ui.Column(c).Key("manage-"+string(app.Kind)).FillWidth().
		Padding(design.SpaceMD).Gap(design.SpaceSM).Margin(design.SpaceXS, 0, 0, 0).
		Background(design.TrackColor(t)).Border(1, t.Border).Radius(design.RadiusLG)
	tray.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
			ui.Text(c, "管理"+app.Label).FontSize(design.FontSmall).FontWeight(600).TextColor(t.Text).SingleLine()
			ui.Spacer(c)
			if appTinyButton(c, "收起", "收起应用管理", false) {
				form.AppManager = ""
			}
		})
		for i, item := range app.Items {
			if i > 0 {
				ui.Divider(c)
			}
			appManagerRow(c, h, app, item)
		}
		if len(app.Items) == 0 {
			mutedHint(c, "列表为空，未指定应用时使用系统默认。")
		}
		appManagerFoot(c, h, app)
		mutedHint(c, "打开系统选择窗口挑选已安装的应用；名称与启动方式自动识别，无需填写路径或参数。")
	})
}

// appManagerRow 构建管理面板里的一个应用行：应用名占满剩余宽度、过长省略；
// 自定义应用带标签，右侧是「设为默认 / 默认」与「移除」两个行内动作。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - app：该项应用的下拉快照；
//   - item：该行的应用条目。
func appManagerRow(c *ui.Context, h Host, app AppSetting, item AppItem) {
	t := c.Theme()
	ui.Row(c).Key(item.ID).FillWidth().MinHeight(design.RowCompact).
		AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
		ui.Text(c, item.Name).FontSize(design.FontSmall).TextColor(t.Text).
			Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
		if item.Custom {
			appTag(c, "自定义")
		}
		text := "设为默认"
		isDefault := app.DefaultID == item.ID
		if isDefault {
			text = "默认"
		}
		if appTinyButton(c, text, "设为默认 "+item.Name, isDefault) {
			h.SettingsDefaultApp(app.Kind, item.ID)
		}
		if appTinyButton(c, "移除", "移除应用 "+item.Name, false) {
			h.SettingsRemoveApp(app.Kind, item.ID)
		}
	})
}

// appManagerFoot 构建管理面板底部动作行：左侧「恢复自动识别列表」（有隐藏项时），
// 右侧主按钮「选择本机应用」（选择进行中显示「等待选择…」并禁用）。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - app：该项应用的下拉快照。
func appManagerFoot(c *ui.Context, h Host, app AppSetting) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
		if app.HasHidden && appTinyButton(c, "恢复自动识别列表", "恢复自动识别列表", false) {
			h.SettingsRestoreApps(app.Kind)
		}
		ui.Spacer(c)
		picking := h.SettingsForm().AppPicking == string(app.Kind)
		text := "选择本机应用"
		if picking {
			text = "等待选择…"
		}
		if h.SettingsButton(c, Button{Icon: plusIcon, Text: text, Label: "添加" + app.Label, Primary: true}).
			Disabled(picking).Clicked() {
			h.SettingsAddApp(app.Kind)
		}
	})
}

// appTinyButton 构建管理面板里的行内文字动作（收起 / 设为默认 / 移除 / 恢复自动识别列表）：
// 无底色、24 高、hover 与 pressed 有浅底，键盘聚焦时画统一焦点环。
//
// 参数：
//   - c：绘制上下文；
//   - text：按钮上显示的文字；
//   - label：无障碍名（读屏与测试定位用）；
//   - disabled：是否禁用。
//
// 返回：按钮本次是否被点击（禁用时恒为 false）。
func appTinyButton(c *ui.Context, text, label string, disabled bool) bool {
	t := c.Theme()
	btn := ui.ButtonBase(c).Label(label).Disabled(disabled).Shrink(0).
		MinHeight(appMiniButtonHeight).Padding(0, design.SpaceSM).
		Radius(design.RadiusMD).AlignItems(ui.Center)
	btn.Draw(func(p *ui.Painter, r ui.Rect) {
		if disabled {
			return
		}
		switch {
		case btn.Pressed():
			p.Fill(r, t.SurfacePressed, design.RadiusMD)
		case btn.Hovered():
			p.Fill(r, t.SurfaceHover, design.RadiusMD)
		}
	})
	btn.Children(func() {
		ui.Text(c, text).FontSize(design.FontSmall).FontWeight(500).TextColor(t.TextMuted).SingleLine()
	})
	widget.FocusRing(btn, design.RadiusMD)
	return !disabled && btn.Clicked()
}

// appTag 构建应用名旁边的「自定义」标签：11 号次要色文字，底色与描边和内容面分层。
//
// 参数：
//   - c：绘制上下文；
//   - text：标签文字。
func appTag(c *ui.Context, text string) {
	t := c.Theme()
	ui.Box(c).Shrink(0).Padding(design.SpaceXXS, design.SpaceSM).Radius(design.RadiusSM).
		Border(1, t.Border).Background(t.Surface).Children(func() {
		ui.Text(c, text).FontSize(design.FontCaption).FontWeight(500).TextColor(t.TextMuted).SingleLine()
	})
}

// notifySettingBody 构建「通用 · 任务通知」的开关：默认开启，改动即时落盘。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func notifySettingBody(c *ui.Context, h Host, st Status) {
	on := st.TaskNotifyOn
	if ui.Checkbox(c, &on, "任务结束时发送系统通知").Label("任务结束时发送系统通知").Changed() {
		h.SettingsSetTaskNotify(on)
	}
}

// linkSettingBody 构建「通用 · 打开链接」的开关：应用内打开，改了立即落盘。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func linkSettingBody(c *ui.Context, h Host, st Status) {
	accountInApp := !st.LinksInBrowser
	if ui.Checkbox(c, &accountInApp, "账号链接在应用内打开").Label("账号链接在应用内打开").Changed() {
		h.SettingsSetLinksInBrowser(!accountInApp)
	}
	panelInApp := !st.PanelLinksInBrowser
	if ui.Checkbox(c, &panelInApp, "服务器面板链接在应用内打开").Label("服务器面板链接在应用内打开").Changed() {
		h.SettingsSetPanelLinksInBrowser(!panelInApp)
	}
}

// autoFillSettingBody 构建「密码库 · 自动填充」的开关：它决定密码能否被填进网页，
// 归在密码库而不是通用里。改了立即落盘。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func autoFillSettingBody(c *ui.Context, h Host, st Status) {
	fill := st.AutoFillPassword
	if ui.Checkbox(c, &fill, "允许「打开并登录」自动填充账号密码").
		Label("允许「打开并登录」自动填充账号密码").Changed() {
		h.SettingsSetAutoFillPassword(fill)
	}
}
