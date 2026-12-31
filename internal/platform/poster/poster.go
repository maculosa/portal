// 文件：poster.go
// 功能：用纯 Go（golang.org/x/image）把书签信息绘制成 PNG 分享海报。
//
//	使用随二进制内嵌的 Fusion Pixel 中文字体（OFL 1.1），不依赖系统字体与 cgo。
//
// 作者：Portal
// 日期：2026-12-31
package poster

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
	"sync"
	"time"

	"cc.banmao.portal/portal/assets"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	// Width 是海报宽度（像素）。
	Width = 720
	// Height 是海报高度（像素）。
	Height = 1080
	// fontPath 是内嵌中文字体在 assets.Fonts 里的路径。
	fontPath = "fonts/fusion-pixel-10px-proportional-zh_hans.ttf"
	// 版心边距（像素）。
	padX      = 56
	padTop    = 64
	padBottom = 52
)

// ErrFontUnavailable 表示内嵌字体无法加载（正常构建不会发生）。
var ErrFontUnavailable = errors.New("platform: 海报字体不可用")

// Card 是一张书签海报需要展示的内容。所有字段都由调用方传入，海报不访问存储。
type Card struct {
	Title    string    // 书签标题（空时回退到 Host，再回退到「未命名书签」）
	Host     string    // 站点域名（可选）
	Summary  string    // 书签摘要/说明（可选，自动换行）
	Category string    // 分类名（可选，作为角标）
	Copy     string    // 推荐文案（可选，作为主引文）
	URL      string    // 书签链接（可选，底部展示）
	Date     time.Time // 生成日期（零值用当前时间）
	Brand    string    // 底部品牌名（可选，默认「Portal 书签」）
}

// 版式配色：与 Graphite 风格一致的深色底 + 青绿强调。
var (
	colorCanvas = color.RGBA{R: 10, G: 13, B: 16, A: 255}
	colorPanel  = color.RGBA{R: 17, G: 22, B: 27, A: 255}
	colorLine   = color.RGBA{R: 31, G: 39, B: 46, A: 255}
	colorText   = color.RGBA{R: 232, G: 240, B: 245, A: 255}
	colorText2  = color.RGBA{R: 163, G: 177, B: 188, A: 255}
	colorText3  = color.RGBA{R: 110, G: 125, B: 137, A: 255}
	colorAccent = color.RGBA{R: 53, G: 214, B: 168, A: 255}
)

// fontBundle 缓存解析后的字体与不同字号的 face。
type fontBundle struct {
	once  sync.Once
	font  *opentype.Font
	err   error
	mu    sync.Mutex
	faces map[float64]font.Face
}

// bundle 是全局字体缓存：字体解析一次，face 按字号复用。
var bundle = &fontBundle{faces: map[float64]font.Face{}}

// loadFont 懒加载内嵌字体，失败时返回 ErrFontUnavailable。
func (b *fontBundle) loadFont() (*opentype.Font, error) {
	b.once.Do(func() {
		data, err := assets.Fonts.ReadFile(fontPath)
		if err != nil {
			b.err = fmt.Errorf("%w: %v", ErrFontUnavailable, err)
			return
		}
		f, err := opentype.Parse(data)
		if err != nil {
			b.err = fmt.Errorf("%w: %v", ErrFontUnavailable, err)
			return
		}
		b.font = f
	})
	return b.font, b.err
}

// face 返回指定像素字号的字体 face，复用缓存。
func (b *fontBundle) face(size float64) (font.Face, error) {
	f, err := b.loadFont()
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if fc, ok := b.faces[size]; ok {
		return fc, nil
	}
	fc, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil, err
	}
	b.faces[size] = fc
	return fc, nil
}

// Render 把书签卡片绘制成 PNG 字节。
//
// 参数：
//   - card：海报内容。
//
// 返回：
//   - PNG 字节；
//   - 内嵌字体不可用时返回 ErrFontUnavailable。
func Render(card Card) ([]byte, error) {
	img, err := Draw(card)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("platform: 编码海报失败: %w", err)
	}
	return buf.Bytes(), nil
}

