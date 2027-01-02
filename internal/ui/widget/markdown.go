// 文件：internal/ui/widget/markdown.go
// 功能：共享的 Markdown 预览能力：安全解码 data: 内嵌图片、把 HTML 块转成
//       安全的 Markdown 片段渲染、按正文光标定位顶层块，以及统一的预览选项。
// 作者：Portal
// 日期：2026-12-30

package widget

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // DecodeConfig 识别 GIF
	_ "image/jpeg" // DecodeConfig 识别 JPEG
	_ "image/png"  // DecodeConfig 识别 PNG
	"regexp"
	"strconv"
	"strings"

	_ "golang.org/x/image/bmp"  // DecodeConfig 识别 BMP
	_ "golang.org/x/image/webp" // DecodeConfig 识别 WebP

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
	"github.com/egoist/mygo/ui/richtext"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
)

const (
	// maxDataImageBase64 是 data: 图片 URI 的长度上限（约 6 MiB 原始数据）。
	maxDataImageBase64 = 8 << 20
	// maxDataImagePixels 是位图图片的像素数上限，与 mygo 富文本粘贴保持一致。
	maxDataImagePixels = 1 << 25
	// maxSVGImageBytes 是内嵌 SVG 的字节数上限，避免解析超大矢量文档。
	maxSVGImageBytes = 2 << 20
)

// ErrNotDataImage 表示地址不是 data: 内嵌图片（网络图片不抓取）。
var ErrNotDataImage = errors.New("只支持 data: 内嵌图片")

// ErrDataImageInvalid 表示 data: 图片格式不支持或内容损坏。
var ErrDataImageInvalid = errors.New("data: 图片格式不支持或内容损坏")

// ErrDataImageTooLarge 表示 data: 图片超过长度、像素或字节上限。
var ErrDataImageTooLarge = errors.New("data: 图片超过大小限制")

