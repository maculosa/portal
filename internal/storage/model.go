// Package store 定义 Portal 自身数据的模型（项目清单、备注、设置），
// 并负责其序列化到 portal.json 与从其中恢复。
//
// 所有方法都必须从主线程调用（与视图同一线程），因此内部不加锁。
package storage

import "time"

// 数据结构版本号，写入 portal.json 的 version 字段，供后续演进判断。
// v2 起账号提升为全局账号库，项目只保留引用。
const Version = 2

// Project 表示一个被 Portal 管理的本地项目。
type Project struct {
	// ID 是项目的稳定标识：首次添加时生成随机十六进制串，之后不随路径或名称变化。
	ID string `json:"id"`
	// Name 是显示名称，默认取目录名，可由用户编辑。
	Name string `json:"name"`
	// Path 是项目在本地的绝对路径（写入前已做 filepath.Clean 归一化）。
	Path string `json:"path"`
	// Description 是一句话描述，可为空。
	Description string `json:"description"`
	// Owner 是项目的归属（数字资产所属方），取值来自设置页维护的归属清单（Settings.Owners）；
	// 空表示未指定。
	Owner string `json:"owner,omitempty"`
	// Tags 是附在项目上的标签集合（可被搜索命中；侧栏分组按 Owner 归属进行），可为空切片。
	Tags []string `json:"tags"`
	// Notes 是 Markdown 格式的备注文本。
	Notes string `json:"notes"`
	// CreatedAt 是项目首次添加的时间。
	CreatedAt time.Time `json:"createdAt"`
	// UpdatedAt 是项目最近一次被修改的时间（备注、字段编辑等）。
	UpdatedAt time.Time `json:"updatedAt"`
	// LastOpenedAt 是最近一次在 Portal 中被选中的时间；零值表示从未打开，序列化时省略。
	LastOpenedAt time.Time `json:"lastOpenedAt,omitzero"`
	// PinnedAt 是最近一次置顶的时间，零值表示未置顶；项目侧栏把置顶的排在整个列表最前。
	PinnedAt time.Time `json:"pinnedAt,omitzero"`
	// Tasks 是这个项目下可执行的任务，按用户维护的顺序保存。
	Tasks []Task `json:"tasks,omitempty"`
	// Servers 是这个项目引用的服务器（含项目专属的远端目录），可为空切片。
	Servers []ProjectServer `json:"servers,omitempty"`
	// Accounts 是这个项目引用的全局账号库条目（引用上带项目级子目录），
	// 按用户维护的顺序保存。
	Accounts []ProjectAccount `json:"accounts,omitempty"`
}

// Server 是一台可执行远端命令的服务器；凭据不在这里，全部交给系统 ssh。
type Server struct {
	// ID 是稳定标识（NewID 生成），项目引用与界面路由都用它。
	ID string `json:"id"`
	// Name 是显示名，如「生产 web 1」。
	Name string `json:"name"`
	// Host 是 ssh 目标：~/.ssh/config 别名，或 user@host 形式。
	Host string `json:"host"`
	// Port 是 ssh 端口；0 表示由 ssh 决定（含配置文件里的 Port）。
	Port int `json:"port,omitempty"`
	// User 是登录用户；空表示由 Host 或 ssh 配置决定。
	User string `json:"user,omitempty"`
	// Dir 是默认远端工作目录，可为空。
	Dir string `json:"dir,omitempty"`
	// Notes 是备注文本（Markdown），可为空。
	Notes string `json:"notes,omitempty"`
	// Panels 是这台服务器上登记的管理面板（宝塔 / 1Panel 等），可为空切片。
	// 面板的密码存在系统钥匙串里，不落盘。
	Panels []Panel `json:"panels,omitempty"`

	// 以下为资产信息（可空）：记录这台机器是谁的、在哪、什么规格。

	// Vendor 是云厂商或机房，如「阿里云」「腾讯云」「自建机房」，可为空。
	Vendor string `json:"vendor,omitempty"`
	// Region 是机房所在地区，如「华东1（杭州）」「香港」，可为空。
	Region string `json:"region,omitempty"`
	// Company 是这台服务器所属的公司 / 业务方，如「宸阳」，可为空。
	Company string `json:"company,omitempty"`
	// Tags 是资产标签集合，可为空切片。
	Tags []string `json:"tags,omitempty"`
	// Spec 是配置规格（CPU / 内存 / 磁盘 / 带宽 / 系统 / 到期时间），可为空。
	Spec ServerSpec `json:"spec,omitzero"`
	// Status 是人工维护的运行状态，存稳定代码（见 ServerStatus* 常量）；
	// 空（含旧数据与未知代码）一律按 ServerStatusRunning 处理。
	Status string `json:"status,omitempty"`
	// PinnedAt 是最近一次置顶的时间，零值表示未置顶；服务器侧栏把置顶的排在最前。
	PinnedAt time.Time `json:"pinnedAt,omitzero"`
}

