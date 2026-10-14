package store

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
func (c Credential) SecretRefName() string {
	if c.SecretRef != "" {
		return c.SecretRef
	}
	return "account:" + c.ID
}

// NutstoreSecretRef 是坚果云备份应用密码的钥匙串引用名。
// 它是全局唯一的一条（不像服务器 / 账号那样按 ID 分条），因此用固定名。
const NutstoreSecretRef = "nutstore:password"

// UpdateSecretRef 是「检查更新」访问令牌的钥匙串引用名（同样全局唯一一条）。
// 只有更新源需要鉴权（如私有仓库）时才需要填。
const UpdateSecretRef = "update:token"
