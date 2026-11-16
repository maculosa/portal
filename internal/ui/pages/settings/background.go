// 文件：internal/ui/pages/settings/background.go
// 功能：设置页「窗口背景」小节的入口：背景类型下拉，以及按类型分发给
//       预设 / 颜色 / 图片编辑器；透明度与最近使用追加在末尾。
// 作者：Portal
// 日期：2026-11-16

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// backgroundSettingBody 构建「通用设置 · 窗口背景」的全部控件。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func backgroundSettingBody(c *ui.Context, h Host, st Status) {
	bg := st.Background
	if st.BackgroundCrop != nil {
		backgroundCropEditor(c, h, st)
		return
	}
	modeLabel := settingsstate.BackgroundModeLabel(bg.Mode)
	widget.FormGrid(c, widget.FormField{
		Label: "背景类型", Span: 6, Input: true,
		Build: func() {
			if ui.Select(c, &modeLabel, settingsstate.BackgroundModeOptions()).
				Label("背景类型").FillWidth().Changed() {
				next := bg
				if modeLabel == settingsstate.BackgroundColorLabel {
					// 「颜色」是合并类型：保留用户已选的纯色 / 渐变样式。
					if bg.Mode != design.BackdropSolid && bg.Mode != design.BackdropGradient {
						next.Mode = design.BackdropSolid
					}
				} else {
					next.Mode = settingsstate.BackgroundModeOfLabel(modeLabel)
				}
				h.SettingsApplyBackground(next)
			}
		},
	})

	switch bg.Mode {
	case design.BackdropPreset:
		backgroundPresetRow(c, h, st)
	case design.BackdropSolid, design.BackdropGradient:
		backgroundColorMode(c, h, st)
	case design.BackdropImage:
		backgroundImageFields(c, h, st)
	}

	backgroundOpacityField(c, h, st)
	backgroundContentOpacityField(c, h, st)
	backgroundHistoryRow(c, h, st)
}
