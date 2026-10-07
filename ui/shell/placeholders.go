package shell

import "github.com/egoist/mygo/ui"

// serversPage 构建「服务器」页：服务器管理的落点，Phase 5 实现。
func serversPage(c *ui.Context) {
	placeholder(c, "服务器", "在此管理部署目标与远端服务器", "Phase 5")
}

// placeholder 构建占位页：标题、说明与后续阶段，避免让用户误以为功能已可用。
func placeholder(c *ui.Context, title, desc, phase string) {
	t := c.Theme()
	ui.Text(c, title).FontSize(24).Bold()
	ui.Text(c, desc).TextColor(t.TextMuted)
	ui.Text(c, "即将实现（"+phase+"）").FontSize(12).TextColor(t.TextMuted)
}
