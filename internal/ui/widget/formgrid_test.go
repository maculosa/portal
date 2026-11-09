// 文件：formgrid_test.go
// 功能：验证 12 列表单栅格的换行规则与窄窗回退行为。
// 作者：Portal
// 日期：2026-11-09

package widget

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestPlaceGridFields 验证 12 列栅格的排布：放不下换行、越界列数被收敛。
func TestPlaceGridFields(t *testing.T) {
	cases := []struct {
		name  string
		spans []int
		want  []gridPlacement
	}{
		{
			name:  "整行",
			spans: []int{12},
			want:  []gridPlacement{{Row: 1, Col: 1, Span: 12}},
		},
		{
			name:  "两个半行",
			spans: []int{6, 6},
			want:  []gridPlacement{{Row: 1, Col: 1, Span: 6}, {Row: 1, Col: 7, Span: 6}},
		},
		{
			name:  "放不下换行",
			spans: []int{6, 4, 4},
			want:  []gridPlacement{{Row: 1, Col: 1, Span: 6}, {Row: 1, Col: 7, Span: 4}, {Row: 2, Col: 1, Span: 4}},
		},
		{
			name:  "三个五列各自换行",
			spans: []int{5, 5, 5},
			want:  []gridPlacement{{Row: 1, Col: 1, Span: 5}, {Row: 1, Col: 6, Span: 5}, {Row: 2, Col: 1, Span: 5}},
		},
		{
			name:  "越界列数收敛",
			spans: []int{0, -3, 20},
			want:  []gridPlacement{{Row: 1, Col: 1, Span: 1}, {Row: 1, Col: 2, Span: 1}, {Row: 2, Col: 1, Span: 12}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := placeGridFields(tc.spans)
			if len(got) != len(tc.want) {
				t.Fatalf("位置数应为 %d，得到 %d：%+v", len(tc.want), len(got), got)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Errorf("第 %d 项应为 %+v，得到 %+v", i+1, tc.want[i], got[i])
				}
			}
		})
	}
}

// TestEffectiveSpans 验证窄窗回退规则：宽窗原样、成对字段 6+6、其余短字段整行。
func TestEffectiveSpans(t *testing.T) {
	cases := []struct {
		name   string
		fields []FormField
		narrow bool
		want   []int
	}{
		{
			name:   "宽窗保持声明列数",
			fields: []FormField{{Span: 5}, {Span: 2}, {Span: 3}, {Span: 7}},
			narrow: false,
			want:   []int{5, 2, 3, 7},
		},
		{
			name:   "窄窗成对五列变两个半行",
			fields: []FormField{{Span: 5}, {Span: 5}},
			narrow: true,
			want:   []int{6, 6},
		},
		{
			name:   "窄窗四连五列两两成行",
			fields: []FormField{{Span: 5}, {Span: 5}, {Span: 5}, {Span: 5}},
			narrow: true,
			want:   []int{6, 6, 6, 6},
		},
		{
			name:   "窄窗三列字段回到整行",
			fields: []FormField{{Span: 3}, {Span: 3}},
			narrow: true,
			want:   []int{12, 12},
		},
		{
			name:   "窄窗单列短字段独占一行",
			fields: []FormField{{Span: 5}, {Span: 2}, {Span: 12}},
			narrow: true,
			want:   []int{12, 12, 12},
		},
		{
			name:   "窄窗六列与整行保持不变",
			fields: []FormField{{Span: 6}, {Span: 6}, {Span: 12}},
			narrow: true,
			want:   []int{6, 6, 12},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := effectiveSpans(tc.fields, tc.narrow)
			if len(got) != len(tc.want) {
				t.Fatalf("列数应为 %d 项，得到 %d：%v", len(tc.want), len(got), got)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Errorf("第 %d 个字段应为 %d 列，得到 %d（全部：%v）", i+1, tc.want[i], got[i], got)
				}
			}
		})
	}
}

// TestFormGridNarrowStacksLoneShortField 验证真实渲染下窄窗把单独的五列字段拉成整行，
// 而宽窗里它只占半行：同一份字段定义，宽度由窗口决定。
func TestFormGridNarrowStacksLoneShortField(t *testing.T) {
	var name, host, port string
	view := testView(func(c *ui.Context) {
		FormGrid(c,
			FormField{Label: "名称", Span: 5, Input: true, Build: func() {
				ui.TextInput(c, &name).Label("名称输入").FillWidth()
			}},
			FormField{Label: "IP", Span: 5, Input: true, Build: func() {
				ui.TextInput(c, &host).Label("IP 输入").FillWidth()
			}},
			FormField{Label: "端口", Span: 2, Input: true, Build: func() {
				ui.TextInput(c, &port).Label("端口输入").FillWidth()
			}},
		)
	})

	wide := ui.NewTester(view, 1200, 700)
	nameRect, ok := wide.Find("名称输入")
	if !ok {
		t.Fatalf("宽窗找不到名称输入：%q", wide.Texts())
	}
	portRect, ok := wide.Find("端口输入")
	if !ok {
		t.Fatalf("宽窗找不到端口输入：%q", wide.Texts())
	}
	if portRect.W >= nameRect.W {
		t.Errorf("宽窗里端口（2 列）应比名称（5 列）窄：端口 %.0f / 名称 %.0f", portRect.W, nameRect.W)
	}

	narrow := ui.NewTester(view, 760, 700)
	narrowPort, ok := narrow.Find("端口输入")
	if !ok {
		t.Fatalf("窄窗找不到端口输入：%q", narrow.Texts())
	}
	narrowName, ok := narrow.Find("名称输入")
	if !ok {
		t.Fatalf("窄窗找不到名称输入：%q", narrow.Texts())
	}
	if narrowPort.W < narrowName.W*1.5 {
		t.Errorf("窄窗里端口应回到整行（明显宽于半行名称）：端口 %.0f / 名称 %.0f", narrowPort.W, narrowName.W)
	}
	if narrowPort.Y <= narrowName.Y {
		t.Errorf("窄窗里端口应换到名称下方：端口 Y=%.0f / 名称 Y=%.0f", narrowPort.Y, narrowName.Y)
	}
}
