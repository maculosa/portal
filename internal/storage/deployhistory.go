// 文件：store/deployhistory.go
// 功能：部署历史的模型、裁剪与持久化。历史独立存于 deploy-history.json，
// 不进入 portal.json，避免长期部署输出把主数据文件撑大。
// 作者：Portal
// 日期：2026-11-08

package storage

import (
	"cc.banmao.portal/portal/internal/domain"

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

// 部署记录模型（DeployConfig / DeployStageRecord / DeployRecord）与状态常量
// 在 internal/domain/deploy.go。

// deployHistoryDocument 是 deploy-history.json 的根结构。
type deployHistoryDocument struct {
	// Version 是部署历史数据结构版本。
	Version int `json:"version"`
	// Runs 按开始先后存储（末尾最新），读取时由 DeployRuns 转成最新在前。
	Runs []domain.DeployRecord `json:"runs,omitempty"`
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
func (s *Store) AppendDeploy(rec domain.DeployRecord) domain.DeployRecord {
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
	kept := make([]domain.DeployRecord, 0, len(s.deployHistory.Runs))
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
func (s *Store) DeployRuns(projectID, serverID string) []domain.DeployRecord {
	out := make([]domain.DeployRecord, 0, DeployHistoryLimit)
	for i := len(s.deployHistory.Runs) - 1; i >= 0; i-- {
		r := s.deployHistory.Runs[i]
		if r.ProjectID == projectID && r.ServerID == serverID {
			out = append(out, r)
		}
	}
	return out
}

// ProjectDeploys 返回某项目在全部服务器上的部署记录，最新在前。
// 概览页的「部署状态」只展示最近一次真实部署。
func (s *Store) ProjectDeploys(projectID string) []domain.DeployRecord {
	out := make([]domain.DeployRecord, 0, 8)
	for i := len(s.deployHistory.Runs) - 1; i >= 0; i-- {
		r := s.deployHistory.Runs[i]
		if r.ProjectID == projectID {
			out = append(out, r)
		}
	}
	return out
}

// DeployHistorySnapshot 返回全库部署历史的独立快照，按开始时间倒序（最新在前）。
//
// 与 ProjectDeploys 不同，本方法不限制项目或服务器，供 CLI 等只读调用方使用。
// 每条记录的输出行也会复制，调用方修改快照不会影响 Store 内存状态。
//
// 返回：部署记录切片；没有历史时返回非 nil 空切片。
func (s *Store) DeployHistorySnapshot() []domain.DeployRecord {
	runs := make([]domain.DeployRecord, 0, len(s.deployHistory.Runs))
	for i := len(s.deployHistory.Runs) - 1; i >= 0; i-- {
		run := s.deployHistory.Runs[i]
		run.Lines = slices.Clone(run.Lines)
		runs = append(runs, run)
	}
	// 正常记录按开始先后追加；排序也能兼容手工编辑或导入后时间乱序的文件。
	slices.SortStableFunc(runs, func(a, b domain.DeployRecord) int {
		return b.StartedAt.Compare(a.StartedAt)
	})
	return runs
}

// DeployRunByID 返回某条部署记录；不存在时返回 false。
func (s *Store) DeployRunByID(projectID, serverID, runID string) (domain.DeployRecord, bool) {
	for i := range s.deployHistory.Runs {
		r := s.deployHistory.Runs[i]
		if r.ProjectID == projectID && r.ServerID == serverID && r.ID == runID {
			return r, true
		}
	}
	return domain.DeployRecord{}, false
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
	s.deployHistory.Runs = slices.DeleteFunc(s.deployHistory.Runs, func(r domain.DeployRecord) bool {
		return r.ProjectID == projectID && r.ServerID == serverID
	})
	return before - len(s.deployHistory.Runs)
}

// RemoveServerDeploys 删除某台服务器的全部部署记录，返回删除的条数；
// 服务器被删除时调用。
func (s *Store) RemoveServerDeploys(serverID string) int {
	before := len(s.deployHistory.Runs)
	s.deployHistory.Runs = slices.DeleteFunc(s.deployHistory.Runs, func(r domain.DeployRecord) bool {
		return r.ServerID == serverID
	})
	return before - len(s.deployHistory.Runs)
}

// RemoveProjectDeploys 删除某项目的全部部署记录，返回删除的条数；项目被移除时调用。
func (s *Store) RemoveProjectDeploys(projectID string) int {
	before := len(s.deployHistory.Runs)
	s.deployHistory.Runs = slices.DeleteFunc(s.deployHistory.Runs, func(r domain.DeployRecord) bool {
		return r.ProjectID == projectID
	})
	return before - len(s.deployHistory.Runs)
}

// DeployHistoryCount 返回全部部署记录条数。
func (s *Store) DeployHistoryCount() int {
	return len(s.deployHistory.Runs)
}