// 服务器状态：存进 JSON 的稳定值，界面负责中文显示与颜色。
const (
	ServerStatusRunning     = "running"     // 运行中
	ServerStatusMaintenance = "maintenance" // 维护中
	ServerStatusStopped     = "stopped"     // 已停止
	ServerStatusRetired     = "retired"     // 已下线
)

// ServerSpec 是一台服务器的配置规格；字段是宽松文本（不做单位校验），全部可空。
type ServerSpec struct {
	// CPU 是 CPU 核数，如「2」。
	CPU string `json:"cpu,omitempty"`
	// Memory 是内存大小（GB），如「4」。
	Memory string `json:"memory,omitempty"`
	// Disk 是磁盘大小（GB），如「80」。
	Disk string `json:"disk,omitempty"`
	// Bandwidth 是带宽（Mbps），如「5」。
	Bandwidth string `json:"bandwidth,omitempty"`
	// OS 是操作系统，如「CentOS 7.9」。
	OS string `json:"os,omitempty"`
	// Expiry 是到期时间（YYYY-MM-DD 文本），如「2026-12-31」。
	Expiry string `json:"expiry,omitempty"`
}

// Panel 是服务器上一个管理面板的登记信息；密码放在系统钥匙串里，不落盘。
type Panel struct {
	// ID 是稳定标识（NewID 生成），钥匙串以它定位密码。
	ID string `json:"id"`
	// Kind 是面板类型，存稳定代码（见 PanelKind* 常量）。
	Kind string `json:"kind"`
	// Label 是显示名；空时界面按 Kind 取默认名。
	Label string `json:"label,omitempty"`
	// URL 是面板地址（含端口与安全入口），可为空。
	URL string `json:"url,omitempty"`
	// Account 是面板登录账号，可为空。
	Account string `json:"account,omitempty"`
}

// 面板类型：存进 JSON 的稳定值，界面负责中文显示。
const (
	PanelKindBT     = "bt"     // 宝塔面板
	PanelKind1Panel = "1panel" // 1Panel
	PanelKindOther  = "other"  // 其他面板
)

// ProjectServer 是项目对某台服务器的引用。
type ProjectServer struct {
	// ServerID 指向全局库里的服务器。
	ServerID string `json:"serverId"`
	// Dir 是本项目在这台服务器上的远端目录，覆盖 Server.Dir；可空。
	// 它既是远端命令的工作目录，也是部署上传的目标目录。
	Dir string `json:"dir,omitempty"`
	// 以下为部署参数（Phase 5b）：四个阶段各自可空，留空即跳过该阶段。

	// Build 是本地构建命令（在项目根执行），空表示跳过构建。
	Build string `json:"build,omitempty"`
	// Source 是上传内容的本地相对目录（相对项目根），空表示项目根。
	Source string `json:"source,omitempty"`
	// Excludes 是上传时的排除规则，每项一条（rsync --exclude），空表示不排除。
	Excludes []string `json:"excludes,omitempty"`
	// DeleteExtraneous 为真时上传会删除远端目录里多余的文件（rsync --delete），
	// 默认关闭：它可能删掉远端生成的日志或用户上传目录。
	DeleteExtraneous bool `json:"deleteExtraneous,omitempty"`
	// Post 是远端发布后命令（在远端目录内执行），空表示跳过发布。
	Post string `json:"post,omitempty"`
	// Health 是部署后的健康检查命令（在 current 目录内执行），空表示跳过检查。
	// 命令非 0 退出即视为部署失败，需要自行处理超时（如 curl --max-time 5）。
	Health string `json:"health,omitempty"`
	// AutoRollback 为真时，健康检查失败会自动把 current 切回上一个发布版本。
	AutoRollback bool `json:"autoRollback,omitempty"`
	// KeepReleases 是远端 releases 下保留的版本目录数（含当前版本）；
	// 0 表示不清理。当前版本与它的上一个版本始终保留，保证回滚可用。
	KeepReleases int `json:"keepReleases,omitempty"`
}

