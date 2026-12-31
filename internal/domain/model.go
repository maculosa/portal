// 文件：internal/domain/model.go
// 功能：Portal 数据文档的根模型与应用级设置（纯数据结构，零 IO、零 UI、零文件系统）。
// 作者：Portal
// 日期：2026-11-10

package domain

import "time"

// Version 是数据结构版本号，写入 portal.json 的 version 字段，供后续演进判断。
// v2 起账号提升为全局账号库，项目只保留引用；v3 起新增个人工作台（可空字段）。
const Version = 3

// Document 是 portal.json 的根结构。
type Document struct {
	// Version 是数据结构版本。
	Version int `json:"version"`
	// Settings 是应用级设置。
	Settings Settings `json:"settings"`
	// Projects 是被管理的项目清单，保持用户添加的先后顺序。
	Projects []Project `json:"projects"`
	// Servers 是全局服务器库，保持用户添加的先后顺序。
	Servers []Server `json:"servers,omitempty"`
	// Accounts 是全局账号库，保持用户添加的先后顺序。
	Accounts []Account `json:"accounts,omitempty"`
	// Workbench 是个人工作台的数据（收件箱 / 待办 / 笔记 / 回顾日志）。
	// 全部字段可空：旧文件没有这个对象时按零值处理（空工作台），无需迁移搬运。
	Workbench Workbench `json:"workbench,omitzero"`
	// Bookmarks 是书签管理的数据（分类、书签、限时分享、每日推荐缓存）。
	// 全部字段可空：旧文件没有这个对象时按零值处理，无需迁移搬运。
	Bookmarks BookmarkData `json:"bookmarks,omitzero"`
}

type ExternalApp struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Path     string   `json:"path"`
	OpenArgs []string `json:"openArgs"`
	SSHArgs  []string `json:"sshArgs,omitempty"`
	// Launcher is an optional dock-managed launch profile; empty means direct argv templates.
	Launcher string `json:"launcher,omitempty"`
}

