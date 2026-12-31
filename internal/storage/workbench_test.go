// 文件：internal/storage/workbench_test.go
// 功能：个人工作台的往返、旧版本兼容与关联清理测试：v2 文档迁移不丢账号引用、
//       工作台数据落盘往返、旧文件加载为空工作台、空工作台不写进 JSON。
// 作者：Portal
// 日期：2026-12-28

package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"
)

// writePortal 把一段 JSON 文本写入测试目录的 portal.json。
func writePortal(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte(content), 0o644); err != nil {
		t.Fatalf("写入 portal.json：%v", err)
	}
}

// TestLoadV2DocumentKeepsAccounts 验证 v2 文件不会被当成 v1 迁移：
// 账号数量不变、项目里的账号引用与子目录保持原样，版本升到 3。
func TestLoadV2DocumentKeepsAccounts(t *testing.T) {
	dir := t.TempDir()
	writePortal(t, dir, `{
  "version": 2,
  "settings": {"editor": "code"},
  "projects": [{
    "id": "p1", "name": "项目一", "path": "/tmp/p1",
    "accounts": [{"accountId": "acc1", "dir": "shop"}]
  }],
  "accounts": [{"id": "acc1", "name": "前台"}]
}`)
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load v2：%v", err)
	}
	if got := len(s.Accounts()); got != 1 {
		t.Errorf("账号数应保持 1，得到 %d：%+v", got, s.Accounts())
	}
	p, ok := s.ByID("p1")
	if !ok {
		t.Fatal("项目应加载成功")
	}
	if len(p.Accounts) != 1 || p.Accounts[0].AccountID != "acc1" || p.Accounts[0].Dir != "shop" {
		t.Errorf("项目账号引用不应被 v1 迁移覆盖：%+v", p.Accounts)
	}
	if s.doc.Version != 3 {
		t.Errorf("版本应升到 3，得到 %d", s.doc.Version)
	}
	if wb := s.Workbench(); len(wb.Items) != 0 || len(wb.Notes) != 0 || len(wb.Reviews) != 0 {
		t.Errorf("旧文件应加载为空工作台：%+v", wb)
	}
}

// TestOldDocumentLoadsWithEmptyWorkbench 验证没有 workbench 字段的 v2 文档
// 加载后三个切片长度为 0 且不 panic。
func TestOldDocumentLoadsWithEmptyWorkbench(t *testing.T) {
	dir := t.TempDir()
	writePortal(t, dir, `{"version":2,"settings":{},"projects":[],"servers":[],"accounts":[]}`)
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load：%v", err)
	}
	wb := s.Workbench()
	if len(wb.Items) != 0 || len(wb.Notes) != 0 || len(wb.Reviews) != 0 {
		t.Errorf("空工作台应为零值：%+v", wb)
	}
	if len(s.Items()) != 0 || len(s.Notes()) != 0 || len(s.Reviews()) != 0 {
		t.Error("工作台访问器应返回空切片")
	}
}

// TestWorkbenchRoundTrip 验证工作项 / 笔记 / 回顾落盘后重新加载逐项一致。
func TestWorkbenchRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load：%v", err)
	}
	item := s.AddItem(domain.CaptureWorkItem("  给张三回电话  ", time.Now()))
	itemID := item.ID
	if item.Title != "给张三回电话" || item.Status != domain.ItemInbox {
		t.Fatalf("捕捉的工作项不符合预期：%+v", item)
	}
	s.UpdateItem(itemID, func(it *domain.WorkItem) {
		it.Body = "明天上午"
		domain.ScheduleItem(it, "2026-12-28", time.Now())
	})
	note := s.AddNote(domain.Note{Title: "排版的三个决定", Body: "一、留白", ItemID: itemID})
	noteID := note.ID
	s.SaveReview(domain.Review{Date: "2026-12-28", DoneCount: 2, Captured: 3, NoteCount: 1, Note: "还不错"})
	// 同日再存一次应该覆盖而不是追加。
	s.SaveReview(domain.Review{Date: "2026-12-28", DoneCount: 4, Captured: 3, NoteCount: 1, Note: "改一下"})

	if err := s.Save(); err != nil {
		t.Fatalf("Save：%v", err)
	}
	again, err := Load(dir)
	if err != nil {
		t.Fatalf("重新 Load：%v", err)
	}
	it, ok := again.ItemByID(itemID)
	if !ok {
		t.Fatal("工作项应落盘")
	}
	if it.Title != "给张三回电话" || it.Body != "明天上午" || it.Status != domain.ItemOpen || it.DueOn != "2026-12-28" {
		t.Errorf("工作项字段不一致：%+v", it)
	}
	nt, ok := again.NoteByID(noteID)
	if !ok || nt.Title != "排版的三个决定" || nt.Body != "一、留白" || nt.ItemID != itemID {
		t.Errorf("笔记字段不一致：%+v", nt)
	}
	reviews := again.Reviews()
	if len(reviews) != 1 {
		t.Fatalf("同一天的回顾应只有一条，得到 %d", len(reviews))
	}
	if reviews[0].DoneCount != 4 || reviews[0].Note != "改一下" {
		t.Errorf("同日回顾应被覆盖：%+v", reviews[0])
	}
	if reviews[0].At.IsZero() {
		t.Error("回顾应补齐确认时间")
	}
}

// TestSaveDropsEmptyWorkbench 验证空工作台不会在 JSON 里留下 workbench 键。
func TestSaveDropsEmptyWorkbench(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load：%v", err)
	}
	if err := s.Save(); err != nil {
		t.Fatalf("Save：%v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"workbench"`) {
		t.Errorf("空工作台不应写出 workbench 键：%s", raw)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	if root["version"] != float64(3) {
		t.Errorf("版本应为 3，得到 %v", root["version"])
	}
}

// TestItemsSliceEmptyNotWrittenAsNull 验证有工作项但笔记 / 回顾为空时，
// 空切片被 omitempty 省略而不是写成 null。
func TestItemsSliceEmptyNotWrittenAsNull(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load：%v", err)
	}
	s.AddItem(domain.CaptureWorkItem("一条念头", time.Now()))
	if err := s.Save(); err != nil {
		t.Fatalf("Save：%v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "null") {
		t.Errorf("空切片不应写成 null：%s", raw)
	}
}

// TestRemoveProjectClearsWorkbenchRefs 验证移除项目后工作项与笔记上的悬空引用被清空、
// 条目本身保留。
func TestRemoveProjectClearsWorkbenchRefs(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load：%v", err)
	}
	p, err := s.Add(filepath.Join(dir, "p1"), "项目一")
	if err != nil {
		t.Fatalf("添加项目：%v", err)
	}
	item := s.AddItem(domain.WorkItem{Title: "对一下接口", Status: domain.ItemOpen, ProjectID: p.ID, TaskID: "t1"})
	note := s.AddNote(domain.Note{Title: "接口笔记", Body: "正文", ProjectID: p.ID})
	itemID, noteID := item.ID, note.ID

	if !s.Remove(p.ID) {
		t.Fatal("移除项目应成功")
	}
	it, ok := s.ItemByID(itemID)
	if !ok {
		t.Fatal("工作项不应随项目一起被删除")
	}
	if it.ProjectID != "" || it.TaskID != "" {
		t.Errorf("悬空的 projectId / taskId 应被清空：%+v", it)
	}
	nt, ok := s.NoteByID(noteID)
	if !ok {
		t.Fatal("笔记不应随项目一起被删除")
	}
	if nt.ProjectID != "" {
		t.Errorf("笔记的 projectId 应被清空：%+v", nt)
	}
}
