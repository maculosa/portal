package storage

import (
	"cc.banmao.portal/portal/internal/domain"
	"os"
	"slices"
	"strings"
	"testing"
)

// TestSecretRefs 验证密码引用名的枚举覆盖服务器 / 面板 / 账号凭据 / 坚果云 / 大模型 Key，并按字典序排列。
func TestSecretRefs(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	s.AddServer(domain.Server{
		ID:     "srv-b",
		Panels: []domain.Panel{{ID: "p2"}, {ID: "p1"}},
	})
	s.AddServer(domain.Server{ID: "srv-a"})
	s.AddAccount(domain.Account{
		ID: "acc-2",
		Credentials: []domain.Credential{
			{ID: "c2"},
			{ID: "c1"},
			{ID: "c3", SecretRef: "project:p1:account:c3"},
		},
	})

	want := []string{
		"account:c1",
		"account:c2",
		domain.LLMSecretRef,
		domain.NutstoreSecretRef,
		"project:p1:account:c3",
		"server:srv-a:ssh",
		"server:srv-b:panel:p1",
		"server:srv-b:panel:p2",
		"server:srv-b:ssh",
	}
	if got := s.SecretRefs(); !slices.Equal(got, want) {
		t.Errorf("SecretRefs = %q，期望 %q", got, want)
	}

	// 空库只留坚果云应用密码与大模型 Key 两个全局项；重复调用顺序稳定。
	empty, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got, want := empty.SecretRefs(), []string{domain.LLMSecretRef, domain.NutstoreSecretRef}; !slices.Equal(got, want) {
		t.Errorf("空库 SecretRefs = %q，期望 %q", got, want)
	}
	if first, second := empty.SecretRefs(), empty.SecretRefs(); !slices.Equal(first, second) {
		t.Errorf("重复调用顺序不稳定：%q vs %q", first, second)
	}
}

// TestSecretRefsDedupe 验证同一引用名只出现一次（数据异常时不重复迁移）。
func TestSecretRefsDedupe(t *testing.T) {
	s, _ := Load(t.TempDir())
	s.AddAccount(domain.Account{
		ID: "acc",
		Credentials: []domain.Credential{
			{ID: "c1"},
			{ID: "c1"}, // 数据异常的重复 ID：两条凭据推导出同一个引用名
		},
	})
	refs := s.SecretRefs()
	if n := len(refs); n != 3 { // account:c1 + llm:apikey + nutstore:password
		t.Fatalf("SecretRefs = %q，期望去重后的 3 项", refs)
	}
}

// TestStoreDir 验证 Store 暴露数据目录，供密码库文件定位。
func TestStoreDir(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := s.Dir(); got != dir {
		t.Errorf("Dir = %q，期望 %q", got, dir)
	}
}

// TestVaultSettingsRoundTrip 验证密码库自动锁定与钥匙串托管设置的落盘与重载。
func TestVaultSettingsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := s.Settings().VaultAutoLockMinutes; got != 0 {
		t.Errorf("未设置时自动锁定分钟数应为 0（表示默认 5），得到 %d", got)
	}
	if s.Settings().VaultKeychainCustody {
		t.Error("未设置时不应启用钥匙串托管")
	}

	s.SetVaultAutoLockMinutes(15)
	s.SetVaultKeychainCustody(true)
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	raw, err := os.ReadFile(s.Path())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"vaultAutoLockMinutes": 15`, `"vaultKeychainCustody": true`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("数据文件缺少 %s：\n%s", want, raw)
		}
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatalf("重新 Load: %v", err)
	}
	if got := again.Settings().VaultAutoLockMinutes; got != 15 {
		t.Errorf("自动锁定分钟数未恢复，得到 %d", got)
	}
	if !again.Settings().VaultKeychainCustody {
		t.Error("钥匙串托管未恢复")
	}

	// 默认值（0 / false）不写进文件。
	fresh, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := fresh.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	freshRaw, err := os.ReadFile(fresh.Path())
	if err != nil {
		t.Fatal(err)
	}
	for _, unwanted := range []string{"vaultAutoLockMinutes", "vaultKeychainCustody"} {
		if strings.Contains(string(freshRaw), unwanted) {
			t.Errorf("默认值不应写进数据文件，却出现了 %q：\n%s", unwanted, freshRaw)
		}
	}
}
