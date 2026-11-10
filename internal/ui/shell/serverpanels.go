// 文件：serverpanels.go
// 功能：服务器「管理面板」页签的卡片、摘要与增删编辑。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/dock"
	serverpkg "cc.banmao.portal/portal/internal/ui/shell/server"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// serverPanels 构建「管理面板」分区：分区标题右侧是「＋ 添加面板」，下方是面板列表。
func (a *App) serverPanels(c *ui.Context, d *serverpkg.Draft) {
	head := widget.SectionHead(c, "管理面板", "", c.Theme().TextMuted)
	head.Children(func() {
		if a.iconButton(c, buttonSpec{
			icon: plusIcon, text: "添加面板", meaning: "添加一个管理面板入口",
		}).Clicked() {
			a.serverCtl.AddPanel(d)
		}
	})
	a.panelCards(c, d)
}

// panelCards 构建管理面板列表：默认折叠成一行摘要，点「编辑」展开字段；
// 「移除面板」收在卡片行尾的 ⋯ 里，只从草稿移除，「保存」后生效。
func (a *App) panelCards(c *ui.Context, d *serverpkg.Draft) {
	t := c.Theme()
	remove := -1
	for i := range d.Panels {
		p := &d.Panels[i]
		index := i // 闭包捕获当帧的下标
		widget.Card(ui.Column(c).Key(p.ID).Gap(8).Padding(10), t).Children(func() {
			a.panelSummary(c, d, p)
			if !p.Expanded {
				return
			}
			ui.Column(c).Key("fields-" + p.ID).Gap(8).Transition(panelFold).Children(func() {
				a.panelFields(c, d, p)
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Spacer(c)
					overflowMenu(c, "更多面板操作 "+serverpkg.PanelName(*p), "更多面板操作", func(m *ui.Menu) {
						if m.Item("移除面板").Chosen() {
							remove = index // 遍历结束后再确认与删除，避免遍历中途改切片
						}
					})
				})
			})
		})
	}
	if remove >= 0 {
		a.serverCtl.AskRemovePanel(d, remove)
	}
}

// panelSummary 构建面板摘要行：折叠时是「类型 · 地址 · 账号」一行加摘要动作，
// 展开时动作末位换成「收起」；缺地址 / 缺账号显示灰色占位。
func (a *App) panelSummary(c *ui.Context, d *serverpkg.Draft, p *serverpkg.PanelDraft) {
	t := c.Theme()
	name := serverpkg.PanelName(*p)
	toggle := "编辑"
	if p.Expanded {
		toggle = "收起"
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, p.Kind).FontSize(12).SingleLine().Shrink(0)
		ui.Text(c, "·").FontSize(12).TextColor(t.TextMuted)
		if url := strings.TrimSpace(p.URL); url == "" {
			ui.Text(c, "未填地址").FontSize(12).TextColor(t.TextMuted).SingleLine()
		} else {
			ui.Text(c, url).FontSize(12).SingleLine()
		}
		ui.Text(c, "·").FontSize(12).TextColor(t.TextMuted)
		if account := strings.TrimSpace(p.Account); account == "" {
			ui.Text(c, "未填账号").FontSize(12).TextColor(t.TextMuted).SingleLine()
		} else {
			ui.Text(c, "账号 "+account).FontSize(12).SingleLine()
		}
		ui.Spacer(c)
		// 动作按钮只在能用时出现：缺地址 / 缺账号 / 钥匙串没密码时不收进一排失效按钮。
		if strings.TrimSpace(p.URL) != "" {
			if a.iconButton(c, buttonSpec{
				icon: externalIcon, text: "打开面板", label: "打开面板 " + name,
				meaning: "在浏览器中打开 " + name,
			}).Clicked() {
				a.openIn(dock.KindURL, serverpkg.NormalizeAddr(p.URL))
			}
		}
		if strings.TrimSpace(p.Account) != "" {
			if a.iconButton(c, buttonSpec{
				icon: copyIcon, text: "复制账号", label: "复制账号 " + name,
				meaning: "把 " + name + " 的账号复制到剪贴板",
			}).Clicked() {
				c.WriteClipboard(p.Account)
				a.notifySuccess(name + "的账号已复制到剪贴板")
			}
		}
		// 复制密码沿用密码行的可用性规则：密码功能可用、服务器已落盘；
		// 锁定态也可点，点击后先解锁再判断条目是否存在。
		if ref := a.panelRefFor(d, *p); a.secretCopyable(ref) {
			if a.iconButton(c, buttonSpec{
				icon: copyIcon, text: "复制密码", label: "复制密码 " + name,
				meaning: "把 " + name + " 的密码复制到剪贴板",
			}).Clicked() {
				a.copySecret(vaultOriginMain, ref, panelSecretWhat(*p))
			}
		}
		toggleIcon := chevronDownIcon
		if p.Expanded {
			toggleIcon = chevronUpIcon
		}
		if a.iconButton(c, buttonSpec{
			icon: toggleIcon, text: toggle, label: toggle + " " + name,
			meaning: toggle + name + " 的字段",
		}).Clicked() {
			p.Expanded = !p.Expanded
		}
	})
}

// panelFields 构建展开的字段表单：类型、显示名、地址、账号与密码行。
// 面板卡片比服务器页窄，字段按 12 列栅格两两成行，地址整行。
func (a *App) panelFields(c *ui.Context, d *serverpkg.Draft, p *serverpkg.PanelDraft) {
	name := serverpkg.PanelName(*p)
	widget.FormGrid(c,
		widget.FormField{Label: "类型", Span: 4, Input: true, Build: func() {
			ui.Select(c, &p.Kind, serverpkg.PanelKindNames).Label("面板类型 " + name).FillWidth()
		}},
		widget.FormField{Label: "显示名", Span: 8, Input: true, Build: func() {
			ui.TextInput(c, &p.Label).Placeholder("留空用类型默认名").
				Label("面板显示名 " + name).FillWidth()
		}},
		widget.FormField{Label: "地址", Span: 12, Input: true, Build: func() {
			ui.TextInput(c, &p.URL).Placeholder("如 1.2.3.4:8888/abc").
				Label("面板地址 " + name).Font("monospace").FillWidth()
		}},
		widget.FormField{Label: "账号", Span: 5, Input: true, Build: func() {
			ui.TextInput(c, &p.Account).Placeholder("可空").Label("面板账号 " + name).FillWidth()
		}},
		widget.FormField{Label: "密码", Span: 7, Input: true, Build: func() {
			a.passwordRow(c, &p.Password, a.panelRefFor(d, *p), panelSecretWhat(*p))
		}},
	)
}
