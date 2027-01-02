// 文件：settingsbookmark.go
// 功能：设置页「模型」与「书签与分享」两个分类的动作与状态组装：
//       大模型的启用 / 厂商预设 / 地址 / 模型名 / API Key，以及分享默认值与端口。
//       小节的展示在 ui/pages/settings 的 llm.go 与 bookmark.go。
// 作者：Portal
// 日期：2026-12-31

package shell

import (
	"strconv"
	"strings"
	"time"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/platform/llm"
	settingspage "cc.banmao.portal/portal/internal/ui/pages/settings"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
)

// settingsLLM 组装大模型小节的只读状态快照。
func (a *App) settingsLLM() settingspage.LLMStatus {
	cfg := a.store.Settings().LLM.Normalize()
	available := a.secrets != nil && a.secrets.Available()
	locked := a.vaultLocked()
	hasKey := false
	if available {
		if locked {
			// 锁定态无法访问密码库，按「已保存过」展示，避免误判为未设置。
			hasKey = a.vaultKeyEntryExists(domain.LLMSecretRef)
		} else {
			hasKey = a.secrets.Has(domain.LLMSecretRef)
		}
	}
	return settingspage.LLMStatus{
		Enabled:         cfg.Enabled,
		ProviderLabel:   settingsstate.LLMProviderLabel(cfg.Provider),
		Endpoint:        cfg.Endpoint,
		Model:           cfg.Model,
		KeyDraft:        &a.formsCtl.LLMKeyDraft,
		HasKey:          hasKey,
		SecretAvailable: available,
		VaultLocked:     locked,
		EndpointValid:   cfg.Endpoint == "" || llm.EndpointValid(cfg.Endpoint),
	}
}

// vaultKeyEntryExists 在密码库锁定时尽量判断引用是否存在：查不到时返回 true（按已存在处理），
// 避免把已保存的 Key 误报成未保存。只看路由里是否有对应条目，不解密。
func (a *App) vaultKeyEntryExists(ref string) bool {
	if a.vault == nil {
		return false
	}
	// 锁定态 Vault.Has 无法查看内存条目（解锁前不加载），此时按「已存在」处理，
	// 与上方注释一致：锁定不代表没保存过，避免界面误报成未保存。
	if a.vaultLocked() {
		return true
	}
	return a.vault.Has(ref)
}

// settingsBookmark 组装书签与分享小节的只读状态快照。
func (a *App) settingsBookmark() settingspage.BookmarkStatus {
	bs := a.store.Settings().Bookmarks
	out := settingspage.BookmarkStatus{
		ShareTTL:       strconv.Itoa(bs.EffectiveShareTTL()),
		ShareMaxVisits: strconv.Itoa(bs.EffectiveShareMaxVisits()),
		SharePort:      strconv.Itoa(bs.SharePort),
		LayoutLabel:    settingsstate.BookmarkLayoutLabel(bs.EffectiveLayout()),
	}
	if a.shareSrv != nil && a.shareSrv.Running() {
		out.ShareRunning = true
		out.ShareAddr = a.shareSrv.Addr()
	}
	now := time.Now()
	for _, sh := range a.store.BookmarkShares() {
		if sh.Active(now) {
			out.ShareLinks++
		}
	}
	return out
}

// setLLMEnabled 切换大模型启用开关并落盘。
//
// 参数：
//   - on：是否启用。
func (a *App) setLLMEnabled(on bool) {
	cfg := a.store.Settings().LLM
	cfg.Enabled = on
	a.store.SetLLMSettings(cfg)
	a.formsCtl.LLMEnabled = on
	a.persist()
	a.invalidate()
	if on {
		a.notifySettingsSuccess("已启用大模型推荐；若未填齐配置或调用失败会自动降级为离线推荐")
	} else {
		a.notifySettingsSuccess("已关闭大模型推荐，将使用本地规则离线推荐")
	}
}

// setLLMProvider 应用模型厂商下拉的选择：预设则一键填入地址与推荐模型，自定义只改标记。
// 不改动启用开关与 API Key：换厂商后需用户自己确认 Key 是否属于该厂商。
//
// 参数：
//   - label：下拉里选中的显示名。
func (a *App) setLLMProvider(label string) {
	id := settingsstate.LLMProviderIDOfLabel(label)
	cfg := a.store.Settings().LLM
	if id == domain.LLMProviderCustom {
		if cfg.Provider == domain.LLMProviderCustom {
			return // 已经是自定义：不重复落盘与刷新
		}
		cfg.Provider = domain.LLMProviderCustom
		a.store.SetLLMSettings(cfg)
		a.persist()
		a.invalidate()
		return
	}
	preset, ok := domain.LLMProviderByID(id)
	if !ok {
		return
	}
	if cfg.Provider == id && cfg.Endpoint == preset.Endpoint && cfg.Model == preset.Model {
		return // 已是该预设且地址、模型未被改过：不重复提示
	}
	cfg.Provider = id
	cfg.Endpoint = preset.Endpoint
	cfg.Model = preset.Model
	a.store.SetLLMSettings(cfg)
	a.formsCtl.LLMEndpoint = preset.Endpoint
	a.formsCtl.LLMModel = preset.Model
	a.persist()
	a.invalidate()
	a.notifySettingsSuccess("已填入 " + preset.Name + " 的配置，请确认 API Key 属于该厂商")
}

