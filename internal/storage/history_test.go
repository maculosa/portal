// 文件：store/history_test.go
// 功能：任务运行历史的持久化、裁剪与清理测试。
// 作者：Portal
// 日期：2026-11-07

package storage

import (
	"cc.banmao.portal/portal/internal/domain"
	"encoding/json"

	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// historyRecord 构造一条测试用运行记录。
func historyRecord(projectID, taskID string) domain.RunRecord {
	return domain.RunRecord{
		ProjectID: projectID,
		TaskID:    taskID,
		TaskName:  "构建",
		Command:   "make build",
		StartedAt: time.Now(),
		EndedAt:   time.Now(),
		Status:    domain.RunStatusExited,
		Code:      0,
		Lines:     []string{"step 1", "step 2"},
	}
}

// TestAppendRunTrimsOutput 验证单条记录只保留末尾 HistoryLineLimit 行，
// 并记下被省略的行数。
func TestAppendRunTrimsOutput(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("加载空库：%v", err)
	}
	rec := historyRecord("p1", "t1")
	for i := 0; i < HistoryLineLimit+300; i++ {
		rec.Lines = append(rec.Lines, fmt.Sprintf("line %d", i))
	}

	got := s.AppendRun(rec)
	if len(got.Lines) != HistoryLineLimit {
		t.Fatalf("应只保留 %d 行，得到 %d", HistoryLineLimit, len(got.Lines))
	}
	if got.Dropped != 302 {
		t.Errorf("省略行数应为 302，得到 %d", got.Dropped)
	}
	if want := fmt.Sprintf("line %d", 300); got.Lines[0] != want {
		t.Errorf("应保留末尾输出，首行为 %q，期望 %q", got.Lines[0], want)
	}
	if got.ID == "" {
		t.Error("应自动生成记录 ID")
	}
	if len(rec.Lines) != HistoryLineLimit+302 {
		t.Errorf("调用方的切片不应被修改，得到 %d 行", len(rec.Lines))
	}
}

// TestHistorySnapshotCopiesLines 验证历史快照复制每条记录的输出行，
// 后续裁剪或追加不会改变已交给后台导出的数据。
func TestHistorySnapshotCopiesLines(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("加载空库：%v", err)
	}
	s.AppendRun(historyRecord("p1", "t1"))
	runs := s.HistorySnapshot()
	s.history.Runs[0].Lines[0] = "modified"
	s.history.Runs[0].TaskName = "modified"
	if runs[0].Lines[0] != "step 1" || runs[0].TaskName != "构建" {
		t.Fatalf("历史快照未与原记录独立：%+v", runs[0])
	}

	res, err := ExportHistoryFrom(runs)
	if err != nil {
		t.Fatalf("ExportHistoryFrom: %v", err)
	}
	var doc HistoryExport
	if err := json.Unmarshal(res.Data, &doc); err != nil {
		t.Fatalf("解析历史导出：%v", err)
	}
	if doc.Runs[0].Lines[0] != "step 1" || doc.Runs[0].TaskName != "构建" {
		t.Errorf("导出内容使用了被修改后的历史：%+v", doc.Runs[0])
	}
}

// TestTaskHistoryRetention 验证每个任务只保留最近 TaskHistoryLimit 条，
// 且不同任务互不影响。
func TestTaskHistoryRetention(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("加载空库：%v", err)
	}
	for i := 0; i < TaskHistoryLimit+5; i++ {
		rec := historyRecord("p1", "t1")
		rec.Lines = []string{fmt.Sprintf("run %d", i)}
		s.AppendRun(rec)
	}
	s.AppendRun(historyRecord("p1", "t2"))

	if got := len(s.TaskRuns("p1", "t1")); got != TaskHistoryLimit {
		t.Errorf("任务 t1 应保留 %d 条，得到 %d", TaskHistoryLimit, got)
	}
	if got := len(s.TaskRuns("p1", "t2")); got != 1 {
		t.Errorf("任务 t2 应有 1 条，得到 %d", got)
	}
	// 最新在前：最后保留的应是第 24 次运行。
	if got := s.TaskRuns("p1", "t1")[0].Lines[0]; got != fmt.Sprintf("run %d", TaskHistoryLimit+4) {
		t.Errorf("最新记录应为最后一次运行，得到 %q", got)
	}
}

