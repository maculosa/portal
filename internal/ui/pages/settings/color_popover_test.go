package settings

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
)

func TestColorPopover(t *testing.T) {
	for _, size := range [][2]int{{340, 420}, {620, 420}, {900, 600}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			color := ui.RGB(10, 116, 232)
			draft := settingsstate.ColorDraft{}
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Fill().Padding(16).Gap(16).Children(func() {
					ui.Box(c).Height(144).Shrink(0)
					colorPopover(c, "测试色", color, &draft, func(next ui.Color) { color = next })
					ui.Button(c, "外部按钮")
				})
			}, size[0], size[1])
			click := func(label string) {
				t.Helper()
				if scroll, ok := tt.Find("测试色 颜色面板"); ok {
					if target, found := tt.Find(label); found && label != "测试色 关闭选色器" {
						if target.Y < scroll.Y {
							tt.Scroll(scroll.X+scroll.W/2, scroll.Y+scroll.H/2, 0, target.Y-scroll.Y-8)
						} else if target.Y+target.H > scroll.Y+scroll.H {
							tt.Scroll(scroll.X+scroll.W/2, scroll.Y+scroll.H/2, 0, target.Y+target.H-scroll.Y-scroll.H+8)
						}
					}
				}
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			if tt.HasText("常用颜色") {
				t.Fatal("关闭时不应显示取色面板")
			}
			click("测试色 自定义颜色")
			for _, label := range []string{"测试色 选色器", "测试色 颜色面板", "测试色 关闭选色器"} {
				bounds, ok := tt.Find(label)
				if !ok || bounds.X < 0 || bounds.Y < 0 || bounds.X+bounds.W > float32(size[0])+1 || bounds.Y+bounds.H > float32(size[1])+1 {
					t.Fatalf("%s 越界：%+v，窗口 %v", label, bounds, size)
				}
			}
			setText := func(value string) {
				t.Helper()
				click("测试色 颜色值")
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Type(value)
			}
			for _, value := range []string{"#abc", "rgb(10, 116, 232)", "hsl(210 60% 50%)"} {
				setText(value)
				want, _ := design.ParseColor(value)
				if color != want || draft.Invalid || !tt.HasText(design.FormatHex(want)) {
					t.Fatalf("输入 %q 后未应用/预览：%v，文本 %q", value, color, tt.Texts())
				}
			}
			before := color
			setText("rgb(NaN 0 0)")
			if color != before || !draft.Invalid {
				t.Fatal("非法输入不应覆盖已应用颜色")
			}
			click("RGB")
			if draft.Text != design.FormatRGB(color) || draft.Invalid {
				t.Fatal("格式切换应格式化当前颜色并清除错误")
			}
			click("HSL")
			if draft.Text != design.FormatHSL(color) {
				t.Fatal("HSL 格式切换未生效")
			}
			click("颜色 晚霞橙")
			if color != ui.Hex("#E8833A") {
				t.Fatal("命名色选择未生效")
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if draft.Open || tt.HasText("常用颜色") {
				t.Fatal("Esc 应关闭 Popover")
			}
			click("测试色 自定义颜色")
			tt.ClickAt(1, 1)
			tt.Frame()
			if draft.Open {
				t.Fatal("点击外部应关闭 Popover")
			}
			click("测试色 自定义颜色")
			click("测试色 关闭选色器")
			tt.Frame()
			if draft.Open {
				t.Fatal("完成按钮应关闭 Popover")
			}
		})
	}
}
