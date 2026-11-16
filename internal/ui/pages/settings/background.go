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

// backgroundSettingBody 构建「外观 · 窗口背景」的全部控件。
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
				next.Mode = settingsstate.BackgroundModeOfLabel(modeLabel)
				for i := range h.SettingsForm().Background.Colors {
					h.SettingsForm().Background.Colors[i].Open = false
				}
				h.SettingsApplyBackground(next)
			}
		},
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
	case design.BackdropPaper:
		mutedHint(c, "温暖纸底与细纤维纹理，浅色和深色主题均可使用。")
	case design.BackdropFrosted:
		mutedHint(c, "柔和彩色背景经过窗口内模糊，不依赖系统液态玻璃。")
	case design.BackdropBrutal:
		mutedHint(c, "粗边框、硬阴影和高对比几何色块。")
	case design.BackdropImage:
		backgroundImageFields(c, h, st)
	case design.BackdropGlass:
		// 设置窗口是不透明窗口、没有系统玻璃，这里显示的是极光；说明一下，
		// 免得用户以为切换没生效。
		ui.Text(c, "液态玻璃透出主窗口后的系统材质；旧系统使用磨砂材质，设置窗口显示极光预览。").
			FontSize(design.FontCaption).TextColor(c.Theme().TextMuted)
	}

	backgroundOpacityField(c, h, st)
	backgroundContentOpacityField(c, h, st)
	backgroundHistoryRow(c, h, st)
}
