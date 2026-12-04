// 文件：store/history.go
// 功能：任务运行历史的模型、裁剪与持久化。历史独立存于 history.json，
// 不进入 portal.json，避免长期运行输出把主数据文件撑大。
// 作者：Portal
// 日期：2026-11-07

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

// 历史文件名与保留上限。
const (
	historyFileName   = "history.json"     // 历史数据文件名
	historyBackupName = "history.json.bak" // 历史文件损坏时的备份名
	HistoryVersion    = 1                  // 历史数据结构版本
	TaskHistoryLimit  = 20                 // 每个任务保留的运行记录条数
	HistoryLineLimit  = 2000               // 每条记录保留的输出行数
	HistoryMaxRuns    = 500                // 全部任务合计保留的记录条数
)

// 运行结束时写入历史的状态值与 RunRecord 在 internal/domain 包。

// historyDocument 是 history.json 的根结构。
type historyDocument struct {
	// Version 是历史数据结构版本。
	Version int `json:"version"`
	// Runs 按开始先后存储（末尾最新），读取时由 TaskRuns 转成最新在前。
	Runs []domain.RunRecord `json:"runs,omitempty"`
}

// loadHistory 读取 dir 下的 history.json。
//
// 文件不存在视为没有历史；解析失败时把损坏文件备份为 history.json.bak，
// 以空历史继续并通过 warning 说明原因。读取失败不阻断主数据加载，
// 同样记入 warning，避免历史问题导致应用无法启动。
func (s *Store) loadHistory(dir string) {
	s.history = historyDocument{Version: HistoryVersion}
	path := filepath.Join(dir, historyFileName)
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return
	case err != nil:
		s.appendWarning(fmt.Sprintf("无法读取历史文件 %s：%v", historyFileName, err))
		return
	}
	if err := json.Unmarshal(data, &s.history); err != nil {
		backup := filepath.Join(dir, historyBackupName)
		if renameErr := os.Rename(path, backup); renameErr != nil {
			s.appendWarning(fmt.Sprintf("历史文件无法解析（%v），且备份失败：%v", err, renameErr))
		} else {
			s.appendWarning(fmt.Sprintf("历史文件无法解析（%v），已备份为 %s", err, backup))
		}
		s.history = historyDocument{Version: HistoryVersion}
		return
	}
	if s.history.Version <= 0 {
		s.history.Version = HistoryVersion
	}
}

// appendWarning 把一条非致命问题追加进启动提示（多条之间用分号连接）。
func (s *Store) appendWarning(msg string) {
	if s.warning == "" {
		s.warning = msg
		return
	}
	s.warning += "；" + msg
}

// SaveHistory 把历史原子写入 history.json。
//
// 参数：无。
// 返回：写入失败时返回错误，内存中的历史保持不变，调用方可提示用户。
func (s *Store) SaveHistory() error {
	data, err := json.MarshalIndent(s.history, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(s.dir, historyFileName), append(data, '\n'))
}

// AppendRun 追加一条运行记录：补齐 ID、按输出行上限裁剪，并按任务与全局上限
// 丢弃最旧的记录。
//
// 参数：
//   - rec：待追加的记录；ID 为空时自动生成。
//
// 返回：实际写入内存的记录（Lines、Dropped 可能已被裁剪）。
// 调用方在合适时机调用 SaveHistory 落盘。
func (s *Store) AppendRun(rec domain.RunRecord) domain.RunRecord {
	if rec.ID == "" {
		rec.ID = NewID()
	}
	if rec.EndedAt.IsZero() {
		rec.EndedAt = time.Now()
	}
	if extra := len(rec.Lines) - HistoryLineLimit; extra > 0 {
		rec.Dropped += extra
		rec.Lines = slices.Clone(rec.Lines[extra:])
	}
	s.history.Runs = append(s.history.Runs, rec)
	s.trimRuns()
	return rec
}

// trimRuns 按上限裁剪历史：每个任务只留最新 TaskHistoryLimit 条，
// 全库再限制为最新 HistoryMaxRuns 条；记录的先后顺序保持不变。
func (s *Store) trimRuns() {
	seen := make(map[string]int, len(s.history.Runs))
	kept := make([]domain.RunRecord, 0, len(s.history.Runs))
	// 从新到旧扫描，保证每个任务留下的是最近的记录。
	for i := len(s.history.Runs) - 1; i >= 0; i-- {
		r := s.history.Runs[i]
		key := r.ProjectID + "\x00" + r.TaskID
		if seen[key] >= TaskHistoryLimit {
			continue
		}
		seen[key]++
		kept = append(kept, r)
	}
	slices.Reverse(kept)
	if len(kept) > HistoryMaxRuns {
		kept = kept[len(kept)-HistoryMaxRuns:]
	}
	s.history.Runs = kept
}

// TaskRuns 返回某任务最近的运行记录，按开始时间倒序（最新在前）。
// 返回的切片是副本，调用方可自由读取。
func (s *Store) TaskRuns(projectID, taskID string) []domain.RunRecord {
	out := make([]domain.RunRecord, 0, TaskHistoryLimit)
	for i := len(s.history.Runs) - 1; i >= 0; i-- {
		r := s.history.Runs[i]
		if r.ProjectID == projectID && r.TaskID == taskID {
			out = append(out, r)
		}
	}
	return out
}

