// 文件：theme.go
// 功能：把界面配色集中在一处，并补上主题结构里没有的语义色
//       （禁用文字、遮罩、柔和强调、进度轨）。浅色 / 深色两套映射跟随系统外观；
//       设置页可把外观固定为亮色或暗色，或继续跟随系统。
// 作者：Portal
// 日期：2026-11-05

package shell

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 界面外观的取值：与 store.Settings.Theme 的存储值一致。
// 空串表示跟随系统（默认值，不写盘），见 themeSetting。
const (
	themeLight  = "light"
	themeDark   = "dark"
	themeSystem = "system"
)

// 设置页主题下拉的显示名：顺序即下拉里的顺序。
const (
	themeLightLabel  = "亮色"
	themeDarkLabel   = "暗色"
	themeSystemLabel = "跟随系统"
)

// themeOptions 是设置页主题下拉的全部选项。
var themeOptions = []string{themeLightLabel, themeDarkLabel, themeSystemLabel}

// themeChoice 把已存的外观值归一成下拉的取值：
// 非法值与空串都按「跟随系统」处理，避免旧数据或手改文件让下拉显示空白。
//
// 参数：
//   - theme：store.Settings.Theme 的存储值。
//
// 返回：themeLight、themeDark 或 themeSystem。
func themeChoice(theme string) string {
	switch theme {
	case themeLight, themeDark:
		return theme
	default:
		return themeSystem
	}
}

// themeLabel 返回外观取值在下拉里的显示名。
//
// 参数：
//   - choice：已归一的外观取值。
//
// 返回：亮色 / 暗色 / 跟随系统。
func themeLabel(choice string) string {
	switch choice {
	case themeLight:
		return themeLightLabel
	case themeDark:
		return themeDarkLabel
	default:
		return themeSystemLabel
	}
}

// themeChoiceOfLabel 把下拉显示名反解成外观取值；未知显示名回落为跟随系统。
//
// 参数：
//   - label：下拉里选中的显示名。
//
// 返回：themeLight、themeDark 或 themeSystem。
func themeChoiceOfLabel(label string) string {
	switch label {
	case themeLightLabel:
		return themeLight
	case themeDarkLabel:
		return themeDark
	default:
		return themeSystem
	}
}

// themeSetting 返回应落盘的取值：「跟随系统」存空串（默认值，不写盘），其余原样保存。
//
// 参数：
//   - choice：已归一的外观取值。
//
// 返回：light / dark / 空串。
func themeSetting(choice string) string {
	if choice == themeLight || choice == themeDark {
		return choice
	}
	return ""
}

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
//   - theme：store.Settings.Theme 的存储值。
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
// 浅色 / 深色两套映射按当前生效的外观取（可固定为亮色、暗色或跟随系统）。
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
	t.Radius = radiusLG
	c.SetTheme(&t)
}

// contentSurface 返回内容面板的近实底：只留极弱的背景色透出，
// 让正文、表格和输入框有一个稳定的阅读底，而不是叠在彩色光斑上。
// 深色提高到 0.96，避免极光透过正文区让文字显得发灰。
//
// 参数：
//   - t：当前主题。
//
// 返回：内容面板底色。
func contentSurface(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGBA(16, 23, 35, 0.96)
	}
	return ui.RGBA(250, 251, 253, 0.94)
}

// cardSurface 返回内容区卡片的填充：比内容底略深一档（浅色）或略亮一档（深色），
// 靠描边分层，不再用第二层玻璃去折射第一层玻璃。
//
// 参数：
//   - t：当前主题。
//
// 返回：卡片底色。
func cardSurface(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGBA(255, 255, 255, 0.045)
	}
	return ui.RGBA(22, 38, 60, 0.035)
}

// textDisabled 返回禁用态文字色。禁用文字允许低于 4.5:1，但不得承载操作信息。
//
// 参数：
//   - t：当前主题。
//
// 返回：禁用文字色。
func textDisabled(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.Hex("#6B7C91")
	}
	return ui.Hex("#8C99AB")
}

// overlayColor 返回模态遮罩色：深色下更重，抵消亮背景衬托。
//
// 参数：
//   - t：当前主题。
//
// 返回：遮罩色。
func overlayColor(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGBA(0, 0, 0, 0.48)
	}
	return ui.RGBA(0, 0, 0, 0.28)
}

// accentSoft 返回柔和强调底（列表选中、置顶卡片底），正式命名主题里的 Selection。
//
// 参数：
//   - t：当前主题。
//
// 返回：柔和强调底色。
func accentSoft(t *ui.Theme) ui.Color {
	return t.Selection
}

// trackColor 返回进度轨 / 空槽底色，用于 Meter、进度条与占位条。
//
// 参数：
//   - t：当前主题。
//
// 返回：轨道底色。
func trackColor(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGBA(255, 255, 255, 0.10)
	}
	return ui.RGBA(0, 0, 0, 0.08)
}
