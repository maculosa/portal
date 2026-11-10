// 文件：serverbadges.go
// 功能：服务器页的状态徽章、连接信息与引用列表。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	remotepkg "cc.banmao.portal/portal/internal/ui/shell/remote"
	serverpkg "cc.banmao.portal/portal/internal/ui/shell/server"
)

// serverBadges 构建页头常驻徽章：连接状态 pill 与引用 pill；
// 引用 pill 点击就地展开被引用的项目清单（默认折叠）。
func (a *App) serverBadges(c *ui.Context, d *serverpkg.Draft) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		a.connectionBadge(c, d.ForID)
		a.refsBadge(c, d)
		// 连接串摘要：明细里最常被找的事实，放在页头一眼可见，不必逐行读表单。
		if conn := serverConnString(d); conn != "" {
			ui.Text(c, conn).Font("monospace").FontSize(12).TextColor(t.Text).SingleLine()
		}
		// 资产摘要（公司 · 厂商 · 地区）：都为空时不占位
		if summary := serverpkg.AssetSummary(d); summary != "" {
			ui.Text(c, summary).FontSize(12).TextColor(t.TextMuted).SingleLine()
		}
	})
	if d.ShowRefs {
		a.refsList(c, d.ForID)
	}
}

// serverConnString 组合页头的连接串摘要：user@host:port，
// 用户与端口留空时对应段落省略；host 为空返回空串。
func serverConnString(d *serverpkg.Draft) string {
	host := strings.TrimSpace(d.Host)
	if host == "" {
		return ""
	}
	conn := host
	if user := strings.TrimSpace(d.User); user != "" {
		conn = user + "@" + host
	}
	if port, err := serverpkg.ParsePort(d.Port); err == nil && port > 0 {
		conn = fmt.Sprintf("%s:%d", conn, port)
	}
	return conn
}

// connectionBadge 构建连接状态徽章：未测试 / 正在测试 / 正常（含耗时）/ 失败（含原因）。
func (a *App) connectionBadge(c *ui.Context, serverID string) {
	t := c.Theme()
	dot, dotColor, text, textColor := "●", t.TextMuted, "未测试", t.TextMuted
	switch r := a.serverCtl.TestOf(serverID); {
	case r == nil:
	case r.Running:
		text = "正在测试…"
	case r.Err != "":
		dot, dotColor, text, textColor = "✗", t.Danger, "失败："+r.Err, t.Danger
	default:
		dotColor, textColor = t.Success, t.Text
		text = "连接正常 · " + remoteElapsedText(r.Elapsed)
	}
	statusPill(c, dot, dotColor, text, textColor)
}

// refsBadge 构建引用徽章：显示被引用数，点击展开 / 收回项目清单；
// 没有引用时显示灰色提示，不可点击。
func (a *App) refsBadge(c *ui.Context, d *serverpkg.Draft) {
	t := c.Theme()
	refs := len(a.serverCtl.Referring(d.ForID))
	if refs == 0 {
		statusPill(c, "", t.TextMuted, "暂无项目引用", t.TextMuted)
		return
	}
	text := fmt.Sprintf("被 %d 个项目引用", refs)
	marker := arrowRightIcon
	tip := "展开被引用的项目清单"
	if d.ShowRefs {
		marker = chevronDownIcon
		tip = "收起被引用的项目清单"
	}
	b := badgeButton(c, text, func() {
		ui.Icon(c, marker).FontSize(12).TextColor(t.TextMuted).Shrink(0)
		ui.Text(c, text).FontSize(12).TextColor(t.Text).SingleLine()
	})
	b.Tooltip(tip)
	if b.Clicked() {
		d.ShowRefs = !d.ShowRefs
	}
}

// refsList 构建被引用项目清单：项目名与它在这台服务器上的远端目录，点击进入该项目。
func (a *App) refsList(c *ui.Context, serverID string) {
	refs := a.serverCtl.Referring(serverID)
	if len(refs) == 0 {
		return
	}
	ui.Column(c).Gap(4).AlignItems(ui.Start).Children(func() {
		for _, p := range refs {
			ref, _ := remotepkg.ProjectRefOf(&p, serverID)
			label := p.Name
			if ref.Dir != "" {
				label += "（" + ref.Dir + "）"
			}
			if a.iconButton(c, buttonSpec{
				icon: folderOpenIcon, text: label, label: "进入项目 " + p.Name,
				meaning: "打开引用了这台服务器的项目",
			}).Clicked() {
				a.openProject(p.ID)
			}
		}
	})
}

// statusPill 构建状态徽章：小圆点 + 文案，圆角底让它在形状上区别于表单标签；仅作展示。
func statusPill(c *ui.Context, dot string, dotColor ui.Color, text string, textColor ui.Color) {
	t := c.Theme()
	ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(2, 8).Radius(t.Radius + 2).
		Background(t.Surface).Shrink(0).Children(func() {
		if dot != "" {
			ui.Text(c, dot).FontSize(10).TextColor(dotColor)
		}
		ui.Text(c, text).FontSize(12).TextColor(textColor).SingleLine()
	})
}

// badgeButton 构建可点击的 pill 徽章；children 绘制内容，Label 供无障碍与测试定位。
func badgeButton(c *ui.Context, label string, children func()) *ui.Element {
	b := ui.ButtonBase(c).Padding(2, 8).Gap(6).Radius(c.Theme().Radius + 2).
		Background(c.Theme().Surface).Label(label)
	b.Children(children)
	return b
}

// remoteElapsedText 把往返耗时格式化为毫秒或秒。
func remoteElapsedText(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return elapsedText(d)
}
