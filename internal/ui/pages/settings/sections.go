// 文件：internal/ui/pages/settings/sections.go
// 功能：设置窗口的分类表：左侧列表项与右侧小节的内容构建函数。
//       新增设置项 = 这里加一项（或加一个小节）+ 对应的 Body 函数。
// 作者：Portal
// 日期：2026-11-15

package settings

import (
	"github.com/egoist/mygo/ui"

	vaultpage "cc.banmao.portal/portal/internal/ui/pages/vault"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
)

// resolveSection 返回有效的分类 ID：未选过或已不存在的分类落到第一个分类。
// 要在取状态快照之前确定分类，快照只组装该分类用到的数据。
//
// 参数：
//   - id：会话里记住的分类。
//
// 返回：可显示的分类 ID。
func resolveSection(id string) string {
	switch id {
	case settingsstate.SectionPrefs, settingsstate.SectionAppearance, settingsstate.SectionOwners,
		settingsstate.SectionLLM, settingsstate.SectionBookmark,
		settingsstate.SectionVault, settingsstate.SectionBackup, settingsstate.SectionKeys,
		settingsstate.SectionAbout:
		return id
	}
	return settingsstate.SectionPrefs
}

// sections 用已取好的状态快照构建分类表，避免同一帧重复组装状态。
//
// 参数：
//   - h：宿主能力；
//   - st：本帧的只读状态快照。
//
// 返回：全部分类。
func sections(h Host, st Status) []Section {
	vh := h.VaultHost()
	return []Section{
		{
			ID: settingsstate.SectionPrefs, Group: navGroupPrefs, Label: "通用", Icon: prefsIcon,
			Hint: "Portal 的行为：打开项目用的外部应用、任务通知与链接的打开方式。",
			Subs: []Sub{
				{
					Title: "默认应用",
					Hint:  "选择即设为默认；可管理自动识别与自定义应用，移除不会卸载软件。",
					Body:  func(c *ui.Context) { appSettingBody(c, h, st) },
				},
				{
					Title: "任务通知",
					Hint:  "通知含任务名、耗时与退出码；正看着该任务的输出时不打扰。",
					Body:  func(c *ui.Context) { notifySettingBody(c, h, st) },
				},
				{
					Title: "打开链接",
					Hint:  "分别设置「打开域名」与「打开面板」的打开方式；关闭后使用系统浏览器。「登录」仍需应用内窗口（Windows 需 WebView2）。",
					Body:  func(c *ui.Context) { linkSettingBody(c, h, st) },
				},
			},
		},
		{
			ID: settingsstate.SectionAppearance, Group: navGroupPrefs, Label: "外观", Icon: slidersIcon,
			Hint:         "主题、主色调、窗口背景与 Markdown 预览；改动立即生效，无需重启。",
			ContentMax:   appearanceCardMax,
			HeaderAction: func(c *ui.Context) { resetAppearanceAction(c, h, st) },
			Subs: []Sub{
				{
					Title: "主题",
					Hint:  "「跟随系统」会随系统外观自动切换。",
					Card:  true,
					Body:  func(c *ui.Context) { themeSettingBody(c, h, st) },
				},
				{
					Title: "窗口背景",
					Hint:  "选择材质、颜色、插画或本地图片；图片只保存在本机，不随坚果云备份同步。",
					Card:  true,
					Body:  func(c *ui.Context) { backgroundSettingBody(c, h, st) },
				},
				{
					Title: "Markdown 预览",
					Hint:  "笔记页预览与概览备注卡片共用这套样式。",
					Card:  true,
					Action: func(c *ui.Context) {
						if st.MarkdownCustom && cardAction(c, "恢复默认风格", "恢复默认 Markdown 风格", undoIcon, false) {
							h.SettingsResetMarkdown()
						}
					},
					Body: func(c *ui.Context) { markdownSettingBody(c, h, st) },
				},
			},
		},
		{
			ID: settingsstate.SectionKeys, Group: navGroupPrefs, Label: "快捷键", Icon: keyboardIcon,
			Hint:   "改动即时生效，各处的键位提示会自动跟随；Esc 是「取消」语义，不参与自定义。",
			Action: func(c *ui.Context) { shortcutFooter(c, h, st) },
			Subs:   shortcutSubs(h, st),
		},
		{
			ID: settingsstate.SectionLLM, Group: navGroupPrefs, Label: "模型", Icon: bookmarkIcon,
			Hint: "每日书签推荐与书签自动分类的大模型配置：启用后每天调用一次生成推荐，新建或编辑书签时用于生成分类建议；失败或未配置时自动改用本地规则并标注。",
			Subs: []Sub{{
				Title: "大模型（OpenAI 兼容接口）",
				Body:  func(c *ui.Context) { llmSettingBody(c, h, st) },
			}},
		},
		{
			ID: settingsstate.SectionBookmark, Group: navGroupPrefs, Label: "书签与分享", Icon: shareIcon,
			Hint: "新建限时分享的默认有效期与次数上限，以及本地分享服务的端口；改动立即生效。",
			Subs: []Sub{{
				Title: "限时分享默认值",
				Body:  func(c *ui.Context) { bookmarkSettingBody(c, h, st) },
			}},
		},
		{
			ID: settingsstate.SectionOwners, Group: navGroupData, Label: "资产归属", Icon: ownersIcon,
			Hint: "项目「所属」与服务器「所属公司」共用的清单；只在这里维护，两处只能从中选择。",
			Subs: []Sub{{Body: func(c *ui.Context) { ownerSettingBody(c, h, st) }}},
		},
		{
			ID: settingsstate.SectionVault, Group: navGroupData, Label: "密码库", Icon: lockIcon,
			Hint: "密码只在本机以密文保存；解锁状态决定能否读取。",
			Subs: []Sub{
				{Title: "状态", Body: func(c *ui.Context) { vaultpage.StatusBody(c, vh) }},
				{Title: "主密码", Body: func(c *ui.Context) { vaultpage.MasterBody(c, vh) }},
				{Title: "闲置自动锁定", Body: func(c *ui.Context) { vaultpage.AutoLockBody(c, vh) }},
				{
					Title: "自动填充",
					Hint:  "「打开并登录」只填入账号与密码，不点击登录、不提交表单；页面域名与目标域名不一致时不填。",
					Body:  func(c *ui.Context) { autoFillSettingBody(c, h, st) },
				},
				{
					Title: "危险动作", Body: func(c *ui.Context) { vaultpage.DangerBody(c, vh) },
					Action: func(c *ui.Context) { vaultpage.DangerAction(c, vh) },
				},
			},
		},
		{
			ID: settingsstate.SectionBackup, Group: navGroupData, Label: "备份与导出", Icon: backupIcon,
			Hint: "本地 JSON 导出用于查阅或迁移到其它工具，不能导回；要恢复数据请用坚果云备份。",
			Subs: []Sub{
				{
					Title: "导出到本地文件",
					Hint:  "密码默认不导出；勾选「包含密码」会以明文写入文件，导出前会再确认。",
					Body:  func(c *ui.Context) { exportSettingBody(c, h, st) },
				},
				{
					Title:  "坚果云备份（WebDAV）",
					Hint:   "应用密码在坚果云「账户信息 → 安全选项 → 第三方应用管理」里生成，不是登录密码。",
					Body:   func(c *ui.Context) { nutstoreSettingBody(c, h, st) },
					Action: func(c *ui.Context) { nutstorePasswordAction(c, h, st) },
				},
			},
		},
		{
			ID: settingsstate.SectionAbout, Label: "关于 Portal", Icon: aboutIcon,
			Hint: "版本、数据位置与本机统计。",
			Subs: []Sub{{Body: func(c *ui.Context) { aboutSettingBody(c, h, st) }}},
		},
	}
}

// SectionOf 返回指定分类；不存在（或还没选过）时返回 nil。
//
// 参数：
//   - sections：分类表；
//   - id：分类标识。
//
// 返回：匹配的分类指针；找不到为 nil。
func SectionOf(sections []Section, id string) *Section {
	for i := range sections {
		if sections[i].ID == id {
			return &sections[i]
		}
	}
	return nil
}
