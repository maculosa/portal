// 文件：panels.go
// 功能：服务器「管理面板」页签的卡片、摘要与增删编辑。
// 作者：Portal
// 日期：2026-11-15

package servers

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/ui/serverstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// panelFold 是面板字段区的展开 / 收起动效：高度收起的同时淡入淡出。
// 键按面板 ID 取，多张面板同时展开时仍是各自独立的动画。
var panelFold = ui.ElementTransition{
	Duration: 160 * time.Millisecond,
	Enter:    &ui.Motion{Collapse: true},
	Exit:     &ui.Motion{Collapse: true},
}

// panels 构建「管理面板」分区：分区标题右侧是「＋ 添加面板」，下方是面板列表。
func panels(c *ui.Context, h Host, d *serverstate.Draft) {
	head := widget.SectionHead(c, "管理面板", "", c.Theme().TextMuted)
	head.Children(func() {
		if h.LibraryButton(c, Button{
			Icon: plusIcon, Text: "添加面板", Meaning: "添加一个管理面板入口",
		}).Clicked() {
			h.ServerController().AddPanel(d)
		}
	})
	panelCards(c, h, d)
}

// panelCards 构建管理面板列表：默认折叠成一行摘要，点「编辑」展开字段；
// 「移除面板」收在卡片行尾的 ⋯ 里，只从草稿移除，「保存」后生效。
func panelCards(c *ui.Context, h Host, d *serverstate.Draft) {
	t := c.Theme()
	remove := -1
	for i := range d.Panels {
		p := &d.Panels[i]
		index := i // 闭包捕获当帧的下标
		widget.Card(ui.Column(c).Key(p.ID).Gap(8).Padding(10), t).Children(func() {
			panelSummary(c, h, d, p)
			if !p.Expanded {
				return
			}
			ui.Column(c).Key("fields-" + p.ID).Gap(8).Transition(panelFold).Children(func() {
				panelFields(c, h, d, p)
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Spacer(c)
					h.LibraryOverflowMenu(c, "更多面板操作 "+serverstate.PanelName(*p), "更多面板操作", func(m *ui.Menu) {
						if m.Item("移除面板").Chosen() {
							remove = index // 遍历结束后再确认与删除，避免遍历中途改切片
						}
					})
				})
			})
		})
	}
	if remove >= 0 {
		h.ServerController().AskRemovePanel(d, remove)
	}
}

// panelSummary 构建面板摘要行：折叠时是「类型 · 地址 · 账号」一行加摘要动作，
// 展开时动作末位换成「收起」；缺地址 / 缺账号显示灰色占位。
func panelSummary(c *ui.Context, h Host, d *serverstate.Draft, p *serverstate.PanelDraft) {
	t := c.Theme()
	name := serverstate.PanelName(*p)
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
		ref := panelRefFor(d, *p)
		if strings.TrimSpace(p.URL) != "" {
			if h.LibraryButton(c, Button{
				Icon: externalIcon, Text: "打开面板", Label: "打开面板 " + name,
				Meaning: "打开面板对应的网址",
			}).Clicked() {
				h.OpenPanel(d.ForID, p.ID, name, p.URL)
			}
		}
		// 打开并登录：只在设置开启自动填充时出现；没有账号也没有密码时不显示。
		if strings.TrimSpace(p.URL) != "" && h.AutoFillAllowed() &&
			(strings.TrimSpace(p.Account) != "" || h.SecretCopyable(ref)) {
			if h.LibraryButton(c, Button{
				Icon: externalIcon, Text: "登录", Label: "打开并登录 " + name,
				Meaning: "在应用内打开面板，并填入这条面板的账号与密码（不自动提交）",
			}).Clicked() {
				h.OpenPanelLogin(d.ForID, p.ID, name, p.URL, p.Account)
			}
		}
		if strings.TrimSpace(p.Account) != "" {
			if h.LibraryButton(c, Button{
				Icon: copyIcon, Text: "复制账号", Label: "复制账号 " + name,
				Meaning: "把 " + name + " 的账号复制到剪贴板",
			}).Clicked() {
				c.WriteClipboard(p.Account)
				h.NotifySuccess(name + "的账号已复制到剪贴板")
			}
		}
		// 复制密码沿用密码行的可用性规则：密码功能可用、服务器已落盘；
		// 锁定态也可点，点击后先解锁再判断条目是否存在。
		if h.SecretCopyable(ref) {
			if h.LibraryButton(c, Button{
				Icon: copyIcon, Text: "复制密码", Label: "复制密码 " + name,
				Meaning: "把 " + name + " 的密码复制到剪贴板",
			}).Clicked() {
				h.CopySecret(ref, panelSecretWhat(*p))
			}
		}
		toggleIcon := chevronDownIcon
		if p.Expanded {
			toggleIcon = chevronUpIcon
		}
		if h.LibraryButton(c, Button{
			Icon: toggleIcon, Text: toggle, Label: toggle + " " + name,
			Meaning: toggle + name + " 的字段",
		}).Clicked() {
			p.Expanded = !p.Expanded
		}
	})
}

// panelFields 构建展开的字段表单：类型、显示名、地址、账号与密码行。
// 面板卡片比服务器页窄，字段按 12 列栅格两两成行，地址整行。
func panelFields(c *ui.Context, h Host, d *serverstate.Draft, p *serverstate.PanelDraft) {
	name := serverstate.PanelName(*p)
	widget.FormGrid(c,
		widget.FormField{Label: "类型", Span: 4, Input: true, Build: func() {
			ui.Select(c, &p.Kind, serverstate.PanelKindNames).Label("面板类型 " + name).FillWidth()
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
			h.PasswordRow(c, &p.Password, panelRefFor(d, *p), panelSecretWhat(*p))
		}},
	)
}

// panelSecretWhat 返回面板密码在提示里的名字，如「宝塔面板的密码」。
//
// 参数：
//   - p：面板草稿。
//
// 返回：提示用的名字。
func panelSecretWhat(p serverstate.PanelDraft) string {
	return serverstate.PanelName(p) + "的密码"
}
