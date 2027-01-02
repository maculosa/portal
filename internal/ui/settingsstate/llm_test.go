// 文件：internal/ui/settingsstate/llm_test.go
// 功能：模型厂商预设映射的纯函数测试：下拉选项顺序、预设 ID 与显示名互逆、
//       空串 / 自定义 / 未知值的回落。
// 作者：Portal
// 日期：2027-01-01

package settingsstate

import (
	"testing"

	"cc.banmao.portal/portal/internal/domain"
)

// TestLLMProviderOptions 验证下拉选项：首项为自定义，其后与 domain 预设表同序。
func TestLLMProviderOptions(t *testing.T) {
	got := LLMProviderOptions()
	providers := domain.LLMProviders()
	if len(got) != len(providers)+1 {
		t.Fatalf("选项数量 = %d，期望 %d", len(got), len(providers)+1)
	}
	if got[0] != LLMProviderCustomLabel {
		t.Errorf("首项应为自定义 %q，得到 %q", LLMProviderCustomLabel, got[0])
	}
	for i, p := range providers {
		if got[i+1] != p.Name {
			t.Errorf("第 %d 项 = %q，期望 %q", i+1, got[i+1], p.Name)
		}
	}
	// 返回切片可被调用方改动，不影响后续调用。
	got[1] = "改过"
	if again := LLMProviderOptions(); again[1] == "改过" {
		t.Error("LLMProviderOptions 应每次返回新切片")
	}
}

// TestLLMProviderLabel 验证预设 ID 转显示名；空串、自定义与未知 ID 都显示自定义。
func TestLLMProviderLabel(t *testing.T) {
	for _, p := range domain.LLMProviders() {
		if got := LLMProviderLabel(p.ID); got != p.Name {
			t.Errorf("LLMProviderLabel(%q) = %q，期望 %q", p.ID, got, p.Name)
		}
	}
	for _, id := range []string{"", domain.LLMProviderCustom, "nonsense"} {
		if got := LLMProviderLabel(id); got != LLMProviderCustomLabel {
			t.Errorf("LLMProviderLabel(%q) = %q，期望自定义 %q", id, got, LLMProviderCustomLabel)
		}
	}
}

// TestLLMProviderIDOfLabel 验证显示名转预设 ID：预设名往返一致，自定义与未知显示名回落 custom。
func TestLLMProviderIDOfLabel(t *testing.T) {
	for _, p := range domain.LLMProviders() {
		if got := LLMProviderIDOfLabel(p.Name); got != p.ID {
			t.Errorf("LLMProviderIDOfLabel(%q) = %q，期望 %q", p.Name, got, p.ID)
		}
		if got := LLMProviderLabel(LLMProviderIDOfLabel(p.Name)); got != p.Name {
			t.Errorf("显示名 %q 往返后变成 %q", p.Name, got)
		}
	}
	for _, label := range []string{LLMProviderCustomLabel, "", "nonsense", "openai"} {
		if got := LLMProviderIDOfLabel(label); got != domain.LLMProviderCustom {
			t.Errorf("LLMProviderIDOfLabel(%q) = %q，期望回落 %q", label, got, domain.LLMProviderCustom)
		}
	}
}

// TestLLMProviderOptionsRoundTrip 验证下拉里的每个选项都能反解回可识别的预设 ID。
func TestLLMProviderOptionsRoundTrip(t *testing.T) {
	for _, label := range LLMProviderOptions() {
		id := LLMProviderIDOfLabel(label)
		if id == domain.LLMProviderCustom {
			if label != LLMProviderCustomLabel {
				t.Errorf("选项 %q 意外回落成自定义", label)
			}
			continue
		}
		if _, ok := domain.LLMProviderByID(id); !ok {
			t.Errorf("选项 %q 反解出未知预设 ID %q", label, id)
		}
	}
}
