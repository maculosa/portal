// 文件：internal/ui/pages/settings/background_color_test.go
// 功能：验证取色器在白、黑、灰等无法反推色相的颜色上保留色相与饱和度。
// 作者：Portal
// 日期：2026-11-16

package settings

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
)

// TestColorHSVKeepsHue 验证草稿命中时原样沿用，失效时只补回无法反推的分量。
func TestColorHSVKeepsHue(t *testing.T) {
	draft := [3]float32{210, 0.6, 0}
	black := ui.RGB(0, 0, 0)

	h, s, v := colorHSV(draft, design.FormatHex(black), black)
	if h != 210 || s != 0.6 || v != 0 {
		t.Fatalf("草稿命中时应原样沿用：%v %v %v", h, s, v)
	}

	white := ui.RGB(255, 255, 255)
	h, s, v = colorHSV(draft, "#000000", white)
	if h != 210 || s != 0 || v != 1 {
		t.Fatalf("白色应保留色相、饱和度取 0：%v %v %v", h, s, v)
	}

	h, s, _ = colorHSV([3]float32{}, "", ui.RGB(255, 0, 0))
	if h != 0 || s != 1 {
		t.Fatalf("没有草稿时应直接从 RGB 反推：%v %v", h, s)
	}

	h, s, _ = colorHSV(draft, "#112233", black)
	if h != 210 || s != 0.6 {
		t.Fatalf("纯黑应保留色相与饱和度：%v %v", h, s)
	}
}
