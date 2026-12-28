// 文件：internal/domain/project.go
// 功能：项目与项目引用的领域模型（纯数据结构，零 IO、零 UI、零文件系统）。
// 作者：Portal
// 日期：2026-11-10

package domain

import "time"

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
	// TaskGroups 是项目任务分组注册表，可包含尚未分配任务的空分组；不含保留名「未分组」。
	TaskGroups []string `json:"taskGroups,omitempty"`
	// ServerGroups 是项目服务器引用的分组注册表（仅项目内生效），可包含空分组。
	ServerGroups []string `json:"serverGroups,omitempty"`
	// AccountGroups 是项目账号引用的分组注册表（仅项目内生效，不影响全局 Account.Group），可包含空分组。
	AccountGroups []string `json:"accountGroups,omitempty"`
	// DocExcludeDirs 是项目文档扫描的额外排除目录规则：不含 / 为任意层级目录名，含 / 为相对根目录路径。
	DocExcludeDirs []string `json:"docExcludeDirs,omitempty"`
}

// ProjectServer 是项目对某台服务器的引用。
type ProjectServer struct {
	// ServerID 指向全局库里的服务器。
	ServerID string `json:"serverId"`
	// Dir 是本项目在这台服务器上的远端目录，覆盖 Server.Dir；可空。
	// 它既是远端命令的工作目录，也是部署上传的目标目录。
	Dir string `json:"dir,omitempty"`
	// Group 是服务器引用在本项目内的分组名，仅本项目内生效，与全局服务器库无关；空表示未分组。
	Group string `json:"group,omitempty"`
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

// ProjectAccount 是项目对全局账号库里一个账号的引用。
type ProjectAccount struct {
	// AccountID 指向全局账号库里的账号。
	AccountID string `json:"accountId"`
	// Dir 是服务代码的相对目录（monorepo 子目录，相对项目根）；空表示项目根。
	Dir string `json:"dir,omitempty"`
	// Group 是账号引用在本项目内的分组名，仅本项目内生效，与全局账号库的 Account.Group 无关；空表示未分组。
	Group string `json:"group,omitempty"`
}
