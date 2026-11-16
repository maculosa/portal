// 文件：internal/ui/pages/settings/owner.go
// 功能：「资产归属」小节的展示：条目 chip（× 移除）与输入框回车添加。
// 作者：Portal
// 日期：2026-11-15

package settings

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
)

// ownerSettingBody 构建「资产归属」的控件。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func ownerSettingBody(c *ui.Context, h Host, st Status) {
	ownerSettingRows(c, h, st)
}

// ownerSettingRows 构建归属清单：条目 chip（× 移除）、输入框回车添加。
// 移除仍被引用的条目先二次确认；已有数据不清洗（保留原值）。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func ownerSettingRows(c *ui.Context, h Host, st Status) {
	t := c.Theme()
	owners := st.Owners
	if len(owners) == 0 {
		ui.Text(c, "清单为空，先在下方添加").FontSize(design.FontSmall).TextColor(t.TextMuted)
	}
	remove := -1
	ui.Row(c).Wrap().GapX(design.SpaceSM).GapY(design.SpaceSM).Children(func() {
		for i, name := range owners {
			ui.Row(c).Key(name).Gap(design.SpaceXS).AlignItems(ui.Center).
				Padding(design.SpaceXXS, design.SpaceMD).Radius(design.RadiusFull).
				Background(design.CardSurface(t)).Border(1, t.Border).Children(func() {
				ui.Text(c, name).FontSize(design.FontSmall)
				// × 是自绘图标按钮：内边距与圆角让焦点环有可识别的形状，也放大点击区域。
				if h.SettingsIconOnlyButton(c, closeIcon, "", "移除归属 "+name, "移除归属 "+name).
					Padding(design.SpaceXXS, design.SpaceXS).MinWidth(18).MinHeight(18).
					Radius(design.RadiusSM).Clicked() {
					remove = i
				}
			})
		}
	})
	if remove >= 0 {
		h.SettingsAskRemoveOwner(owners[remove])
	}
	form := h.SettingsForm()
	ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
		input := ui.TextInput(c, &form.OwnerDraft).Placeholder("输入归属名，回车或点「添加」").
			Label("添加归属").Width(220)
		add := h.SettingsButton(c, Button{
			Icon: plusIcon, Text: "添加", Label: "添加到归属清单", Meaning: "把输入的名称加入归属清单",
		}).Disabled(strings.TrimSpace(form.OwnerDraft) == "")
		if input.Submitted() || add.Clicked() {
			h.SettingsAddOwner(form.OwnerDraft)
		}
	})
}
