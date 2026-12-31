// 文件：internal/domain/workbench_test.go
// 功能：工作台纯规则函数测试：标题截断、状态机归一化、完成 / 安排 / 归档切换。
// 作者：Portal
// 日期：2026-12-28

package domain

import (
	"strings"
	"testing"
	"time"
)

func TestTruncateRunes(t *testing.T) {
	if got, cut := TruncateRunes("abc", 5); got != "abc" || cut {
		t.Errorf("短文本不应截断：%q %v", got, cut)
	}
	got, cut := TruncateRunes("一二三四五", 3)
	if got != "一二三" || !cut {
		t.Errorf("应按 rune 截断：%q %v", got, cut)
	}
	if got, _ := TruncateRunes("任意长度", 0); got != "任意长度" {
		t.Errorf("上限 ≤0 表示不截断：%q", got)
	}
}

func TestNormalizeItemTitle(t *testing.T) {
	got, cut := NormalizeItemTitle("  给张三回电话  ")
	if got != "给张三回电话" || cut {
		t.Errorf("应去首尾空白：%q %v", got, cut)
	}
	long := strings.Repeat("字", MaxItemTitle+20)
	got, cut = NormalizeItemTitle(long)
	if !cut || len([]rune(got)) != MaxItemTitle {
		t.Errorf("超长标题应截断到 %d：%d %v", MaxItemTitle, len([]rune(got)), cut)
	}
}

func TestNormalizeWorkItem(t *testing.T) {
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.Local)
	it := WorkItem{Title: "  交电费 ", Status: "bogus", DueOn: "2026-12-28", TaskID: "t1"}
	NormalizeWorkItem(&it, now)
	if it.Title != "交电费" {
		t.Errorf("标题应去空白：%q", it.Title)
	}
	if it.Status != ItemInbox {
		t.Errorf("非法状态应回落为收件箱：%q", it.Status)
	}
	if it.DueOn != "" {
		t.Errorf("收件箱条目不允许带 dueOn：%q", it.DueOn)
	}
	if it.TaskID != "" {
		t.Errorf("没有项目时 taskId 应清空：%q", it.TaskID)
	}
	if !it.CreatedAt.Equal(now) || !it.UpdatedAt.Equal(now) {
		t.Errorf("时间戳应补齐：%v %v", it.CreatedAt, it.UpdatedAt)
	}
}

func TestSetItemDone(t *testing.T) {
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.Local)
	it := WorkItem{Title: "看日志", Status: ItemOpen, DueOn: "2026-12-28"}
	if !SetItemDone(&it, true, now) {
		t.Fatal("open → done 应生效")
	}
	if it.Status != ItemDone || !it.CompletedAt.Equal(now) {
		t.Errorf("完成状态不对：%+v", it)
	}
	if SetItemDone(&it, true, now) {
		t.Error("重复完成应返回 false")
	}
	later := now.Add(time.Hour)
	if !SetItemDone(&it, false, later) {
		t.Fatal("done → open 应生效")
	}
	if it.Status != ItemOpen || !it.CompletedAt.IsZero() {
		t.Errorf("取消完成应清空 completedAt：%+v", it)
	}
	inbox := WorkItem{Title: "念头", Status: ItemInbox}
	if SetItemDone(&inbox, true, now) {
		t.Error("收件箱条目不应参与完成切换")
	}
	archived := WorkItem{Title: "旧事", Status: ItemArchived}
	if SetItemDone(&archived, true, now) {
		t.Error("归档条目不应参与完成切换")
	}
}

func TestScheduleAndArchive(t *testing.T) {
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.Local)
	it := CaptureWorkItem("整理收件箱", now)
	ScheduleItem(&it, "2026-12-29", now)
	if it.Status != ItemOpen || it.DueOn != "2026-12-29" {
		t.Errorf("安排应置为待做并记 dueOn：%+v", it)
	}
	ScheduleItem(&it, "", now)
	if it.DueOn != "" {
		t.Errorf("以后再说应清空 dueOn：%+v", it)
	}
	ArchiveItem(&it, now)
	if it.Status != ItemArchived || !it.ArchivedAt.Equal(now) {
		t.Errorf("归档状态不对：%+v", it)
	}
	RestoreItem(&it, now)
	if it.Status != ItemInbox || !it.ArchivedAt.IsZero() {
		t.Errorf("放回收件箱应清 archivedAt：%+v", it)
	}
}

func TestNoteFromItem(t *testing.T) {
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.Local)
	it := WorkItem{ID: "i1", Title: "排版的三个决定", Body: "留白优先", ProjectID: "p1"}
	n := NoteFromItem(it, now)
	if n.Title != it.Title || n.Body != it.Body || n.ItemID != "i1" || n.ProjectID != "p1" {
		t.Errorf("转出的笔记应带上来源与归属：%+v", n)
	}
	if !n.CreatedAt.Equal(now) {
		t.Errorf("应补齐创建时间：%v", n.CreatedAt)
	}
}