// Draw 把书签卡片绘制成 RGBA 图像（供测试与预览直接检查像素）。
//
// 参数：同 Render。
//
// 返回：图像与错误（字体不可用时 ErrFontUnavailable）。
func Draw(card Card) (*image.RGBA, error) {
	img := image.NewRGBA(image.Rect(0, 0, Width, Height))
	fillImage(img, img.Bounds(), colorCanvas)
	drawBackdrop(img)

	title := strings.TrimSpace(card.Title)
	if title == "" {
		title = strings.TrimSpace(card.Host)
	}
	if title == "" {
		title = "未命名书签"
	}
	host := strings.TrimSpace(card.Host)
	summary := strings.TrimSpace(card.Summary)
	copyText := strings.TrimSpace(card.Copy)
	category := strings.TrimSpace(card.Category)
	urlText := strings.TrimSpace(card.URL)
	brand := strings.TrimSpace(card.Brand)
	if brand == "" {
		brand = "Portal 书签"
	}
	date := card.Date
	if date.IsZero() {
		date = time.Now()
	}

	fSmall, err := bundle.face(20)
	if err != nil {
		return nil, err
	}
	// 顶部：品牌与日期。
	drawString(img, fSmall, padX, padTop+18, brand, colorText2)
	dateText := date.Format("2006.01.02")
	if w := measure(fSmall, dateText); w > 0 {
		drawString(img, fSmall, Width-padX-w, padTop+18, dateText, colorText3)
	}
	// 分类角标。
	if category != "" {
		drawPill(img, fSmall, padX, padTop+56, category)
	}

	// 主卡片面板。
	cardTop := padTop + 104
	cardBottom := Height - padBottom - 44
	drawRoundRect(img, image.Rect(padX, cardTop, Width-padX, cardBottom), 20, colorPanel, colorLine)

	inner := image.Rect(padX+36, cardTop+36, Width-padX-36, cardBottom-36)
	// 链接区预留在卡片底部：y 在 linkY 以下不再排正文。
	linkY := cardBottom - 26
	bodyBottom := linkY - 36
	curY := inner.Min.Y

	// 站点域名。
	if host != "" {
		drawString(img, fSmall, inner.Min.X, curY+16, host, colorAccent)
		curY += 32
	}

	// 标题：最多 3 行，超出省略。
	fTitle, err := bundle.face(44)
	if err != nil {
		return nil, err
	}
	curY += 8
	for _, line := range wrapText(fTitle, title, inner.Dx(), 3, true) {
		drawString(img, fTitle, inner.Min.X, curY+38, line, colorText)
		curY += 56
	}

	// 强调短线分隔。
	curY += 8
	fillImage(img, image.Rect(inner.Min.X, curY, inner.Min.X+64, curY+3), colorAccent)
	curY += 28

	// 推荐文案优先；没有时用摘要。
	body := copyText
	bodyColor := colorText
	if body == "" {
		body = summary
		bodyColor = colorText2
	}
	if body != "" && curY < bodyBottom {
		fBody, err := bundle.face(28)
		if err != nil {
			return nil, err
		}
		maxLines := (bodyBottom - curY) / 42
		if maxLines < 1 {
			maxLines = 1
		}
		lines := wrapText(fBody, body, inner.Dx(), maxLines, true)
		for i, line := range lines {
			drawString(img, fBody, inner.Min.X, curY+26, line, bodyColor)
			curY += 42
			if i == len(lines)-1 {
				curY += 12
			}
		}
	}

	// 推荐文案与摘要同时存在时，摘要作为补充紧跟其后。
	if copyText != "" && summary != "" && summary != copyText && curY < bodyBottom {
		fNote, err := bundle.face(22)
		if err != nil {
			return nil, err
		}
		maxLines := (bodyBottom - curY) / 32
		if maxLines > 0 {
			for _, line := range wrapText(fNote, summary, inner.Dx(), maxLines, true) {
				drawString(img, fNote, inner.Min.X, curY+20, line, colorText3)
				curY += 32
			}
		}
	}

	// 底部链接：卡片内贴底，超宽省略。
	if urlText != "" {
		fLink, err := bundle.face(20)
		if err != nil {
			return nil, err
		}
		if display := fitLine(fLink, stripScheme(urlText)+"  ↗", inner.Dx()); display != "" {
			drawString(img, fLink, inner.Min.X, linkY, display, colorAccent)
		}
	}

	// 页脚。
	fFoot, err := bundle.face(18)
	if err != nil {
		return nil, err
	}
	drawString(img, fFoot, padX, Height-padBottom+8, "每日一个书签，慢慢读", colorText3)
	return img, nil
}

