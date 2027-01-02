// 文件：internal/domain/llm_provider_test.go
// 功能：常用大模型厂商预设表的纯规则测试：数量与顺序、字段完整性（ID 唯一、Name 非空、
//       地址为合法 http/https、模型名非空）、按 ID 查询命中与未命中、返回副本。
// 作者：Portal
// 日期：2027-01-01

package domain

import (
	"net/url"
	"strings"
	"testing"
)

// TestLLMProviders 验证 8 个内置厂商预设的字段完整性：ID 唯一且不与 custom 冲突，
// 名称、地址、模型名齐备，地址是带主机名的 http/https 地址。
func TestLLMProviders(t *testing.T) {
	items := LLMProviders()
	if len(items) != 8 {
		t.Fatalf("预设数量 = %d，期望 8", len(items))
	}
	order := []string{"openai", "deepseek", "qwen", "zhipu", "kimi", "siliconflow", "openrouter", "ollama"}
	seen := make(map[string]bool, len(items))
	for i, p := range items {
		if p.ID != order[i] {
			t.Errorf("第 %d 项 ID = %q，期望 %q", i, p.ID, order[i])
		}
		if seen[p.ID] {
			t.Errorf("预设 ID 重复：%q", p.ID)
		}
		seen[p.ID] = true
		if p.ID == LLMProviderCustom {
			t.Errorf("预设 ID 不应与自定义标记 %q 冲突", LLMProviderCustom)
		}
		if strings.TrimSpace(p.Name) == "" {
			t.Errorf("预设 %q 缺少厂商名", p.ID)
		}
		if strings.TrimSpace(p.Model) == "" {
			t.Errorf("预设 %q 缺少推荐模型名", p.ID)
		}
		u, err := url.Parse(p.Endpoint)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			t.Errorf("预设 %q 的服务地址不合法：%q", p.ID, p.Endpoint)
		}
		if p.Endpoint != strings.TrimRight(strings.TrimSpace(p.Endpoint), "/") {
			t.Errorf("预设 %q 的地址应已归一化（无空白与末尾斜杠）：%q", p.ID, p.Endpoint)
		}
		if strings.HasSuffix(p.Endpoint, "/chat/completions") {
			t.Errorf("预设 %q 的地址应是根地址，不含接口路径：%q", p.ID, p.Endpoint)
		}
	}
}

// TestLLMProviderByID 验证按 ID 查询：命中返回对应预设，自定义、空串与未知 ID 返回未命中。
func TestLLMProviderByID(t *testing.T) {
	for _, want := range LLMProviders() {
		got, ok := LLMProviderByID(want.ID)
		if !ok || got != want {
			t.Errorf("LLMProviderByID(%q) = (%+v, %v)，期望 (%+v, true)", want.ID, got, ok, want)
		}
	}
	for _, id := range []string{"", LLMProviderCustom, "nonsense", "OpenAI"} {
		if got, ok := LLMProviderByID(id); ok {
			t.Errorf("LLMProviderByID(%q) 不应命中，得到 %+v", id, got)
		}
	}
}

// TestLLMProvidersCopy 验证 LLMProviders 每次返回新切片：改动返回值不影响内置表。
func TestLLMProvidersCopy(t *testing.T) {
	first := LLMProviders()
	first[0].Name = "改过"
	if got := LLMProviders()[0].Name; got == "改过" {
		t.Error("LLMProviders 应每次返回新切片，避免调用方改动内置预设")
	}
	if got, ok := LLMProviderByID("openai"); !ok || got.Name != "OpenAI" {
		t.Errorf("内置预设被改动：%+v", got)
	}
}
