package keychain

import (
	"sync"

	execpkg "cc.banmao.portal/portal/internal/platform/exec"
)

// VaultMasterRef 是「主密码交给系统钥匙串保管」时使用的引用名。
// 它仍在服务名 portal 的钥匙串里，与业务密码的引用名区分开。
const VaultMasterRef = "vault:master"

// SecretRouter 在系统钥匙串与本地加密密码库之间路由，实现 SecretStore。
//
// 未创建密码库时完全代理钥匙串（旧行为）；一旦创建（或文件损坏），
// 所有读写都只走密码库，不回退钥匙串，避免把密码写到错误的地方。
// 路由对象在 App 生命周期内不替换，方法可被后台协程调用。
type SecretRouter struct {
	mu       sync.RWMutex
	keychain SecretStore
	vault    *Vault
	broken   error
}

// NewSecretRouter 构造路由。vault 为 nil 且 broken 为 nil 表示尚未创建密码库；
// broken 非空表示密码库文件存在但无法读取（格式 / 版本不支持等）。
func NewSecretRouter(keychain SecretStore, vault *Vault, broken error) *SecretRouter {
	return &SecretRouter{keychain: keychain, vault: vault, broken: broken}
}

// Configured 报告是否已创建（或发现损坏）密码库。
func (r *SecretRouter) Configured() bool {
	_, v, broken := r.snapshot()
	return v != nil || broken != nil
}

// Vault 返回当前密码库；未创建或损坏时为 nil。
func (r *SecretRouter) Vault() *Vault {
	_, v, _ := r.snapshot()
	return v
}

// UseVault 切换密码库：创建 / 恢复后指向新库，删除密码库时传 nil 回到钥匙串。
// 切换会清除损坏状态。
func (r *SecretRouter) UseVault(v *Vault) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.vault = v
	r.broken = nil
}

// Broken 返回密码库损坏时的固定错误；正常时为 nil。
func (r *SecretRouter) Broken() error {
	_, _, broken := r.snapshot()
	return broken
}

// Available 报告密码功能是否可用：有密码库（含锁定 / 损坏）时为 true，
// 否则沿用钥匙串的可用性。
func (r *SecretRouter) Available() bool {
	kc, v, broken := r.snapshot()
	if v != nil || broken != nil {
		return true
	}
	return kc != nil && kc.Available()
}

// Set 见 SecretStore：密码库模式下写入密码库，其余情况写钥匙串。
func (r *SecretRouter) Set(ref, password string) error {
	kc, v, broken := r.snapshot()
	switch {
	case broken != nil:
		return broken
	case v != nil:
		return v.Set(ref, password)
	case kc == nil:
		return execpkg.ErrUnsupported
	default:
		return kc.Set(ref, password)
	}
}

// Get 见 SecretStore：密码库模式下从库读取，锁定 / 损坏时返回对应错误。
func (r *SecretRouter) Get(ref string) (string, error) {
	kc, v, broken := r.snapshot()
	switch {
	case broken != nil:
		return "", broken
	case v != nil:
		return v.Get(ref)
	case kc == nil:
		return "", execpkg.ErrUnsupported
	default:
		return kc.Get(ref)
	}
}

// Has 见 SecretStore：密码库模式下只查内存条目，锁定 / 损坏时为 false。
func (r *SecretRouter) Has(ref string) bool {
	kc, v, broken := r.snapshot()
	switch {
	case broken != nil:
		return false
	case v != nil:
		return v.Has(ref)
	case kc == nil:
		return false
	default:
		return kc.Has(ref)
	}
}

// Delete 见 SecretStore：密码库模式下删除库内条目，其余情况删钥匙串。
func (r *SecretRouter) Delete(ref string) error {
	kc, v, broken := r.snapshot()
	switch {
	case broken != nil:
		return broken
	case v != nil:
		return v.Delete(ref)
	case kc == nil:
		return execpkg.ErrUnsupported
	default:
		return kc.Delete(ref)
	}
}

// snapshot 在读锁内取一份字段快照，避免慢操作（钥匙串命令、Argon2）阻塞 UseVault。
func (r *SecretRouter) snapshot() (SecretStore, *Vault, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.keychain, r.vault, r.broken
}
