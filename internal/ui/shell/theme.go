// 文件：theme.go
// 功能：把界面配色集中在一处。Graphite v2 用固定的扁平深色主题取代旧的
//       玻璃渐变 / 浅色 / 自定义强调色体系：无论存储的外观值是什么，应用时
//       都构造 Dark=true 的石墨主题，框架控件也强制深色源。
//       设置页外观控件与存储函数签名保留（后续阶段再处理），但不再影响配色。
// 作者：Portal
// 日期：2026-11-05

package shell

import (
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 界面外观的取值与显示名定义在 ui/settingsstate；这里保留短名，既有调用点不变。
// 空串表示跟随系统（默认值，不写盘），见 themeSetting。
const (
	themeLight       = settingsstate.ThemeLight
	themeDark        = settingsstate.ThemeDark
	themeSystem      = settingsstate.ThemeSystem
	themeLightLabel  = settingsstate.ThemeLightLabel
	themeDarkLabel   = settingsstate.ThemeDarkLabel
	themeSystemLabel = settingsstate.ThemeSystemLabel
)

// themeOptions 是设置页主题下拉的全部选项。
var themeOptions = settingsstate.ThemeOptions()

// themeChoice 把已存的外观值归一成下拉的取值：
// 非法值与空串都按「跟随系统」处理，避免旧数据或手改文件让下拉显示空白。
//
// 参数：
//   - theme：domain.Settings.Theme 的存储值。
//
// 返回：themeLight、themeDark 或 themeSystem。
func themeChoice(theme string) string { return settingsstate.ThemeChoice(theme) }

// themeLabel 返回外观取值在下拉里的显示名。
//
// 参数：
//   - choice：已归一的外观取值。
//
// 返回：浅色 / 深色 / 跟随系统。
func themeLabel(choice string) string { return settingsstate.ThemeLabel(choice) }

// themeChoiceOfLabel 把下拉显示名反解成外观取值；未知显示名回落为跟随系统。
//
// 参数：
//   - label：下拉里选中的显示名。
//
// 返回：themeLight、themeDark 或 themeSystem。
func themeChoiceOfLabel(label string) string { return settingsstate.ThemeChoiceOfLabel(label) }

// themeSetting 返回应落盘的取值：「跟随系统」存空串（默认值，不写盘），其余原样保存。
//
// 参数：
//   - choice：已归一的外观取值。
//
// 返回：light / dark / 空串。
func themeSetting(choice string) string { return settingsstate.ThemeSetting(choice) }

// themeSource 把外观取值转成 mygo 的外观源。Graphite v2 恒为深色：
// 无论存储的是 light / dark / system，都强制 mygo.ThemeDark，让框架控件始终深色。
//
// 参数：
//   - choice：已归一的外观取值（保留签名，取值不再影响结果）。
//
// 返回：恒为 mygo.ThemeDark。
func themeSource(choice string) mygo.ThemeSource {
	return mygo.ThemeDark
}

// applyThemeSource 把外观应用到当前进程：启动沿用上次选择、设置页切换后
// 立即生效都走这里。Graphite v2 下始终应用深色源（忽略存储值）。
//
// 参数：
//   - theme：domain.Settings.Theme 的存储值（保留签名，取值不再影响结果）。
func applyThemeSource(theme string) {
	mygo.Theme.SetSource(themeSource(themeChoice(theme)))
}

// ApplyStoredTheme 把已保存的外观应用到当前进程；由 main 在创建窗口前调用。
// 不放在 New 里：单元测试也会调用 New，而测试进程没有原生窗口后端。
func (a *App) ApplyStoredTheme() {
	a.themeApply = applyThemeSource
	a.themeApply(a.store.Settings().Theme)
}

// setTheme 应用并保存设置页选中的外观；「跟随系统」清空设置。
//
// 参数：
//   - choice：用户在下拉里选中的外观取值。
func (a *App) setTheme(choice string) {
	setting := themeSetting(choice)
	if a.themeApply != nil {
		a.themeApply(setting)
	}
	a.store.SetTheme(setting)
	a.persist()
	a.notifySettingsSuccess("主题已切换：" + themeLabel(themeChoice(setting)))
}

// applyGraphiteTheme 把本帧主题换成 Graphite v2 扁平深色调色板：近黑 canvas 打底，
// 控件用不透明分层表面 + 1px 描边，青绿强调色只留给主操作与选中。
// 无论当前生效的外观是浅色 / 深色 / 跟随系统，都强制构造 Dark=true 的石墨主题。
//
// 参数：
//   - c：当前帧上下文，函数结束时会把新主题写回上下文。
func applyGraphiteTheme(c *ui.Context) {
	t := *c.Theme()
	t.Dark = true
	t.Background = design.GraphiteCanvas()
	t.Surface = design.GraphiteRaised()
	t.SurfaceHover = design.GraphiteActive()
	t.SurfacePressed = design.GraphiteActive().Mix(ui.RGB(255, 255, 255), 0.06)
	t.Border = design.GraphiteLine()
	t.Text = design.GraphiteText()
	t.TextMuted = design.GraphiteText2()
	t.Accent = design.GraphiteAccent()
	t.AccentHover = design.GraphiteAccentHover()
	t.AccentPressed = design.GraphiteAccentPressed()
	t.AccentText = design.GraphiteOnAccent()
	t.Danger = design.GraphiteDanger()
	t.Warning = design.GraphiteWarning()
	t.Success = design.GraphiteSuccess()
	t.Selection = design.GraphiteAccentSoft()
	t.Focus = design.GraphiteFocus()
	t.Scrollbar = design.GraphiteLineStrong()
	t.Inverse = design.GraphiteText()
	t.InverseText = design.GraphiteCanvas()
	t.Radius = design.RadiusLG
	c.SetTheme(&t)
}

// applyAppearanceTheme 应用石墨主题。Graphite v2 用固定强调色，
// 不再读取用户自定义 AccentColor（设置页控件保留，后续阶段再处理）。
func (a *App) applyAppearanceTheme(c *ui.Context) {
	applyGraphiteTheme(c)
}