// DecodeDataImage 解码 data:image/...;base64,... 内嵌图片，作为 markdown.Options.LoadImage
// 使用。只接受 base64 编码的 image/* 数据 URI；远程地址与其它协议一律返回错误，
// 不发起网络请求。位图按像素上限校验，SVG 按字节上限校验。
//
// 参数：
//   - url：图片地址。
//
// 返回：
//   - 解码后的图片源（*ui.Bitmap 或 *ui.SVG）；
//   - 非 data: 地址返回 ErrNotDataImage，格式不支持或损坏返回 ErrDataImageInvalid，
//     超过限制返回 ErrDataImageTooLarge。
func DecodeDataImage(url string) (ui.ImageSource, error) {
	if len(url) < 5 || !strings.EqualFold(url[:5], "data:") {
		return nil, ErrNotDataImage
	}
	if len(url) > maxDataImageBase64 {
		return nil, ErrDataImageTooLarge
	}
	meta, payload, ok := strings.Cut(url[5:], ",")
	if !ok {
		return nil, ErrDataImageInvalid
	}
	parts := strings.Split(meta, ";")
	if len(parts) < 2 || !strings.EqualFold(parts[len(parts)-1], "base64") {
		return nil, ErrDataImageInvalid
	}
	mime := strings.ToLower(strings.TrimSpace(parts[0]))
	if !strings.HasPrefix(mime, "image/") {
		return nil, ErrDataImageInvalid
	}
	raw, err := decodeBase64(payload)
	if err != nil {
		return nil, ErrDataImageInvalid
	}
	if mime == "image/svg+xml" {
		if len(raw) > maxSVGImageBytes {
			return nil, ErrDataImageTooLarge
		}
		svg, err := ui.ParseSVG(raw)
		if err != nil {
			return nil, ErrDataImageInvalid
		}
		return svg, nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, ErrDataImageInvalid
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxDataImagePixels {
		return nil, ErrDataImageTooLarge
	}
	bm, err := ui.DecodeBitmap(raw)
	if err != nil {
		return nil, ErrDataImageInvalid
	}
	return bm, nil
}

// decodeBase64 解码 base64 载荷：先按带填充的标准编码，失败时再试无填充编码。
//
// 参数：
//   - s：base64 文本。
//
// 返回：解码后的字节；两种编码都失败时返回错误。
func decodeBase64(s string) ([]byte, error) {
	if raw, err := base64.StdEncoding.DecodeString(s); err == nil {
		return raw, nil
	}
	return base64.RawStdEncoding.DecodeString(strings.TrimRight(s, "="))
}

// NewMarkdownOptions 返回默认风格的 Markdown 预览统一选项，等价于
// NewMarkdownOptionsWith(t, domain.MarkdownStyle{}, onLink)。保留给不需要自定义设置的调用点。
//
// 参数：
//   - t：当前主题；
//   - onLink：点击链接时的回调（包括 #标题 锚点）。
//
// 返回：可交给 markdown.View 的选项。
func NewMarkdownOptions(t *ui.Theme, onLink func(string)) *markdown.Options {
	return NewMarkdownOptionsWith(t, domain.MarkdownStyle{}, onLink)
}

// NewMarkdownOptionsWith 返回 Markdown 预览的统一选项：GFM 扩展、按显示设置生成的
// 笔记主题令牌（design.NoteMarkdownThemeWith）、data: 内嵌图片加载（DecodeDataImage）、
// 链接回调与 HTML 块安全渲染。返回值按主题与设置由调用方缓存，二者不变时复用同一份
// 以保留段落解析缓存。
//
// 参数：
//   - t：当前主题；
//   - style：Markdown 显示设置（预设与逐项覆盖；零值表示默认 Graphite 风格）；
//   - onLink：点击链接时的回调（包括 #标题 锚点）。
//
// 返回：可交给 markdown.View 的选项。
func NewMarkdownOptionsWith(t *ui.Theme, style domain.MarkdownStyle, onLink func(string)) *markdown.Options {
	inner := &markdown.Options{
		Theme:          design.NoteMarkdownThemeWith(t, style),
		Extensions:     parser.GFM,
		LoadImage:      DecodeDataImage,
		OnLink:         onLink,
		ShareSelection: true,
	}
	return &markdown.Options{
		Theme:      inner.Theme,
		Extensions: parser.GFM,
		LoadImage:  DecodeDataImage,
		OnLink:     onLink,
		AnchorBlock: func(d *parser.Document, name string) int {
			if i := ParseCaretAnchor(name); i > 0 && i < d.Len() {
				return i
			}
			return -1
		},
		HTML: func(c *ui.Context, html string) {
			renderHTMLBlock(c, html, inner)
		},
	}
}

// renderHTMLBlock 把原始 HTML 块安全地渲染成 Markdown：先掩掉 data: 图片地址
// 避免解析器把位图转成附件后丢失 URL，再用 richtext.ParseHTML 转成 Markdown
// 交给内层 markdown.View；转换不出内容时按等宽灰字显示原文兜底。
//
// 参数：
//   - c：当前帧上下文；
//   - html：HTML 块原文；
//   - inner：内层预览选项（ShareSelection 为真，共享外层选区）。
func renderHTMLBlock(c *ui.Context, html string, inner *markdown.Options) {
	md := HTMLToMarkdown(html)
	if strings.TrimSpace(md) == "" {
		ui.Text(c, html).Font("monospace").FontSize(design.FontCaption).
			TextColor(design.GraphiteText3())
		return
	}
	markdown.View(c, md, inner)
}

// htmlSrcAttr 匹配 HTML 标签里的 src 属性（双引号、单引号与无引号三种写法）。
var htmlSrcAttr = regexp.MustCompile(`(?i)\ssrc\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)

// HTMLToMarkdown 把一段原始 HTML 转成安全的 Markdown：脚本、样式、head 等标签由
// richtext.ParseHTML 剥离，javascript:/data: 等危险链接被清洗，行内格式与标题 /
// 列表 / 引用 / 代码块 / 链接保留；data: 图片地址原样保留给内层预览的 LoadImage；
// 仅含 <hr> 的块输出分隔线，其余解析不出内容的块返回空串。
//
// 参数：
//   - html：HTML 块原文。
//
// 返回：等价的 Markdown 文本，可能为空。
func HTMLToMarkdown(html string) string {
	masked, images := maskHTMLDataImages(html)
	md := richtext.ParseHTML(masked).Markdown()
	for i, uri := range images {
		placeholder := fmt.Sprintf("(portal-data-image-%d)", i)
		md = strings.ReplaceAll(md, placeholder, "("+uri+")")
	}
	if strings.TrimSpace(md) == "" && strings.Contains(strings.ToLower(html), "<hr") {
		return "---"
	}
	return md
}

// maskHTMLDataImages 把 HTML 里 src="data:..." 的地址替换成占位地址，并返回原地址清单。
// 占位地址不含 Markdown 特殊字符，转换完成后按序号换回原地址。
//
// 参数：
//   - src：HTML 原文。
//
// 返回：
//   - 替换后的 HTML；
//   - 按出现顺序记录的原 data: 地址。
func maskHTMLDataImages(src string) (string, []string) {
	matches := htmlSrcAttr.FindAllStringSubmatchIndex(src, -1)
	if len(matches) == 0 {
		return src, nil
	}
	var b strings.Builder
	var uris []string
	last := 0
	for _, m := range matches {
		val := ""
		switch {
		case m[2] >= 0:
			val = src[m[2]:m[3]]
		case m[4] >= 0:
			val = src[m[4]:m[5]]
		case m[6] >= 0:
			val = src[m[6]:m[7]]
		}
		val = strings.TrimSpace(val)
		if !strings.HasPrefix(strings.ToLower(val), "data:") {
			continue
		}
		b.WriteString(src[last:m[0]])
		fmt.Fprintf(&b, ` src="portal-data-image-%d"`, len(uris))
		uris = append(uris, val)
		last = m[1]
	}
	if len(uris) == 0 {
		return src, nil
	}
	b.WriteString(src[last:])
	return b.String(), uris
}

// MarkdownCaretBlock 返回 Markdown 正文中指定 rune 偏移所在（或之前最近）的顶层块下标，
// 供切到预览时定位滚动目标。下标与 parser.Document 的块序号一致，可直接交给
// Options.AnchorBlock 使用。
//
// 参数：
//   - src：Markdown 原文；
//   - runeOff：光标在正文里的 rune 偏移（超出范围时夹到首尾）。
//
// 返回：顶层块下标；正文没有任何块时返回 0。
func MarkdownCaretBlock(src string, runeOff int) int {
	if runeOff < 0 {
		runeOff = 0
	}
	byteOff := byteOffset(src, runeOff)
	d := parser.New(parser.GFM)
	d.Set(src)
	best := 0
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		if b.Parent != 0 {
			continue
		}
		if b.Start <= byteOff {
			best = i
		}
	}
	if best == 0 && d.Len() > 1 {
		return 1
	}
	return best
}

// byteOffset 把 rune 偏移换算成字节偏移；超过文本长度时返回文本字节长度。
//
// 参数：
//   - s：文本；
//   - runeOff：rune 偏移。
//
// 返回：字节偏移。
func byteOffset(s string, runeOff int) int {
	if runeOff <= 0 {
		return 0
	}
	n := 0
	for i := range s {
		if n == runeOff {
			return i
		}
		n++
	}
	return len(s)
}

// ParseCaretAnchor 解析「跳到指定块」的锚点名（如 portal-caret-3），返回块下标；
// 不是该前缀或数字非法时返回 -1。
//
// 参数：
//   - name：锚点名（已去掉 #）。
//
// 返回：块下标；不是光标定位锚点时为 -1。
func ParseCaretAnchor(name string) int {
	const prefix = "portal-caret-"
	if !strings.HasPrefix(name, prefix) {
		return -1
	}
	i, err := strconv.Atoi(strings.TrimPrefix(name, prefix))
	if err != nil || i <= 0 {
		return -1
	}
	return i
}

// CaretAnchor 返回「跳到指定块」的锚点名。
//
// 参数：
//   - block：顶层块下标。
//
// 返回：形如 portal-caret-3 的锚点名。
func CaretAnchor(block int) string {
	return "portal-caret-" + strconv.Itoa(block)
}

// markdownSampleSource 是设置页效果预览的固定示例：标题、正文（含链接、行内代码
// 与加粗）与一个 Go 代码块，用来演示预设、链接色、字号、行高与代码高亮的效果。
const markdownSampleSource = "## 标题示例\n\n正文包含 [链接](https://example.com) 与 `行内代码`，以及 **加粗**。\n\n```go\nfunc main() { println(\"hi\") }\n```\n"

// MarkdownSamplePreview 用给定的显示设置渲染固定示例，供设置页的 Markdown 预览卡使用。
// 示例不含任何用户数据，链接点击为空操作；每次构建都按当前设置重建选项，
// 所以预设、链接色、字号、行高与代码高亮的改动在一帧后即反映到预览里。
//
// 参数：
//   - c：绘制上下文；
//   - style：Markdown 显示设置（预设与逐项覆盖；零值表示默认 Graphite 风格）。
//
// 返回：包裹示例的列元素，可继续链式设置宽度约束。
func MarkdownSamplePreview(c *ui.Context, style domain.MarkdownStyle) ui.Element {
	box := ui.Column(c).Key("markdown-sample").FillWidth()
	box.Children(func() {
		opts := NewMarkdownOptionsWith(c.Theme(), style, func(string) {})
		markdown.View(c, markdownSampleSource, opts)
	})
	return box
}