// Settings 是应用级设置。
type Settings struct {
	CustomTerminals []ExternalApp `json:"customTerminals,omitempty"`
	CustomEditors   []ExternalApp `json:"customEditors,omitempty"`
	HiddenTerminals []string      `json:"hiddenTerminals,omitempty"`
	HiddenEditors   []string      `json:"hiddenEditors,omitempty"`
	// Terminal 是「在终端中打开」使用的终端应用 ID（见 core 终端候选表，
	// 如 wezterm / iterm2 / terminal）；空表示自动（探测结果第一项）。
	Terminal string `json:"terminal,omitempty"`
	// Owners 是归属清单：项目的「所属」与服务器的「所属公司」共用；空切片表示清单为空。
	Owners []string `json:"owners,omitempty"`
	// Editor 是「用编辑器打开」使用的编辑器应用 ID（如 vscode / cursor / zed）；
	// 空表示自动。旧值 code / cursor 与候选 ID 一致，继续生效。
	Editor string `json:"editor"`
	// Theme 是界面外观：light / dark；空表示跟随系统（默认）。
	Theme       string `json:"theme,omitempty"`
	AccentColor string `json:"accentColor,omitempty"`
	// GitBranchWidth 是 Git 页分支面板的宽度（DIP）；0 表示用默认值。
	GitBranchWidth float32 `json:"gitBranchWidth,omitzero"`
	// TaskPaneWidth 是任务页列表的宽度（DIP）；0 表示用默认值。
	TaskPaneWidth float32 `json:"taskPaneWidth,omitzero"`
	// DocPaneWidth 是文档页文件列表的宽度（DIP）；0 表示用默认值。
	DocPaneWidth float32 `json:"docPaneWidth,omitzero"`
	// RemotePaneWidth 是服务器页引用列表的宽度（DIP）；0 表示用默认值。
	RemotePaneWidth float32 `json:"remotePaneWidth,omitzero"`
	// AccountPaneWidth 是账号页列表的宽度（DIP）；0 表示用默认值。
	AccountPaneWidth float32 `json:"accountPaneWidth,omitzero"`
	// SidebarWidth 是主窗口模块侧栏的宽度（DIP）；0 表示用默认值。
	// 侧栏与内容区同处一张卡片，两者之间的分栏线可拖动调整这个宽度。
	SidebarWidth float32 `json:"sidebarWidth,omitzero"`
	// NutstoreAccount 是坚果云备份的账号（注册邮箱）；空表示未配置。
	// 应用密码不在这里，存在 macOS 钥匙串（引用名见 NutstoreSecretRef）。
	NutstoreAccount string `json:"nutstoreAccount,omitempty"`
	// NutstoreAutoBackup 为真时每天自动备份一次到坚果云。
	NutstoreAutoBackup bool `json:"nutstoreAutoBackup,omitempty"`
	// LastBackupAt 是最近一次备份尝试的时间（成功与失败都记）。
	// 供「每天一次」的判断与界面展示，不参与备份文件的内容（见 store/backup.go）。
	LastBackupAt time.Time `json:"lastBackupAt,omitzero"`
	// LastBackupOK 表明最近一次坚果云备份是否成功。
	LastBackupOK bool `json:"lastBackupOK,omitempty"`
	// Shortcuts 是用户自定义的快捷键绑定：动作 ID → 绑定文本
	// （修饰键按 cmd、alt、ctrl、shift 顺序以 "+" 连接，再接主键名，
	// 如 "cmd+shift+c"；见 ui/shell/keymap.go）。只存与默认不同的项，
	// 空表示全部使用默认键位。
	Shortcuts map[string]string `json:"shortcuts,omitempty"`
	// Onboarded 标记用户是否已完成首次使用引导；首次启动时为 false，
	// 引导结束（完成或跳过）后置为 true，后续启动不再显示引导窗口。
	Onboarded bool `json:"onboarded,omitempty"`
	// VaultAutoLockMinutes 是密码库闲置自动锁定的分钟数；0 表示默认 5 分钟。
	VaultAutoLockMinutes int `json:"vaultAutoLockMinutes,omitempty"`
	// VaultKeychainCustody 为真时把主密码交给系统钥匙串保管，启动可自动解锁。
	// 默认关闭；开启后本机无需输入主密码即可解锁，安全性取决于系统登录与钥匙串。
	VaultKeychainCustody bool `json:"vaultKeychainCustody,omitempty"`
	// TaskNotifyOff 为真时关闭「任务结束发系统通知」。
	// 用反向字段是为了让默认值（字段缺失）等于开启，无需迁移旧数据。
	TaskNotifyOff bool `json:"taskNotifyOff,omitempty"`
	// LinksInBrowser 为真时「打开域名」交给系统默认浏览器；
	// 默认（字段缺失）为在 Portal 的应用内网页窗口打开。
	LinksInBrowser bool `json:"linksInBrowser,omitempty"`
	// 显式保存 false，避免旧配置迁移覆盖独立选择。
	PanelLinksInBrowser bool `json:"panelLinksInBrowser"`
	// AutoFillPassword 为真时账号详情里的「登录」按钮会填入账号与密码。
	// 默认关闭；只填不提交，且要求页面域名与账号域名一致。
	AutoFillPassword bool `json:"autoFillPassword,omitempty"`
	// Background 是窗口背景的自定义设置；零值表示内置极光背景（与旧数据兼容）。
	Background Background `json:"background,omitzero"`
	// BackgroundHistory 是最近使用过的背景快照，最新的在最前。
	BackgroundHistory []Background `json:"backgroundHistory,omitempty"`
	// Markdown 是笔记 / 概览备注 Markdown 预览的显示设置；零值表示默认 Graphite 风格。
	Markdown MarkdownStyle `json:"markdown,omitzero"`
	// LLM 是每日推荐使用的大模型配置（OpenAI 兼容接口）；API Key 不入盘，存密码库 llm:apikey。
	LLM LLMSettings `json:"llm,omitzero"`
	// Bookmarks 是书签与限时分享的默认配置。
	Bookmarks BookmarkSettings `json:"bookmarks,omitzero"`
}

// MarkdownStyle 是 Markdown 预览的显示设置：一套内置预设加若干逐项覆盖。
// 所有字段的零值都表示「使用预设 / 默认值」，避免零值与未设置无法区分。
type MarkdownStyle struct {
	// Preset 是内置风格预设 ID（见 design.MarkdownPresets）；空串表示默认 Graphite。
	Preset string `json:"preset,omitempty"`
	// LinkColor 覆盖链接文字色，形如 #RRGGBB；空串表示用预设默认色。
	LinkColor string `json:"linkColor,omitempty"`
	// FontSize 覆盖正文字号（DIP），范围 11~18；0 表示用预设默认值。
	FontSize float32 `json:"fontSize,omitzero"`
	// LineHeight 覆盖正文行高倍数，范围 1.3~2.0；0 表示用预设默认值。
	LineHeight float32 `json:"lineHeight,omitzero"`
	// CodeTheme 是代码块语法高亮配色：dark / light / high-contrast；空串表示跟随预设 / 窗口。
	CodeTheme string `json:"codeTheme,omitempty"`
}

