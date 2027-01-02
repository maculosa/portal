// 文件：internal/ui/pages/settings/background.go
// 功能：设置页「窗口背景」小节的入口：效果预览、背景类型下拉，以及按类型分发给
//       预设 / 颜色 / 图片编辑器；透明度与最近使用追加在末尾。
// 作者：Portal
// 日期：2026-11-16

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
)

// backgroundSettingBody 构建「窗口背景」卡的全部控件：预览带固定在顶部、
// 背景类型与它的模式面板居中、两个不透明度成对排在后面，最近使用收尾。
// 图片剪裁会话进行中时整卡换成剪裁编辑器。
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
	backgroundPreviewBlock(c, st)

	modeLabel := settingsstate.BackgroundModeLabel(bg.Mode)
	fieldBlock(c, fieldOpts{Label: "背景类型", Hint: backgroundModeHint(bg.Mode)}, func() {
		if ui.Select(c, &modeLabel, settingsstate.BackgroundModeOptions()).
			Label("背景类型").FillWidth().MinHeight(appearanceControlH).Changed() {
			next := bg
			next.Mode = settingsstate.BackgroundModeOfLabel(modeLabel)
			for i := range h.SettingsForm().Background.Colors {
				h.SettingsForm().Background.Colors[i].Open = false
			}
			h.SettingsApplyBackground(next)
		}
	})

	switch bg.Mode {
	case design.BackdropPreset, design.BackdropIllustration:
		backgroundPresetRow(c, h, st)
	case design.BackdropSolid:
		backgroundColorFields(c, h, st, false)
	case design.BackdropGradient:
		backgroundPresetRow(c, h, st)
		backgroundColorFields(c, h, st, true)
		backgroundAngleField(c, h, st)
	case design.BackdropImage:
		backgroundImageFields(c, h, st)
	}

	fieldRow(c,
		func() ui.Element { return backgroundOpacityField(c, h, st) },
		func() ui.Element { return backgroundContentOpacityField(c, h, st) },
	)
	backgroundHistoryRow(c, h, st)
}