// drawBackdrop 绘制背景：顶部强调细条与左上角柔和光晕。
func drawBackdrop(img *image.RGBA) {
	for x := 0; x < Width; x++ {
		alpha := uint8(float64(255-x)/float64(Width)*140 + 10)
		img.SetRGBA(x, 0, color.RGBA{R: colorAccent.R, G: colorAccent.G, B: colorAccent.B, A: alpha})
	}
	// 左上角径向光晕：距离越远越透明。
	cx, cy, radius := 90.0, 60.0, 320.0
	maxY := int(math.Min(float64(Height), cy+radius))
	maxX := int(math.Min(float64(Width), cx+radius))
	for y := 0; y < maxY; y++ {
		for x := 0; x < maxX; x++ {
			dx, dy := float64(x)-cx, float64(y)-cy
			d := dx*dx + dy*dy
			if d >= radius*radius {
				continue
			}
			blendPixel(img, x, y, colorAccent, (1-d/(radius*radius))*0.14)
		}
	}
}

// blendPixel 以 alpha 透明度把 c 混合到像素上。
func blendPixel(img *image.RGBA, x, y int, c color.RGBA, alpha float64) {
	if alpha <= 0 || !image.Pt(x, y).In(img.Bounds()) {
		return
	}
	if alpha > 1 {
		alpha = 1
	}
	dst := img.RGBAAt(x, y)
	img.SetRGBA(x, y, color.RGBA{
		R: uint8(float64(c.R)*alpha + float64(dst.R)*(1-alpha)),
		G: uint8(float64(c.G)*alpha + float64(dst.G)*(1-alpha)),
		B: uint8(float64(c.B)*alpha + float64(dst.B)*(1-alpha)),
		A: 255,
	})
}

// fillImage 用纯色填充矩形。
func fillImage(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

// drawString 在 (x, baseline) 绘制一行文字。
func drawString(img *image.RGBA, face font.Face, x, baseline int, text string, c color.Color) {
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(c),
		Face: face,
		Dot:  fixed.P(x, baseline),
	}
	d.DrawString(text)
}

// measure 返回文字在 face 下的绘制宽度（像素）。
func measure(face font.Face, text string) int {
	return font.MeasureString(face, text).Ceil()
}

// wrapText 按宽度换行，最多 maxLines 行；ellipsis 为 true 时截断的末行补省略号。
func wrapText(face font.Face, text string, maxWidth, maxLines int, ellipsis bool) []string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if text == "" || maxWidth <= 0 || maxLines <= 0 {
		return nil
	}
	var lines []string
	truncated := false
	for pi, para := range strings.Split(text, "\n") {
		if pi > 0 && len(lines) >= maxLines {
			truncated = true
			break
		}
		para = strings.TrimSpace(para)
		if para == "" {
			if len(lines) < maxLines {
				lines = append(lines, "")
			}
			continue
		}
		runes := []rune(para)
		start := 0
		for start < len(runes) {
			if len(lines) >= maxLines {
				truncated = true
				break
			}
			end := start
			for end < len(runes) {
				if measure(face, string(runes[start:end+1])) > maxWidth && end > start {
					break
				}
				end++
			}
			// 尽量在空格或标点处断行，避免切开英文单词。
			if end < len(runes) {
				for cut := end; cut > start+1 && cut > end-8; cut-- {
					if isBreakRune(runes[cut-1]) {
						end = cut
						break
					}
				}
			}
			if end <= start {
				end = start + 1
			}
			lines = append(lines, strings.TrimRight(string(runes[start:end]), " "))
			start = end
			for start < len(runes) && runes[start] == ' ' {
				start++
			}
		}
	}
	if ellipsis && truncated && len(lines) > 0 {
		last := []rune(lines[len(lines)-1])
		for len(last) > 0 && measure(face, string(last)+"…") > maxWidth {
			last = last[:len(last)-1]
		}
		lines[len(lines)-1] = string(last) + "…"
	}
	return lines
}

// fitLine 把单行文本裁到 maxWidth 内，超宽时末尾加省略号。
func fitLine(face font.Face, text string, maxWidth int) string {
	if measure(face, text) <= maxWidth {
		return text
	}
	runes := []rune(text)
	for len(runes) > 0 {
		runes = runes[:len(runes)-1]
		candidate := string(runes) + "…"
		if measure(face, candidate) <= maxWidth {
			return candidate
		}
	}
	return ""
}

