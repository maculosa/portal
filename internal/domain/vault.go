// 文件：internal/domain/vault.go
// 功能：密码 / 钥匙串引用名的纯推导规则（零 IO、零 UI、零文件系统）。
//       运行期读写与导出共用同一套规则，避免两处各写一份导致漂移。
// 作者：Portal
// 日期：2026-11-10

package domain

import (
	"strings"
)

// KDFParams 是密码库使用的 Argon2id 参数，随文件头保存。
type KDFParams struct {
	// Time 是迭代次数。
	Time uint32
	// MemoryKiB 是内存开销（KiB）。
	MemoryKiB uint32
	// Threads 是并行度。
	Threads uint8
}

// DefaultKDFParams 是生产环境使用的默认参数：64 MiB / 3 次 / 4 线程。
var DefaultKDFParams = KDFParams{Time: 3, MemoryKiB: 64 * 1024, Threads: 4}

// KDF 参数的允许范围：读取时校验，防止恶意文件造成内存或 CPU 拒绝服务。
const (
	MinKDFTime      = 1
	MaxKDFTime      = 10
	MinKDFMemoryKiB = 8 * 1024
	MaxKDFMemoryKiB = 1 << 20
	MinKDFThreads   = 1
	MaxKDFThreads   = 16
)

// ValidKDFParams 报告参数是否在允许范围内。
//
// 参数：
//   - p：待校验的 Argon2id 参数。
//
// 返回：参数落在允许区间内时为 true。
func ValidKDFParams(p KDFParams) bool {
	return p.Time >= MinKDFTime && p.Time <= MaxKDFTime &&
		p.MemoryKiB >= MinKDFMemoryKiB && p.MemoryKiB <= MaxKDFMemoryKiB &&
		p.Threads >= MinKDFThreads && p.Threads <= MaxKDFThreads
}

// SSHSecretRef 返回一台服务器 SSH 密码的钥匙串引用名。
// serverID 为服务器的稳定 ID（Server.ID）。
func SSHSecretRef(serverID string) string { return "server:" + serverID + ":ssh" }

// PanelSecretRef 返回服务器上一个面板密码的钥匙串引用名。
// serverID 为服务器 ID，panelID 为面板的稳定 ID（Panel.ID）。
func PanelSecretRef(serverID, panelID string) string {
	return "server:" + serverID + ":panel:" + panelID
}

// NutstoreSecretRef 是坚果云备份应用密码的钥匙串引用名。
// 它是全局唯一的一条（不像服务器 / 账号那样按 ID 分条），因此用固定名。
const NutstoreSecretRef = "nutstore:password"

// LLMSecretRef 是每日推荐所用大模型 API Key 的密码库引用名（全局唯一）。
const LLMSecretRef = "llm:apikey"

// BookmarkSecretRef 返回隐藏书签密文的密码库引用名。
// bookmarkID 为书签的稳定 ID（Bookmark.ID）。
func BookmarkSecretRef(bookmarkID string) string { return "bookmark:" + bookmarkID }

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
