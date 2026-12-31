package storage

import (
	"sort"

	"cc.banmao.portal/portal/internal/domain"
)

// 本文件清点当前数据引用的密码项；引用名的推导规则在 internal/domain/vault.go。

// SecretRefs 返回当前数据引用的全部密码项：服务器 SSH、各面板、各账号凭据、
// 坚果云应用密码、大模型 API Key 与隐藏书签密文。结果去重后按字典序排序，
// 供创建密码库时迁移钥匙串与清点条数。
// 坚果云应用密码与大模型 API Key 是全局唯一项，无论是否填写都包含在内（不存在时迁移会跳过）。
func (s *Store) SecretRefs() []string {
	seen := make(map[string]struct{})
	add := func(ref string) {
		if ref == "" {
			return
		}
		seen[ref] = struct{}{}
	}
	for _, srv := range s.doc.Servers {
		add(domain.SSHSecretRef(srv.ID))
		for _, panel := range srv.Panels {
			add(domain.PanelSecretRef(srv.ID, panel.ID))
		}
	}
	for _, acc := range s.doc.Accounts {
		for _, cred := range acc.Credentials {
			add(cred.SecretRefName())
		}
	}
	add(domain.NutstoreSecretRef)
	add(domain.LLMSecretRef)
	for _, b := range s.doc.Bookmarks.Bookmarks {
		if b.Hidden {
			add(domain.BookmarkSecretRef(b.ID))
		}
	}

	refs := make([]string, 0, len(seen))
	for ref := range seen {
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	return refs
}
