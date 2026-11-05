package shell

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// 玻璃外观的尺寸：只收敛圆角，不把整页做成大圆角气泡。
// 结构面板（图标栏 / 侧栏）用 Regular 磨砂；内容区改用近实底，保证正文可读。
const (
	glassPaneRadius = 20
	glassCardRadius = 12
)

// applyGlassTheme 把本帧主题换成中性玻璃调色板：背景留一点冷暖偏移，
// 控件用低对比的中性面，蓝色只留给主操作与选中。跟随系统浅色 / 深色外观。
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
		t.TextMuted = ui.Hex("#5D6C80")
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
	t.Radius = 9
	c.SetTheme(&t)
}

// contentSurface 返回内容面板的近实底：只留极弱的背景色透出，
// 让正文、表格和输入框有一个稳定的阅读底，而不是叠在彩色光斑上。
func contentSurface(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGBA(16, 23, 35, 0.92)
	}
	return ui.RGBA(250, 251, 253, 0.94)
}

// cardSurface 返回内容区卡片的填充：比内容底略深一档（浅色）或略亮一档（深色），
// 靠描边分层，不再用第二层玻璃去折射第一层玻璃。
func cardSurface(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGBA(255, 255, 255, 0.045)
	}
	return ui.RGBA(22, 38, 60, 0.035)
}

// glassBackdrop 构建窗口根背景：极光渐变 + 几团柔光。
// 玻璃面板从它上面取样，透出的就是这层光。
func glassBackdrop(c *ui.Context) *ui.Element {
	return ui.Column(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
		paintAurora(p, r, c.Theme().Dark)
	})
}

// paintAurora 绘制窗口背景：低饱和的对角渐变打底，再叠四团很淡的柔光。
// 内容区已经接近实底，这层光只负责给侧栏、图标栏和浮层的玻璃提供细节，
// 不再把整窗染成蓝紫渐变。
func paintAurora(p *ui.Painter, r ui.Rect, dark bool) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	from, to := ui.Hex("#E7EDF6"), ui.Hex("#F1ECF5")
	if dark {
		from, to = ui.Hex("#070B13"), ui.Hex("#0B121D")
	}
	p.FillGradient(r, ui.LinearGradient{From: from, To: to, Angle: 135, Oklab: true}, 0)

	m := min(r.W, r.H)
	if dark {
		auroraBlob(p, r, 0.18, 0.10, m*0.62, ui.RGBA(37, 99, 235, 0.16), ui.RGBA(37, 99, 235, 0.12))
		auroraBlob(p, r, 0.86, 0.18, m*0.52, ui.RGBA(124, 58, 237, 0.13), ui.RGBA(124, 58, 237, 0.10))
		auroraBlob(p, r, 0.74, 0.92, m*0.62, ui.RGBA(6, 182, 212, 0.10), ui.RGBA(6, 182, 212, 0.08))
		auroraBlob(p, r, 0.08, 0.80, m*0.46, ui.RGBA(219, 39, 119, 0.06), ui.RGBA(219, 39, 119, 0.05))
		// 顶部一道很淡的月光，给玻璃上缘一点高光。
		p.FillGradient(r, ui.LinearGradient{
			From: ui.RGBA(255, 255, 255, 0.05), To: ui.Transparent, Angle: 180, Start: 0, End: 0.38,
		}, 0)
		return
	}
	auroraBlob(p, r, 0.16, 0.10, m*0.60, ui.RGBA(59, 130, 246, 0.11), ui.RGBA(59, 130, 246, 0.08))
	auroraBlob(p, r, 0.86, 0.16, m*0.52, ui.RGBA(139, 92, 246, 0.09), ui.RGBA(139, 92, 246, 0.07))
	auroraBlob(p, r, 0.76, 0.94, m*0.60, ui.RGBA(34, 211, 238, 0.07), ui.RGBA(34, 211, 238, 0.05))
	auroraBlob(p, r, 0.06, 0.82, m*0.44, ui.RGBA(251, 113, 133, 0.05), ui.RGBA(251, 113, 133, 0.04))
	p.FillGradient(r, ui.LinearGradient{
		From: ui.RGBA(255, 255, 255, 0.12), To: ui.Transparent, Angle: 180, Start: 0, End: 0.42,
	}, 0)
}

// auroraBlob 画一团边缘模糊的光斑：实心圆 + 同色外发光，
// 位置与尺寸按窗口宽高的比例给出，缩放窗口时光斑一起走。
func auroraBlob(p *ui.Painter, r ui.Rect, x, y, size float32, core, glow ui.Color) {
	box := ui.Rect{X: r.X + r.W*x - size/2, Y: r.Y + r.H*y - size/2, W: size, H: size}
	radius := size / 2
	p.Fill(box, core, radius)
	p.Shadow(box, radius, 0, 0, size*0.55, 0, glow)
}

