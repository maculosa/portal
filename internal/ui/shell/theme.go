// 文件：theme.go
// 功能：把界面配色集中在一处，并补上主题结构里没有的语义色
//       （禁用文字、遮罩、柔和强调、进度轨）。浅色 / 深色两套映射跟随系统外观；
//       设置页可把外观固定为浅色或深色，或继续跟随系统。
// 作者：Portal
// 日期：2026-11-05

package shell

import (
	"math"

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

// themeSource 把外观取值转成 mygo 的外观源。
//
// 参数：
//   - choice：已归一的外观取值。
//
// 返回：mygo.ThemeLight、mygo.ThemeDark 或 mygo.ThemeSystem。
func themeSource(choice string) mygo.ThemeSource {
	switch choice {
	case themeLight:
		return mygo.ThemeLight
	case themeDark:
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}

// applyThemeSource 把已存的外观值应用到当前进程：启动沿用上次选择、
// 设置页切换后立即生效都走这里。
//
// 参数：
//   - theme：domain.Settings.Theme 的存储值。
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

// applyGlassTheme 把本帧主题换成中性玻璃调色板：背景留一点冷暖偏移，
// 控件用低对比的中性面，蓝色只留给主操作与选中。
// 浅色 / 深色两套映射按当前生效的外观取（可固定为浅色、深色或跟随系统）。
//
// 参数：
//   - c：当前帧上下文，函数结束时会把新主题写回上下文。
func applyGlassTheme(c *ui.Context) {
	base := c.Theme()
	t := *base
	if t.Dark {
		t.Background = ui.Hex("#080C15")
		t.Surface = ui.RGBA(255, 255, 255, 0.08)
		t.SurfaceHover = ui.RGBA(255, 255, 255, 0.12)
		t.SurfacePressed = ui.RGBA(255, 255, 255, 0.18)
		t.Border = ui.RGBA(255, 255, 255, 0.14)
		t.Text = ui.Hex("#EDF3FA")
		t.TextMuted = ui.Hex("#98A8BC")
		t.Accent = ui.Hex("#4D9EF5")
		t.AccentHover = ui.Hex("#74B6FF")
		t.AccentPressed = ui.Hex("#2F86DE")
		t.AccentText = ui.Hex("#06111F")
		t.Danger = ui.Hex("#F26D6D")
		t.Warning = ui.Hex("#E9A23B")
		t.Success = ui.Hex("#3BC98C")
		t.Selection = ui.RGBA(77, 158, 245, 0.26)
		t.Focus = ui.RGBA(116, 182, 255, 0.62)
		t.Scrollbar = ui.RGBA(255, 255, 255, 0.24)
		t.Inverse = ui.RGBA(237, 243, 250, 0.94)
		t.InverseText = ui.Hex("#0A1220")
	} else {
		t.Background = ui.Hex("#E9EEF6")
		t.Surface = ui.RGBA(22, 38, 60, 0.055)
		t.SurfaceHover = ui.RGBA(22, 38, 60, 0.085)
		t.SurfacePressed = ui.RGBA(22, 38, 60, 0.12)
		t.Border = ui.RGBA(22, 38, 60, 0.12)
		t.Text = ui.Hex("#122033")
		// 次要文字加深到 #4E5C6E：11px 副标题压在磨砂玻璃上时对比度约 5.5:1，
		// 原来的 #5D6C80 在偏蓝光斑区只有约 4.2:1，不满足 AA 的小字线。
		t.TextMuted = ui.Hex("#4E5C6E")
		t.Accent = ui.Hex("#0A74E8")
		t.AccentHover = ui.Hex("#2C8DF3")
		t.AccentPressed = ui.Hex("#085FC0")
		t.AccentText = ui.Hex("#FFFFFF")
		t.Danger = ui.Hex("#D6454B")
		t.Warning = ui.Hex("#A96300")
		t.Success = ui.Hex("#0B8F63")
		t.Selection = ui.RGBA(10, 116, 232, 0.16)
		t.Focus = ui.RGBA(10, 116, 232, 0.50)
		t.Scrollbar = ui.RGBA(22, 38, 60, 0.22)
		t.Inverse = ui.RGBA(18, 32, 51, 0.92)
		t.InverseText = ui.Hex("#F5F9FF")
	}
	t.Radius = design.RadiusLG
	c.SetTheme(&t)
}

func (a *App) applyAppearanceTheme(c *ui.Context) {
	applyGlassTheme(c)
	color, ok := design.ParseHexColor(a.store.Settings().AccentColor)
	if !ok {
		return
	}
	t := *c.Theme()
	t.Accent = color
	t.AccentHover = color.Mix(ui.RGB(255, 255, 255), 0.16)
	t.AccentPressed = color.Mix(ui.RGB(0, 0, 0), 0.16)
	t.AccentText = accentForeground(color)
	t.Selection = color.Alpha(0.16)
	t.Focus = color.Alpha(0.5)
	if t.Dark {
		t.Selection = color.Alpha(0.26)
		t.Focus = t.AccentHover.Alpha(0.62)
	}
	c.SetTheme(&t)
}

func accentForeground(color ui.Color) ui.Color {
	linear := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	luminance := 0.2126*linear(color.R) + 0.7152*linear(color.G) + 0.0722*linear(color.B)
	if (luminance+0.05)/0.05 >= 1.05/(luminance+0.05) {
		return ui.RGB(0, 0, 0)
	}
	return ui.RGB(255, 255, 255)
}
