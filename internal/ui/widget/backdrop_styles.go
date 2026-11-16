package widget

import (
	"cc.banmao.portal/portal/internal/ui/design"
	"github.com/egoist/mygo/ui"
)

// paintPaper 用确定性细颗粒与短纤维模拟纸张，不加载图片，也不逐帧随机闪烁。
func paintPaper(p *ui.Painter, r ui.Rect, dark bool) {
	base, shade, fiber := ui.Hex("#F4EFE4"), ui.Hex("#EAE1D0"), ui.RGBA(101, 83, 55, 0.12)
	if dark {
		base, shade, fiber = ui.Hex("#282623"), ui.Hex("#211F1C"), ui.RGBA(222, 205, 173, 0.13)
	}
	p.FillGradient(r, ui.LinearGradient{From: base, To: shade, Angle: 135, Oklab: true}, 0)
	step := max(float32(5), min(r.W, r.H)/40)
	var fibers ui.Path
	for row, y := 0, float32(0); y < r.H; row, y = row+1, y+step {
		for col, x := 0, float32(0); x < r.W; col, x = col+1, x+step {
			n := backdropNoise(uint32(row*131 + col*977 + 17))
			px := r.X + x + float32(n&255)/255*step
			py := r.Y + y + float32((n>>8)&255)/255*step
			p.Fill(ui.Rect{X: px, Y: py, W: 0.8, H: 0.8}, fiber, 0)
			if n%3 == 0 {
				length := min(step*0.7, 3+float32((n>>16)&7))
				fibers.MoveTo(px, py).QuadTo(px+length*0.5, py-0.8, px+length, py+0.6)
			}
		}
	}
	p.StrokePath(&fibers, 0.6, fiber)
}

func backdropNoise(n uint32) uint32 {
	n ^= n >> 16
	n *= 0x7feb352d
	n ^= n >> 15
	n *= 0x846ca68b
	return n ^ (n >> 16)
}

func paintFrostedSource(p *ui.Painter, r ui.Rect, dark bool) {
	from, to := ui.Hex("#ECEDF5"), ui.Hex("#E5EFF0")
	colors := [3]ui.Color{ui.Hex("#B4CDF1"), ui.Hex("#D5BBE7"), ui.Hex("#B5DDD4")}
	if dark {
		from, to = ui.Hex("#171D2B"), ui.Hex("#182C32")
		colors = [3]ui.Color{ui.Hex("#2B456C"), ui.Hex("#4B365F"), ui.Hex("#29574F")}
	}
	p.FillGradient(r, ui.LinearGradient{From: from, To: to, Angle: 135, Oklab: true}, 0)
	blocks := [3][4]float32{{-0.12, -0.15, 0.72, 0.74}, {0.57, 0.02, 0.53, 0.76}, {0.16, 0.63, 0.69, 0.58}}
	for i, b := range blocks {
		box := backdropRect(r, b[0], b[1], b[2], b[3])
		radius := min(box.W, box.H) * 0.45
		p.Shadow(box, radius, 0, 0, min(r.W, r.H)*0.1, 0, colors[i].Alpha(0.3))
		p.Fill(box, colors[i].Alpha(0.72), radius)
	}
}

// paintBrutal 的硬阴影、粗墨线与高对比几何块均为矢量，不带模糊或圆角。
func paintBrutal(p *ui.Painter, r ui.Rect, dark bool) {
	base, ink := ui.Hex("#F4EEDB"), ui.Hex("#161616")
	colors := [3]ui.Color{ui.Hex("#F7CE46"), ui.Hex("#AE9BE8"), ui.Hex("#F2775E")}
	if dark {
		base, ink = ui.Hex("#242424"), ui.Hex("#F4EEDB")
		colors = [3]ui.Color{ui.Hex("#D4AD32"), ui.Hex("#8C76C9"), ui.Hex("#CC614B")}
	}
	p.Fill(r, base, 0)
	unit := min(r.W, r.H)
	border, offset := max(float32(2), unit*0.009), max(float32(4), unit*0.022)
	blocks := [3][4]float32{{0.07, 0.1, 0.35, 0.35}, {0.65, 0.16, 0.25, 0.52}, {0.2, 0.7, 0.4, 0.2}}
	for i, b := range blocks {
		box := backdropRect(r, b[0], b[1], b[2], b[3])
		p.Fill(ui.Rect{X: box.X + offset, Y: box.Y + offset, W: box.W, H: box.H}, ink, 0)
		p.Fill(box, colors[i], 0)
		p.Stroke(box, ink, 0, border)
	}
	circle := &ui.Path{}
	circle.Circle(r.X+r.W*0.51, r.Y+r.H*0.3, unit*0.09)
	p.FillPath(circle, ink)
	for i := range 5 {
		y := r.Y + r.H*(0.51+float32(i)*0.026)
		p.Line(r.X+r.W*0.065, y, r.X+r.W*0.29, y, border, ink)
	}
	p.Stroke(backdropRect(r, 0.025, 0.035, 0.95, 0.93), ink, 0, border)
}

