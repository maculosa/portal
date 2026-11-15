// 文件：settingsnutstore.go
// 功能：坚果云账号、密码与备份列表的动作；小节的展示在 ui/pages/settings。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"fmt"
	"strings"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/webdav"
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
func (a *App) copyNutstorePassword() {
	a.copySecret(vaultOriginSettings, domain.NutstoreSecretRef, "坚果云应用密码")
}

// backupFileMeta 返回列表行里的小字：文件大小与云端修改时间。
//
// 参数：
//   - f：云端文件元数据。
//
// 返回：形如「12.3 KB · 2026-10-14 18:20」的说明；都为空时返回空串。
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
