// 文件：internal/ui/pages/settings/export.go
// 功能：「备份与导出」分类的本地导出入口：每类资源的导出按钮与「包含密码」开关。
// 作者：Portal
// 日期：2026-11-16

package settings

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// exportSettingBody 构建「备份与导出 · 导出到本地文件」的控件：每类资源一个整行栅格字段，
// 与其它小节一样 label 在上、控件在下。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func exportSettingBody(c *ui.Context, h Host, st Status) {
	fields := make([]widget.FormField, 0, len(st.ExportRows))
	for i, r := range st.ExportRows {
		index, row := i, r
		fields = append(fields, widget.FormField{Label: row.RowLabel, Span: 12, Build: func() {
			exportSettingRow(c, h, index, row)
		}})
	}
	widget.FormGrid(c, fields...)
}

// exportSettingRow 构建一项导出设置的控件：包含密码开关、导出按钮与条目数小字。
// 条目数为 0 时按钮禁用并改显示空库提示。IncludeSecrets 非空的行才有会话级「包含密码」开关。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - index：导出入口序号；
//   - row：该入口的展示快照。
func exportSettingRow(c *ui.Context, h Host, index int, row ExportRow) {
	t := c.Theme()
	ui.Row(c).Gap(design.SpaceMD).AlignItems(ui.Center).Children(func() {
		includeSecrets := false
		if row.IncludeSecrets != nil {
			ui.Checkbox(c, row.IncludeSecrets, "包含密码").Label(row.Title + "包含密码")
			includeSecrets = *row.IncludeSecrets
		}
		if h.SettingsButton(c, Button{
			Icon: uploadIcon, Text: "导出", Label: row.Title, Meaning: row.Title,
		}).Disabled(row.Total == 0).Clicked() {
			h.SettingsExport(index, includeSecrets)
		}
		if row.Total == 0 {
			mutedHint(c, row.EmptyMsg)
			return
		}
		ui.Text(c, fmt.Sprintf("共 %d %s", row.Total, row.CountUnit)).FontSize(design.FontSmall).TextColor(t.TextMuted)
	})
}
