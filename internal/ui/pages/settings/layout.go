// 文件：internal/ui/pages/settings/layout.go
// 功能：「外观」分类的卡片化排版骨架：卡片 / 字段块 / 成对字段 / 行内文字动作与
//       滑杆带读数。只读主题与窗口尺寸，不持有状态、不读写存储。
// 作者：Portal
// 日期：2027-01-02

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// 外观页的排版常量（DIP）。卡片与页头共用同一宽度上限，字段块有独立上限，
// 成对字段在卡片内宽足够时才并排，其余情况上下堆叠。
const (
	appearanceCardMax  float32 = 800 // 卡片与页头动作的最大宽度
	appearanceCardPad  float32 = design.SpaceLG
	appearanceFieldMax float32 = 380 // 单字段块的最大宽度
	appearancePairMin  float32 = 440 // 成对字段并排所需的卡片内宽
	appearanceControlH float32 = design.RowDefault
	appearanceMiniH    float32 = 24  // 行内文字动作的高度
	appearancePreviewH float32 = 84  // 背景效果预览带的高度
	appearanceThumbW   float32 = 78  // 预设 / 历史缩略图的宽
	appearanceThumbH   float32 = 46  // 预设 / 历史缩略图的高
	appearanceImageW   float32 = 132 // 当前背景图片预览的宽
	appearanceImageH   float32 = 74  // 当前背景图片预览的高
	appearanceDropH    float32 = 88  // 图片拖放区的高
	// 数值读数的定宽：宽度固定、右对齐，拖动滑杆时读数变化不会让轨道抖动。
	appearanceValuePct  float32 = 52 // 百分比（不透明度）
	appearanceValueDeg  float32 = 36 // 角度
	appearanceValueDim  float32 = 40 // 图片暗化百分比
	appearanceValuePx   float32 = 58 // 字号「13 px」
	appearanceValueLine float32 = 64 // 行高「1.60 倍」
)

// fieldOpts 描述一个字段块：标题行（可带右侧动作）、主控件、读数说明与补充说明。
type fieldOpts struct {
	Label   string // 字段名；读屏与视觉的标题
	Caption string // 控件下方的一行动态读数说明（如「主窗口当前 100%」）
	Hint    string // 控件下方的常规说明
	Action  func() // 字段名行右侧的动作（如「恢复默认」）
	Wide    bool   // 是否放弃 380 的宽度上限（铺满卡片内宽）
}

// appearanceInnerWidth 返回外观卡片的可用内宽：窗口内容宽减去左右页边距、左栏与
// 内容面板边框，再按卡片最大宽截断，最后减去卡片内边距与描边。
//
// 参数：
//   - c：绘制上下文。
//
// 返回：卡片内宽（DIP）。
func appearanceInnerWidth(c *ui.Context) float32 {
	width, _ := c.Size()
	content := float32(width) - 2*design.SpaceMD - navWidthFor(c) - 2*design.Space2XL - 2
	return min(content, appearanceCardMax) - 2*appearanceCardPad - 2
}

// fieldBlock 构建一个字段块：13/600 字段名（可带右侧动作）+ 主控件 + 说明。
// 单字段块宽度不超过 appearanceFieldMax，宽窗口下不会把下拉拉成长条。
//
// 参数：
//   - c：绘制上下文；
//   - o：字段块的标题、说明与动作；
//   - control：主控件构建函数。
//
// 返回：可继续链式调整宽度约束的字段块元素。
func fieldBlock(c *ui.Context, o fieldOpts, control func()) ui.Element {
	t := c.Theme()
	block := ui.Column(c).Gap(design.SpaceSM)
	if !o.Wide {
		block.MaxWidth(appearanceFieldMax)
	}
	block.Children(func() {
		if o.Label != "" || o.Action != nil {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
				if o.Label != "" {
					ui.Text(c, o.Label).FontSize(design.FontBody).FontWeight(600).TextColor(t.Text)
				}
				ui.Spacer(c)
				if o.Action != nil {
					o.Action()
				}
			})
		}
		control()
		if o.Caption != "" {
			ui.Text(c, o.Caption).FontSize(design.FontSmall).TextColor(t.TextMuted).SingleLine()
		}
		if o.Hint != "" {
			mutedHint(c, o.Hint)
		}
	})
	return block
}