// glassPane 把元素变成一块结构玻璃：Regular 磨砂，用于图标栏、侧栏与独立设置窗。
// 内容区不要用它——正文需要稳定的近实底，见 contentPane。
func glassPane(e *ui.Element, radius float32) *ui.Element {
	return e.Radius(radius).Clip().Material(glass.Glass{Tint: ui.RGBA(255, 255, 255, 0.16)})
}

// contentPane 把内容区做成近实底面板：保留一点点背景色相，但不让光斑穿过正文。
func contentPane(e *ui.Element, t *ui.Theme) *ui.Element {
	return e.Radius(glassPaneRadius).Clip().Background(contentSurface(t)).Border(1, t.Border)
}

// glassPaneTinted 是带一层透明色染的玻璃面板：用于需要强调的区块（如引导页插图区）。
func glassPaneTinted(e *ui.Element, radius float32, tint ui.Color) *ui.Element {
	return e.Radius(radius).Clip().Material(glass.Glass{Tint: tint})
}

// glassTile 是一块轻卡片底：叠在内容面板上时用中性面 + 描边分层，
// 不再用第二层玻璃（玻璃叠玻璃会发灰、也看不清边界）。
func glassTile(e *ui.Element, t *ui.Theme, radius float32) *ui.Element {
	return e.Radius(radius).Background(cardSurface(t)).Border(1, t.Border)
}

// glassCard 把元素变成内容区里的一张卡片，带一圈描边。
func glassCard(e *ui.Element, t *ui.Theme) *ui.Element {
	return glassTile(e, t, glassCardRadius)
}

// withNeutralSelection 在构建列表 / 表格 / 侧栏时临时把「选中」用的 Accent 换成中性选中色。
// mygo 的 List / Table / Sidebar 把选中行直接画成 Accent 实底，没有单独的选中令牌；
// 只在这几个控件的构建期间替换，主按钮与链接仍是蓝色。
func withNeutralSelection(c *ui.Context, fn func()) {
	saved := c.Theme()
	t := *saved
	t.Accent, t.AccentHover, t.AccentPressed = t.Selection, t.Selection, t.Selection
	t.AccentText = t.Text
	c.SetTheme(&t)
	defer c.SetTheme(saved)
	fn()
}

// glassToastViewport 把提示放在窗口顶部中央：液态玻璃布局里内容底部常有动作条
// （保存 / 清理 / 上一步），提示落在底部会盖住它们；顶部的浮层也更像通知。
// 布局与配色沿用 MyGo 默认提示，只是换了位置。
func glassToastViewport(c *ui.Context) {
	t := c.Theme()
	fill, text := t.Inverse, t.InverseText
	top := c.TitleBar().Height + t.Space(3)
	ui.ToastViewportBase(c, func(viewport *ui.Element, toasts []ui.Toast) {
		// ToastViewportBase 默认 Justify(End)（底部）；改成 Start 才让 top 内边距生效。
		// 提示靠右上角，不压住页签行与底部动作条，像一条系统通知。
		viewport.Justify(ui.Start).Padding(top, 16, 0, 16).AlignItems(ui.End).Gap(t.Space(2))
		for _, ts := range toasts {
			p := ui.ToastBase(c, ts)
			// 提示是浮在最上层的通知，不该抢走下方页面的点击（页签、动作条）。
			// 透明的提示让指针穿到下面，只有提示里的动作按钮仍可点击。
			p.Root.PassThrough()
			box := p.Root.Row().AlignItems(ui.Center).Gap(t.Space(4)).
				Padding(t.Space(2.5), t.Space(4)).Radius(t.Space(2)).MaxWidth(420).
				Background(fill).TextColor(text)
			box.Shadow(0, 6, 20, 0, ui.RGBA(0, 0, 0, 0.25))
			box.Children(func() {
				if ts.Description == "" {
					ui.Text(c, ts.Title)
				} else {
					ui.Column(c).Shrink(1).Gap(t.Space(0.5)).Children(func() {
						ui.Text(c, ts.Title).FontWeight(600)
						ui.Text(c, ts.Description).TextColor(text.Alpha(0.75))
					})
				}
				if ts.Action == "" {
					return
				}
				b := p.ActionButton().Padding(t.Space(1), t.Space(2.5)).Radius(t.Radius).
					TextColor(t.Accent.Mix(text, 0.35)).FontWeight(600)
				b.Children(func() { ui.Text(c, ts.Action) })
			})
		}
	})
}

// glassBar 把吸顶标题行变成一条磨砂条：滚动内容从下面经过时被磨砂遮住。
func glassBar(e *ui.Element, t *ui.Theme) *ui.Element {
	return e.Material(glass.Glass{}).BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
}

// glassHairline 返回玻璃卡片边缘的细描边：浅色用白色高光，深色用低透明白。
func glassHairline(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGBA(255, 255, 255, 0.14)
	}
	return ui.RGBA(255, 255, 255, 0.55)
}