func backdropRect(r ui.Rect, x, y, w, h float32) ui.Rect {
	return ui.Rect{X: r.X + r.W*x, Y: r.Y + r.H*y, W: r.W * w, H: r.H * h}
}

type illustrationCanvas struct {
	p *ui.Painter
	r ui.Rect
}

func (s illustrationCanvas) move(x, y float32) *ui.Path {
	return (&ui.Path{}).MoveTo(s.r.X+x*s.r.W, s.r.Y+y*s.r.H)
}

func (s illustrationCanvas) line(path *ui.Path, x, y float32) {
	path.LineTo(s.r.X+x*s.r.W, s.r.Y+y*s.r.H)
}

func (s illustrationCanvas) curve(path *ui.Path, x1, y1, x2, y2, x, y float32) {
	path.CubeTo(s.r.X+x1*s.r.W, s.r.Y+y1*s.r.H, s.r.X+x2*s.r.W, s.r.Y+y2*s.r.H, s.r.X+x*s.r.W, s.r.Y+y*s.r.H)
}

func (s illustrationCanvas) polygon(c ui.Color, points ...[2]float32) {
	path := s.move(points[0][0], points[0][1])
	for _, point := range points[1:] {
		s.line(path, point[0], point[1])
	}
	s.p.FillPath(path.Close(), c)
}

func (s illustrationCanvas) disc(x, y, radius float32, c ui.Color) {
	path := (&ui.Path{}).Circle(s.r.X+x*s.r.W, s.r.Y+y*s.r.H, min(s.r.W, s.r.H)*radius)
	s.p.FillPath(path, c)
}

// paintIllustration 以稳定 ID 选择真实场景；调色全部来自传入预设的浅/深色。
func paintIllustration(p *ui.Painter, r ui.Rect, preset design.Preset, dark bool) {
	if _, ok := design.IllustrationPresetByID(preset.ID); !ok {
		preset = design.IllustrationPresets()[0]
	}
	from, to, colors := preset.LightFrom, preset.LightTo, preset.LightBlobs
	if dark {
		from, to, colors = preset.DarkFrom, preset.DarkTo, preset.DarkBlobs
	}
	p.FillGradient(r, ui.LinearGradient{From: from, To: to, Angle: 180, Oklab: true}, 0)
	s := illustrationCanvas{p, r}
	switch preset.ID {
	case "illustration-coast":
		s.coast(to, colors)
	case "illustration-dunes":
		s.dunes(colors)
	case "illustration-night-sky":
		s.nightSky(colors)
	default:
		s.mountains(colors)
	}
}

func (s illustrationCanvas) mountains(c [3]ui.Color) {
	s.disc(0.77, 0.23, 0.075, c[2])
	s.polygon(c[0], [2]float32{0, 0.72}, [2]float32{0.17, 0.31}, [2]float32{0.34, 0.58}, [2]float32{0.53, 0.25}, [2]float32{0.8, 0.64}, [2]float32{0.92, 0.41}, [2]float32{1, 0.58}, [2]float32{1, 1}, [2]float32{0, 1})
	s.polygon(c[2].Alpha(0.75), [2]float32{0.17, 0.31}, [2]float32{0.11, 0.455}, [2]float32{0.17, 0.42}, [2]float32{0.21, 0.45}, [2]float32{0.24, 0.42})
	s.polygon(c[2].Alpha(0.75), [2]float32{0.53, 0.25}, [2]float32{0.45, 0.39}, [2]float32{0.51, 0.36}, [2]float32{0.56, 0.405}, [2]float32{0.61, 0.365})
	s.polygon(c[1], [2]float32{0, 0.86}, [2]float32{0.23, 0.53}, [2]float32{0.44, 0.82}, [2]float32{0.72, 0.52}, [2]float32{1, 0.84}, [2]float32{1, 1}, [2]float32{0, 1})
	for i := range 7 {
		x, y := 0.045+float32(i)*0.038, 0.88+float32(i%3)*0.025
		s.polygon(c[1].Mix(c[2], 0.17), [2]float32{x, y - 0.11}, [2]float32{x - 0.025, y}, [2]float32{x + 0.025, y})
	}
}

