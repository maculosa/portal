// 文件：settingsnutstore.go
// 功能：坚果云账号、密码与备份列表设置。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"cc.banmao.portal/portal/internal/domain"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/webdav"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// saveNutstoreAccount 把坚果云账号存进设置；清空也即时保存（去掉自动备份条件）。
// 与项目名称等输入同一约定：改动即落盘。
func (a *App) saveNutstoreAccount() {
	a.store.SetNutstoreAccount(strings.TrimSpace(a.formsCtl.NutstoreAccount))
	a.persist()
}

// setNutstoreAutoBackup 切换每日自动备份开关并落盘。
//
// 参数：
//   - on：是否开启。
func (a *App) setNutstoreAutoBackup(on bool) {
	a.store.SetNutstoreAutoBackup(on)
	a.persist()
}

// copyNutstorePassword 把已存的应用密码复制到剪贴板；未保存时给提示。
// 复制内容本身由密码存储解密，这里不落任何明文到设置文件。
func (a *App) copyNutstorePassword(_ *ui.Context) {
	a.copySecret(vaultOriginSettings, domain.NutstoreSecretRef, "坚果云应用密码")
}

// nutstoreSettingRows 构建「坚果云备份」小节的控件：账号、应用密码、立即备份、
// 每天自动备份与云端备份列表。账号与密码按 12 列栅格半行/整行摆放。
func (a *App) nutstoreSettingRows(c *ui.Context) {
	t := c.Theme()
	st := a.backupCtl.State()
	widget.FormGrid(c,
		widget.FormField{Label: "账号", Span: 5, Input: true, Build: func() {
			if ui.TextInput(c, &a.formsCtl.NutstoreAccount).Placeholder("坚果云注册邮箱").
				Label("坚果云账号").FillWidth().Changed() {
				a.saveNutstoreAccount() // 改动即落盘（与项目名称等输入同一约定）
			}
		}},
		widget.FormField{Label: "应用密码", Span: 7, Input: true, Build: func() {
			a.nutstorePasswordRow(c)
		}},
	)

	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		if a.iconButton(c, buttonSpec{
			icon: archiveIcon, text: "立即备份", label: "立即备份到坚果云",
			meaning: "现在把数据备份到坚果云",
		}).Disabled(!a.backupCtl.NutstoreReady() || st.Running).Clicked() {
			a.backupCtl.BackupNow()
		}
		widget.FieldHint(c, a.backupCtl.StatusText())
	})
	ui.Text(c, "密码库以密文一并上传，云端无法读取；没创建密码库时只上传元数据。"+
		"旧版备份可能含明文密码，恢复后请删除云端旧文件。").
		FontSize(12).TextColor(t.TextMuted).Wrap()

	autoBackup := a.store.Settings().NutstoreAutoBackup
	if ui.Checkbox(c, &autoBackup, "每天自动备份").Label("每天自动备份到坚果云").Changed() {
		a.setNutstoreAutoBackup(autoBackup)
	}

	// 用 Row + Spacer 让按钮保持自然宽度（列布局里按钮会拉满整宽）。
	ui.Row(c).Children(func() {
		if a.iconButton(c, buttonSpec{
			icon: historyIcon, text: "查看云端备份", label: "查看坚果云上的备份",
			meaning: "列出坚果云上的历史备份",
		}).Disabled(!a.backupCtl.NutstoreReady() || st.ListLoading).Clicked() {
			a.backupCtl.LoadList()
		}
		ui.Spacer(c)
	})
	a.backupListRows(c)
}

// nutstorePasswordAction 构建「坚果云备份」小节标题右侧的 ⋯：清除应用密码收在这里，
// 没有已保存的密码时不出现按钮（清除前仍会二次确认）。
func (a *App) nutstorePasswordAction(c *ui.Context) {
	if !a.secrets.Available() || !a.backupCtl.HasNutstorePassword() {
		return
	}
	overflowMenu(c, "更多坚果云操作", "更多坚果云操作", func(m *ui.Menu) {
		if m.Item("清除坚果云应用密码").Chosen() {
			a.askConfirm("清除密码", "确定清除坚果云应用密码吗？清除后需重新保存才能恢复。", "清除", func() {
				a.backupCtl.ClearPassword()
			})
		}
	})
}

// nutstorePasswordRow 构建应用密码的输入框与保存 / 复制两个动作（清除收在小节标题的 ⋯ 里）。
// 与服务器密码同一套语义（草稿只在内存，点「保存密码」才进钥匙串），
// 但提示留在设置窗口里；label 由外层的栅格字段提供。
func (a *App) nutstorePasswordRow(c *ui.Context) {
	available := a.secrets.Available()
	has := a.backupCtl.HasNutstorePassword()
	st := a.backupCtl.State()
	ui.Column(c).Gap(design.SpaceSM).Children(func() {
		ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &st.PasswordDraft).Password().
				Placeholder("输入后点「保存密码」").Label("输入坚果云应用密码").
				Font("monospace").Grow(1).MinWidth(0).Disabled(!available)
			if a.iconButton(c, buttonSpec{
				icon: saveIcon, text: "保存密码", label: "保存坚果云应用密码",
				meaning: "保存坚果云应用密码到系统钥匙串",
			}).Disabled(!available || st.PasswordDraft == "").Clicked() {
				a.backupCtl.SavePassword()
			}
			if a.iconButton(c, buttonSpec{
				icon: copyIcon, text: "复制密码", label: "复制坚果云应用密码",
				meaning: "复制已保存的坚果云应用密码",
			}).Disabled(!available || !has).Clicked() {
				a.copyNutstorePassword(c)
			}
		})
		if !available {
			widget.FieldHint(c, "当前平台不支持系统钥匙串，密码请用系统工具管理")
		}
	})
}

// backupListRows 构建云端备份列表：加载中、空列表与每一行（文件名 + 大小时间 + 恢复）。
func (a *App) backupListRows(c *ui.Context) {
	t := c.Theme()
	st := a.backupCtl.State()
	switch {
	case st.ListLoading:
		ui.Text(c, "正在读取云端备份…").FontSize(12).TextColor(t.TextMuted)
		return
	case !st.ListLoaded:
		return // 还没点「查看云端备份」
	case len(st.List) == 0:
		ui.Text(c, "云端还没有备份").FontSize(12).TextColor(t.TextMuted)
		return
	}
	for _, e := range st.List {
		f := e.Document
		meta := backupFileMeta(f)
		if e.Vault != nil {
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
		ui.Row(c).Key(f.Name).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, f.Name).FontSize(12)
			widget.FieldHint(c, meta)
			ui.Spacer(c)
			if a.iconButton(c, buttonSpec{
				icon: undoIcon, text: "恢复", label: "从 " + f.Name + " 恢复",
				meaning: "用这份云端备份覆盖本地数据",
			}).Disabled(st.Restoring).Clicked() {
				a.backupCtl.Restore(f.Name)
			}
		})
	}
}

// backupFileMeta 返回列表行里的小字：文件大小与云端修改时间。
func backupFileMeta(f webdav.RemoteFile) string {
	var parts []string
	if f.Size > 0 {
		parts = append(parts, fmt.Sprintf("%.1f KB", float32(f.Size)/1024))
	}
	if !f.Modified.IsZero() {
		parts = append(parts, f.Modified.Local().Format("2006-01-02 15:04"))
	}
	return strings.Join(parts, " · ")
}
