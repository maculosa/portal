// 文件：store/deployhistory_test.go
// 功能：部署历史的持久化、裁剪与清理测试。
// 作者：Portal
// 日期：2026-11-08

package storage

import (
	"cc.banmao.portal/portal/internal/domain"

	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// deployTestRecord 构造一条测试用部署记录。
func deployTestRecord(projectID, serverID string) domain.DeployRecord {
	return domain.DeployRecord{
		ProjectID:  projectID,
		ServerID:   serverID,
		ServerName: "生产 web 1",
		StartedAt:  time.Now(),
		EndedAt:    time.Now(),
		Status:     domain.DeployStatusSucceeded,
		Stages: []domain.DeployStageRecord{
			{Step: "build", DurationMS: 1200},
			{Step: "sync", DurationMS: 3400},
		},
		Config: domain.DeployConfig{Dir: "/srv/app", Source: "dist", Build: "npm run build"},
		Lines:  []string{"== 构建 ==", "ok"},
	}
}

// TestAppendDeployTrimsOutput 验证单条记录只保留末尾 DeployHistoryLineLimit 行，
// 并记下被省略的行数、自动生成 ID。
func TestAppendDeployTrimsOutput(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("加载空库：%v", err)
	}
	rec := deployTestRecord("p1", "s1")
	for i := 0; i < DeployHistoryLineLimit+300; i++ {
		rec.Lines = append(rec.Lines, fmt.Sprintf("line %d", i))
	}

	got := s.AppendDeploy(rec)
	if len(got.Lines) != DeployHistoryLineLimit {
		t.Fatalf("应只保留 %d 行，得到 %d", DeployHistoryLineLimit, len(got.Lines))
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
	if len(rec.Lines) != DeployHistoryLineLimit+302 {
		t.Errorf("调用方的切片不应被修改，得到 %d 行", len(rec.Lines))
	}
}

// TestDeployHistoryRetention 验证每组「项目 × 服务器」只保留最近 DeployHistoryLimit 条，
// 且不同服务器互不影响、读取时最新在前。
func TestDeployHistoryRetention(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("加载空库：%v", err)
	}
	for i := 0; i < DeployHistoryLimit+5; i++ {
		rec := deployTestRecord("p1", "s1")
		rec.Lines = []string{fmt.Sprintf("run %d", i)}
		s.AppendDeploy(rec)
	}
	s.AppendDeploy(deployTestRecord("p1", "s2"))

	if got := len(s.DeployRuns("p1", "s1")); got != DeployHistoryLimit {
		t.Errorf("s1 应保留 %d 条，得到 %d", DeployHistoryLimit, got)
	}
	if got := len(s.DeployRuns("p1", "s2")); got != 1 {
		t.Errorf("s2 应有 1 条，得到 %d", got)
	}
	if got := s.DeployRuns("p1", "s1")[0].Lines[0]; got != fmt.Sprintf("run %d", DeployHistoryLimit+4) {
		t.Errorf("最新记录应为最后一次部署，得到 %q", got)
	}
}

// TestDeployHistoryGlobalLimit 验证全库记录数受 DeployHistoryMaxRuns 限制。
func TestDeployHistoryGlobalLimit(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("加载空库：%v", err)
	}
	groups := DeployHistoryMaxRuns/DeployHistoryLimit + 2
	for i := 0; i < groups; i++ {
		for j := 0; j < DeployHistoryLimit; j++ {
			s.AppendDeploy(deployTestRecord("p1", fmt.Sprintf("s%d", i)))
		}
	}
	if got := s.DeployHistoryCount(); got > DeployHistoryMaxRuns {
		t.Errorf("全库应最多 %d 条，得到 %d", DeployHistoryMaxRuns, got)
	}
}

