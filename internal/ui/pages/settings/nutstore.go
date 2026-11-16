// 文件：internal/ui/pages/settings/nutstore.go
// 功能：「坚果云备份（WebDAV）」小节的展示：账号、应用密码、备份按钮与云端备份列表。
// 作者：Portal
// 日期：2026-11-15

package settings

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/keychain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// nutstoreSettingBody 构建「备份与导出 · 坚果云备份」的控件。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func nutstoreSettingBody(c *ui.Context, h Host, st Status) {
	nutstoreSettingRows(c, h, st)
}

// nutstoreSettingRows 构建「坚果云备份」小节的控件：账号、应用密码、立即备份、
// 每天自动备份与云端备份列表。账号占半行，应用密码连同两个按钮占整行。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func nutstoreSettingRows(c *ui.Context, h Host, st Status) {
	t := c.Theme()
	n := st.Nutstore
	form := h.SettingsForm()
	widget.FormGrid(c,
		widget.FormField{Label: "账号", Span: 6, Input: true, Build: func() {
			if ui.TextInput(c, &form.NutstoreAccount).Placeholder("坚果云注册邮箱").
				Label("坚果云账号").FillWidth().Changed() {
				h.SettingsSaveNutstoreAccount() // 改动即生效，停止输入后落盘
			}
		}},
		widget.FormField{Label: "应用密码", Span: 12, Input: true, Build: func() {
			nutstorePasswordRow(c, h, n)
		}},
	)

	ui.Row(c).Gap(design.SpaceMD).AlignItems(ui.Center).Children(func() {
		if h.SettingsButton(c, Button{
			Icon: archiveIcon, Text: "立即备份", Label: "立即备份到坚果云",
			Meaning: "现在把数据备份到坚果云",
		}).Disabled(!n.Ready || n.Running).Clicked() {
			h.SettingsNutstoreBackupNow()
		}
		mutedHint(c, n.StatusText)
	})
	if reason := nutstoreBlockedReason(n); reason != "" {
		mutedHint(c, reason)
	}
	ui.Text(c, "密码库以密文一并上传，云端无法读取；没创建密码库时只上传元数据。"+
		"旧版备份可能含明文密码，恢复后请删除云端旧文件。").
		FontSize(design.FontSmall).TextColor(t.TextMuted).Wrap()

	autoBackup := n.AutoBackup
	if ui.Checkbox(c, &autoBackup, "每天自动备份").Label("每天自动备份到坚果云").Changed() {
		h.SettingsSetNutstoreAutoBackup(autoBackup)
	}

	// 用 Row + Spacer 让按钮保持自然宽度（列布局里按钮会拉满整宽）。
	ui.Row(c).Children(func() {
		if h.SettingsButton(c, Button{
			Icon: historyIcon, Text: "查看云端备份", Label: "查看坚果云上的备份",
			Meaning: "列出坚果云上的历史备份",
		}).Disabled(!n.Ready || n.ListLoading).Clicked() {
			h.SettingsNutstoreLoadList()
		}
		ui.Spacer(c)
	})
	backupListRows(c, h, n)
}

// nutstoreBlockedReason 说明「立即备份」「查看云端备份」为什么不可用；可用时返回空串。
//
// 参数：
//   - n：坚果云状态快照。
//
// 返回：缺什么就提示补什么。
func nutstoreBlockedReason(n Nutstore) string {
	if n.Ready {
		return ""
	}
	const tail = "，「立即备份」与「查看云端备份」才可用"
	noAccount := strings.TrimSpace(n.Account) == ""
	switch {
	case noAccount && !n.HasPassword:
		return "先填好账号与应用密码" + tail
	case noAccount:
		return "先填写坚果云账号" + tail
	default:
		return "先保存应用密码" + tail
	}
}

// nutstorePasswordAction 构建「坚果云备份」小节标题右侧的 ⋯：清除应用密码收在这里，
// 没有已保存的密码时不出现按钮（清除前仍会二次确认）。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照。
func nutstorePasswordAction(c *ui.Context, h Host, st Status) {
	n := st.Nutstore
	if !n.SecretAvailable || !n.HasPassword {
		return
	}
	h.SettingsOverflowMenu(c, "更多坚果云操作", "更多坚果云操作", func(m *ui.Menu) {
		if m.Item("清除坚果云应用密码").Chosen() {
			h.SettingsNutstoreClearPassword()
		}
	})
}

// nutstorePasswordRow 构建应用密码的输入框与保存 / 复制两个动作（清除收在小节标题的 ⋯ 里）。
// 与服务器密码同一套语义（草稿只在内存，点「保存密码」才进钥匙串），
// 但提示留在设置窗口里；label 由外层的栅格字段提供。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - n：坚果云状态快照（PasswordDraft 指向实时草稿）。
func nutstorePasswordRow(c *ui.Context, h Host, n Nutstore) {
	available := n.SecretAvailable
	has := n.HasPassword
	ui.Column(c).Gap(design.SpaceSM).Children(func() {
		ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, n.PasswordDraft).Password().
				Placeholder("输入后点「保存密码」").Label("输入坚果云应用密码").
				Font("monospace").Grow(1).MinWidth(0).Disabled(!available)
			if h.SettingsButton(c, Button{
				Icon: saveIcon, Text: "保存密码", Label: "保存坚果云应用密码",
				Meaning: "保存坚果云应用密码到" + keychain.StoreName(),
			}).Disabled(!available || *n.PasswordDraft == "").Clicked() {
				h.SettingsNutstoreSavePassword()
			}
			if h.SettingsButton(c, Button{
				Icon: copyIcon, Text: "复制密码", Label: "复制坚果云应用密码",
				Meaning: "复制已保存的坚果云应用密码",
			}).Disabled(!available || !has).Clicked() {
				h.SettingsCopyNutstorePassword()
			}
		})
		if !available {
			mutedHint(c, "当前平台不支持"+keychain.StoreName()+"，密码请用系统工具管理")
		}
	})
}

// backupListRows 构建云端备份列表：加载中、空列表与每一行（文件名 + 大小时间 + 恢复）。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - n：坚果云状态快照。
func backupListRows(c *ui.Context, h Host, n Nutstore) {
	t := c.Theme()
	switch {
	case n.ListLoading:
		ui.Text(c, "正在读取云端备份…").FontSize(design.FontSmall).TextColor(t.TextMuted)
		return
	case !n.ListLoaded:
		return // 还没点「查看云端备份」
	case len(n.List) == 0:
		ui.Text(c, "云端还没有备份").FontSize(design.FontSmall).TextColor(t.TextMuted)
		return
	}
	for _, e := range n.List {
		f := e
		meta := f.Meta
		if f.HasVault {
			if meta != "" {
				meta += " · "
			}
			meta += "含加密密码库"
		} else {
			if meta != "" {
				meta += " · "
			}
			meta += "不含密码库"
		}
		ui.Row(c).Key(f.Name).Gap(design.SpaceMD).AlignItems(ui.Center).Children(func() {
			ui.Text(c, f.Name).FontSize(design.FontSmall)
			mutedHint(c, meta)
			ui.Spacer(c)
			if h.SettingsButton(c, Button{
				Icon: downloadIcon, Text: "恢复", Label: "从 " + f.Name + " 恢复",
				Meaning: "用这份云端备份覆盖本地数据",
			}).Disabled(n.Restoring).Clicked() {
				h.SettingsNutstoreRestore(f.Name)
			}
		})
	}
}