// isBreakRune 判断是否适合作为断行点。
func isBreakRune(r rune) bool {
	switch r {
	case ' ', ',', '.', ';', ':', '，', '。', '；', '：', '、', '）', ')', '】', '》', '-', '/':
		return true
	}
	return false
}

// drawPill 在 (x, y) 绘制分类胶囊标签。
func drawPill(img *image.RGBA, face font.Face, x, y int, text string) {
	w := measure(face, text) + 28
	h := 32
	drawRoundRect(img, image.Rect(x, y, x+w, y+h), 16, colorRGBA(53, 214, 168, 0.18), colorAccent)
	drawString(img, face, x+14, y+22, text, colorAccent)
}

// colorRGBA 把 RGB 与透明度合成带 alpha 的色值（alpha 为 0~1）。
func colorRGBA(r, g, b uint8, alpha float64) color.RGBA {
	if alpha < 0 {
		alpha = 0
	}
	if alpha > 1 {
		alpha = 1
	}
	return color.RGBA{R: r, G: g, B: b, A: uint8(alpha*255 + 0.5)}
}

// drawRoundRect 绘制 1px 描边的圆角矩形（先填充底色再描边）。
func drawRoundRect(img *image.RGBA, r image.Rectangle, radius int, fill, border color.RGBA) {
	if r.Dx() <= 0 || r.Dy() <= 0 {
		return
	}
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			// 距外边界 1px 内为描边，其余填充；四角按圆角半径裁剪。
			edge := x == r.Min.X || x == r.Max.X-1 || y == r.Min.Y || y == r.Max.Y-1
			corner := cornerCoverage(x, y, r, radius)
			if corner <= 0 {
				continue
			}
			base := fill
			if edge {
				base = border
			}
			// 颜色的自身透明度与圆角覆盖率相乘，再做标准 over 混合。
			a := corner * float64(base.A) / 255
			if a <= 0 {
				continue
			}
			dst := img.RGBAAt(x, y)
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(float64(base.R)*a + float64(dst.R)*(1-a)),
				G: uint8(float64(base.G)*a + float64(dst.G)*(1-a)),
				B: uint8(float64(base.B)*a + float64(dst.B)*(1-a)),
				A: uint8(math.Max(float64(dst.A), 255*corner)),
			})
		}
	}
}

// cornerCoverage 返回像素 (x,y) 在圆角矩形 r（圆角半径 radius）内的覆盖率（0~1）。
func cornerCoverage(x, y int, r image.Rectangle, radius int) float64 {
	if radius <= 0 {
		return 1
	}
	if radius > r.Dx()/2 {
		radius = r.Dx() / 2
	}
	if radius > r.Dy()/2 {
		radius = r.Dy() / 2
	}
	// 找到该像素所在角的圆心；非角区域直接返回 1。
	cx, cy := 0, 0
	inCorner := false
	switch {
	case x < r.Min.X+radius && y < r.Min.Y+radius:
		cx, cy, inCorner = r.Min.X+radius, r.Min.Y+radius, true
	case x >= r.Max.X-radius && y < r.Min.Y+radius:
		cx, cy, inCorner = r.Max.X-radius-1, r.Min.Y+radius, true
	case x < r.Min.X+radius && y >= r.Max.Y-radius:
		cx, cy, inCorner = r.Min.X+radius, r.Max.Y-radius-1, true
	case x >= r.Max.X-radius && y >= r.Max.Y-radius:
		cx, cy, inCorner = r.Max.X-radius-1, r.Max.Y-radius-1, true
	}
	if !inCorner {
		return 1
	}
	dx := math.Abs(float64(x) - float64(cx))
	dy := math.Abs(float64(y) - float64(cy))
	d := math.Hypot(dx, dy)
	rr := float64(radius)
	if d <= rr-1 {
		return 1
	}
	if d >= rr {
		return 0
	}
	return rr - d
}

// stripScheme 去掉链接的协议前缀，便于海报底部展示。
func stripScheme(raw string) string {
	s := strings.TrimSpace(raw)
	lower := strings.ToLower(s)
	for _, prefix := range []string{"https://", "http://"} {
		if strings.HasPrefix(lower, prefix) {
			return s[len(prefix):]
		}
	}
	return s
}
