// 文件：internal/ui/widget/wbglass.go
// 功能：工作台三处玻璃表面的唯一入口：图标栏（L1）、今日页捕捉胶囊（L3）、
//       Toast（L3）。三者都走 wbGlassPane：能画玻璃时交给 glass.Glass，
//       系统要求「减弱透明」时退化为不透明底 + 1px 发丝线。
// 作者：Portal
// 日期：2026-12-28

package widget

import (
	"cc.banmao.portal/portal/internal/ui/design"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// wbGlassPane 是所有工作台玻璃表面的唯一入口：玻璃态不画描边——shader 自带
// 的 1px 边缘高光就是边界；「减弱透明」时退化为不透明底 + 1px 发丝线。
//
// 参数：
//   - c：构建上下文（读主题与系统偏好）；
//   - e：被装饰的元素，调用方已设好宽高；
//   - radius：圆角，按 左上 / 右上 / 右下 / 左下 四个值给出；
//   - tint：玻璃染色；
//   - fallback：减弱透明时的不透明底色；
//   - border：减弱透明时的 1px 描边色；
//   - interactive：是否跟随按压轻微膨胀（只有捕捉胶囊为 true）。
//
// 返回：装饰后的元素。
func wbGlassPane(c *ui.Context, e ui.Element, radius [4]float32, tint, fallback, border ui.Color,
	interactive bool) ui.Element {
	if c.Preferences().ReduceTransparency {
		return e.Radius(radius[:]...).Background(fallback).Border(1, border)
	}
	return e.Radius(radius[:]...).Material(glass.Glass{
		Style:       glass.Regular,
		Tint:        tint,
		Interactive: interactive,
	})
}

// WBRailGlass 把图标栏整条变成一枚贴窗口左缘的玻璃板：左侧直角贴边、
// 右侧两角圆角。Native 保持 false：系统玻璃（p.Hole）采样的是窗口材质，
// 不采样同层自绘的 canvas 与环境光。
//
// 参数：
//   - c：构建上下文；
//   - e：图标栏容器（宽高已设好）。
//
// 返回：带玻璃的容器。
func WBRailGlass(c *ui.Context, e ui.Element) ui.Element {
	t, p := c.Theme(), c.Preferences()
	return wbGlassPane(c, e,
		[4]float32{0, design.WBGlassRailRadius, design.WBGlassRailRadius, 0},
		design.WBGlassRailTint(t), design.WBGlassRailFallback(t),
		design.WBGlassRailBorder(t, p), false)
}

// WBTodayHeroGlass 把今日页捕捉条变成一枚可交互的玻璃胶囊：按压时整条
// 微涨约 1 DIP（plugin 内置 150ms；ReduceMotion 下直接到目标）。
//
// 参数：
//   - c：构建上下文；
//   - e：胶囊容器（宽高与定位已设好）。
//
// 返回：带玻璃的胶囊。
func WBTodayHeroGlass(c *ui.Context, e ui.Element) ui.Element {
	t, p := c.Theme(), c.Preferences()
	r := design.WBTodayHeroRadius
	return wbGlassPane(c, e,
		[4]float32{r, r, r, r},
		design.WBGlassPillTint(t), design.WBGlassPillFallback(t),
		design.WBGlassPillBorder(t, p), true)
}

// WBToastGlass 把 Toast 卡片变成浮在内容上的玻璃条。
//
// 参数：
//   - c：构建上下文；
//   - e：Toast 卡片容器。
//
// 返回：带玻璃的卡片。
func WBToastGlass(c *ui.Context, e ui.Element) ui.Element {
	t, p := c.Theme(), c.Preferences()
	r := design.RadiusXL
	return wbGlassPane(c, e,
		[4]float32{r, r, r, r},
		design.WBGlassToastTint(t), design.WBGlassToastFallback(t),
		design.WBGlassToastBorder(t, p), false)
}

// ReducedTransparency 报告当前是否处于「减弱透明」：工作台的玻璃表面此时
// 退化为不透明底，调用方据此决定是否还需要阴影 / 内衬等层次手段。
//
// 参数：
//   - c：构建上下文。
//
// 返回：需要退化时返回 true。
func ReducedTransparency(c *ui.Context) bool { return c.Preferences().ReduceTransparency }
