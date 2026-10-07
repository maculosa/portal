package shell

import "github.com/egoist/mygo/ui"

// tasksPage 构建「任务」页：执行开发与构建的落点，Phase 3 实现。
func tasksPage(c *ui.Context) {
	placeholder(c, "任务", "在此执行开发与构建，查看实时输出", "Phase 3")
}

// gitPage 构建「Git」页：提交日志与分支查看的落点，Phase 2 实现。
func gitPage(c *ui.Context) { placeholder(c, "Git", "在此查看提交日志与分支", "Phase 2") }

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
