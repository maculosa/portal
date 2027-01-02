// 文件：internal/ui/widget/markdown_test.go
// 功能：验证共享 Markdown 预览能力：data: 内嵌图片解码与限制、HTML 块转
//       安全 Markdown、按光标定位块下标与块锚点解析。
// 作者：Portal
// 日期：2026-12-30

package widget

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
)

// tinyPNG 生成一张 w×h 的纯色 PNG 字节。
func tinyPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 255, G: 128, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("编码 PNG：%v", err)
	}
	return buf.Bytes()
}

// dataURI 把 MIME 与原始字节拼成 base64 data URI。
func dataURI(mime string, raw []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw)
}

// TestDecodeDataImagePNG 验证合法 PNG 的 data URI 解码出位图且尺寸正确。
func TestDecodeDataImagePNG(t *testing.T) {
	uri := dataURI("image/png", tinyPNG(t, 4, 3))
	src, err := DecodeDataImage(uri)
	if err != nil {
		t.Fatalf("解码 PNG data URI 失败：%v", err)
	}
	bm, ok := src.(interface{ Size() (int, int) })
	if !ok {
		t.Fatalf("应解码为位图，得到 %T", src)
	}
	if w, h := bm.Size(); w != 4 || h != 3 {
		t.Errorf("位图尺寸 = %d×%d，期望 4×3", w, h)
	}
}

