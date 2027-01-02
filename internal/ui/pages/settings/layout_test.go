// 文件：internal/ui/pages/settings/layout_test.go
// 功能：验证「外观」分类卡片排版的内宽换算：窗口越窄卡片越窄，超过上限后不再变宽。
// 作者：Portal
// 日期：2027-01-02

package settings

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
)

// TestAppearanceInnerWidth 验证外观卡片的可用内宽按窗口宽换算：
// 窗口内容宽先减去左右页边距、左栏、内容区留白与边框，再按 800 的卡片上限截断，
// 最后减去卡片内边距与描边。断点与字段列宽都建立在这个值上。
func TestAppearanceInnerWidth(t *testing.T) {
	cases := []struct {
		name  string
		width int
		want  float32
	}{
		{"最小窗口 780", 780, 472},
		{"中等窗口 920", 920, 612},
		{"宽窗口 1120 已到 800 上限", 1120, 766},
		{"超宽窗口 1600 不再变宽", 1600, 766},
		{"伪窄窗口 620", 620, 312},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got float32
			ui.NewTester(func(c *ui.Context) {
				got = appearanceInnerWidth(c)
			}, tc.width, 600)
			if got != tc.want {
				t.Fatalf("窗口宽 %d 时卡片内宽 = %v，期望 %v", tc.width, got, tc.want)
			}
		})
	}
}

// TestAppearanceInnerWidthPairThreshold 验证成对字段的断点落点：卡片内宽达到
// appearancePairMin 时才两列并排，两侧各占 (内宽−16)/2；低于断点回到单列。
func TestAppearanceInnerWidthPairThreshold(t *testing.T) {
	if appearanceInnerWidthAt(780) < appearancePairMin {
		t.Fatalf("780 窗口应达到并排断点 %v，实际内宽 %v", appearancePairMin, appearanceInnerWidthAt(780))
	}
	if appearanceInnerWidthAt(620) >= appearancePairMin {
		t.Fatalf("620 窗口应低于并排断点 %v，实际内宽 %v", appearancePairMin, appearanceInnerWidthAt(620))
	}
	if got := (appearanceInnerWidthAt(780) - design.SpaceLG) / 2; got != 228 {
		t.Fatalf("780 窗口的字段列宽 = %v，期望 228", got)
	}
	if got := (appearanceInnerWidthAt(1120) - design.SpaceLG) / 2; got != 375 {
		t.Fatalf("1120 窗口的字段列宽 = %v，期望 375", got)
	}
}

// appearanceInnerWidthAt 返回给定窗口宽下的卡片内宽，供断点断言用。
//
// 参数：
//   - width：窗口内容宽（DIP）。
//
// 返回：卡片内宽（DIP）。
func appearanceInnerWidthAt(width int) float32 {
	var got float32
	ui.NewTester(func(c *ui.Context) {
		got = appearanceInnerWidth(c)
	}, width, 600)
	return got
}
