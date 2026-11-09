// 文件：serverform.go
// 功能：服务器详情页的基本信息、凭据、资产引用与备注表单。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"portal/internal/storage"
	"portal/internal/ui/widget"
)

// panelKindName 返回类型代码在界面上的显示名；未知代码回落为「其他」。
func panelKindName(kind string) string {
	if i := slices.Index(panelKindCodes, kind); i >= 0 {
		return panelKindNames[i]
	}
	return panelKindNames[len(panelKindNames)-1]
}

// panelKindCode 返回显示名对应的类型代码；未知显示名回落为「其他」。
func panelKindCode(name string) string {
	if i := slices.Index(panelKindNames, name); i >= 0 {
		return panelKindCodes[i]
	}
	return storage.PanelKindOther
}

// panelKindDefaultName 返回类型代码的默认显示名（显示名留空时使用）。
func panelKindDefaultName(kind string) string {
	switch kind {
	case storage.PanelKindBT:
		return "宝塔面板"
	case storage.PanelKind1Panel:
		return "1Panel"
	default:
		return "面板"
	}
}

// panelName 返回面板草稿的显示名：留空时按类型取默认名。
func panelName(p panelDraft) string {
	if p.Label != "" {
		return p.Label
	}
	return panelKindDefaultName(panelKindCode(p.Kind))
}

// normalizeAddr 归一化地址：去掉首尾空白，无 scheme 时补 http://。
// 面板地址与项目账号的域名共用。
func normalizeAddr(url string) string {
	url = strings.TrimSpace(url)
	if url == "" || strings.Contains(url, "://") {
		return url
	}
	return "http://" + url
}

// serverForm 构建「连接」分区：名称、IP、端口、用户与远端目录。
// 字段按 12 列栅格排：名称与 IP、端口与用户各成一对，远端目录整行；
// 说明写在控件下方的小字里，不再塞进占位符。
func (a *App) serverForm(c *ui.Context, d *serverDraft) {
	t := c.Theme()
	widget.SectionHead(c, "连接", "这台机器怎么连", t.TextMuted)
	widget.FormGrid(c,
		widget.FormField{Label: "名称", Span: 5, Input: true, Build: func() {
			input := ui.TextInput(c, &d.Name).Placeholder("如「生产 web 1」").Label("服务器名称").FillWidth()
			// 只有新建页（草稿 forID 为 new）在出现时抢焦点：
			// 从侧边栏点开已有服务器时，焦点留在页面上，避免误改名称。
			if d.forID == "new" {
				input.AutoFocus()
			}
			widget.FieldHint(c, "留空保存时以 IP 为名")
		}},
		widget.FormField{Label: "IP", Span: 5, Input: true, Build: func() {
			ui.TextInput(c, &d.Host).Placeholder("~/.ssh/config 别名或 user@host").
				Label("服务器 IP").FillWidth()
			widget.FieldHint(c, "支持 ~/.ssh/config 别名")
		}},
		// 端口是纯数字，只给它两列：拉成和名称一样宽会让人误以为要填长内容。
		widget.FormField{Label: "端口", Span: 2, Input: true, Build: func() {
			ui.TextInput(c, &d.Port).Placeholder("22").Label("服务器端口").FillWidth()
			widget.FieldHint(c, "留空用 ssh 默认")
		}},
		widget.FormField{Label: "用户", Span: 3, Input: true, Build: func() {
			ui.TextInput(c, &d.User).Placeholder("deploy").Label("服务器用户").FillWidth()
			widget.FieldHint(c, "留空用 IP 里的用户")
		}},
		widget.FormField{Label: "远端目录", Span: 7, Input: true, Build: func() {
			ui.TextInput(c, &d.Dir).Placeholder("~/apps/portal").Label("远端目录").
				Font("monospace").FillWidth()
			widget.FieldHint(c, "留空用登录目录")
		}},
	)
}

// serverCredential 构建「凭据」分区：SSH 密码行；钥匙串状态写进分区说明。
func (a *App) serverCredential(c *ui.Context, d *serverDraft) {
	t := c.Theme()
	hint, color := "密码保存在 macOS 钥匙串，portal.json 里不落盘", t.TextMuted
	if !a.secrets.Available() {
		hint, color = "当前平台不支持系统钥匙串，密码请用系统工具管理", t.Warning
	}
	widget.SectionHead(c, "凭据", hint, color)
	widget.FormGrid(c,
		// 这一行带两个动作按钮，整行摆放，说明垫到控件下而不是挤在右边。
		widget.FormField{Label: "SSH 密码", Span: 12, Input: true, Build: func() {
			a.passwordRow(c, &d.SSHPassword, a.sshRefFor(d), sshSecretWhat)
			widget.FieldHint(c, "输入后随「保存」生效")
		}},
	)
}