// saveLLMSettings 把地址与模型名草稿写回设置并落盘。地址被手动改成与所选厂商预设不一致时
// 自动转为「自定义」，只改模型名则保留厂商标记。
func (a *App) saveLLMSettings() {
	cfg := a.store.Settings().LLM
	cfg.Endpoint = a.formsCtl.LLMEndpoint
	cfg.Model = a.formsCtl.LLMModel
	next := cfg.Normalize()
	if preset, ok := domain.LLMProviderByID(next.Provider); ok && next.Endpoint != preset.Endpoint {
		next.Provider = domain.LLMProviderCustom
	}
	a.store.SetLLMSettings(next)
	// 归一化后回写草稿，让输入框显示去掉末尾斜杠后的值。
	norm := a.store.Settings().LLM
	a.formsCtl.LLMEndpoint = norm.Endpoint
	a.formsCtl.LLMModel = norm.Model
	a.persist()
	a.invalidate()
}

// saveLLMKey 把 API Key 草稿写入密码存储（锁定态先弹解锁层）；成功后清空草稿。
func (a *App) saveLLMKey() {
	key := strings.TrimSpace(a.formsCtl.LLMKeyDraft)
	if key == "" {
		a.notifySettingsWarn("请输入大模型 API Key")
		return
	}
	if a.secrets == nil || !a.secrets.Available() {
		a.notifySettingsError("当前环境没有可用的密码存储，无法保存 API Key")
		return
	}
	a.withUnlocked(vaultOriginSettings, "保存大模型 API Key", func() {
		a.asyncRun(func() error {
			return a.secrets.Set(domain.LLMSecretRef, key)
		}, func(err error) {
			if err != nil {
				a.notifySettingsError("保存大模型 API Key 失败：" + vaultErrText(err))
				return
			}
			a.formsCtl.LLMKeyDraft = ""
			a.notifySettingsSuccess("已保存大模型 API Key")
			a.invalidate()
		})
	})
}

// clearLLMKey 清除已保存的大模型 API Key（先二次确认，锁定态先解锁）。
func (a *App) clearLLMKey() {
	a.askConfirm("清除大模型 API Key", "确定清除已保存的大模型 API Key 吗？清除后今日推荐与书签自动分类会改用本地规则，直到重新保存。", "清除", func() {
		a.withUnlocked(vaultOriginSettings, "清除大模型 API Key", func() {
			a.asyncRun(func() error {
				return a.secrets.Delete(domain.LLMSecretRef)
			}, func(err error) {
				if err != nil {
					a.notifySettingsError("清除大模型 API Key 失败：" + vaultErrText(err))
					return
				}
				a.notifySettingsSuccess("已清除大模型 API Key")
				a.invalidate()
			})
		})
	})
}

// saveBookmarkSettings 解析并保存书签与分享的默认配置草稿；不合法时保留原值并提示。
func (a *App) saveBookmarkSettings() {
	form := a.formsCtl
	cur := a.store.Settings().Bookmarks
	next := cur
	changed := false

	if ttl, ok := parsePositiveInt(form.BookmarkShareTTL); ok {
		next.ShareTTLMinutes = ttl
	} else {
		form.BookmarkShareTTL = strconv.Itoa(cur.EffectiveShareTTL())
		a.notifySettingsWarn("默认有效期需为大于 0 的整数（分钟），已恢复原值")
	}
	if visits, ok := parseNonNegativeInt(form.BookmarkShareMaxVisits); ok {
		next.ShareMaxVisits = visits
	} else {
		form.BookmarkShareMaxVisits = strconv.Itoa(cur.EffectiveShareMaxVisits())
		a.notifySettingsWarn("默认次数上限需为不小于 0 的整数（0 表示不限），已恢复原值")
	}
	if port, ok := parseSharePort(form.BookmarkSharePort); ok {
		next.SharePort = port
	} else {
		form.BookmarkSharePort = strconv.Itoa(cur.SharePort)
		a.notifySettingsWarn("分享服务端口需为 0（自动）或 1024–65535 的整数，已恢复原值")
	}
	if next != cur {
		a.store.SetBookmarkSettings(next)
		a.persist()
		changed = true
	}
	// 归一化草稿：把「0 / 空」等形式统一成存储里的有效值。
	form.BookmarkShareTTL = strconv.Itoa(next.EffectiveShareTTL())
	form.BookmarkShareMaxVisits = strconv.Itoa(next.EffectiveShareMaxVisits())
	form.BookmarkSharePort = strconv.Itoa(next.SharePort)
	if changed {
		a.notifySettingsSuccess("已保存书签与分享设置")
	}
	a.invalidate()
}

// parsePositiveInt 解析一个大于 0 的整数（忽略首尾空白）。
//
// 参数：
//   - raw：输入文本。
//
// 返回：解析结果与是否合法。
func parsePositiveInt(raw string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// parseNonNegativeInt 解析一个不小于 0 的整数（空串按 0 处理）。
//
// 参数：
//   - raw：输入文本。
//
// 返回：解析结果与是否合法。
func parseNonNegativeInt(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, true
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

// parseSharePort 解析分享服务端口：0 表示自动，其余必须落在 1024–65535。
//
// 参数：
//   - raw：输入文本；空串按 0 处理。
//
// 返回：端口与是否合法。
func parseSharePort(raw string) (int, bool) {
	n, ok := parseNonNegativeInt(raw)
	if !ok {
		return 0, false
	}
	if n == 0 {
		return 0, true
	}
	if n < 1024 || n > 65535 {
		return 0, false
	}
	return n, true
}
