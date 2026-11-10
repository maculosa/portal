// 文件：settings.go
// 功能：设置窗口的展示层结构（分类 / 小节）与纯渲染函数。
//       这里只描述「长什么样」，不持有会话状态、不读写存储；
//       状态与数据由 shell 层组装成 Section 传入。
// 作者：Portal
// 日期：2026-11-10

package pages

import (
	"github.com/egoist/mygo/ui"
)

// Sub 是分类里的一个小节：可选的小标题 + 说明 + 控件。
// 单小节的分类（个人偏好、资产归属）通常不给小标题，避免与分类名重复；
// 需要表达二级层级时（通用设置 · 基础设置）仍给标题。
// Action 挂在小标题右侧，承载该小节里常驻会碍事的破坏性动作（如删除密码库）。
type Sub struct {
	Title  string            // 小节标题；空则不占一行
	Hint   string            // 小节说明
	Body   func(*ui.Context) // 小节的控件
	Action func(*ui.Context) // 小标题右侧的动作（可选）
}

// Section 是设置窗口里的一个分类：左侧列表项 + 右侧内容（若干小节）。
type Section struct {
	ID     string            // 分类标识（会话态记住选中项）
	Label  string            // 分类名（左侧列表与右侧标题共用）
	Icon   *ui.SVG           // 左侧列表项前的图标（装饰）
	Hint   string            // 右侧标题下的一句说明
	Action func(*ui.Context) // 标题右侧的动作（可选，如「全部恢复默认」）
	Subs   []Sub             // 右侧的小节，按顺序排列
}

// SectionBody 构建右侧内容：分类名 + 说明 + 该分类的各小节，
// 底部是该分类的动作（如「全部恢复默认」），与微信设置的底部按钮位置一致。
//
// 参数：
//   - c：绘制上下文；
//   - sec：要渲染的分类；nil 时什么都不画。
func SectionBody(c *ui.Context, sec *Section) {
	if sec == nil {
		return
	}
	t := c.Theme()
	ui.Column(c).Gap(20).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, sec.Label).FontSize(18).Bold()
			ui.Text(c, sec.Hint).FontSize(12).TextColor(t.TextMuted)
		})
		for _, sub := range sec.Subs {
			ui.Column(c).Gap(12).Children(func() {
				if sub.Title != "" {
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						ui.Text(c, sub.Title).FontSize(13).Bold()
						ui.Spacer(c)
						if sub.Action != nil {
							sub.Action(c)
						}
					})
				}
				if sub.Hint != "" {
					ui.Text(c, sub.Hint).FontSize(12).TextColor(t.TextMuted)
				}
				sub.Body(c)
			})
		}
		// 分类动作放在底部（如快捷键页的「全部恢复默认」）。
		if sec.Action != nil {
			sec.Action(c)
		}
	})
}

// TitleBarStrip 在隐藏标题栏的窗口顶部留一条与窗口控件同高的透明窗口条：
// 红绿灯浮在极光背景上，整条都可以拖动窗口。
// 平台不上报标题栏高度（c.TitleBar() 为零）时不占位。
//
// 参数：
//   - c：绘制上下文。
func TitleBarStrip(c *ui.Context) {
	bar := c.TitleBar()
	if bar.Height <= 0 {
		return
	}
	ui.Row(c).FillWidth().Height(bar.Height).Shrink(0).DragWindow()
}
