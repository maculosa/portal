// 文件：internal/domain/deploy.go
// 功能：部署记录的领域模型（纯数据结构，零 IO、零 UI、零文件系统）。
//       持久化与裁剪在 internal/storage/deployhistory.go。
// 作者：Portal
// 日期：2026-11-10

package domain

import "time"

// 部署记录的结束状态；存稳定代码，界面负责中文显示。
const (
	DeployStatusSucceeded = "succeeded" // 全部阶段成功
	DeployStatusFailed    = "failed"    // 某个阶段失败或无法启动
	DeployStatusStopped   = "stopped"   // 被用户主动停止
)

// DeployConfig 是一次部署使用的参数快照，供「重试本次部署」原样复现。
type DeployConfig struct {
	// Dir 是远端部署目录。
	Dir string `json:"dir,omitempty"`
	// Source 是上传内容在项目内的相对目录；空串表示项目根。
	Source string `json:"source,omitempty"`
	// Build 是本地构建命令；空串表示跳过。
	Build string `json:"build,omitempty"`
	// Post 是远端发布后命令；空串表示跳过。
	Post string `json:"post,omitempty"`
	// Excludes 是上传排除规则。
	Excludes []string `json:"excludes,omitempty"`
	// Delete 表示上传时删除远端多余文件。
	Delete bool `json:"delete,omitempty"`
	// Health 是部署后的健康检查命令；空表示未配置。
	Health string `json:"health,omitempty"`
	// AutoRollback 表示健康检查失败时是否自动回滚。
	AutoRollback bool `json:"autoRollback,omitempty"`
	// KeepReleases 是远端保留的版本目录数；0 表示不清理。
	KeepReleases int `json:"keepReleases,omitempty"`
}

// DeployStageRecord 是一次部署里某个阶段的耗时与退出码。
type DeployStageRecord struct {
	// Step 是阶段标识：build / prepare / sync / switch / post / health / prune / rollback。
	Step string `json:"step"`
	// DurationMS 是该阶段的耗时（毫秒）。
	DurationMS int64 `json:"durationMs"`
	// Code 是该阶段的退出码；成功为 0。
	Code int `json:"code,omitempty"`
}

// DeployRecord 是一次部署的完整记录，供重启后在服务器页回溯。
type DeployRecord struct {
	// ID 是记录的稳定标识（storage.NewID 生成）。
	ID string `json:"id"`
	// ProjectID 是所属项目 ID。
	ProjectID string `json:"projectId"`
	// ServerID 是部署目标服务器 ID。
	ServerID string `json:"serverId"`
	// ServerName 是部署时的服务器名快照，改名后历史仍可读。
	ServerName string `json:"serverName"`
	// StartedAt 是开始时刻。
	StartedAt time.Time `json:"startedAt"`
	// EndedAt 是结束时刻。
	EndedAt time.Time `json:"endedAt,omitzero"`
	// Status 是结束状态，取 DeployStatus* 常量。
	Status string `json:"status"`
	// Stage 是失败阶段标识；成功或停止时为空。
	Stage string `json:"stage,omitempty"`
	// Code 是失败阶段的退出码。
	Code int `json:"code,omitempty"`
	// Message 是非退出码的失败原因（启动失败、本地内容缺失等）。
	Message string `json:"message,omitempty"`
	// Stages 是各已执行阶段的耗时，按执行先后排列。
	Stages []DeployStageRecord `json:"stages,omitempty"`
	// Release 是本次发布的版本号（远端 releases 下的目录名）；回滚记录为空。
	Release string `json:"release,omitempty"`
	// Commit 是部署时本地 HEAD 的短哈希；不是 git 仓库时为空。
	Commit string `json:"commit,omitempty"`
	// CommitSubject 是 HEAD 提交的标题，供历史里直接看出发布了什么。
	CommitSubject string `json:"commitSubject,omitempty"`
	// Batch 是批量部署的批次号（开始时刻的时间戳）；单独部署为空。
	Batch string `json:"batch,omitempty"`
	// BatchIndex 是本条记录在批次里的台号（1 起始）；不在批次里为 0。
	BatchIndex int `json:"batchIndex,omitempty"`
	// BatchTotal 是批次的目标服务器数；不在批次里为 0。
	BatchTotal int `json:"batchTotal,omitempty"`
	// Config 是本次部署使用的参数快照。
	Config DeployConfig `json:"config"`
	// Lines 是保留的部署输出（只保留末尾 storage.DeployHistoryLineLimit 行）。
	Lines []string `json:"lines,omitempty"`
	// Dropped 是输出超过上限、未能保留的更早行数。
	Dropped int `json:"dropped,omitempty"`
}
