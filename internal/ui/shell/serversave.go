// 文件：serversave.go
// 功能：服务器页底部的动作条（未保存指示、保存与取消）。
//       保存 / 取消的具体流程在服务器模块的控制器里。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"github.com/egoist/mygo/ui"

	serverpkg "cc.banmao.portal/portal/internal/ui/shell/server"
)

// serverActions 构建常驻底部的动作条：右侧未保存指示与保存 / 取消；
// 顶部细分线铺满窗宽，把它与限宽居中的滚动内容分隔开。删除服务器已收进页头 ⋯，
// 底栏不再放破坏性按钮。只有存在未保存改动（或正在新建）时才出现「未保存指示 + 保存」
// 这一簇：干净状态下不占位、不暗示「还有东西没保存」，取消入口始终保留。
func (a *App) serverActions(c *ui.Context, d *serverpkg.Draft, creating bool) {
	t := c.Theme()
	dirty := creating || a.serverCtl.DraftDirty(d)
	ui.Row(c).FillWidth().Padding(12, 28).Gap(8).AlignItems(ui.Center).Shrink(0).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Background(t.Surface).Children(func() {
		ui.Spacer(c)
		if dirty {
			if !creating {
				ui.Text(c, "● 有未保存的更改").FontSize(12).TextColor(t.Danger).Shrink(0)
			}
			if a.primaryIconOnlyButton(c, saveIcon, actServerSave, "保存",
				"保存这台服务器的配置").Key("server-save").Clicked() {
				a.serverCtl.Save(d)
			}
		}
		if a.iconOnlyButton(c, closeIcon, "", "取消", "放弃修改并返回服务器列表").
			Key("server-cancel").Clicked() {
			a.serverCtl.Cancel(creating)
		}
	})
}
