// 文件：internal/ui/widget/backdrop.go
// 功能：窗口背景的可配置绘制：内置极光 / 预设 / 纯色 / 渐变 / 本地图片，
//       并支持背景不透明度与图片暗化遮罩。
// 作者：Portal
// 日期：2026-11-16

package widget

import (
	"cc.banmao.portal/portal/internal/ui/design"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// Backdrop 是一帧窗口背景的绘制参数；零值等价于默认极光背景。
type Backdrop struct {
	// Mode 是背景模式：空串表示极光，其余见 design.Backdrop* 常量。
	Mode string
	// Preset 是已解析的内置预设；仅 preset 模式使用。
	Preset design.Preset
	// From、To 是纯色 / 渐变颜色。
	From, To ui.Color
	// Angle 是渐变角度（度）；0 表示 135。
	Angle float32
	// Start、End 是渐变两端在方向线上的位置（0~1）；两者都为 0 时取 0 与 1。
	Start, End float32
	// Opacity 是背景不透明度（0~1）；0 表示完全透明，让桌面透出。
	Opacity float32
	// Dim 是图片模式的暗化遮罩强度（0~0.6）。
	Dim float32
	// Image 是已解码的背景图片；为空时回退极光。
	Image *ui.Bitmap
	// Fit 是图片填充方式。
	Fit ui.Fit
	// Missing 表示图片本应存在但读取失败，用于界面提示。
	Missing bool
}

// DefaultBackdrop 返回默认极光背景参数。
//
// 返回：极光模式、完全不透明的背景参数。
func DefaultBackdrop() Backdrop {
	return Backdrop{Mode: design.BackdropAurora, Opacity: 1}
}

// GlassBackdropWith 构建窗口根背景：背景画在一层独立、不参与布局的底层上，
// 不透明度只作用于这一层，正文与按钮保持原样清晰。窗口需以透明模式创建，
// 0% 时才能露出桌面；玻璃模式整层不绘制，交给窗口材质。
//
// 参数：
//   - c：绘制上下文；
//   - b：本帧背景参数。
//
// 返回：填满父容器的容器，调用方把界面元素作为它的子元素挂上。
func GlassBackdropWith(c *ui.Context, b Backdrop) ui.Element {
	col := ui.Column(c).Fill()
	opacity := clampOpacity(b.Opacity)
	// 玻璃模式下没有可淡出的自绘背景，整层跳过：此前把不透明度加在根容器上，
	// 会把所有子元素一起变淡，文字与按钮对比度被压到几乎看不清。
	if b.Mode == design.BackdropGlass || opacity == 0 {
		// Opacity(0) 在绘制层里等同于 1，因此完全透明时同样直接不绘制。
		return col
	}
	// 绝对定位元素按绘制顺序排在流内元素之后，若不压层级会盖住整块界面。
	// ZIndex(-1) 让它画在同级元素之下、父容器背景之上。
	col.Children(func() {
		ui.Box(c).Absolute().Fill().ZIndex(-1).PassThrough().Opacity(opacity).Draw(func(p *ui.Painter, r ui.Rect) {
			paintBackdrop(p, r, c, b)
		})
	})
	return col
}

// clampOpacity 把不透明度限制在 0~1，非法值按完全不透明处理。
//
// 参数：
//   - v：背景不透明度。
//
// 返回：0~1 的值。
func clampOpacity(v float32) float32 {
	switch {
	case v < 0 || v > 1:
		return 1
	default:
		return v
	}
}

// paintBackdrop 绘制背景各层。背景元素每帧重绘，这里只做绘制，不读盘、不解码。
func paintBackdrop(p *ui.Painter, r ui.Rect, c *ui.Context, b Backdrop) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	t := c.Theme()
	dark := t.Dark
	// 玻璃模式整层不绘制：留给窗口的系统玻璃材质（Vibrancy）透出，
	// 面板由 glass.Glass{Native: true} 直接采样这层材质。
	// 只有窗口真的能显示材质时才敢留空（macOS、Windows 11 22H2+）；
	// 其他平台或系统关掉材质时回退极光，避免露出一片空白底。
	if b.Mode == design.BackdropGlass {
		if c.Vibrancy() {
			return
		}
		paintAurora(p, r, dark)
		return
	}
	// 先铺主题底色：纯色 / 渐变的不透明度与图片的留白都以此为底。
	p.Fill(r, t.Background, 0)

	mode := b.Mode
	// 图片缺失时回退极光，避免露出纯主题底色。
	if mode == design.BackdropImage && b.Image == nil {
		mode = design.BackdropAurora
	}
	switch mode {
	case design.BackdropSolid:
		p.Fill(r, b.From, 0)
	case design.BackdropGradient:
		p.FillGradient(r, ui.LinearGradient{
			From: b.From, To: b.To, Angle: angleOr(b.Angle),
			Start: b.Start, End: b.End, Oklab: true,
		}, 0)
	case design.BackdropPreset:
		paintPreset(p, r, b.Preset, dark)
	case design.BackdropImage:
		p.Image(b.Image, r, b.Fit)
	default:
		paintAurora(p, r, dark)
	}

	// 图片暗化放在最后，保证遮罩强度不受背景不透明度影响。
	if mode == design.BackdropImage && b.Dim > 0 {
		p.Fill(r, ui.RGBA(0, 0, 0, b.Dim), 0)
	}
}

// paintPreset 绘制内置预设：渐变打底 + 三团柔光。
func paintPreset(p *ui.Painter, r ui.Rect, preset design.Preset, dark bool) {
	from, to := preset.LightFrom, preset.LightTo
	blobs := preset.LightBlobs
	if dark {
		from, to = preset.DarkFrom, preset.DarkTo
		blobs = preset.DarkBlobs
	}
	p.FillGradient(r, ui.LinearGradient{From: from, To: to, Angle: 135, Oklab: true}, 0)

	blob := max(r.W, r.H) * 0.42
	positions := [3][3]float32{
		{0.16, 0.10, 1.0},
		{0.86, 0.16, 0.86},
		{0.76, 0.94, 1.0},
	}
	for i, pos := range positions {
		auroraBlob(p, r, pos[0], pos[1], blob*pos[2], blobs[i], blobs[i].Alpha(0.75))
	}
}

// angleOr 返回渐变角度：0 表示默认 135。
func angleOr(angle float32) float32 {
	if angle == 0 {
		return 135
	}
	return angle
}

// ContentPaneWithOpacity 把内容区做成指定不透明度的近实底面板。
// alpha < 0 时沿用主题默认值；0 表示完全透明，此时连描边也一并去掉。
//
// 参数：
//   - e：要装饰的元素；
//   - t：当前主题；
//   - alpha：内容面板不透明度（0~1），负数表示未设置。
//
// 返回：装饰后的元素。
func ContentPaneWithOpacity(e ui.Element, t *ui.Theme, alpha float32) ui.Element {
	if alpha == 0 {
		return e.Radius(GlassPaneRadius).Clip()
	}
	// Liquid Glass 模式且用户没单独调过内容不透明度时，正文面板也做成系统玻璃：
	// 玻璃材质本身就是磨砂底，比再叠一层近实底更贴近原生观感。
	if alpha < 0 && NativeGlass() {
		return e.Radius(GlassPaneRadius).Clip().Material(glass.Glass{Native: true, Clarity: 0.35}).
			Border(1, t.Border)
	}
	return e.Radius(GlassPaneRadius).Clip().
		Background(design.ContentSurfaceAlpha(t, alpha)).Border(1, t.Border)
}
