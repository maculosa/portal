package shell

import (
	"github.com/egoist/mygo/ui"

	"portal/store"
)

// overview 构建项目概览页。
// 本步骤先展示名称与路径；字段编辑、探测卡片、快捷打开与备注在下一步补全。
func (a *App) overview(c *ui.Context, p *store.Project) {
	t := c.Theme()
	ui.Text(c, p.Name).FontSize(24).Bold()
	ui.Text(c, p.Path).TextColor(t.TextMuted)
}
