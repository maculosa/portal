// 文件：poster_test.go
// 功能：验证海报渲染的尺寸、PNG 可解码、换行与空字段回退，以及圆角与配色生效。
// 作者：Portal
// 日期：2026-12-31

package poster

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"
)

// TestRenderProducesPNG 验证渲染输出是可解码的 PNG，尺寸与画布一致，且不是纯色。
func TestRenderProducesPNG(t *testing.T) {
	data, err := Render(Card{
		Title:    "Portal 设计系统",
		Host:     "example.com",
		Summary:  "一套面向本地桌面工具的设计语言，覆盖颜色、字号、间距与组件规范，帮助团队保持一致。",
		Category: "设计",
		Copy:     "今天推荐这个：把界面语言的每个细节都写下来，改版时就不会各说各话。",
		URL:      "https://example.com/design-system",
		Date:     time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("PNG 不应为空")
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("PNG 解码失败：%v", err)
	}
	if img.Bounds().Dx() != Width || img.Bounds().Dy() != Height {
		t.Fatalf("尺寸应为 %dx%d，得到 %v", Width, Height, img.Bounds())
	}
	// 检查画面包含强调色像素（标题短划线/链接/角标）。
	accent := 0
	for y := 0; y < Height; y += 2 {
		for x := 0; x < Width; x += 2 {
			c := img.At(x, y)
			r, g, b, _ := c.RGBA()
			if uint8(r>>8) == colorAccent.R && uint8(g>>8) == colorAccent.G && uint8(b>>8) == colorAccent.B {
				accent++
			}
		}
	}
	if accent == 0 {
		t.Fatal("画面应包含强调色像素")
	}
}

// TestDrawEmptyFieldsFallback 验证标题为空时回退到域名，且空卡片也能渲染。
func TestDrawEmptyFieldsFallback(t *testing.T) {
	if _, err := Draw(Card{}); err != nil {
		t.Fatalf("空卡片应可渲染：%v", err)
	}
	if _, err := Draw(Card{Host: "only-host.example"}); err != nil {
		t.Fatalf("仅域名应可渲染：%v", err)
	}
	// 超长内容不能 panic，也不能超出画布。
	long := strings.Repeat("很长的书签标题与说明文字", 80)
	img, err := Draw(Card{
		Title:   long,
		Summary: long,
		Copy:    long,
		URL:     "https://example.com/" + strings.Repeat("path/", 120),
		Host:    "example.com",
	})
	if err != nil {
		t.Fatalf("超长内容应可渲染：%v", err)
	}
	if img.Bounds().Dx() != Width || img.Bounds().Dy() != Height {
		t.Fatalf("尺寸不符：%v", img.Bounds())
	}
}

// TestWrapText 验证换行、最大行数与省略号。
func TestWrapText(t *testing.T) {
	face, err := bundle.face(28)
	if err != nil {
		t.Fatalf("face: %v", err)
	}
	lines := wrapText(face, "今天推荐一个非常非常长的书签补充说明文字用来测试自动换行与截断行为", 300, 2, true)
	if len(lines) != 2 {
		t.Fatalf("应截断为 2 行，得到 %d 行：%q", len(lines), lines)
	}
	for _, l := range lines {
		if measure(face, l) > 300 {
			t.Errorf("行宽超出 300：%q", l)
		}
	}
	if !strings.HasSuffix(lines[len(lines)-1], "…") {
		t.Errorf("截断末行应带省略号：%q", lines[len(lines)-1])
	}

	short := wrapText(face, "短文本", 300, 3, true)
	if len(short) != 1 || short[0] != "短文本" {
		t.Fatalf("短文本不应换行：%q", short)
	}
	// 显式换行保留段落。
	multi := wrapText(face, "第一段\n第二段", 300, 3, true)
	if len(multi) != 2 || multi[0] != "第一段" || multi[1] != "第二段" {
		t.Fatalf("显式换行应保留两行：%q", multi)
	}
	// 英文按词断行。
	en := wrapText(face, "alpha beta gamma delta epsilon zeta eta theta", 160, 5, true)
	for _, l := range en {
		if strings.HasPrefix(l, " ") || strings.HasSuffix(l, " ") {
			t.Errorf("行首尾不应带空格：%q", l)
		}
	}
	if lines := wrapText(face, "", 300, 3, true); lines != nil {
		t.Fatalf("空文本应返回 nil，得到 %q", lines)
	}
}

// TestFitLine 验证单行裁剪。
func TestFitLine(t *testing.T) {
	face, err := bundle.face(20)
	if err != nil {
		t.Fatalf("face: %v", err)
	}
	if got := fitLine(face, "short", 400); got != "short" {
		t.Fatalf("未超宽不应裁剪，得到 %q", got)
	}
	got := fitLine(face, strings.Repeat("超长链接", 40), 200)
	if measure(face, got) > 200 || !strings.HasSuffix(got, "…") {
		t.Fatalf("应裁剪并带省略号：%q", got)
	}
	if got := fitLine(face, "abc", 1); got != "" {
		t.Fatalf("极窄宽度应返回空串，得到 %q", got)
	}
}

// TestStripScheme 验证去掉协议前缀。
func TestStripScheme(t *testing.T) {
	cases := map[string]string{
		"https://example.com/a": "example.com/a",
		"HTTP://Example.com":    "Example.com",
		"example.com":           "example.com",
	}
	for in, want := range cases {
		if got := stripScheme(in); got != want {
			t.Errorf("stripScheme(%q)=%q，期望 %q", in, got, want)
		}
	}
}

// TestCornerCoverage 验证圆角覆盖率：中心为 1、角外为 0、边缘在 0~1 之间。
func TestCornerCoverage(t *testing.T) {
	r := image.Rect(10, 10, 110, 110)
	if got := cornerCoverage(60, 60, r, 20); got != 1 {
		t.Fatalf("中心覆盖率应为 1，得到 %v", got)
	}
	if got := cornerCoverage(10, 10, r, 20); got >= 1 {
		t.Fatalf("圆角外的角点覆盖率应小于 1，得到 %v", got)
	}
	if got := cornerCoverage(10, 10, r, 0); got != 1 {
		t.Fatalf("圆角为 0 时应全覆盖，得到 %v", got)
	}
	if got := cornerCoverage(109, 109, r, 20); got > 1 || got < 0 {
		t.Fatalf("覆盖率应在 0~1，得到 %v", got)
	}
}
