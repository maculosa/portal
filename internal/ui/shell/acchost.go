// 文件：acchost.go
// 功能：账号模块的宿主适配：App 实现 account.Host，桥接到 store、路由与提示。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"strings"

	"cc.banmao.portal/portal/internal/domain"
	accpkg "cc.banmao.portal/portal/internal/ui/accountstate"

	"cc.banmao.portal/portal/internal/platform/dock"
)

// 编译期断言：App 必须实现账号模块的宿主契约。
var _ accpkg.Host = (*App)(nil)

// AccountByID 返回账号的只读视图。
func (a *App) AccountByID(id string) (*domain.Account, bool) {
	return a.store.AccountByID(id)
}

// AddAccount 新增账号到全局账号库。
func (a *App) AddAccount(acc domain.Account) { a.store.AddAccount(acc) }

// UpdateAccount 就地修改账号；ID 不存在时返回 false。
func (a *App) UpdateAccount(id string, fn func(*domain.Account)) bool {
	return a.store.UpdateAccount(id, fn)
}

// RemoveAccount 删除账号；ID 不存在时返回 false。
func (a *App) RemoveAccount(id string) bool { return a.store.RemoveAccount(id) }

// AddAccountRef 让项目引用账号；已引用时返回 false。
func (a *App) AddAccountRef(projectID, accountID string) bool {
	return a.store.AddAccountRef(projectID, accountID)
}

// RemoveAccountRef 移除项目对账号的引用；未引用时返回 false。
func (a *App) RemoveAccountRef(projectID, accountID string) bool {
	return a.store.RemoveAccountRef(projectID, accountID)
}

// AccountRef 返回项目引用上账号的记录（含子目录）。
func (a *App) AccountRef(projectID, accountID string) (*domain.ProjectAccount, bool) {
	return a.store.AccountRef(projectID, accountID)
}

// AccountRefCount 返回引用了该账号的项目数。
func (a *App) AccountRefCount(id string) int { return a.store.AccountRefCount(id) }

// PinAccount 置顶账号（记时间 + 移到库首）。
func (a *App) PinAccount(id string) bool { return a.store.PinAccount(id) }

// UnpinAccount 取消账号置顶。
func (a *App) UnpinAccount(id string) bool { return a.store.UnpinAccount(id) }

// SetAccountGroup 移动账号到指定分组。
func (a *App) SetAccountGroup(id, group string) bool {
	return a.store.SetAccountGroup(id, group)
}

// RenameAccountGroup 重命名分组并同步组内账号。
func (a *App) RenameAccountGroup(oldName, newName string) bool {
	return a.store.RenameAccountGroup(oldName, newName)
}

// DissolveAccountGroup 解散分组但保留组内账号。
func (a *App) DissolveAccountGroup(name string) int {
	return a.store.DissolveAccountGroup(name)
}

// WritePasswords 在后台把本次保存的凭据密码写入钥匙串；账号草稿已随保存丢弃，
// 这里一律不带清空回调（clear 为 nil），语义与原 saveAccountDraft 一致。
func (a *App) WritePasswords(writes []accpkg.PasswordWrite, okMsg, failHint string) {
	sw := make([]secretWrite, 0, len(writes))
	for _, w := range writes {
		sw = append(sw, secretWrite{ref: w.Ref, password: w.Password, what: w.What})
	}
	a.writeSecrets(sw, okMsg, failHint)
}

// OpenURL 在系统浏览器打开链接；服务器面板等宿主使用。
//
// 参数：
//   - raw：网址或域名，协议由 normalizeAddr 补齐。
func (a *App) OpenURL(raw string) { a.openIn(dock.KindURL, normalizeAddr(raw)) }

// OpenAccountURL 打开账号域名：按设置交给系统浏览器，或在应用内网页窗口打开。
//
// 参数：
//   - id：账号 ID。
func (a *App) OpenAccountURL(id string) {
	acc, ok := a.store.AccountByID(id)
	if !ok || strings.TrimSpace(acc.URL) == "" {
		return
	}
	if a.store.Settings().LinksInBrowser {
		a.openIn(dock.KindURL, normalizeAddr(acc.URL))
		return
	}
	a.openAccountWindow(*acc, nil)
}

// CurrentAccountID 返回当前路由所在账号的 ID；不在账号详情页时返回空串。
func (a *App) CurrentAccountID() string { return a.currentAccountID() }

// PushAccount 推进到某个账号的详情路由。
func (a *App) PushAccount(id string) { a.router.Push(accountRoute(id)) }

// PushNewAccount 推进到「新建账号」路由。
func (a *App) PushNewAccount() { a.router.Push(accountNewRoute) }

// ReplaceAccount 替换到某个账号的详情路由。
func (a *App) ReplaceAccount(id string) { a.router.Replace(accountRoute(id)) }

// ReplaceAccountsHome 替换到账号模块的落地页路由。
func (a *App) ReplaceAccountsHome() { a.router.Replace(a.defaultModulePath(moduleAccounts)) }
