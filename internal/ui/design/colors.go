// 文件：colors.go
// 功能：定义与主题无关的纯色彩计算函数，供内容面、卡片、禁用态、遮罩与轨道复用。
//       这些函数只读主题，不持有状态，也不依赖界面外壳。
// 作者：Portal
// 日期：2026-11-09

package design

import "github.com/egoist/mygo/ui"

// ContentSurface 返回内容面板的近实底：只留极弱的背景色透出，
// 让正文、表格和输入框有一个稳定的阅读底，而不是叠在彩色光斑上。
// 深色提高到 0.96，避免极光透过正文区让文字显得发灰。
//
// 参数：
//   - t：当前主题。
//
// 返回：内容面板底色。
func ContentSurface(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGBA(16, 23, 35, 0.96)
	}
	return ui.RGBA(250, 251, 253, 0.94)
}

// CardSurface 返回内容区卡片的填充：比内容底略深一档（浅色）或略亮一档（深色），
// 靠描边分层，不再用第二层玻璃去折射第一层玻璃。
//
// 参数：
//   - t：当前主题。
//
// 返回：卡片底色。
func CardSurface(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGBA(255, 255, 255, 0.045)
	}
	return ui.RGBA(22, 38, 60, 0.035)
}

// TextDisabled 返回禁用态文字色。禁用文字允许低于 4.5:1，但不得承载操作信息。
//
// 参数：
//   - t：当前主题。
//
// 返回：禁用文字色。
func TextDisabled(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.Hex("#6B7C91")
	}
	return ui.Hex("#8C99AB")
}

// OverlayColor 返回模态遮罩色：深色下更重，抵消亮背景衬托。
//
// 参数：
//   - t：当前主题。
//
// 返回：遮罩色。
func OverlayColor(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGBA(0, 0, 0, 0.48)
	}
	return ui.RGBA(0, 0, 0, 0.28)
}

// AccentSoft 返回柔和强调底（列表选中、置顶卡片底），正式命名主题里的 Selection。
//
// 参数：
//   - t：当前主题。
//
// 返回：柔和强调底色。
func AccentSoft(t *ui.Theme) ui.Color {
	return t.Selection
}

// TrackColor 返回进度轨 / 空槽底色，用于 Meter、进度条与占位条。
//
// 参数：
//   - t：当前主题。
//
// 返回：轨道底色。
func TrackColor(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGBA(255, 255, 255, 0.10)
	}
	return ui.RGBA(0, 0, 0, 0.08)
}
