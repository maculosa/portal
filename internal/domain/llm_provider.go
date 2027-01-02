// 文件：internal/domain/llm_provider.go
// 功能：常用大模型厂商预设：内置的 OpenAI 兼容服务地址与推荐模型，供设置页一键填入。
//       本文件零 IO、零 UI，只做静态表的查询与副本返回。
// 作者：Portal
// 日期：2027-01-01

package domain

// LLMProviderCustom 表示不使用厂商预设、由用户手动填写服务地址与模型名。
const LLMProviderCustom = "custom"

// LLMProvider 是一个常用大模型厂商的预设：选中后一键填入兼容 /chat/completions 的
// 服务地址与推荐模型，用户仍可在设置页手动修改。
type LLMProvider struct {
	// ID 是预设的稳定标识，写入 LLMSettings.Provider 持久化。
	ID string
	// Name 是设置页下拉里展示的厂商名。
	Name string
	// Endpoint 是 OpenAI 兼容服务的根地址（不含 /chat/completions）。
	Endpoint string
	// Model 是选中该厂商时推荐填入的模型名。
	Model string
}

// llmProviders 是内置厂商预设表：顺序即设置页下拉顺序，只读不改。
var llmProviders = [...]LLMProvider{
	{ID: "openai", Name: "OpenAI", Endpoint: "https://api.openai.com/v1", Model: "gpt-5-mini"},
	{ID: "deepseek", Name: "DeepSeek", Endpoint: "https://api.deepseek.com", Model: "deepseek-flash"},
	{
		ID: "qwen", Name: "通义千问（阿里云百炼）",
		Endpoint: "https://dashscope.aliyuncs.com/compatible-mode/v1", Model: "qwen-plus",
	},
	{ID: "zhipu", Name: "智谱 GLM", Endpoint: "https://open.bigmodel.cn/api/paas/v4", Model: "glm-4.7-flash"},
	{ID: "kimi", Name: "Kimi（月之暗面）", Endpoint: "https://api.moonshot.cn/v1", Model: "kimi-k3"},
	{
		ID: "siliconflow", Name: "硅基流动",
		Endpoint: "https://api.siliconflow.cn/v1", Model: "deepseek-ai/DeepSeek-V3",
	},
	{ID: "openrouter", Name: "OpenRouter", Endpoint: "https://openrouter.ai/api/v1", Model: "openai/gpt-5-mini"},
	{ID: "ollama", Name: "Ollama（本地）", Endpoint: "http://localhost:11434/v1", Model: "qwen3:8b"},
}

// LLMProviders 返回全部常用厂商预设（每次返回新切片，调用方改动不影响内置表）。
//
// 返回：按设置页下拉顺序排列的预设副本。
func LLMProviders() []LLMProvider {
	out := make([]LLMProvider, len(llmProviders))
	copy(out, llmProviders[:])
	return out
}

// LLMProviderByID 按预设 ID 查找厂商。
//
// 参数：
//   - id：LLMSettings.Provider 里保存的预设 ID。
//
// 返回：命中的预设与 true；为空、custom 或未知 ID 时返回零值与 false。
func LLMProviderByID(id string) (LLMProvider, bool) {
	for _, p := range llmProviders {
		if p.ID == id {
			return p, true
		}
	}
	return LLMProvider{}, false
}
