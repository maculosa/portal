// 文件：internal/ui/shell/settingsdraft.go
// 功能：把持久化设置里的「大模型 / 书签与分享」字段同步到设置页的表单草稿。
//       启动构造与从备份恢复后的会话重置都要调用，避免草稿与磁盘数据不一致。
// 作者：Portal
// 日期：2026-12-31

package shell

import "strconv"

// syncSettingsDrafts 从当前存储设置刷新设置页的草稿字段（大模型与书签分享默认值）。
func (a *App) syncSettingsDrafts() {
	if a.formsCtl == nil || a.store == nil {
		return
	}
	llm := a.store.Settings().LLM.Normalize()
	a.formsCtl.LLMEnabled = llm.Enabled
	a.formsCtl.LLMEndpoint = llm.Endpoint
	a.formsCtl.LLMModel = llm.Model
	a.formsCtl.LLMKeyDraft = ""
	bs := a.store.Settings().Bookmarks
	a.formsCtl.BookmarkShareTTL = strconv.Itoa(bs.EffectiveShareTTL())
	a.formsCtl.BookmarkShareMaxVisits = strconv.Itoa(bs.EffectiveShareMaxVisits())
	a.formsCtl.BookmarkSharePort = strconv.Itoa(bs.SharePort)
}