// TestDeployHistoryPersistAndReload 验证部署历史写入 deploy-history.json 后重新加载完整。
func TestDeployHistoryPersistAndReload(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("加载空库：%v", err)
	}
	rec := s.AppendDeploy(deployTestRecord("p1", "s1"))
	if err := s.SaveDeployHistory(); err != nil {
		t.Fatalf("保存部署历史：%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, deployHistoryFileName)); err != nil {
		t.Fatalf("应生成 %s：%v", deployHistoryFileName, err)
	}

	reloaded, err := Load(dir)
	if err != nil {
		t.Fatalf("重新加载：%v", err)
	}
	runs := reloaded.DeployRuns("p1", "s1")
	if len(runs) != 1 {
		t.Fatalf("重新加载后应有 1 条记录，得到 %d", len(runs))
	}
	got := runs[0]
	if got.ID != rec.ID || got.ServerName != "生产 web 1" || got.Status != domain.DeployStatusSucceeded {
		t.Errorf("记录未完整还原：%+v", got)
	}
	if got.Config.Dir != "/srv/app" || got.Config.Source != "dist" || got.Config.Build != "npm run build" {
		t.Errorf("参数快照未完整还原：%+v", got.Config)
	}
	if len(got.Stages) != 2 || got.Stages[1].Step != "sync" || got.Stages[1].DurationMS != 3400 {
		t.Errorf("阶段耗时未完整还原：%+v", got.Stages)
	}
	if _, ok := reloaded.DeployRunByID("p1", "s1", rec.ID); !ok {
		t.Error("应能按 ID 取回记录")
	}
}

// TestRemoveDeployHistory 验证移除引用 / 删除服务器 / 移除项目时清理对应记录。
func TestRemoveDeployHistory(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("加载空库：%v", err)
	}
	s.AppendDeploy(deployTestRecord("p1", "s1"))
	s.AppendDeploy(deployTestRecord("p1", "s1"))
	s.AppendDeploy(deployTestRecord("p1", "s2"))
	s.AppendDeploy(deployTestRecord("p2", "s2"))

	if n := s.RemoveRefDeploys("p1", "s1"); n != 2 {
		t.Errorf("应删除 p1×s1 的 2 条，得到 %d", n)
	}
	if n := s.RemoveServerDeploys("s2"); n != 2 {
		t.Errorf("应删除 s2 的 2 条，得到 %d", n)
	}
	if got := s.DeployHistoryCount(); got != 0 {
		t.Errorf("记录应已清空，得到 %d 条", got)
	}

	s.AppendDeploy(deployTestRecord("p3", "s3"))
	if n := s.RemoveProjectDeploys("p3"); n != 1 {
		t.Errorf("应删除 p3 的 1 条，得到 %d", n)
	}
	if n := s.RemoveProjectDeploys("missing"); n != 0 {
		t.Errorf("不存在的项目应删除 0 条，得到 %d", n)
	}
}

// TestDeleteDeployRun 验证按 ID 删除单条记录，不影响同组的其他记录。
func TestDeleteDeployRun(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("加载空库：%v", err)
	}
	first := s.AppendDeploy(deployTestRecord("p1", "s1"))
	second := s.AppendDeploy(deployTestRecord("p1", "s1"))

	if !s.DeleteDeployRun("p1", "s1", first.ID) {
		t.Fatal("应删除存在的记录")
	}
	runs := s.DeployRuns("p1", "s1")
	if len(runs) != 1 || runs[0].ID != second.ID {
		t.Errorf("应只保留另一条记录，得到 %+v", runs)
	}
	if _, ok := s.DeployRunByID("p1", "s1", first.ID); ok {
		t.Error("被删除的记录不应再能取回")
	}
	if s.DeleteDeployRun("p1", "s1", first.ID) {
		t.Error("重复删除同一条记录应返回 false")
	}
}

// TestDeployHistoryCorruptFile 验证部署历史文件损坏时备份为 .bak，并记入启动提示。
func TestDeployHistoryCorruptFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, deployHistoryFileName)
	if err := os.WriteFile(path, []byte("{ 不是 JSON"), 0o644); err != nil {
		t.Fatal(err)
	}

	s, err := Load(dir)
	if err != nil {
		t.Fatalf("部署历史损坏不应阻断启动：%v", err)
	}
	if s.Warning() == "" {
		t.Error("应通过 Warning 说明部署历史文件损坏")
	}
	if _, err := os.Stat(filepath.Join(dir, deployHistoryBackupName)); err != nil {
		t.Errorf("损坏的文件应备份为 %s：%v", deployHistoryBackupName, err)
	}
	if got := s.DeployHistoryCount(); got != 0 {
		t.Errorf("损坏后应以空历史启动，得到 %d 条", got)
	}
}
