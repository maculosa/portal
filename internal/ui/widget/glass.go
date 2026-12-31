// 文件：glass.go
// 功能：Graphite v2 扁平深色表面的基础构件：窗口背景、结构面板、内容面板、
//       卡片底、中性选中色、顶部提示层与吸顶条。旧的「液态玻璃」材质已被
//       不透明分层表面 + 1px 描边取代；导出函数签名保留，调用点无需改动。
// 作者：Portal
// 日期：2026-11-05

package widget

import (
	"sync/atomic"

	"cc.banmao.portal/portal/internal/ui/design"
	"github.com/egoist/mygo/ui"
)

// 石墨表面的尺寸：只收敛圆角，不把整页做成大圆角气泡。
// 结构面板（图标栏 / 侧栏）与内容区都用不透明分层表面 + 描边。
// 数值来自 design 令牌，避免两处圆角各自漂移。
const (
	GlassPaneRadius = design.Radius2XL
	GlassCardRadius = design.RadiusXL
)

// GlassBackdrop 构建窗口根背景：默认极光渐变 + 几团柔光。
// 玻璃面板从它上面取样，透出的就是这层光。
// 需要自定义背景时用 GlassBackdropWith。
func GlassBackdrop(c *ui.Context) ui.Element {
	return GlassBackdropWith(c, DefaultBackdrop())
}

// paintAurora 绘制窗口背景。深色（Graphite v2 主路径）：纯 canvas 实底，
// 与原型一致——界面层次全部由不透明面板与 1px 描边承担；工作台引入后，
// 只在贴左缘画一团极弱的环境光，给图标栏的玻璃一个可采样的光源。
// 浅色分支保留但不再是主路径。
func paintAurora(p *ui.Painter, r ui.Rect, dark bool) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	if dark {
		p.Fill(r, design.GraphiteCanvas(), 0)
		drawRailAmbient(p, r)
		return
	}
	// 光斑基准尺寸按窗口长边取：大屏铺得开，小屏也不会糊成一团。
	blob := max(r.W, r.H) * 0.42
	from, to := ui.Hex("#E7EDF6"), ui.Hex("#F1ECF5")
	p.FillGradient(r, ui.LinearGradient{From: from, To: to, Angle: 135, Oklab: true}, 0)
	// 浅色只留蓝 / 紫 / 青三团：粉色在浅底上几乎不可见，只多一层绘制成本。
	auroraBlob(p, r, 0.16, 0.10, blob, ui.RGBA(59, 130, 246, 0.11), ui.RGBA(59, 130, 246, 0.08))
	auroraBlob(p, r, 0.86, 0.16, blob*0.86, ui.RGBA(139, 92, 246, 0.09), ui.RGBA(139, 92, 246, 0.07))
	auroraBlob(p, r, 0.76, 0.94, blob, ui.RGBA(34, 211, 238, 0.07), ui.RGBA(34, 211, 238, 0.05))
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

// drawRailAmbient 在窗口左缘画一团极弱的光斑，给图标栏的玻璃一个可采样的光源。
// 中心 x = 窗口宽 2%、y = 高 34%、直径 = 长边 ×0.40；只能透过图标栏与 8 DIP 的缝看见。
// 系统要求「减弱透明」时玻璃已退化为实底，这团光只剩噪点，因此不画。
//
// 参数：
//   - p：绘制器（读主题与系统偏好）；
//   - r：窗口矩形。
func drawRailAmbient(p *ui.Painter, r ui.Rect) {
	if p.Preferences().ReduceTransparency {
		return
	}
	t := p.Theme()
	blob := max(r.W, r.H) * 0.40
	auroraBlob(p, r, 0.02, 0.34, blob, design.WBRailAmbientCore(t), design.WBRailAmbientGlow(t))
}