// serverAsset 构建「归属」分区：状态、所属公司、云厂商、地区与标签；
// 状态与公司从清单里选，厂商与地区给输入建议但允许自由填写；改动都随「保存」生效。
// 四个短字段两两成行（各占 5 列），标签独占整行：省下的纵向高度让页面少滚一屏。
func (a *App) serverAsset(c *ui.Context, d *serverDraft) {
	t := c.Theme()
	widget.SectionHead(c, "归属", "所属公司、云厂商与地区，便于按来源区分", t.TextMuted)
	widget.FormGrid(c,
		widget.FormField{Label: "状态", Span: 5, Input: true, Build: func() {
			ui.Select(c, &d.Status, serverStatusNames).Label("服务器状态").FillWidth()
		}},
		widget.FormField{Label: "所属公司", Span: 5, Input: true, Build: func() {
			// 取值来自设置页维护的归属清单；旧值不在清单时并入选项，不丢数据。
			choice := ownerChoiceLabel(d.Company)
			ui.Combobox(c, &choice, ownerOptions(a.store.Owners(), d.Company)).FillWidth()
			d.Company = ownerChoiceValue(choice) // 选中即同步进草稿；保存才生效
		}},
		// 厂商与地区同属「开放取值 + 建议」：都用建议输入框，空时显示灰色示例。
		widget.FormField{Label: "云厂商", Span: 5, Input: true, Build: func() {
			ui.Autocomplete(c, &d.Vendor, cloudVendors).Placeholder("如「阿里云」").FillWidth()
		}},
		widget.FormField{Label: "地区", Span: 5, Input: true, Build: func() {
			ui.Autocomplete(c, &d.Region, commonRegions).
				Placeholder("如「华东1（杭州）」").FillWidth()
		}},
		widget.FormField{Label: "标签", Span: 12, Input: true, Build: func() {
			ui.TokenField(c, &d.Tags, a.serverTagSuggestions()).Label("服务器标签").FillWidth()
			widget.FieldHint(c, "输入后回车添加，点标签上的 × 移除")
		}},
	)
}

// serverSpec 构建「配置」分区：CPU / 内存 / 磁盘 / 带宽 / 操作系统 / 到期时间。
// 四个数字字段各占 3 列排成一行，系统与到期时间各占 6 列；
// 都是宽松短文本（不校验数字），全部可空，单位写在控件下的小字里。
func (a *App) serverSpec(c *ui.Context, d *serverDraft) {
	widget.SectionHead(c, "配置", "规格与到期时间，留空即不记录", c.Theme().TextMuted)
	num := func(label string, value *string, example, unit string) widget.FormField {
		return widget.FormField{Label: label, Span: 3, Input: true, Build: func() {
			ui.TextInput(c, value).Placeholder(example).FillWidth()
			widget.FieldHint(c, unit)
		}}
	}
	widget.FormGrid(c,
		num("CPU", &d.Spec.CPU, "2", "核"),
		num("内存", &d.Spec.Memory, "4", "GB"),
		num("磁盘", &d.Spec.Disk, "80", "GB"),
		num("带宽", &d.Spec.Bandwidth, "5", "Mbps"),
		widget.FormField{Label: "操作系统", Span: 6, Input: true, Build: func() {
			ui.TextInput(c, &d.Spec.OS).Placeholder("CentOS 7.9").FillWidth()
		}},
		widget.FormField{Label: "到期时间", Span: 6, Input: true, Build: func() {
			ui.TextInput(c, &d.Spec.Expiry).Placeholder("2026-12-31").FillWidth()
		}},
	)
}

// serverNotes 构建「备注」分区：Markdown 文本区随「保存」落盘。
func (a *App) serverNotes(c *ui.Context, d *serverDraft) {
	widget.SectionHead(c, "备注", "", c.Theme().TextMuted)
	ui.TextArea(c, &d.Notes).Placeholder("面板入口、到期时间、维护要点（支持 Markdown）").
		Label("服务器备注").Font("monospace").FillWidth().Height(140)
}

// sshRefFor 返回草稿 SSH 密码的钥匙串引用名；新建服务器尚未落盘时返回空串。
func (a *App) sshRefFor(d *serverDraft) string {
	if d.forID == "new" {
		return ""
	}
	return storage.SSHSecretRef(d.forID)
}

// panelRefFor 返回面板草稿密码的钥匙串引用名；新建服务器尚未落盘时返回空串。
func (a *App) panelRefFor(d *serverDraft, p panelDraft) string {
	if d.forID == "new" {
		return ""
	}
	return storage.PanelSecretRef(d.forID, p.ID)
}

// passwordRow 构建一行密码编辑：输入框 + 复制密码 + ⋯（清除密码收在 ⋯ 里，清除前二次确认）。
// ref 为空（新建尚未落盘）或钥匙串不可用或钥匙串里没有这一项时，复制与 ⋯ 都不出现。
func (a *App) passwordRow(c *ui.Context, draft *string, ref, what string) {
	// 复制与清除在密码功能可用且引用非空时出现；锁定态也能点，点击后先解锁。
	// 没有可复制的内容时不放失效按钮，行里只留输入框。
	copyable := a.secretCopyable(ref)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c, draft).Password().Placeholder("输入新密码，留空不改").
			Label("输入 " + what).Font("monospace").Grow(1).MinWidth(0).Disabled(!a.secrets.Available())
		if !copyable {
			return
		}
		if a.iconButton(c, buttonSpec{
			icon: copyIcon, text: "复制密码", label: "复制 " + what,
			meaning: "把" + secretQuoted(what) + "复制到剪贴板",
		}).Clicked() {
			a.copySecret(vaultOriginMain, ref, what)
		}
		overflowMenu(c, "更多密码操作 "+what, "更多密码操作", func(m *ui.Menu) {
			if m.Item("清除 " + what).Chosen() {
				a.askConfirm("清除密码", "确定清除"+secretQuoted(what)+"吗？清除后需重新保存才能恢复。", "清除", func() {
					a.clearSecret(ref, what)
				})
			}
		})
	})
}

// secretQuoted 给密码的名字加「」；名字本身已以「开头（如「前台」admin的密码）时原样返回。
func secretQuoted(what string) string {
	if strings.HasPrefix(what, "「") {
		return what
	}
	return "「" + what + "」"
}
