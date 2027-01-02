// 文件：internal/ui/settingsstate/llm.go
// 功能：模型厂商预设的设置页取值映射：下拉选项、预设 ID 与显示名互转。
//       纯函数，不持有界面、不读写存储。
// 作者：Portal
// 日期：2027-01-01

package settingsstate

import "cc.banmao.portal/portal/internal/domain"

// LLMProviderCustomLabel 是「手动配置」在模型厂商下拉里的显示名。
const LLMProviderCustomLabel = "自定义（手动填写）"

// LLMProviderOptions 返回模型厂商下拉的全部选项：首项是自定义，其后按 domain 预设表顺序。
//
// 返回：下拉显示名列表（新建切片，调用方可随意改动）。
func LLMProviderOptions() []string {
	providers := domain.LLMProviders()
	out := make([]string, 0, len(providers)+1)
	out = append(out, LLMProviderCustomLabel)
	for _, p := range providers {
		out = append(out, p.Name)
	}
	return out
}

// LLMProviderLabel 返回存储的预设 ID 对应的显示名。
//
// 参数：
//   - provider：LLMSettings.Provider 的存储值。
//
// 返回：命中预设时为厂商名；空串、custom 与未知 ID 都按自定义显示。
func LLMProviderLabel(provider string) string {
	if p, ok := domain.LLMProviderByID(provider); ok {
		return p.Name
	}
	return LLMProviderCustomLabel
}

// LLMProviderIDOfLabel 把下拉显示名反解成预设 ID。
//
// 参数：
//   - label：下拉里选中的显示名。
//
// 返回：命中预设时为预设 ID；自定义与未知显示名回落 domain.LLMProviderCustom。
func LLMProviderIDOfLabel(label string) string {
	for _, p := range domain.LLMProviders() {
		if p.Name == label {
			return p.ID
		}
	}
	return domain.LLMProviderCustom
}