// Background 是窗口背景设置：内置预设、纯色、渐变或本地图片。
// 所有浮点字段的 0 都表示「使用默认值」，避免零值与未设置无法区分。
type Background struct {
	// Mode 为空串时表示内置极光，其余取值对应背景样式。
	Mode string `json:"mode,omitempty"`
	// Preset 是内置背景、渐变或插画的预设 ID。
	Preset string `json:"preset,omitempty"`
	// Color 是纯色背景色或渐变起始色，形如 #RRGGBB。
	Color string `json:"color,omitempty"`
	// Color2 是渐变结束色，形如 #RRGGBB；纯色与图片模式忽略。
	Color2 string `json:"color2,omitempty"`
	// Angle 是渐变角度（0~360，顺时针）；0 表示默认 135。
	Angle float32 `json:"angle,omitzero"`
	// GradientStart / GradientEnd 是渐变两端在方向线上的位置（0~1）；
	// GradientEnd 为 0 表示默认 1，必须大于 GradientStart。
	GradientStart float32 `json:"gradientStart,omitzero"`
	GradientEnd   float32 `json:"gradientEnd,omitzero"`
	// Opacity 是背景不透明度（0~1）；nil 表示默认完全不透明，0 表示全透明。
	Opacity *float32 `json:"opacity,omitempty"`
	// Dim 是图片模式的暗化遮罩强度（0~0.6）；0 表示不暗化。
	Dim float32 `json:"dim,omitzero"`
	// HasImage 表示数据目录里已保存背景图片；图片模式且为假时回退默认背景。
	HasImage bool `json:"hasImage,omitempty"`
	// Image 是背景图片文件名（数据目录内）；空串表示旧版固定文件名 background。
	Image string `json:"image,omitempty"`
	// ImageFit 是图片填充方式：cover（铺满）或 contain（适应）；空表示 cover。
	ImageFit string `json:"imageFit,omitempty"`
	// ContentOpacity 是内容面板不透明度（0~1）；nil 表示沿用主题默认值，0 表示全透明。
	ContentOpacity *float32 `json:"contentOpacity,omitempty"`
}

// Account 是全局账号库里的一个账号：服务名、域名、凭据列表与关联服务器。
// 账号可被多个项目引用（见 ProjectAccount），也可以不属于任何项目；
// 密码存在系统钥匙串里（引用名见 Credential.SecretRefName），不落盘。
type Account struct {
	// ID 是稳定标识（NewID 生成）；旧数据的密码按它引用，迁移时原样保留。
	ID string `json:"id"`
	// Name 是服务名，如「前台」「宝塔」；必填。
	Name string `json:"name"`
	// URL 是域名或地址（可含协议），可为空。
	URL string `json:"url,omitempty"`
	// Credentials 是这个服务下的登录凭据（账号 + 各自的密码），可为空切片。
	Credentials []Credential `json:"credentials,omitempty"`
	// ServerID 指向全局服务器库（Server.ID），可为空（未指定）。
	ServerID string `json:"serverId,omitempty"`
	// Group 是账号在管理侧栏中的分组名；空串表示未分组。首尾空白在写入时清理，
	// 分组随账号聚合，不单独保存空分组。
	Group string `json:"group,omitempty"`
	// PinnedAt 是最近一次置顶的时间，零值表示未置顶；账号管理列表把置顶的排在前面。
	PinnedAt time.Time `json:"pinnedAt,omitzero"`
}

// Credential 是账号下的一条登录凭据：登录账号与一句话备注；密码在系统钥匙串里，不落盘。
type Credential struct {
	// ID 是稳定标识（NewID 生成）；钥匙串引用名与它绑定，一经保存不再变化。
	ID string `json:"id"`
	// Account 是登录账号，可为空。
	Account string `json:"account,omitempty"`
	// Notes 是一句话备注，如「仅后台使用」「只读」；可为空。
	Notes string `json:"notes,omitempty"`
	// SecretRef 是这条密码的钥匙串引用名：只为读取 v1 迁移数据保留
	// （旧数据用 project:<项目ID>:account:<凭据ID>）；新凭据留空，按 account:<凭据ID> 推出。
	SecretRef string `json:"secretRef,omitempty"`
}
