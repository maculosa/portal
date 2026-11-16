// 文件：internal/ui/widget/backdrop.go
// 功能：窗口背景的可配置绘制：内置极光 / 预设 / 纯色 / 渐变 / 本地图片，
//       并支持背景不透明度与图片暗化遮罩。
// 作者：Portal
// 日期：2026-11-16

package widget

import (
	"cc.banmao.portal/portal/internal/ui/design"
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
	// Opacity 是背景不透明度（0.2~1）；0 表示完全不透明。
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

// GlassBackdropWith 构建窗口根背景：先铺主题底色，再按参数绘制背景层，
// 最后按不透明度淡出并叠加暗化遮罩。子界面在这之后绘制，不受透明度影响。
//
// 参数：
//   - c：绘制上下文；
//   - b：本帧背景参数。
//
// 返回：填满父容器的背景元素。
func GlassBackdropWith(c *ui.Context, b Backdrop) *ui.Element {
	return ui.Column(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
		paintBackdrop(p, r, c, b)
	})
}

// paintBackdrop 绘制背景各层。背景元素每帧重绘，这里只做绘制，不读盘、不解码。
func paintBackdrop(p *ui.Painter, r ui.Rect, c *ui.Context, b Backdrop) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	t := c.Theme()
	dark := t.Dark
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
		p.FillGradient(r, ui.LinearGradient{From: b.From, To: b.To, Angle: angleOr(b.Angle), Oklab: true}, 0)
	case design.BackdropPreset:
		paintPreset(p, r, b.Preset, dark)
	case design.BackdropImage:
		p.Image(b.Image, r, b.Fit)
	default:
		paintAurora(p, r, dark)
	}

	// 背景不透明度：用主题底色把整层背景按比例淡出；0 表示完全透明（整层被盖住）。
	if opacity := b.Opacity; opacity >= 0 && opacity < 1 {
		p.Fill(r, t.Background.Alpha(1-opacity), 0)
	}

	// 图片暗化放在淡出之后，保证遮罩强度不受背景不透明度影响。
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
func ContentPaneWithOpacity(e *ui.Element, t *ui.Theme, alpha float32) *ui.Element {
	if alpha == 0 {
		return e.Radius(GlassPaneRadius).Clip()
	}
	return e.Radius(GlassPaneRadius).Clip().
		Background(design.ContentSurfaceAlpha(t, alpha)).Border(1, t.Border)
}
