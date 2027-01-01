// 文件：internal/ui/pages/settings/bookmark.go
// 功能：「书签与分享」小节的展示：新建限时分享的默认有效期、默认访问次数上限、
//       本地分享服务端口，以及当前分享服务的运行状态。
// 作者：Portal
// 日期：2026-12-31

package settings

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// bookmarkLayoutOptions 是书签展示方式下拉的全部选项（包初始化时取一次）。
var bookmarkLayoutOptions = settingsstate.BookmarkLayoutOptions()

// bookmarkSettingBody 构建「书签与分享」小节的控件：书签列表展示方式下拉、
// 三个数字输入框（期限 / 次数 / 端口）与当前分享服务的运行状态。
// 改动停止输入或点「保存」时由宿主解析并落盘。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照（Bookmark 字段已填）。
func bookmarkSettingBody(c *ui.Context, h Host, st Status) {
	t := c.Theme()
	form := h.SettingsForm()
	b := st.Bookmark

	layout := b.LayoutLabel
	widget.FormGrid(c, widget.FormField{Label: "书签展示方式", Span: 4, Input: true, Build: func() {
		if ui.Select(c, &layout, bookmarkLayoutOptions).Label("书签展示方式").FillWidth().Changed() {
			h.SettingsSetBookmarkLayout(layout)
		}
		mutedHint(c, "默认卡片视图用多列卡片展示书签；列显示保留紧凑单列行。也可在书签页页头随时切换。")
	}})

	widget.FormGrid(c,
		widget.FormField{Label: "默认有效期（分钟）", Span: 4, Input: true, Build: func() {
			if ui.TextInput(c, &form.BookmarkShareTTL).
				Placeholder("60").Label("默认分享有效期（分钟）").
				FillWidth().Changed() {
				h.SettingsSaveBookmarkSettings()
			}
			mutedHint(c, "新建限时分享时预选的有效期；"+strconv.Itoa(domain.DefaultShareTTLMinutes)+" 分钟即 1 小时，1440 即 1 天。")
		}},
		widget.FormField{Label: "默认次数上限", Span: 4, Input: true, Build: func() {
			if ui.TextInput(c, &form.BookmarkShareMaxVisits).
				Placeholder("0").Label("默认分享访问次数上限").
				FillWidth().Changed() {
				h.SettingsSaveBookmarkSettings()
			}
			mutedHint(c, "填 0 表示不限次数；访问次数用完链接自动失效。")
		}},
		widget.FormField{Label: "分享服务端口", Span: 4, Input: true, Build: func() {
			if ui.TextInput(c, &form.BookmarkSharePort).
				Placeholder("0").Label("本地分享服务端口").
				FillWidth().Changed() {
				h.SettingsSaveBookmarkSettings()
			}
			mutedHint(c, "填 0 由系统自动挑选空闲端口；固定端口范围 1024–65535，修改后下次启动分享服务生效。")
		}},
	)

	status := bookmarkShareStatusText(b)
	ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
		ui.Text(c, status).FontSize(design.FontSmall).TextColor(t.TextMuted)
	})
	mutedHint(c, "分享链接只在 Portal 运行时有效：本机用 127.0.0.1 地址，同一局域网的其他设备用本机内网地址；"+
		"到期、次数用完或提前失效后，链接会立即返回失效页面。")
}

// bookmarkShareStatusText 把分享服务的运行状态拼成一句话。
//
// 参数：
//   - b：书签与分享小节状态快照。
//
// 返回：状态文案。
func bookmarkShareStatusText(b BookmarkStatus) string {
	var parts []string
	if b.ShareRunning && b.ShareAddr != "" {
		parts = append(parts, "分享服务正在运行（"+b.ShareAddr+"）")
	} else if b.ShareRunning {
		parts = append(parts, "分享服务正在运行")
	} else {
		parts = append(parts, "分享服务未启动（生成分享链接时自动启动）")
	}
	links := strconv.Itoa(b.ShareLinks)
	parts = append(parts, "当前有效分享链接 "+links+" 条")
	return strings.Join(parts, " · ")
}