// ProjectRuns 返回某项目全部任务的运行记录，按开始时间倒序（最新在前）。
// 概览页的「最近任务」与运行统计用它汇总整个项目的执行情况。
// 返回的切片是副本，调用方可自由读取。
func (s *Store) ProjectRuns(projectID string) []domain.RunRecord {
	out := make([]domain.RunRecord, 0, 16)
	for i := len(s.history.Runs) - 1; i >= 0; i-- {
		r := s.history.Runs[i]
		if r.ProjectID == projectID {
			out = append(out, r)
		}
	}
	return out
}

// RunByID 返回某任务某条运行记录的副本；不存在时返回 false。
func (s *Store) RunByID(projectID, taskID, runID string) (domain.RunRecord, bool) {
	for i := range s.history.Runs {
		r := s.history.Runs[i]
		if r.ProjectID == projectID && r.TaskID == taskID && r.ID == runID {
			return r, true
		}
	}
	return domain.RunRecord{}, false
}

// DeleteRun 删除某任务的一条历史记录。
//
// 参数：
//   - projectID：记录所属项目 ID
//   - taskID：记录所属任务 ID
//   - runID：要删除的记录 ID
//
// 返回：找到并删除该记录时为 true；记录不存在时为 false。
// 调用方在删除成功后调用 SaveHistory 落盘。
func (s *Store) DeleteRun(projectID, taskID, runID string) bool {
	for i := range s.history.Runs {
		r := s.history.Runs[i]
		if r.ProjectID == projectID && r.TaskID == taskID && r.ID == runID {
			s.history.Runs = slices.Delete(s.history.Runs, i, i+1)
			return true
		}
	}
	return false
}

// RemoveTaskRuns 删除某任务的全部历史，返回删除的条数；任务被删除时调用。
func (s *Store) RemoveTaskRuns(projectID, taskID string) int {
	before := len(s.history.Runs)
	s.history.Runs = slices.DeleteFunc(s.history.Runs, func(r domain.RunRecord) bool {
		return r.ProjectID == projectID && r.TaskID == taskID
	})
	return before - len(s.history.Runs)
}

// HistoryRunCount 返回全部任务合计的历史记录条数。
func (s *Store) HistoryRunCount() int {
	return len(s.history.Runs)
}

// HistoryExport 是任务运行历史导出文件的根结构（format = portal-history）。
type HistoryExport struct {
	// Format 固定为 ExportFormatHistory，供消费方识别文件类型。
	Format string `json:"format"`
	// Version 是历史数据结构版本（HistoryVersion）。
	Version int `json:"version"`
	// ExportedAt 是导出时间。
	ExportedAt time.Time `json:"exportedAt"`
	// Runs 是全部运行记录，按开始先后排列（末尾最新）。
	Runs []domain.RunRecord `json:"runs"`
}

// ExportHistory 把全部运行历史打包成可读 JSON，供设置页导出到本地文件。
// 历史里没有密码等敏感字段，因此不需要 includeSecrets 之类的开关。
//
// 返回：Data 为两空格缩进 + 末尾换行的 JSON；Count 为导出的记录条数。
func (s *Store) ExportHistory() (ExportResult, error) {
	return ExportHistoryFrom(s.HistorySnapshot())
}

// HistorySnapshot 返回任务历史的深拷贝，供后台导出脱离 Store 的可变状态。
// 每条记录的输出行也一并复制，后续追加或裁剪历史不会影响快照。
//
// 返回：与当前历史独立的运行记录切片。
func (s *Store) HistorySnapshot() []domain.RunRecord {
	// 空历史也要返回非 nil：导出 JSON 约定为 [] 而不是 null。
	runs := make([]domain.RunRecord, len(s.history.Runs))
	copy(runs, s.history.Runs)
	for i := range runs {
		runs[i].Lines = slices.Clone(runs[i].Lines)
	}
	return runs
}

// ExportHistoryFrom 根据任务历史快照构建导出文档。
//
// 参数：runs 为 HistorySnapshot 返回的独立记录集合。
// 返回：导出数据与统计；JSON 序列化失败时返回错误。
func ExportHistoryFrom(runs []domain.RunRecord) (ExportResult, error) {
	doc := HistoryExport{
		Format:     ExportFormatHistory,
		Version:    HistoryVersion,
		ExportedAt: time.Now(),
		Runs:       runs,
	}
	return finishExport(doc, ExportResult{Count: len(runs)})
}

// RemoveProjectRuns 删除某项目的全部历史，返回删除的条数；项目被移除时调用。
func (s *Store) RemoveProjectRuns(projectID string) int {
	before := len(s.history.Runs)
	s.history.Runs = slices.DeleteFunc(s.history.Runs, func(r domain.RunRecord) bool {
		return r.ProjectID == projectID
	})
	return before - len(s.history.Runs)
}
