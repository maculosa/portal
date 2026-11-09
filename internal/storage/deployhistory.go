// 文件：store/deployhistory.go
// 功能：部署历史的模型、裁剪与持久化。历史独立存于 deploy-history.json，
// 不进入 portal.json，避免长期部署输出把主数据文件撑大。
// 作者：Portal
// 日期：2026-11-08

package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// 部署历史的文件名与保留上限。
const (
	deployHistoryFileName   = "deploy-history.json"     // 部署历史数据文件名
	deployHistoryBackupName = "deploy-history.json.bak" // 文件损坏时的备份名
	DeployHistoryVersion    = 1                         // 部署历史数据结构版本
	DeployHistoryLimit      = 20                        // 每个「项目 × 服务器」保留的记录条数
	DeployHistoryLineLimit  = 2000                      // 每条记录保留的输出行数
	DeployHistoryMaxRuns    = 500                       // 全部记录合计保留的条数
)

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
	// ID 是记录的稳定标识（NewID 生成）。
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
	// Lines 是保留的部署输出（只保留末尾 DeployHistoryLineLimit 行）。
	Lines []string `json:"lines,omitempty"`
	// Dropped 是输出超过上限、未能保留的更早行数。
	Dropped int `json:"dropped,omitempty"`
}

// deployHistoryDocument 是 deploy-history.json 的根结构。
type deployHistoryDocument struct {
	// Version 是部署历史数据结构版本。
	Version int `json:"version"`
	// Runs 按开始先后存储（末尾最新），读取时由 DeployRuns 转成最新在前。
	Runs []DeployRecord `json:"runs,omitempty"`
}

// loadDeployHistory 读取 dir 下的 deploy-history.json。
//
// 文件不存在视为没有历史；解析失败时把损坏文件备份为 deploy-history.json.bak，
// 以空历史继续并通过 warning 说明原因。读取失败不阻断主数据加载，
// 同样记入 warning，避免历史问题导致应用无法启动。
func (s *Store) loadDeployHistory(dir string) {
	s.deployHistory = deployHistoryDocument{Version: DeployHistoryVersion}
	path := filepath.Join(dir, deployHistoryFileName)
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return
	case err != nil:
		s.appendWarning(fmt.Sprintf("无法读取部署历史文件 %s：%v", deployHistoryFileName, err))
		return
	}
	if err := json.Unmarshal(data, &s.deployHistory); err != nil {
		backup := filepath.Join(dir, deployHistoryBackupName)
		if renameErr := os.Rename(path, backup); renameErr != nil {
			s.appendWarning(fmt.Sprintf("部署历史文件无法解析（%v），且备份失败：%v", err, renameErr))
		} else {
			s.appendWarning(fmt.Sprintf("部署历史文件无法解析（%v），已备份为 %s", err, backup))
		}
		s.deployHistory = deployHistoryDocument{Version: DeployHistoryVersion}
		return
	}
	if s.deployHistory.Version <= 0 {
		s.deployHistory.Version = DeployHistoryVersion
	}
}

// SaveDeployHistory 把部署历史原子写入 deploy-history.json。
//
// 参数：无。
// 返回：写入失败时返回错误，内存中的历史保持不变，调用方可提示用户。
func (s *Store) SaveDeployHistory() error {
	data, err := json.MarshalIndent(s.deployHistory, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(s.dir, deployHistoryFileName), append(data, '\n'))
}

// AppendDeploy 追加一条部署记录：补齐 ID、按输出行上限裁剪，并按每组与全局上限
// 丢弃最旧的记录。
//
// 参数：
//   - rec：待追加的记录；ID 为空时自动生成。
//
// 返回：实际写入内存的记录（Lines、Dropped 可能已被裁剪）。
// 调用方在合适时机调用 SaveDeployHistory 落盘。
func (s *Store) AppendDeploy(rec DeployRecord) DeployRecord {
	if rec.ID == "" {
		rec.ID = NewID()
	}
	if rec.EndedAt.IsZero() {
		rec.EndedAt = time.Now()
	}
	if extra := len(rec.Lines) - DeployHistoryLineLimit; extra > 0 {
		rec.Dropped += extra
		rec.Lines = slices.Clone(rec.Lines[extra:])
	}
	s.deployHistory.Runs = append(s.deployHistory.Runs, rec)
	s.trimDeploys()
	return rec
}

