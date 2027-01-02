// 文件：internal/ui/pages/settings/llm.go
// 功能：「每日书签推荐 · 大模型」小节的展示：启用开关、模型厂商预设下拉、服务地址、
//       模型名与 API Key。只负责画控件；读写设置与密码存储由宿主完成。
// 作者：Portal
// 日期：2026-12-31

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/keychain"
	"cc.banmao.portal/portal/internal/ui/design"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
	"cc.banmao.portal/portal/internal/ui/widget"
)

// llmSettingBody 构建「大模型」小节的控件：启用开关、模型厂商下拉、服务地址与模型名两个
// 输入框、API Key 的输入 / 保存 / 清除。选厂商预设即填入地址与推荐模型，地址与模型名改动
// 即落盘；API Key 只在内存草稿里，点「保存 API Key」才写入密码存储（锁定态会先弹解锁层）。
//
// 参数：
//   - c：绘制上下文；
//   - h：宿主能力；
//   - st：本帧状态快照（LLM 字段已填）。
func llmSettingBody(c *ui.Context, h Host, st Status) {
	t := c.Theme()
	form := h.SettingsForm()
	enabled := st.LLM.Enabled

	ui.Column(c).Gap(design.SpaceSM).Children(func() {
		if ui.Checkbox(c, &enabled, "启用大模型生成每日推荐").Label("启用大模型生成每日推荐").Changed() {
			h.SettingsSetLLMEnabled(enabled)
		}
		mutedHint(c, "开启后，今日页每天调用一次大模型生成一条体验过的书签推荐与一条新网站推荐，并配推荐文案；"+
			"新建或编辑书签时也会用大模型识别网址并生成分类建议；"+
			"关闭、未填齐配置或调用失败时自动改用本地规则，推荐标注「离线推荐」、分类则提示未生成 AI 分类。")
	})

	provider := st.LLM.ProviderLabel
	widget.FormGrid(c, widget.FormField{Label: "模型厂商", Span: 6, Input: true, Build: func() {
		if ui.Select(c, &provider, settingsstate.LLMProviderOptions()).
			Label("模型厂商").FillWidth().Changed() {
			h.SettingsSetLLMProvider(provider)
		}
	}})
	mutedHint(c, "选厂商会自动填入 OpenAI 兼容地址与推荐模型，仍可手动修改；"+
		"列表外的服务选「自定义（手动填写）」。")

	widget.FormGrid(c,
		widget.FormField{Label: "服务地址", Span: 6, Input: true, Build: func() {
			if ui.TextInput(c, &form.LLMEndpoint).
				Placeholder("https://api.openai.com/v1").Label("大模型服务地址").
				FillWidth().Changed() {
				h.SettingsSaveLLMSettings()
			}
			if !st.LLM.EndpointValid {
				ui.Text(c, "地址应以 http:// 或 https:// 开头，并包含主机名。").
					FontSize(design.FontCaption).TextColor(t.Danger)
			}
		}},
		widget.FormField{Label: "模型名", Span: 6, Input: true, Build: func() {
			if ui.TextInput(c, &form.LLMModel).
				Placeholder("gpt-4o-mini").Label("大模型模型名").
				FillWidth().Changed() {
				h.SettingsSaveLLMSettings()
			}
		}},
	)
	mutedHint(c, "服务需兼容 OpenAI 的 /chat/completions 接口（如 OpenAI、DeepSeek、通义千问兼容模式、Ollama 等）。"+
		"服务地址填到版本路径即可，请求时自动追加接口路径。")

	// API Key 行：密码框 + 保存 + 清除（清除收在行尾，且先二次确认）。
	ui.Column(c).Gap(design.SpaceSM).Children(func() {
		ui.Text(c, "大模型 API Key").FontSize(design.FontSmall).FontWeight(600).TextColor(t.Text)
		ui.Row(c).Gap(design.SpaceSM).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, st.LLM.KeyDraft).Password().
				Placeholder("输入后点「保存 API Key」").Label("输入大模型 API Key").
				Font("monospace").Grow(1).MinWidth(0).Disabled(!st.LLM.SecretAvailable)
			if h.SettingsButton(c, Button{
				Icon: saveIcon, Text: "保存 API Key", Label: "保存大模型 API Key",
				Meaning: "保存大模型 API Key 到" + keychain.StoreName(),
			}).Disabled(!st.LLM.SecretAvailable || st.LLM.KeyDraft == nil || *st.LLM.KeyDraft == "").Clicked() {
				h.SettingsSaveLLMKey()
			}
			if h.SettingsButton(c, Button{
				Icon: eraserIcon, Text: "清除", Label: "清除大模型 API Key",
				Meaning: "清除已保存的大模型 API Key",
			}).Disabled(!st.LLM.HasKey || st.LLM.VaultLocked).Clicked() {
				h.SettingsClearLLMKey()
			}
		})
		mutedHint(c, llmKeyHint(st.LLM, keychain.StoreName()))
		mutedHint(c, "API Key 只保存在本机密码存储里（引用名 llm:apikey），不会写入数据文件或备份的明文；"+
			"清除后只影响今日推荐与书签自动分类的在线生成，已有书签与推荐缓存不受影响。")
	})
}

// llmKeyHint 返回 API Key 行的状态提示：密码存储不可用、密码库锁定、已保存或未保存。
//
// 参数：
//   - s：大模型小节状态快照；
//   - store：当前平台的密码存储名（如「系统钥匙串」）。
//
// 返回：界面提示文案。
func llmKeyHint(s LLMStatus, store string) string {
	switch {
	case !s.SecretAvailable:
		return "当前平台不支持" + store + "，无法保存 API Key；大模型调用会保持关闭。"
	case s.VaultLocked:
		return "密码库已锁定：解锁后才能读取或更换 API Key。"
	case s.HasKey:
		return "已保存 API Key（密文存于" + store + "，界面上不再显示）。"
	default:
		return "尚未保存 API Key；不填也能用离线推荐。"
	}
}