// TestHistoryGlobalLimit 验证全库记录数受 HistoryMaxRuns 限制。
func TestHistoryGlobalLimit(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("加载空库：%v", err)
	}
	for i := 0; i < HistoryMaxRuns/TaskHistoryLimit+2; i++ {
		for j := 0; j < TaskHistoryLimit; j++ {
			s.AppendRun(historyRecord("p1", fmt.Sprintf("t%d", i)))
		}
	}
	if got := len(s.history.Runs); got > HistoryMaxRuns {
		t.Errorf("全库应最多 %d 条，得到 %d", HistoryMaxRuns, got)
	}
}

// TestHistoryPersistAndReload 验证历史写入 history.json 后重新加载仍然完整。
func TestHistoryPersistAndReload(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("加载空库：%v", err)
	}
	rec := s.AppendRun(historyRecord("p1", "t1"))
	if err := s.SaveHistory(); err != nil {
		t.Fatalf("保存历史：%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, historyFileName)); err != nil {
		t.Fatalf("应生成 history.json：%v", err)
	}

	reloaded, err := Load(dir)
	if err != nil {
		t.Fatalf("重新加载：%v", err)
	}
	runs := reloaded.TaskRuns("p1", "t1")
	if len(runs) != 1 {
		t.Fatalf("重新加载后应有 1 条记录，得到 %d", len(runs))
	}
	got := runs[0]
	if got.ID != rec.ID || got.TaskName != "构建" || len(got.Lines) != 2 {
		t.Errorf("记录未完整还原：%+v", got)
	}
	if _, ok := reloaded.RunByID("p1", "t1", rec.ID); !ok {
		t.Error("应能按 ID 取回记录")
	}
}

// TestRemoveTaskAndProjectRuns 验证删除任务 / 项目时清理对应历史。
func TestRemoveTaskAndProjectRuns(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("加载空库：%v", err)
	}
	s.AppendRun(historyRecord("p1", "t1"))
	s.AppendRun(historyRecord("p1", "t2"))
	s.AppendRun(historyRecord("p2", "t3"))

	if n := s.RemoveTaskRuns("p1", "t1"); n != 1 {
		t.Errorf("应删除 1 条，得到 %d", n)
	}
	if n := s.RemoveProjectRuns("p1"); n != 1 {
		t.Errorf("应删除项目 p1 余下的 1 条，得到 %d", n)
	}
	if got := len(s.TaskRuns("p2", "t3")); got != 1 {
		t.Errorf("其他项目的记录不应受影响，得到 %d", got)
	}
}

// TestDeleteRun 验证按 ID 删除单条记录，且不影响同任务的其他记录。
func TestDeleteRun(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("加载空库：%v", err)
	}
	first := s.AppendRun(historyRecord("p1", "t1"))
	second := s.AppendRun(historyRecord("p1", "t1"))
	s.AppendRun(historyRecord("p1", "t2"))

	if !s.DeleteRun("p1", "t1", first.ID) {
		t.Fatal("应删除存在的记录")
	}
	runs := s.TaskRuns("p1", "t1")
	if len(runs) != 1 || runs[0].ID != second.ID {
		t.Errorf("应只保留另一条记录，得到 %+v", runs)
	}
	if _, ok := s.RunByID("p1", "t1", first.ID); ok {
		t.Error("被删除的记录不应再能取回")
	}
	if s.DeleteRun("p1", "t1", first.ID) {
		t.Error("重复删除同一条记录应返回 false")
	}
	if s.DeleteRun("p1", "t1", "missing") {
		t.Error("不存在的记录应返回 false")
	}
	if got := len(s.TaskRuns("p1", "t2")); got != 1 {
		t.Errorf("其他任务的记录不应受影响，得到 %d", got)
	}
}

// TestHistoryCorruptFile 验证历史文件损坏时备份为 .bak，并记入启动提示。
func TestHistoryCorruptFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, historyFileName)
	if err := os.WriteFile(path, []byte("{ 不是 JSON"), 0o644); err != nil {
		t.Fatal(err)
	}

	s, err := Load(dir)
	if err != nil {
		t.Fatalf("历史损坏不应阻断启动：%v", err)
	}
	if s.Warning() == "" {
		t.Error("应通过 Warning 说明历史文件损坏")
	}
	if _, err := os.Stat(filepath.Join(dir, historyBackupName)); err != nil {
		t.Errorf("损坏的历史应备份为 %s：%v", historyBackupName, err)
	}
	if got := len(s.TaskRuns("p1", "t1")); got != 0 {
		t.Errorf("损坏后应以空历史启动，得到 %d 条", got)
	}
}
