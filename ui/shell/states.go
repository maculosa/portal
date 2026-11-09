// 文件：states.go
// 功能：统一「加载 / 空 / 错误」三种状态的布局与文案结构，
//       避免每页各写一套灰字，导致空态没有下一步、错误只弹一下提示条。
// 作者：Portal
// 日期：2026-11-05

package shell

import (
	"github.com/egoist/mygo/ui"

	"portal/internal/ui/design"
)

// stateAction 是状态页里的一个真实可点的动作（标签 + 回调）。
type stateAction struct {
	Label   string  // 按钮文案；空字符串表示不显示按钮
	Icon    *ui.SVG // 左侧图标；为空时用调用场景的默认图标
	OnClick func()  // 点击回调
}

// emptyStateOptions 描述一次空态渲染。
// Compact 为真时用于侧栏等窄区域：左对齐、标题降一档、上下留白更小。
type emptyStateOptions struct {
	Title   string      // 标题，一句话说明「这里是什么」
	Detail  string      // 补充说明，讲「怎么开始」
	Primary stateAction // 主行动；只有一个，且必须真的能点
	Compact bool        // 窄区域紧凑排版
}

// loadingState 渲染统一加载态：旋转指示器 + 一句「正在做什么」。
// 调用方负责延迟显示（建议超过 400ms 再渲染），避免一闪而过。
//
// 参数：
//   - c：当前帧上下文。
//   - label：加载文案，如「正在读取提交…」。
func loadingState(c *ui.Context, label string) {
	t := c.Theme()
	ui.Column(c).Padding(design.Space3XL, design.SpaceMD).AlignItems(ui.Center).Gap(design.SpaceSM).Children(func() {
		ui.Spinner(c)
		ui.Text(c, label).FontSize(design.FontSmall).TextColor(t.TextMuted)
	})
}

// emptyState 渲染统一空态：标题（15 号）+ 一句说明 + 一个主按钮。
// 空态永远表示「这里现在可以是空的」，无权限或文件缺失请用 errorState。
//
// 参数：
//   - c：当前帧上下文。
//   - o：空态内容与主行动。
func emptyState(c *ui.Context, o emptyStateOptions) {
	t := c.Theme()
	box := ui.Column(c).Gap(design.SpaceSM).Padding(design.Space2XL, design.SpaceMD)
	if o.Compact {
		box.Padding(design.Space2XL, design.SpaceSM).Gap(design.SpaceXS)
	} else {
		box.FillHeight().Justify(ui.Center).AlignItems(ui.Center).MaxWidth(320).Gap(design.SpaceSM)
	}
	box.Children(func() {
		title := ui.Text(c, o.Title).FontSize(design.FontTitle).FontWeight(600)
		if o.Compact {
			title.FontSize(design.FontBody)
		}
		if o.Detail != "" {
			detail := ui.Text(c, o.Detail).FontSize(design.FontSmall).TextColor(t.TextMuted).Wrap()
			if o.Compact {
				detail.FontSize(design.FontCaption).LineHeight(design.LineNormal)
			}
		}
		if o.Primary.Label == "" || o.Primary.OnClick == nil {
			return
		}
		ui.Spacer(c).Height(design.SpaceXS)
		icon := o.Primary.Icon
		if icon == nil {
			icon = plusIcon
		}
		if plainIconButton(c, icon, o.Primary.Label, o.Primary.Label, true).Clicked() {
			o.Primary.OnClick()
		}
	})
}

// errorStateOptions 描述一次错误态渲染。
type errorStateOptions struct {
	Title  string      // 发生了什么，如「读取提交失败」
	Reason string      // 为什么 / 下一步，原文照录，不翻译成「出错了」
	Retry  stateAction // 重试动作；为空则不显示按钮
}

// errorState 渲染就地错误态：左侧 2 DIP 危险色竖条 + 标题 + 原因 + 重试。
// 错误信息必须留在原地，不能用 Toast 代替（Toast 会消失）。
//
// 参数：
//   - c：当前帧上下文。
//   - o：错误标题、原因与重试动作。
func errorState(c *ui.Context, o errorStateOptions) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(design.SpaceMD).Padding(design.SpaceSM, 0).Children(func() {
		ui.Box(c).Width(2).FillHeight().Background(t.Danger).Radius(1)
		ui.Column(c).Grow(1).Gap(design.SpaceXS).Children(func() {
			ui.Text(c, o.Title).FontSize(design.FontBody).FontWeight(600).TextColor(t.Danger).Wrap()
			if o.Reason != "" {
				ui.Text(c, o.Reason).FontSize(design.FontSmall).TextColor(t.TextMuted).Wrap()
			}
			if o.Retry.Label == "" || o.Retry.OnClick == nil {
				return
			}
			ui.Spacer(c).Height(design.SpaceXXS)
			icon := o.Retry.Icon
			if icon == nil {
				icon = refreshIcon
			}
			if plainIconButton(c, icon, o.Retry.Label, o.Retry.Label, false).Clicked() {
				o.Retry.OnClick()
			}
		})
	})
}