// Account 是全局账号库里的一个账号：服务名、域名、凭据列表与关联服务器。
// 账号可被多个项目引用（见 ProjectAccount），也可以不属于任何项目；
// 密码存在系统钥匙串里（引用名见 Credential.SecretRef），不落盘。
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
	// PinnedAt 是最近一次置顶的时间，零值表示未置顶；账号管理列表把置顶的排在前面。
	PinnedAt time.Time `json:"pinnedAt,omitzero"`
}

// ProjectAccount 是项目对全局账号库里一个账号的引用。
type ProjectAccount struct {
	// AccountID 指向全局账号库里的账号。
	AccountID string `json:"accountId"`
	// Dir 是服务代码的相对目录（monorepo 子目录，相对项目根）；空表示项目根。
	Dir string `json:"dir,omitempty"`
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

// Task 是一个可执行的任务定义：一条命令加上它在哪跑。
type Task struct {
	// ID 是任务的稳定标识（NewID 生成）。
	ID string `json:"id"`
	// Name 是显示名，如「启动开发服务」。
	Name string `json:"name"`
	// Command 是命令行，经 shell 执行（sh -lc），可用管道、&& 与内联环境变量。
	Command string `json:"command"`
	// Dir 是相对项目根的工作目录，空表示项目根。
	Dir string `json:"dir,omitempty"`
	// Group 是任务在列表中的分组名（自由文本）；空表示未分组，列表里排在最末。
	// 列表按分组名升序分段展示，组内保持 p.Tasks 中的保存顺序。
	Group string `json:"group,omitempty"`
	// Env 是追加在系统环境之后的环境变量，每项形如 KEY=VALUE。
	Env []string `json:"env,omitempty"`
	// ScheduleMode 是定时运行方式：空表示不定时，可选 "interval" 与 "daily"。
	ScheduleMode string `json:"scheduleMode,omitempty"`
	// ScheduleEvery 是 interval 模式的间隔分钟数（1–10080）。
	ScheduleEvery int `json:"scheduleEvery,omitempty"`
	// ScheduleDailyAt 是 daily 模式的运行时刻，形如 "09:30"。
	ScheduleDailyAt string `json:"scheduleDailyAt,omitempty"`
	// RetryCount 是非零退出后自动重试的次数（0 表示不重试）。
	RetryCount int `json:"retryCount,omitempty"`
	// RetryDelay 是每次重试前的等待秒数（0 表示立即重试）。
	RetryDelay int `json:"retryDelay,omitempty"`
}

// 任务定时运行方式（Task.ScheduleMode 的取值）。
const (
	// ScheduleInterval 表示按固定间隔运行，间隔见 Task.ScheduleEvery。
	ScheduleInterval = "interval"
	// ScheduleDaily 表示每天固定时刻运行，时刻见 Task.ScheduleDailyAt。
	ScheduleDaily = "daily"
)

// Settings 是应用级设置。
type Settings struct {
	// Terminal 是「在终端中打开」使用的终端应用 ID（见 core 终端候选表，
	// 如 wezterm / iterm2 / terminal）；空表示自动（探测结果第一项）。
	Terminal string `json:"terminal,omitempty"`
	// Owners 是归属清单：项目的「所属」与服务器的「所属公司」共用；空切片表示清单为空。
	Owners []string `json:"owners,omitempty"`
	// Editor 是「用编辑器打开」使用的编辑器应用 ID（如 vscode / cursor / zed）；
	// 空表示自动。旧值 code / cursor 与候选 ID 一致，继续生效。
	Editor string `json:"editor"`
	// Theme 是界面外观：light / dark；空表示跟随系统（默认）。
	Theme string `json:"theme,omitempty"`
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
}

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
}

// newDocument 返回带默认值的空文档。
func newDocument() Document {
	return Document{
		Version:  Version,
		Settings: Settings{Editor: "code"},
		Projects: []Project{},
		Servers:  []Server{},
		Accounts: []Account{},
	}
}
