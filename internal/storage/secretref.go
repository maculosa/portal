package storage

import (
	"sort"
	"strings"
)

// 本文件推导钥匙串引用名：服务器 SSH 密码、面板密码与账号凭据密码的条目名。
// 运行期读写与导出共用同一套规则，避免两处各写一份导致漂移。

// SSHSecretRef 返回一台服务器 SSH 密码的钥匙串引用名。
// serverID 为服务器的稳定 ID（Server.ID）。
func SSHSecretRef(serverID string) string { return "server:" + serverID + ":ssh" }

// PanelSecretRef 返回服务器上一个面板密码的钥匙串引用名。
// serverID 为服务器 ID，panelID 为面板的稳定 ID（Panel.ID）。
func PanelSecretRef(serverID, panelID string) string {
	return "server:" + serverID + ":panel:" + panelID
}

// SecretRefName 返回这条凭据密码的钥匙串引用名。
// v1 迁移数据沿用 SecretRef 里记录的旧引用名（project:<项目ID>:account:<凭据ID>），
// 新凭据按 account:<凭据ID> 推出；凭据 ID 一经生成不再变化，引用名随之稳定。
// 只有符合 v1 形态的旧引用名才被采纳：SecretRef 会随数据文件与备份一起流转，
// 不做校验就可能被改成 vault:master 等内部条目，让业务字段读到别处的密码。
func (c Credential) SecretRefName() string {
	if c.SecretRef != "" && legacySecretRef(c.SecretRef, c.ID) {
		return c.SecretRef
	}
	return "account:" + c.ID
}

// legacySecretRef 判断 ref 是否是 v1 迁移写入的合法引用名
// （project:<项目ID>:account:<本凭据ID>）：前缀与「本凭据 ID」后缀都必须对上，
// 中间的 project ID 不能为空。
func legacySecretRef(ref, credID string) bool {
	const prefix, marker = "project:", ":account:"
	// 空 ID 无法推出引用名，也挡掉只写了前缀的伪造值。
	return credID != "" &&
		strings.HasPrefix(ref, prefix) &&
		strings.HasSuffix(ref, marker+credID) &&
		len(ref) > len(prefix)+len(marker+credID)
}

// NutstoreSecretRef 是坚果云备份应用密码的钥匙串引用名。
// 它是全局唯一的一条（不像服务器 / 账号那样按 ID 分条），因此用固定名。
const NutstoreSecretRef = "nutstore:password"

// SecretRefs 返回当前数据引用的全部密码项：服务器 SSH、各面板、各账号凭据、
// 坚果云应用密码。结果去重后按字典序排序，供创建密码库时迁移钥匙串与清点条数。
// 坚果云应用密码是全局唯一项，无论账号是否填写都包含在内（不存在时迁移会跳过）。
func (s *Store) SecretRefs() []string {
	seen := make(map[string]struct{})
	add := func(ref string) {
		if ref == "" {
			return
		}
		seen[ref] = struct{}{}
	}
	for _, srv := range s.doc.Servers {
		add(SSHSecretRef(srv.ID))
		for _, panel := range srv.Panels {
			add(PanelSecretRef(srv.ID, panel.ID))
		}
	}
	for _, acc := range s.doc.Accounts {
		for _, cred := range acc.Credentials {
			add(cred.SecretRefName())
		}
	}
	add(NutstoreSecretRef)

	refs := make([]string, 0, len(seen))
	for ref := range seen {
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	return refs
}
