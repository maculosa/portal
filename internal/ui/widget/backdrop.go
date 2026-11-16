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
	// Preset 是已解析的内置预设；preset 与 illustration 模式使用。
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
	if b.Mode == design.BackdropGlass && c.Vibrancy() || opacity == 0 {
		// Opacity(0) 在绘制层里等同于 1，因此完全透明时同样直接不绘制。
		return col
	}
	// 绝对定位元素按绘制顺序排在流内元素之后，若不压层级会盖住整块界面。
	// ZIndex(-1) 让它画在同级元素之下、父容器背景之上。
	col.Children(func() {
		background := ui.Box(c).Absolute().Fill().ZIndex(-1).PassThrough().Opacity(opacity).Draw(func(p *ui.Painter, r ui.Rect) {
			paintBackdrop(p, r, c, b)
		})
		if b.Mode == design.BackdropFrosted {
			// 模糊仅作用于背景组，避免正文随背景变淡或模糊。
			background.Clip().Children(func() {
				ui.Box(c).Absolute().Fill().PassThrough().Material(glass.Blur{Radius: 18})
			})
		}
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

// paintBackdrop 绘制窗口内的背景源；磨砂采样层由 GlassBackdropWith 挂载。
func paintBackdrop(p *ui.Painter, r ui.Rect, c *ui.Context, b Backdrop) {
	paintBackdropScene(p, r, b, c.Theme(), c.Vibrancy())
}

// 系统玻璃无法在缩略图中采样桌面，预览使用极光替代。
func PaintBackdropPreview(p *ui.Painter, r ui.Rect, b Backdrop, t *ui.Theme) {
	paintBackdropScene(p, r, b, t, false)
	if b.Mode == design.BackdropFrosted && r.W > 0 && r.H > 0 {
		p.Clip(r, 0, func() {
			glass.Blur{Radius: 18}.PaintMaterial(p, r, [4]float32{})
		})
	}
}

// paintBackdropScene 是窗口与预览的唯一模式分派入口，绘制限制在 r 内。
func paintBackdropScene(p *ui.Painter, r ui.Rect, b Backdrop, t *ui.Theme, vibrancy bool) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	if t == nil {
		t = p.Theme()
	}
	p.Clip(r, 0, func() { paintBackdropLayers(p, r, b, t, vibrancy) })
}

func paintBackdropLayers(p *ui.Painter, r ui.Rect, b Backdrop, t *ui.Theme, vibrancy bool) {
	dark := t.Dark
	// 无系统材质时绘制极光，避免窗口出现空白背景。
	if b.Mode == design.BackdropGlass {
		if vibrancy {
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
	case design.BackdropPaper:
		paintPaper(p, r, dark)
	case design.BackdropFrosted:
		paintFrostedSource(p, r, dark)
	case design.BackdropBrutal:
		paintBrutal(p, r, dark)
	case design.BackdropIllustration:
		paintIllustration(p, r, b.Preset, dark)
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

// contentTintCeiling 是内容区磨砂底色能达到的最大浓度。
// 磨砂感来自「背景透过玻璃被模糊」，底色若像纯色面板那样接近实底，
// 背景等于被完全盖住、看起来仍是一块纯色卡片。因此把上限压在 0.6：
// 100% 时仍有约四成背景以磨砂形式透出，正文压在底色上依旧清晰。
const contentTintCeiling float32 = 0.6

// contentTintAlpha 把「内容区不透明度」换算成磨砂底色的 alpha。
//
// 参数：
//   - alpha：内容面板不透明度（0~1），负数表示未设置。
//
// 返回：底色 alpha（0~contentTintCeiling），0 表示只留模糊、不叠底色。
func contentTintAlpha(alpha float32) float32 {
	if alpha < 0 {
		return contentTintCeiling
	}
	return contentTintCeiling * min(alpha, 1)
}

// ContentPaneWithOpacity 把内容区做成指定浓淡的磨砂玻璃面板。
// 玻璃负责模糊、折射与边缘高光，内容面板色作为染色叠在它上面：
// 不透明度越高染色越浓、越接近实底，背景始终以磨砂形式隐约透出；
// 0 表示完全透明，此时连圆角描边都去掉，背景完整透出。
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
	tint := design.ContentSurfaceAlpha(t, contentTintAlpha(alpha))
	// Clarity 比结构面板（0.5）更低：正文区的底要更磨砂一些，文字才稳。
	material := glass.Glass{Tint: tint}
	if NativeGlass() {
		// 系统玻璃直接采样窗口材质（macOS 26 的 Liquid Glass）。
		material = glass.Glass{Tint: tint, Native: true, Clarity: 0.35}
	}
	return e.Radius(GlassPaneRadius).Clip().Material(material).Border(1, t.Border)
}