// TestDecodeDataImageSVG 验证 SVG data URI 解码出矢量图。
func TestDecodeDataImageSVG(t *testing.T) {
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="20"><rect width="10" height="20"/></svg>`)
	src, err := DecodeDataImage(dataURI("image/svg+xml", svg))
	if err != nil {
		t.Fatalf("解码 SVG data URI 失败：%v", err)
	}
	svgSrc, ok := src.(interface{ Size() (float32, float32) })
	if !ok {
		t.Fatalf("应解码为 SVG，得到 %T", src)
	}
	if w, h := svgSrc.Size(); w != 10 || h != 20 {
		t.Errorf("SVG 尺寸 = %v×%v，期望 10×20", w, h)
	}
}

// TestDecodeDataImageErrors 验证各种非法输入返回对应错误且不发起网络请求。
func TestDecodeDataImageErrors(t *testing.T) {
	raw := tinyPNG(t, 2, 2)
	cases := []struct {
		name string
		url  string
		want error
	}{
		{"远程 http", "https://example.com/a.png", ErrNotDataImage},
		{"空地址", "", ErrNotDataImage},
		{"相对路径", "images/a.png", ErrNotDataImage},
		{"非 image 类型", "data:text/plain;base64,aGVsbG8=", ErrDataImageInvalid},
		{"没有逗号", "data:image/png;base64", ErrDataImageInvalid},
		{"缺少 base64", "data:image/png,aGVsbG8=", ErrDataImageInvalid},
		{"坏 base64", "data:image/png;base64,@@@", ErrDataImageInvalid},
		{"不是图片数据", dataURI("image/png", []byte("not an image")), ErrDataImageInvalid},
		{"坏 SVG", dataURI("image/svg+xml", []byte("<svg")), ErrDataImageInvalid},
		{"超过长度上限", "data:image/png;base64," + strings.Repeat("A", maxDataImageBase64), ErrDataImageTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodeDataImage(tc.url)
			if !errors.Is(err, tc.want) {
				t.Fatalf("DecodeDataImage(%q) 错误 = %v，期望 %v", tc.name, err, tc.want)
			}
		})
	}

	// 无填充的 base64 也能解码（部分编辑器会省略 =）。
	noPad := "data:image/png;base64," + strings.TrimRight(base64.StdEncoding.EncodeToString(raw), "=")
	if _, err := DecodeDataImage(noPad); err != nil {
		t.Errorf("无填充 base64 应能解码：%v", err)
	}
}

// TestDecodeDataImageTooManyPixels 验证位图像素数超过上限时返回 ErrDataImageTooLarge。
func TestDecodeDataImageTooManyPixels(t *testing.T) {
	// 只构造一个合法的 PNG 头，像素数超过上限：DecodeConfig 能读出尺寸即可，
	// 不需要真的编码上亿像素。
	var buf bytes.Buffer
	hdr := &pngHeader{width: 20000, height: 20000}
	buf.Write([]byte("\x89PNG\r\n\x1a\n"))
	ihdr := make([]byte, 13)
	ihdr[0] = byte(hdr.width >> 24)
	ihdr[1] = byte(hdr.width >> 16)
	ihdr[2] = byte(hdr.width >> 8)
	ihdr[3] = byte(hdr.width)
	ihdr[4] = byte(hdr.height >> 24)
	ihdr[5] = byte(hdr.height >> 16)
	ihdr[6] = byte(hdr.height >> 8)
	ihdr[7] = byte(hdr.height)
	ihdr[8] = 8
	ihdr[9] = 2
	writeChunk(&buf, "IHDR", ihdr)
	writeChunk(&buf, "IEND", nil)
	_, err := DecodeDataImage(dataURI("image/png", buf.Bytes()))
	if !errors.Is(err, ErrDataImageTooLarge) {
		t.Fatalf("超大像素应返回 ErrDataImageTooLarge，得到 %v", err)
	}
}

// pngHeader 仅用于构造超大尺寸的 PNG 头。
type pngHeader struct{ width, height int }

// writeChunk 向 PNG 流写入一个块（长度 + 类型 + 数据 + CRC）。
func writeChunk(buf *bytes.Buffer, typ string, data []byte) {
	var l [4]byte
	l[0] = byte(len(data) >> 24)
	l[1] = byte(len(data) >> 16)
	l[2] = byte(len(data) >> 8)
	l[3] = byte(len(data))
	buf.Write(l[:])
	buf.WriteString(typ)
	buf.Write(data)
	crc := crc32.NewIEEE()
	crc.Write([]byte(typ))
	crc.Write(data)
	var c [4]byte
	binary.BigEndian.PutUint32(c[:], crc.Sum32())
	buf.Write(c[:])
}

// TestHTMLToMarkdown 验证 HTML 块转换成安全 Markdown：格式保留、脚本与样式剥离、
// 危险链接清洗、data: 图片地址保留、<hr> 输出分隔线、无内容返回空串。
func TestHTMLToMarkdown(t *testing.T) {
	cases := []struct {
		name string
		html string
		want string
	}{
		{"行内加粗", `<p>你好 <b>世界</b></p>`, "你好 **世界**"},
		{"丢掉样式属性", `<div style="color:red">样式文本</div>`, "样式文本"},
		{"脚本剥离", `<script>alert(1)</script>`, ""},
		{"样式表剥离", `<style>.a{}</style>`, ""},
		{"水平线", `<hr>`, "---"},
		{"注释剥离", `<!-- comment -->`, ""},
		{"危险链接只留文字", `<p><a href="javascript:alert(1)">坏</a> <a href="https://go.dev">好</a></p>`, "坏 [好](https://go.dev)"},
		{"列表", `<ul><li>一</li><li>二</li></ul>`, "- 一\n- 二"},
		{"代码块", `<pre><code>func main() {}</code></pre>`, "```\nfunc main() {}\n```"},
		{"表格退化为段落", `<table><tr><td>a</td><td>b</td></tr></table>`, "a b"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := HTMLToMarkdown(tc.html); got != tc.want {
				t.Errorf("HTMLToMarkdown(%q) = %q，期望 %q", tc.html, got, tc.want)
			}
		})
	}
}

// TestHTMLToMarkdownKeepsDataImage 验证 data: 图片地址不会被富文本解析器吞掉，
// 转换后仍保留完整 URI，供内层预览的 LoadImage 解码。
func TestHTMLToMarkdownKeepsDataImage(t *testing.T) {
	uri := dataURI("image/png", tinyPNG(t, 3, 3))
	got := HTMLToMarkdown(`<p><img src="` + uri + `" alt="示意图"></p>`)
	want := "![示意图](" + uri + ")"
	if got != want {
		t.Fatalf("data 图片转换结果 = %q，期望 %q", got, want)
	}
	// 单引号与无引号写法同样接受。
	if got := HTMLToMarkdown(`<img src='` + uri + `' alt="x">`); !strings.Contains(got, uri) {
		t.Errorf("单引号 src 应保留 data 地址，得到 %q", got)
	}
	if got := HTMLToMarkdown(`<img src=` + uri + ` alt="x">`); !strings.Contains(got, uri) {
		t.Errorf("无引号 src 应保留 data 地址，得到 %q", got)
	}
	// 非 data 地址原样保留，不参与掩码。
	if got := HTMLToMarkdown(`<img src="https://example.com/a.png" alt="远程">`); !strings.Contains(got, "https://example.com/a.png") {
		t.Errorf("远程图片地址应原样保留，得到 %q", got)
	}
}

// TestMarkdownCaretBlock 验证按光标 rune 偏移定位所在顶层块，覆盖空文本、
// 开头、中间与越界位置。
func TestMarkdownCaretBlock(t *testing.T) {
	src := "# 标题\n\n第一段\n\n第二段"
	if got := MarkdownCaretBlock("", 0); got != 0 {
		t.Errorf("空文本应返回 0，得到 %d", got)
	}
	if got := MarkdownCaretBlock("只有一段", 0); got != 1 {
		t.Errorf("单块文本光标在开头应定位到第 1 块，得到 %d", got)
	}
	titleAt := MarkdownCaretBlock(src, 0)
	firstAt := MarkdownCaretBlock(src, 7)   // 「第一段」中间
	secondAt := MarkdownCaretBlock(src, 12) // 「第二段」中间
	if titleAt != 1 {
		t.Errorf("光标在标题应定位到第 1 块，得到 %d", titleAt)
	}
	if firstAt <= titleAt {
		t.Errorf("光标移到第一段应定位到更后的块：标题 %d，第一段 %d", titleAt, firstAt)
	}
	if secondAt <= firstAt {
		t.Errorf("光标移到第二段应定位到更后的块：第一段 %d，第二段 %d", firstAt, secondAt)
	}
	if got := MarkdownCaretBlock(src, -5); got != 1 {
		t.Errorf("负偏移应夹到开头（第 1 块），得到 %d", got)
	}
	if got := MarkdownCaretBlock(src, 9999); got != secondAt {
		t.Errorf("超出范围的偏移应定位到最后一块 %d，得到 %d", secondAt, got)
	}
}

// TestParseCaretAnchor 验证块锚点的生成与解析往返，以及非法锚点返回 -1。
func TestParseCaretAnchor(t *testing.T) {
	if got := ParseCaretAnchor(CaretAnchor(7)); got != 7 {
		t.Errorf("块锚点往返 = %d，期望 7", got)
	}
	for _, name := range []string{"notes", "portal-caret-", "portal-caret-0", "portal-caret-x", "portal-caret--1", ""} {
		if got := ParseCaretAnchor(name); got != -1 {
			t.Errorf("ParseCaretAnchor(%q) = %d，期望 -1", name, got)
		}
	}
}

// TestMarkdownSamplePreviewFollowsStyle 验证设置页的 Markdown 效果预览：固定示例由
// 标题、正文（链接、行内代码、加粗）与一个 Go 代码块组成，且随字号、行高与预设
// 重新排版（字号变大时标题变高，行高变大时正文变高，换预设时整体字号随之变化）。
func TestMarkdownSamplePreviewFollowsStyle(t *testing.T) {
	build := func(style domain.MarkdownStyle) *ui.Tester {
		t.Helper()
		return ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Fill().Padding(16).Children(func() {
				MarkdownSamplePreview(c, style)
			})
		}, 520, 600)
	}
	base := build(domain.MarkdownStyle{})
	for _, want := range []string{
		"标题示例",
		"正文包含 链接 与 行内代码，以及 加粗。",
		`func main() { println("hi") }`,
	} {
		if !base.HasText(want) {
			t.Fatalf("示例预览应显示 %q：%q", want, base.Texts())
		}
	}
	heading, _ := base.Find("标题示例")
	paragraph, _ := base.Find("正文包含 链接 与 行内代码，以及 加粗。")

	big := build(domain.MarkdownStyle{FontSize: 18})
	bigHeading, _ := big.Find("标题示例")
	if bigHeading.H <= heading.H {
		t.Fatalf("字号变大后预览标题应变高：%v → %v", heading.H, bigHeading.H)
	}

	loose := build(domain.MarkdownStyle{LineHeight: 2.0})
	looseParagraph, _ := loose.Find("正文包含 链接 与 行内代码，以及 加粗。")
	if looseParagraph.H <= paragraph.H {
		t.Fatalf("行高变大后预览正文应变高：%v → %v", paragraph.H, looseParagraph.H)
	}

	compact := build(domain.MarkdownStyle{Preset: "compact"})
	compactHeading, _ := compact.Find("标题示例")
	if compactHeading.H >= heading.H {
		t.Fatalf("紧凑预设应让预览标题变小：%v → %v", heading.H, compactHeading.H)
	}

	// 链接色只改颜色不改排版：文本仍完整显示。
	link := build(domain.MarkdownStyle{LinkColor: "#E8833A"})
	if !link.HasText("正文包含 链接 与 行内代码，以及 加粗。") {
		t.Fatalf("改链接色后示例正文不应消失：%q", link.Texts())
	}
}
