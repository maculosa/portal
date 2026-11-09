// 文件：accountdraft.go
// 功能：账号草稿的构造、脏检查与保存。
// 作者：Portal
// 日期：2026-11-09

package shell

import (
	"slices"
	"strings"

	"portal/internal/storage"
)

// newAccountDraft 返回一份新的账号草稿：新 ID 与一行空白凭据。
func newAccountDraft() *accountDraft {
	return &accountDraft{
		ID: storage.NewID(), ServerLabel: accountServerNone,
		Credentials: []credentialDraft{{ID: storage.NewID()}},
	}
}

// draftOfAccount 把已存账号转成编辑草稿（含迁移凭据的旧钥匙串引用名）。
func (a *App) draftOfAccount(acc storage.Account) *accountDraft {
	d := &accountDraft{ID: acc.ID, Name: acc.Name, URL: acc.URL}
	d.ServerID, d.ServerLabel, d.serverMissing = a.resolveAccountServer(acc.ServerID)
	for _, cred := range acc.Credentials {
		d.Credentials = append(d.Credentials, credentialDraft{
			ID: cred.ID, Account: cred.Account, Notes: cred.Notes, SecretRef: cred.SecretRef,
		})
	}
	return d
}

// beginCreateAccount 进入新建账号的编辑态（保存时自动引用本项目）。
func (a *App) beginCreateAccount(projectID string) {
	a.accountStateOf(projectID).edit = newAccountDraft()
}

// beginEditAccount 进入已有账号的编辑态（草稿是副本，取消即丢弃）。
func (a *App) beginEditAccount(projectID, accountID string) {
	acc, ok := a.store.AccountByID(accountID)
	if !ok {
		return
	}
	a.accountStateOf(projectID).edit = a.draftOfAccount(*acc)
}

// cancelAccountEdit 退出编辑态，丢弃草稿。
func (a *App) cancelAccountEdit(projectID string) {
	a.accountStateOf(projectID).edit = nil
}

// saveAccount 保存项目页签的编辑草稿到全局账号库；新建的账号自动被本项目引用。
func (a *App) saveAccount(projectID string) {
	s := a.accountStateOf(projectID)
	if s.edit == nil {
		return
	}
	if a.vaultLocked() && accountDraftHasPassword(*s.edit) {
		a.withUnlocked(vaultOriginMain, "保存账号密码", func() { a.saveAccount(projectID) })
		return
	}
	acc, ok := a.saveAccountDraft(*s.edit, projectID)
	if !ok {
		return
	}
	s.selected, s.edit = acc.ID, nil
}

// accountDraftHasPassword 报告账号草稿里是否有待写入的密码。
func accountDraftHasPassword(d accountDraft) bool {
	for _, cred := range d.Credentials {
		if cred.Password != "" {
			return true
		}
	}
	return false
}

// accountDraftDirty 报告账号草稿是否与库里已存的账号不一致。
// 库里没有这个 ID（新建）永远视为有改动；已存账号按「保存后的形态」比较
// 服务名 / 域名 / 服务器与凭据集合，另外待写入的密码也算改动（它随保存进钥匙串）。
func (a *App) accountDraftDirty(d *accountDraft) bool {
	acc, ok := a.store.AccountByID(d.ID)
	if !ok {
		return true
	}
	if accountDraftHasPassword(*d) {
		return true
	}
	if strings.TrimSpace(d.Name) != acc.Name || strings.TrimSpace(d.URL) != acc.URL ||
		d.ServerID != acc.ServerID {
		return true
	}
	return !sameCredentials(buildAccountFromDraft(*d).Credentials, acc.Credentials)
}

// sameCredentials 报告两组凭据是否等价：逐项比较 ID、账号、备注与旧钥匙串引用名。
// 顺序与保存时一致，按位比较即可。
func sameCredentials(a, b []storage.Credential) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Account != b[i].Account ||
			a[i].Notes != b[i].Notes || a[i].SecretRef != b[i].SecretRef {
			return false
		}
	}
	return true
}

// buildAccountFromDraft 把编辑草稿转成待落盘的账号：行内账号与密码都为空即丢弃
// （只填备注的空白行同样不保存）；凭据的 SecretRef 原样保留（迁移数据的旧引用名）。
func buildAccountFromDraft(d accountDraft) storage.Account {
	acc := storage.Account{ID: d.ID, Name: d.Name, URL: d.URL, ServerID: d.ServerID}
	for _, cred := range d.Credentials {
		account, notes := strings.TrimSpace(cred.Account), strings.TrimSpace(cred.Notes)
		if account == "" && cred.Password == "" {
			continue
		}
		acc.Credentials = append(acc.Credentials, storage.Credential{
			ID: cred.ID, Account: account, Notes: notes, SecretRef: cred.SecretRef,
		})
	}
	return acc
}

// saveAccountDraft 把草稿落盘到全局账号库，并处理钥匙串写入与清理；服务名为空时拒绝。
// ensureRefProject 非空时保证该项目引用这个账号（项目页新建时自动引用本项目）。
// 返回保存后的账号与是否成功；失败不回滚字段，只给可读提示。
func (a *App) saveAccountDraft(d accountDraft, ensureRefProject string) (storage.Account, bool) {
	d.Name = strings.TrimSpace(d.Name)
	d.URL = strings.TrimSpace(d.URL)
	if d.Name == "" {
		a.notifyError("服务名不能为空")
		return storage.Account{}, false
	}
	acc := buildAccountFromDraft(d)

	var old storage.Account
	existed := false
	if cur, ok := a.store.AccountByID(acc.ID); ok {
		old, existed = *cur, true // 先留一份旧值，供清理被移除凭据的钥匙串项
		a.store.UpdateAccount(acc.ID, func(x *storage.Account) { *x = acc })
	} else {
		a.store.AddAccount(acc)
	}
	if ensureRefProject != "" {
		a.store.AddAccountRef(ensureRefProject, acc.ID)
	}
	a.persist()

	// 被移除的凭据：钥匙串项一并清理（失败只提示，不阻断保存）。
	if existed {
		var removed []string
		for _, cred := range old.Credentials {
			if !slices.ContainsFunc(acc.Credentials, func(n storage.Credential) bool { return n.ID == cred.ID }) {
				removed = append(removed, cred.SecretRefName())
			}
		}
		a.deleteSecrets(removed)
	}

	// 逐条写入非空密码（草稿已随保存丢弃，clear 为 nil）；失败时提示重新编辑保存。
	var writes []secretWrite
	for i, cred := range d.Credentials {
		if cred.Password == "" {
			continue
		}
		writes = append(writes, secretWrite{
			ref:      storage.Credential{ID: cred.ID, SecretRef: cred.SecretRef}.SecretRefName(),
			password: cred.Password,
			what:     accountCredentialWhat(acc.Name, cred.Account, i),
		})
	}
	a.writeSecrets(writes, "已保存账号："+acc.Name, "；密码未保存，请重新编辑并保存")
	return acc, true
}