// fieldRow 把若干字段块排成一行：卡片内宽达到 appearancePairMin 时两列并排等宽，
// 否则上下堆叠并各自占满列宽。
//
// 参数：
//   - c：绘制上下文；
//   - builds：各字段块的构建函数。
func fieldRow(c *ui.Context, builds ...func() ui.Element) {
	if appearanceInnerWidth(c) >= appearancePairMin && len(builds) > 1 {
		ui.Row(c).FillWidth().Gap(design.SpaceLG).AlignItems(ui.Start).Children(func() {
			for _, build := range builds {
				build().Grow(1).MinWidth(0)
			}
		})
		return
	}
	ui.Column(c).FillWidth().Gap(design.SpaceLG).Children(func() {
		for _, build := range builds {
			build().FillWidth()
		}
	})
}

// cardAction 构建卡片内 24 高的行内文字动作（恢复默认 / 清空 / 完成 / 更换图片…）：
// 无底色，hover 与 pressed 有浅底，键盘聚焦时画统一焦点环。
//
// 参数：
//   - c：绘制上下文；
//   - text：按钮上显示的文字；
//   - label：无障碍名（读屏与测试定位用）；
//   - ic：按钮左侧的图标，可为 nil；
//   - accent：是否用强调色（主操作，如选色器的「完成」）。
//
// 返回：按钮本次是否被点击。
func cardAction(c *ui.Context, text, label string, ic *ui.SVG, accent bool) bool {
	t := c.Theme()
	btn := ui.ButtonBase(c).Label(label).Shrink(0).MinHeight(appearanceMiniH).
		Padding(0, design.SpaceSM).Radius(design.RadiusMD).Gap(design.SpaceXXS).AlignItems(ui.Center)
	btn.Draw(func(p *ui.Painter, r ui.Rect) {
		switch {
		case btn.Pressed():
			p.Fill(r, t.SurfacePressed, design.RadiusMD)
		case btn.Hovered():
			p.Fill(r, t.SurfaceHover, design.RadiusMD)
		}
	})
	btn.Children(func() {
		color := t.TextMuted
		if accent {
			color = t.Accent
		}
		if ic != nil {
			ui.Icon(c, ic).FontSize(design.IconInline).TextColor(color).Shrink(0)
		}
		ui.Text(c, text).FontSize(design.FontSmall).FontWeight(500).TextColor(color).SingleLine()
	})
	widget.FocusRing(btn, design.RadiusMD)
	return btn.Clicked()
}

// sliderSpec 描述一行「滑杆 + 定宽读数」：无障碍名、取值、范围、步长与读数格式。
type sliderSpec struct {
	Label   string   // 滑杆的无障碍名
	Value   *float64 // 滑杆绑定的值
	Lo, Hi  float64  // 取值范围
	Step    float64  // 步长；0 表示连续滑杆
	Format  string   // 读数格式，如 "%.0f%%"
	Width   float32  // 读数宽度（定宽防抖）
	Changed func()   // 值变化时写回设置
}

// sliderWithValue 构建一行滑杆：轨道占满字段列剩余宽度，右侧是定宽右对齐的读数。
//
// 参数：
//   - c：绘制上下文；
//   - spec：滑杆与读数的描述。
func sliderWithValue(c *ui.Context, spec sliderSpec) {
	t := c.Theme()
	ui.Row(c).FillWidth().MinHeight(appearanceControlH).AlignItems(ui.Center).
		Gap(design.SpaceSM).Children(func() {
		var sl ui.Element
		if spec.Step > 0 {
			sl = ui.StepSlider(c, spec.Value, spec.Lo, spec.Hi, spec.Step).Label(spec.Label)
		} else {
			sl = ui.Slider(c, spec.Value, spec.Lo, spec.Hi).Label(spec.Label)
		}
		sl.Grow(1).MinWidth(0)
		if sl.Changed() {
			spec.Changed()
		}
		ui.Textf(c, spec.Format, *spec.Value).FontSize(design.FontSmall).FontWeight(500).
			TextColor(t.Text).Width(spec.Width).TextAlign(ui.End).SingleLine()
	})
}