func (s illustrationCanvas) coast(sand ui.Color, c [3]ui.Color) {
	s.disc(0.22, 0.24, 0.065, c[2])
	s.p.Fill(backdropRect(s.r, 0, 0.46, 1, 0.54), c[0], 0)
	wave := s.move(0, 0.63)
	s.curve(wave, 0.26, 0.53, 0.65, 0.77, 1, 0.59)
	s.line(wave, 1, 1)
	s.line(wave, 0, 1)
	s.p.FillPath(wave.Close(), c[1])
	shore := s.move(0, 0.87)
	s.curve(shore, 0.25, 0.69, 0.56, 1.01, 1, 0.73)
	s.line(shore, 1, 1)
	s.line(shore, 0, 1)
	s.p.FillPath(shore.Close(), sand)
	foam := s.move(0, 0.83)
	s.curve(foam, 0.25, 0.65, 0.56, 0.97, 1, 0.69)
	s.p.StrokePath(foam, max(float32(1), s.r.H*0.009), c[2].Alpha(0.75))
	// 帆船与地平线构成海岸的识别特征，不只是换色的波浪。
	s.polygon(c[1], [2]float32{0.68, 0.56}, [2]float32{0.82, 0.56}, [2]float32{0.8, 0.595}, [2]float32{0.71, 0.595})
	s.polygon(c[2], [2]float32{0.755, 0.32}, [2]float32{0.755, 0.545}, [2]float32{0.66, 0.545})
	s.polygon(c[2].Mix(c[0], 0.25), [2]float32{0.765, 0.385}, [2]float32{0.765, 0.545}, [2]float32{0.83, 0.545})
	bird := s.move(0.41, 0.27)
	s.curve(bird, 0.42, 0.24, 0.44, 0.24, 0.455, 0.27)
	s.curve(bird, 0.47, 0.24, 0.49, 0.24, 0.5, 0.27)
	s.p.StrokePath(bird, max(float32(1), s.r.H*0.006), c[1])
}

func (s illustrationCanvas) dunes(c [3]ui.Color) {
	s.disc(0.72, 0.24, 0.095, c[2])
	back := s.move(0, 0.6)
	s.curve(back, 0.22, 0.35, 0.48, 0.7, 1, 0.46)
	s.line(back, 1, 1)
	s.line(back, 0, 1)
	s.p.FillPath(back.Close(), c[0])
	front := s.move(0, 0.78)
	s.curve(front, 0.38, 0.98, 0.6, 0.39, 1, 0.73)
	s.line(front, 1, 1)
	s.line(front, 0, 1)
	s.p.FillPath(front.Close(), c[1])
	for i := range 4 {
		y := float32(i) * 0.032
		ripple := s.move(0.42, 0.86+y)
		s.curve(ripple, 0.61, 0.71+y, 0.76, 0.69+y, 0.89, 0.8+y)
		s.p.StrokePath(ripple, max(float32(0.7), s.r.H*0.003), c[0].Alpha(0.6))
	}
	// 仙人掌：主干、两条弯折枝，区别于海岸及山峦。
	cactus := s.move(0.17, 0.91)
	s.line(cactus, 0.17, 0.63)
	arm := s.move(0.17, 0.79)
	s.line(arm, 0.115, 0.79)
	s.line(arm, 0.115, 0.7)
	s.line(cactus, 0.17, 0.74)
	s.line(cactus, 0.225, 0.74)
	s.line(cactus, 0.225, 0.65)
	ink := c[1].Mix(c[0], 0.22)
	width := max(float32(2), min(s.r.W, s.r.H)*0.022)
	s.p.StrokePath(cactus, width, ink)
	s.p.StrokePath(arm, width, ink)
}

func (s illustrationCanvas) nightSky(c [3]ui.Color) {
	for i := range 44 {
		n := backdropNoise(uint32(i*977 + 29))
		x := 0.03 + float32(n&1023)/1023*0.94
		y := 0.04 + float32((n>>10)&1023)/1023*0.63
		s.disc(x, y, 0.002+float32(i%3)*0.001, c[2].Alpha(0.65+float32(i%3)*0.15))
	}
	// 两段 Bézier 弧构成新月，不靠背景色盖圆（天空仍保留渐变）。
	moon := s.move(0.79, 0.14)
	s.curve(moon, 0.67, 0.12, 0.66, 0.37, 0.8, 0.36)
	s.curve(moon, 0.72, 0.3, 0.72, 0.19, 0.79, 0.14)
	s.p.FillPath(moon.Close(), c[2])
	shooting := s.move(0.28, 0.16)
	s.line(shooting, 0.42, 0.27)
	s.p.StrokePath(shooting, max(float32(1), s.r.H*0.004), c[2].Alpha(0.6))
	s.disc(0.42, 0.27, 0.006, c[2])
	s.polygon(c[0], [2]float32{0, 0.82}, [2]float32{0.16, 0.63}, [2]float32{0.35, 0.8}, [2]float32{0.51, 0.66}, [2]float32{0.72, 0.85}, [2]float32{0.87, 0.72}, [2]float32{1, 0.83}, [2]float32{1, 1}, [2]float32{0, 1})
	hill := s.move(0, 0.93)
	s.curve(hill, 0.2, 0.74, 0.44, 1, 0.62, 0.91)
	s.curve(hill, 0.8, 0.82, 0.88, 0.86, 1, 0.94)
	s.line(hill, 1, 1)
	s.line(hill, 0, 1)
	s.p.FillPath(hill.Close(), c[1])
}
