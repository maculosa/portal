package keychain

import (
	execpkg "cc.banmao.portal/portal/internal/platform/exec"
	"errors"
	"sync"
	"testing"
)

// fakeKeychain 是内存版 SecretStore，记录每类调用次数，用于断言路由没有回退。
type fakeKeychain struct {
	mu          sync.Mutex
	available   bool
	items       map[string]string
	getCalls    int
	setCalls    int
	hasCalls    int
	deleteCalls int
}

// Available 见 SecretStore。
func (f *fakeKeychain) Available() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.available
}

// Set 见 SecretStore。
func (f *fakeKeychain) Set(ref, password string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.setCalls++
	if !f.available {
		return execpkg.ErrUnsupported
	}
	if f.items == nil {
		f.items = map[string]string{}
	}
	f.items[ref] = password
	return nil
}

// Get 见 SecretStore。
func (f *fakeKeychain) Get(ref string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.getCalls++
	if !f.available {
		return "", execpkg.ErrUnsupported
	}
	pwd, ok := f.items[ref]
	if !ok {
		return "", ErrNoSecret
	}
	return pwd, nil
}

// Has 见 SecretStore。
func (f *fakeKeychain) Has(ref string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hasCalls++
	if !f.available {
		return false
	}
	_, ok := f.items[ref]
	return ok
}

// Delete 见 SecretStore。
func (f *fakeKeychain) Delete(ref string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleteCalls++
	if !f.available {
		return execpkg.ErrUnsupported
	}
	delete(f.items, ref)
	return nil
}

