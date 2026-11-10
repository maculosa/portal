package storage

import (
	"testing"

	"cc.banmao.portal/portal/internal/domain"
)

// TestSecretRefNameDefault 验证新凭据按 account:<凭据ID> 推出引用名。
func TestSecretRefNameDefault(t *testing.T) {
	cred := domain.Credential{ID: "c1"}
	if got := cred.SecretRefName(); got != "account:c1" {
		t.Errorf("引用名为 %q，期望 %q", got, "account:c1")
	}
}

// TestSecretRefNameLegacy 验证 v1 迁移写入的合法旧引用名被沿用。
func TestSecretRefNameLegacy(t *testing.T) {
	cred := domain.Credential{ID: "c1", SecretRef: "project:p1:account:c1"}
	if got := cred.SecretRefName(); got != "project:p1:account:c1" {
		t.Errorf("合法旧引用名应沿用，得到 %q", got)
	}
}

// TestSecretRefNameRejectsForeignRef 验证不符合 v1 形态的引用名被丢弃，
// 防止被改成 vault:master / nutstore:password 等内部条目。
func TestSecretRefNameRejectsForeignRef(t *testing.T) {
	cases := []struct {
		name string
		cred domain.Credential
	}{
		{"主密码条目", domain.Credential{ID: "c1", SecretRef: "vault:master"}},
		{"坚果云密码条目", domain.Credential{ID: "c1", SecretRef: domain.NutstoreSecretRef}},
		{"别人的凭据", domain.Credential{ID: "c1", SecretRef: "project:p1:account:c2"}},
		{"缺少项目 ID", domain.Credential{ID: "c1", SecretRef: "project::account:c1"}},
		{"凭据 ID 为空", domain.Credential{SecretRef: "project:p1:account:c1"}},
	}
	for _, tc := range cases {
		if got := tc.cred.SecretRefName(); got != "account:"+tc.cred.ID {
			t.Errorf("%s：引用名为 %q，期望 %q", tc.name, got, "account:"+tc.cred.ID)
		}
	}
}
