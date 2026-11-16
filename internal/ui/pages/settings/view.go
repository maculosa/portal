// 文件：internal/ui/pages/settings/view.go
// 功能：设置窗口的整体视图：窗口条 + 左侧分类列表 + 右侧该分类的内容，
//       以及设置窗口自己的提示与解锁弹层。
// 作者：Portal
// 日期：2026-11-15

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/design"
	vaultpage "cc.banmao.portal/portal/internal/ui/pages/vault"
	"cc.banmao.portal/portal/internal/ui/vaultstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// View 构建设置窗口：顶部窗口条（隐藏标题栏时）+ 左侧分类列表 + 右侧该分类的内容。
// 窗口与主窗口一样隐藏标题栏、由界面自绘窗口条；Esc 关闭窗口；右侧内容区随窗口高度滚动。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力。
func View(c *ui.Context, h Host) {
	h.SettingsApplyGlassTheme(c)
	// 先取背景参数：图片缺失的检测会更新状态快照里的提示标记。
	backdrop := h.SettingsBackdrop()
	// 设置窗口没有系统玻璃材质，结构面板一律用着色器玻璃；
	// 主窗口每帧构建视图时会重新按背景模式打开原生玻璃。
	widget.SetNativeGlass(false)
	form := h.SettingsForm()
	form.SettingsSection = resolveSection(form.SettingsSection)
	section := form.SettingsSection
	st := h.SettingsStatus(section)
	// 录制快捷键时 Esc 归录制用（取消录制），不关窗口；
	// 解锁弹层打开时 Esc 交给弹层取消，同样不关窗口。
	if !st.ShortcutRecording && !h.SettingsVaultUnlockOpen() && c.Shortcut(0, ui.KeyEscape) {
		h.SettingsClose()
	}
	secs := sections(h, st)
	widget.GlassBackdropWith(c, backdrop).Children(func() {
		ui.Column(c).Grow(1).MinHeight(0).Children(func() {
			TitleBarStrip(c)
			ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Padding(design.SpaceMD).Gap(design.SpaceMD).Children(func() {
				Nav(c, h, secs, form)
				// 本帧在左栏切换了分类：快照只含旧分类的数据，按新分类重取一次。
				if form.SettingsSection != section {
					secs = sections(h, h.SettingsStatus(form.SettingsSection))
				}
				// 内容区不透明度只作用于主窗口：设置窗口要始终可读，
				// 否则调到 0% 时连这个滑杆都看不清。
				widget.ContentPane(
					ui.Scroll(c).Grow(1).MinWidth(0).Padding(design.Space2XL).Clip(),
					c.Theme(),
				).Children(func() {
					SectionBody(c, SectionOf(secs, form.SettingsSection))
				})
			})
		})
	})
	widget.GlassToastViewport(c)
	// 设置窗口里发起的敏感操作在锁定态会弹出解锁层（盖在内容之上）。
	vaultpage.UnlockModal(c, h.VaultHost(), vaultstate.OriginSettings)
	// 设置里的动作（切换应用、增删归属、导出、备份、打开数据目录）产生的提示显示在本窗口。
	h.SettingsFlushPending(c)
}