// nativeGlassMode 记录窗口背景是否为「Liquid Glass」模式。Graphite v2 下
// 结构面板已改为扁平不透明表面，该开关不再影响材质；保留它是为了兼容
// 背景模式机器（shell 仍按模式调用 SetNativeGlass）与既有导出 API。
var nativeGlassMode atomic.Bool

// SetNativeGlass 记录是否处于「Liquid Glass」背景模式。Graphite v2 下
// 不再改变面板材质（面板恒为扁平表面），仅保留状态供背景模式机器查询。
//
// 参数：
//   - on：背景模式是否为系统玻璃。
func SetNativeGlass(on bool) { nativeGlassMode.Store(on) }

// NativeGlass 报告当前是否处于「Liquid Glass」背景模式。
//
// 返回：背景模式开关的状态（不再决定面板材质）。
func NativeGlass() bool { return nativeGlassMode.Load() }

// GlassPane 把元素变成一块石墨结构面板：不透明 base 底 + 1px line 描边，
// 用于图标栏、侧栏与独立设置窗。需要内容面板见 ContentPaneWithOpacity。
func GlassPane(e ui.Element, radius float32) ui.Element {
	return e.Radius(radius).Clip().Background(design.GraphiteBase()).Border(1, design.GraphiteLine())
}

// ContentPane 把内容区做成石墨内容面板（不可调不透明度时使用）。
func ContentPane(e ui.Element, t *ui.Theme) ui.Element {
	return ContentPaneWithOpacity(e, t, -1)
}

// GlassPaneTinted 是带一层强调色染的石墨面板：把传入 tint 叠在扁平 base 上
// 合成不透明底色，用于需要强调的区块（如引导页插图区）。保留签名。
func GlassPaneTinted(e ui.Element, radius float32, tint ui.Color) ui.Element {
	return e.Radius(radius).Clip().Background(tint.Over(design.GraphiteBase())).Border(1, design.GraphiteLine())
}

// Tile 是一块轻卡片底：叠在内容面板上时用中性面 + 描边分层，
// 不再用第二层玻璃（玻璃叠玻璃会发灰、也看不清边界）。
func Tile(e ui.Element, t *ui.Theme, radius float32) ui.Element {
	return e.Radius(radius).Background(design.CardSurface(t)).Border(1, t.Border)
}

// Card 把元素变成内容区里的一张卡片，带一圈描边。
func Card(e ui.Element, t *ui.Theme) ui.Element {
	return Tile(e, t, GlassCardRadius)
}

// WithNeutralSelection 在构建列表 / 表格 / 侧栏时临时把「选中」用的 Accent 换成中性选中色。
// mygo 的 List / Table / Sidebar 把选中行直接画成 Accent 实底，没有单独的选中令牌；
// 只在这几个控件的构建期间替换，主按钮与链接仍是青绿强调色。
func WithNeutralSelection(c *ui.Context, fn func()) {
	saved := c.Theme()
	t := *saved
	t.Accent, t.AccentHover, t.AccentPressed = t.Selection, t.Selection, t.Selection
	t.AccentText = t.Text
	c.SetTheme(&t)
	defer c.SetTheme(saved)
	fn()
}