// trimDeploys 按上限裁剪部署历史：每个「项目 × 服务器」只留最新 DeployHistoryLimit 条，
// 全库再限制为最新 DeployHistoryMaxRuns 条；记录的先后顺序保持不变。
func (s *Store) trimDeploys() {
	seen := make(map[string]int, len(s.deployHistory.Runs))
	kept := make([]DeployRecord, 0, len(s.deployHistory.Runs))
	// 从新到旧扫描，保证每组留下的是最近的记录。
	for i := len(s.deployHistory.Runs) - 1; i >= 0; i-- {
		r := s.deployHistory.Runs[i]
		key := r.ProjectID + "\x00" + r.ServerID
		if seen[key] >= DeployHistoryLimit {
			continue
		}
		seen[key]++
		kept = append(kept, r)
	}
	slices.Reverse(kept)
	if len(kept) > DeployHistoryMaxRuns {
		kept = kept[len(kept)-DeployHistoryMaxRuns:]
	}
	s.deployHistory.Runs = kept
}

// DeployRuns 返回某项目在某台服务器上最近的部署记录，按开始时间倒序（最新在前）。
// 返回的切片是副本，调用方可自由读取。
func (s *Store) DeployRuns(projectID, serverID string) []DeployRecord {
	out := make([]DeployRecord, 0, DeployHistoryLimit)
	for i := len(s.deployHistory.Runs) - 1; i >= 0; i-- {
		r := s.deployHistory.Runs[i]
		if r.ProjectID == projectID && r.ServerID == serverID {
			out = append(out, r)
		}
	}
	return out
}

// DeployRunByID 返回某条部署记录；不存在时返回 false。
func (s *Store) DeployRunByID(projectID, serverID, runID string) (DeployRecord, bool) {
	for i := range s.deployHistory.Runs {
		r := s.deployHistory.Runs[i]
		if r.ProjectID == projectID && r.ServerID == serverID && r.ID == runID {
			return r, true
		}
	}
	return DeployRecord{}, false
}

// DeleteDeployRun 删除一条部署记录。
//
// 参数：
//   - projectID：记录所属项目 ID
//   - serverID：记录所属服务器 ID
//   - runID：要删除的记录 ID
//
// 返回：找到并删除该记录时为 true；记录不存在时为 false。
// 调用方在删除成功后调用 SaveDeployHistory 落盘。
func (s *Store) DeleteDeployRun(projectID, serverID, runID string) bool {
	for i := range s.deployHistory.Runs {
		r := s.deployHistory.Runs[i]
		if r.ProjectID == projectID && r.ServerID == serverID && r.ID == runID {
			s.deployHistory.Runs = slices.Delete(s.deployHistory.Runs, i, i+1)
			return true
		}
	}
	return false
}

// RemoveRefDeploys 删除某项目对某台服务器的全部部署记录，返回删除的条数；
// 移除项目引用时调用。
func (s *Store) RemoveRefDeploys(projectID, serverID string) int {
	before := len(s.deployHistory.Runs)
	s.deployHistory.Runs = slices.DeleteFunc(s.deployHistory.Runs, func(r DeployRecord) bool {
		return r.ProjectID == projectID && r.ServerID == serverID
	})
	return before - len(s.deployHistory.Runs)
}

// RemoveServerDeploys 删除某台服务器的全部部署记录，返回删除的条数；
// 服务器被删除时调用。
func (s *Store) RemoveServerDeploys(serverID string) int {
	before := len(s.deployHistory.Runs)
	s.deployHistory.Runs = slices.DeleteFunc(s.deployHistory.Runs, func(r DeployRecord) bool {
		return r.ServerID == serverID
	})
	return before - len(s.deployHistory.Runs)
}

// RemoveProjectDeploys 删除某项目的全部部署记录，返回删除的条数；项目被移除时调用。
func (s *Store) RemoveProjectDeploys(projectID string) int {
	before := len(s.deployHistory.Runs)
	s.deployHistory.Runs = slices.DeleteFunc(s.deployHistory.Runs, func(r DeployRecord) bool {
		return r.ProjectID == projectID
	})
	return before - len(s.deployHistory.Runs)
}

// DeployHistoryCount 返回全部部署记录条数。
func (s *Store) DeployHistoryCount() int {
	return len(s.deployHistory.Runs)
}
