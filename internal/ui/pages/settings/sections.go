// 文件：internal/ui/pages/settings/sections.go
// 功能：设置窗口的分类表：左侧列表项与右侧小节的内容构建函数。
//       新增设置项 = 这里加一项（或加一个小节）+ 对应的 Body 函数。
// 作者：Portal
// 日期：2026-11-15

package settings

import (
	"github.com/egoist/mygo/ui"

	"cc.banmao.portal/portal/internal/platform/keychain"
	vaultpage "cc.banmao.portal/portal/internal/ui/pages/vault"
	"cc.banmao.portal/portal/internal/ui/settingsstate"
)

// Sections 返回设置分类表：顺序即左侧列表顺序。
//
// 参数：
//   - h：宿主能力。
//
// 返回：全部分类（个人偏好 / 通用设置 / 资产归属 / 密码库 / 备份与导出 / 快捷键 / 关于）。
func Sections(h Host) []Section {
	return sections(h, h.SettingsStatus())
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
			ID: settingsstate.SectionPrefs, Label: "个人偏好", Icon: prefsIcon,
			Hint: "本机使用习惯：打开项目目录时用哪个外部应用，以及任务结束是否发系统通知。",
			Subs: []Sub{
				{
					Title: "默认应用",
					Hint:  "「在终端中打开」与「在编辑器中打开」使用的应用；候选来自本机自动识别，默认按优先级自动选择。",
					Body:  func(c *ui.Context) { appSettingBody(c, h, st) },
				},
				{
					Title: "任务通知",
					Hint: "任务运行结束时发系统通知，内容含任务名、耗时与退出码；" +
						"正看着该任务的输出且窗口在前台时不打扰。",
					Body: func(c *ui.Context) { notifySettingBody(c, h, st) },
				},
				{
					Title: "打开链接",
					Hint: "「打开域名」与服务器「打开面板」默认在 Portal 自己的网页窗口里打开；" +
						"应用内网页由系统 WebView 渲染，Windows 需要 WebView2 运行时（Windows 10/11 通常已自带）。" +
						"「打开并登录」只填入账号与密码，不点击登录、不提交表单；" +
						"页面域名与目标域名不一致时不会填充。",
					Body: func(c *ui.Context) { linkSettingBody(c, h, st) },
				},
			},
		},
		{
			ID: settingsstate.SectionGeneral, Label: "通用设置", Icon: slidersIcon,
			Hint: "界面外观等通用选项；改动立即生效，不需要重启。",
			Subs: []Sub{
				{
					Title: "基础设置",
					Hint:  "主题决定 Portal 的配色；「跟随系统」会随系统的浅色 / 深色外观切换。",
					Body:  func(c *ui.Context) { themeSettingBody(c, h, st) },
				},
				{
					Title: "窗口背景",
					Hint: "可选内置预设，或自定义纯色、渐变与本地图片。背景图片只保存在本机，" +
						"不随坚果云备份同步；调低「内容区不透明度」会让背景透到正文下面，可能影响可读性。",
					Body: func(c *ui.Context) { backgroundSettingBody(c, h, st) },
				},
			},
		},
		{
			ID: settingsstate.SectionOwners, Label: "资产归属", Icon: ownersIcon,
			Hint: "项目「所属」与服务器「所属公司」共用的清单；只在这里维护，两处只能从中选择。",
			Subs: []Sub{{Body: func(c *ui.Context) { ownerSettingBody(c, h, st) }}},
		},
		{
			ID: settingsstate.SectionVault, Label: "密码库", Icon: lockIcon,
			Hint: "密码只在本机以密文保存；解锁状态决定能否读取。",
			Subs: []Sub{
				{Title: "状态", Body: func(c *ui.Context) { vaultpage.StatusBody(c, vh) }},
				{Title: "主密码", Body: func(c *ui.Context) { vaultpage.MasterBody(c, vh) }},
				{Title: "闲置自动锁定", Body: func(c *ui.Context) { vaultpage.AutoLockBody(c, vh) }},
				{
					Title: "危险动作", Body: func(c *ui.Context) { vaultpage.DangerBody(c, vh) },
					Action: func(c *ui.Context) { vaultpage.DangerAction(c, vh) },
				},
			},
		},
		{
			ID: settingsstate.SectionBackup, Label: "备份与导出", Icon: backupIcon,
			Hint: "把数据带出去：导出为本地 JSON 文件，或整库备份到坚果云。",
			Subs: []Sub{
				{
					Title: "导出到本地文件",
					Hint: "保存位置在系统「另存为」对话框中选。密码只在" + keychain.StoreName() + "里，默认不导出；" +
						"勾选「包含密码」会以明文写入文件，导出前会再确认。",
					Body: func(c *ui.Context) { exportSettingBody(c, h, st) },
				},
				{
					Title: "坚果云备份（WebDAV）",
					Hint: "账号填坚果云注册邮箱；密码填在坚果云" +
						"「账户信息 → 安全选项 → 第三方应用管理」里生成的应用密码（不是登录密码）。" +
						"备份由元数据与加密密码库两个文件组成，云端无法读取密码。",
					Body:   func(c *ui.Context) { nutstoreSettingBody(c, h, st) },
					Action: func(c *ui.Context) { nutstorePasswordAction(c, h, st) },
				},
			},
		},
		{
			ID: settingsstate.SectionKeys, Label: "快捷键", Icon: keyboardIcon,
			Hint:   "改动即时生效，各处的键位提示会自动跟随；Esc 是「取消」语义，不参与自定义。",
			Action: func(c *ui.Context) { shortcutHead(c, h, st) },
			Subs:   shortcutSubs(h, st),
		},
		{
			ID: settingsstate.SectionAbout, Label: "关于 Portal", Icon: aboutIcon,
			Hint: "版本、数据位置、密码库位置与本机统计。",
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