// GlassToastViewport 把提示放在窗口顶部中央：液态玻璃布局里内容底部常有动作条
// （保存 / 清理 / 上一步），提示落在底部会盖住它们；顶部的浮层也更像通知。
// 布局与配色沿用 MyGo 默认提示，只是换了位置。
func GlassToastViewport(c *ui.Context) {
	t := c.Theme()
	text := t.Text
	top := c.TitleBar().Height + t.Space(3)
	ui.ToastViewportBase(c, func(viewport ui.Element, toasts []ui.Toast) {
		// ToastViewportBase 默认 Justify(End)（底部）；改成 Start 才让 top 内边距生效。
		// 提示靠右上角，不压住页签行与底部动作条，像一条系统通知。
		viewport.Justify(ui.Start).Padding(top, 16, 0, 16).AlignItems(ui.End).Gap(t.Space(2))
		for _, ts := range toasts {
			p := ui.ToastBase(c, ts)
			// 提示是浮在最上层的通知，不该抢走下方页面的点击（页签、动作条）。
			// 透明的提示让指针穿到下面，只有提示里的动作按钮仍可点击。
			p.Root.PassThrough()
			// 工作台第三处玻璃：Toast 卡片浮在内容之上，玻璃下是实底页面，
			// 文字改用主文字色（玻璃在深色下压暗、浅色下提亮，不再反色）。
			box := p.Root.Row().AlignItems(ui.Center).Gap(t.Space(4)).
				Padding(t.Space(2.5), t.Space(4)).MaxWidth(420)
			box = WBToastGlass(c, box)
			box.TextColor(text)
			// 卡片本身也不吃指针：多条提示叠在右上角时会盖住页头的动作按钮，
			// 让指针穿过去；卡片里真正的动作按钮是独立子元素，仍可点击。
			box.PassThrough()
			box.Shadow(0, 6, 20, 0, ui.RGBA(0, 0, 0, 0.25))
			box.Children(func() {
				// 类型色标：成功绿、警告黄、错误红；普通信息不画。只做视觉区分，
				// 无障碍名写出类型，读屏用户也能听出这条提示是成功还是失败。
				if color, ok := toastMarkerColor(t, ts.Type); ok {
					ui.Box(c).Width(3).Height(t.Space(4.5)).Radius(t.Space(1.5)).
						Background(color).Shrink(0).Label(ToastTypeLabel(ts.Type)).PassThrough()
				}
				// 文字同样要穿透：MyGo 的命中表按元素逐个收集，只让父级穿透
				// 仍然会把点击记在文字上，导致下面的页头按钮点不到。
				if ts.Description == "" {
					ui.Text(c, ts.Title).PassThrough()
				} else {
					ui.Column(c).Shrink(1).Gap(t.Space(0.5)).PassThrough().Children(func() {
						ui.Text(c, ts.Title).FontWeight(600).PassThrough()
						ui.Text(c, ts.Description).TextColor(t.TextMuted).PassThrough()
					})
				}
				if ts.Action == "" {
					return
				}
				b := p.ActionButton().Padding(t.Space(1), t.Space(2.5)).Radius(t.Radius).
					TextColor(t.Accent).FontWeight(600)
				b.Children(func() { ui.Text(c, ts.Action) })
			})
		}
	})
}

// ToastTypeLabel 返回提示类型的中文名，用作色标的无障碍名。
//
// 参数：
//   - typ：ui.Toast.Type 的取值（success / warning / error），其余按普通提示处理。
//
// 返回：成功 / 警告 / 错误 / 提示。
func ToastTypeLabel(typ string) string {
	switch typ {
	case "success":
		return "成功"
	case "warning":
		return "警告"
	case "error":
		return "错误"
	default:
		return "提示"
	}
}

// toastMarkerColor 返回提示左侧色标的颜色；普通信息不画色标（ok 为 false）。
func toastMarkerColor(t *ui.Theme, typ string) (ui.Color, bool) {
	switch typ {
	case "success":
		return t.Success, true
	case "warning":
		return t.Warning, true
	case "error":
		return t.Danger, true
	default:
		return ui.Color{}, false
	}
}

// GlassBar 把吸顶标题行变成一条石墨条：不透明 content 底 + 底部 1px 描边，
// 滚动内容从下面经过时被实底遮住。
func GlassBar(e ui.Element, t *ui.Theme) ui.Element {
	return e.Background(design.GraphiteContent()).BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
}

// GlassHairline 返回石墨面板边缘的细描边：深色用 line #1F272E，浅色保留白色高光。
func GlassHairline(t *ui.Theme) ui.Color {
	if t.Dark {
		return design.GraphiteLine()
	}
	return ui.RGBA(255, 255, 255, 0.55)
}