// TestSecretRouterProxiesKeychain 验证未创建密码库时完全代理钥匙串（旧行为）。
func TestSecretRouterProxiesKeychain(t *testing.T) {
	kc := &fakeKeychain{available: true, items: map[string]string{"k": "keychain-pw"}}
	r := NewSecretRouter(kc, nil, nil)

	if r.Configured() {
		t.Error("未创建密码库时 Configured 应为 false")
	}
	if r.Vault() != nil {
		t.Error("未创建密码库时 Vault 应为 nil")
	}
	if r.Broken() != nil {
		t.Error("正常状态 Broken 应为 nil")
	}
	if !r.Available() {
		t.Error("钥匙串可用时 Available 应为 true")
	}

	if got, err := r.Get("k"); err != nil || got != "keychain-pw" {
		t.Fatalf("Get = %q, %v", got, err)
	}
	if !r.Has("k") {
		t.Error("Has 应返回 true")
	}
	if err := r.Set("n", "new-pw"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if kc.items["n"] != "new-pw" {
		t.Error("Set 应写入钥匙串")
	}
	if err := r.Delete("k"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := r.Get("k"); !errors.Is(err, ErrNoSecret) {
		t.Errorf("删除后 Get 应返回 ErrNoSecret，得到 %v", err)
	}

	if kc.getCalls != 2 || kc.setCalls != 1 || kc.hasCalls != 1 || kc.deleteCalls != 1 {
		t.Errorf("钥匙串调用次数不符：get=%d set=%d has=%d delete=%d",
			kc.getCalls, kc.setCalls, kc.hasCalls, kc.deleteCalls)
	}
}

// TestSecretRouterUsesVault 验证创建密码库后读写全部走库，锁定也不回退钥匙串。
func TestSecretRouterUsesVault(t *testing.T) {
	v, _ := newVaultForTest(t, map[string]string{"k": "vault-pw"})
	kc := &fakeKeychain{available: true, items: map[string]string{"k": "keychain-pw", "other": "kc"}}
	r := NewSecretRouter(kc, v, nil)

	if !r.Configured() {
		t.Error("有密码库时 Configured 应为 true")
	}
	if r.Vault() != v {
		t.Error("Vault 应返回注入的密码库")
	}
	if got, err := r.Get("k"); err != nil || got != "vault-pw" {
		t.Fatalf("Get = %q, %v；应读密码库而不是钥匙串", got, err)
	}
	if _, err := r.Get("other"); !errors.Is(err, ErrNoSecret) {
		t.Errorf("只有钥匙串里有的项应视为不存在，得到 %v", err)
	}
	if r.Has("other") {
		t.Error("Has 不应回退钥匙串")
	}
	if err := r.Set("n", "vault-new"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if kc.items["n"] != "" {
		t.Error("Set 不应写入钥匙串")
	}
	if got, err := v.Get("n"); err != nil || got != "vault-new" {
		t.Fatalf("Set 后密码库 Get = %q, %v", got, err)
	}
	if err := r.Delete("n"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if v.Has("n") {
		t.Error("Delete 应删除密码库里的条目")
	}

	// 锁定后：Available 仍为 true，但读写返回 ErrVaultLocked，且不碰钥匙串。
	v.Lock()
	if !r.Available() {
		t.Error("密码库锁定但存在时 Available 仍应为 true")
	}
	if _, err := r.Get("k"); !errors.Is(err, ErrVaultLocked) {
		t.Errorf("锁定后 Get 应返回 ErrVaultLocked，得到 %v", err)
	}
	if r.Has("k") {
		t.Error("锁定后 Has 应返回 false")
	}
	if err := r.Set("x", "y"); !errors.Is(err, ErrVaultLocked) {
		t.Errorf("锁定后 Set 应返回 ErrVaultLocked，得到 %v", err)
	}
	if err := r.Delete("k"); !errors.Is(err, ErrVaultLocked) {
		t.Errorf("锁定后 Delete 应返回 ErrVaultLocked，得到 %v", err)
	}
	if kc.getCalls != 0 || kc.setCalls != 0 || kc.deleteCalls != 0 || kc.hasCalls != 0 {
		t.Errorf("密码库模式下不应调用钥匙串：get=%d set=%d has=%d delete=%d",
			kc.getCalls, kc.setCalls, kc.hasCalls, kc.deleteCalls)
	}

	if err := v.Unlock(vaultTestMaster); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got, err := r.Get("k"); err != nil || got != "vault-pw" {
		t.Fatalf("重新解锁后 Get = %q, %v", got, err)
	}
}

// TestSecretRouterBroken 验证密码库损坏时所有操作返回固定错误，不回退钥匙串。
func TestSecretRouterBroken(t *testing.T) {
	kc := &fakeKeychain{available: true, items: map[string]string{"k": "keychain-pw"}}
	r := NewSecretRouter(kc, nil, ErrVaultFormat)

	if !r.Configured() {
		t.Error("密码库损坏时 Configured 应为 true")
	}
	if r.Vault() != nil {
		t.Error("损坏时 Vault 应为 nil")
	}
	if !errors.Is(r.Broken(), ErrVaultFormat) {
		t.Errorf("Broken 应返回注入的错误，得到 %v", r.Broken())
	}
	if !r.Available() {
		t.Error("密码库文件存在时 Available 应为 true（即使损坏）")
	}
	if _, err := r.Get("k"); !errors.Is(err, ErrVaultFormat) {
		t.Errorf("Get 应返回 ErrVaultFormat，得到 %v", err)
	}
	if r.Has("k") {
		t.Error("损坏时 Has 应返回 false")
	}
	if err := r.Set("k", "x"); !errors.Is(err, ErrVaultFormat) {
		t.Errorf("Set 应返回 ErrVaultFormat，得到 %v", err)
	}
	if err := r.Delete("k"); !errors.Is(err, ErrVaultFormat) {
		t.Errorf("Delete 应返回 ErrVaultFormat，得到 %v", err)
	}
	if kc.getCalls+kc.setCalls+kc.hasCalls+kc.deleteCalls != 0 {
		t.Error("损坏时不应回退钥匙串")
	}
}

// TestSecretRouterUseVault 验证创建 / 恢复后切换密码库，以及删除后回到钥匙串。
func TestSecretRouterUseVault(t *testing.T) {
	v, _ := newVaultForTest(t, map[string]string{"k": "vault-pw"})
	kc := &fakeKeychain{available: true, items: map[string]string{"k": "keychain-pw"}}
	r := NewSecretRouter(kc, nil, ErrVaultFormat)

	r.UseVault(v)
	if r.Broken() != nil {
		t.Error("UseVault 应清除损坏状态")
	}
	if r.Vault() != v || !r.Configured() {
		t.Error("UseVault 后应使用新密码库")
	}
	if got, err := r.Get("k"); err != nil || got != "vault-pw" {
		t.Fatalf("切换后 Get = %q, %v", got, err)
	}
	if kc.getCalls != 0 {
		t.Error("切换后不应再读钥匙串")
	}

	// 删除密码库后显式回到钥匙串模式。
	r.UseVault(nil)
	if r.Configured() {
		t.Error("UseVault(nil) 后应回到未创建状态")
	}
	if r.Broken() != nil {
		t.Error("UseVault(nil) 后 Broken 应为 nil")
	}
	if got, err := r.Get("k"); err != nil || got != "keychain-pw" {
		t.Fatalf("回到钥匙串后 Get = %q, %v", got, err)
	}
}

// TestSecretRouterConcurrentAccess 验证切换与读写并发安全（配合 -race）。
func TestSecretRouterConcurrentAccess(t *testing.T) {
	v, _ := newVaultForTest(t, map[string]string{"k": "v"})
	kc := &fakeKeychain{available: true, items: map[string]string{"k": "kc"}}
	r := NewSecretRouter(kc, v, nil)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				_, _ = r.Get("k")
				_ = r.Has("k")
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for j := 0; j < 100; j++ {
			r.UseVault(v)
			r.UseVault(nil)
		}
	}()
	wg.Wait()
	r.UseVault(v)
	if got, err := r.Get("k"); err != nil || got != "v" {
		t.Fatalf("并发结束后 Get = %q, %v", got, err)
	}
}

// TestVaultMasterRef 钉住托管主密码的钥匙串引用名。
func TestVaultMasterRef(t *testing.T) {
	if VaultMasterRef != "vault:master" {
		t.Errorf("VaultMasterRef = %q，期望 vault:master", VaultMasterRef)
	}
}
