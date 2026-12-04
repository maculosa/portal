// 文件：read_only_test.go
// 功能：验证 CLI 专用只读加载不会创建或改名文件，并验证部署历史全库快照的顺序与独立性。
// 作者：Portal
// 日期：2026-12-04

package storage

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"
)

// TestLoadReadOnlyMissingDirectory 验证数据目录不存在时返回空库且不创建目录。
func TestLoadReadOnlyMissingDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	store, err := LoadReadOnly(dir)
	if err != nil {
		t.Fatalf("缺失主文件应视为空库：%v", err)
	}
	if store == nil || len(store.Projects()) != 0 {
		t.Fatalf("应返回空项目库，得到 %+v", store)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("只读加载不应创建数据目录，stat 错误为 %v", err)
	}
}

// TestLoadReadOnlyCorruptFilesDoNotWrite 验证三类 JSON 损坏都直接报错，且目录内容不变。
func TestLoadReadOnlyCorruptFilesDoNotWrite(t *testing.T) {
	tests := []struct {
		name string // 子测试名称
		file string // 损坏文件名
	}{
		{name: "主数据", file: fileName},
		{name: "任务历史", file: historyFileName},
		{name: "部署历史", file: deployHistoryFileName},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, tt.file)
			original := []byte("{broken-json")
			if err := os.WriteFile(path, original, 0o600); err != nil {
				t.Fatal(err)
			}
			before := directoryEntries(t, dir)

			store, err := LoadReadOnly(dir)
			if err == nil || store != nil {
				t.Fatalf("损坏文件应返回 nil Store 与错误，得到 %+v, %v", store, err)
			}
			after := directoryEntries(t, dir)
			if !slices.Equal(before, after) {
				t.Fatalf("只读加载改变了目录：before=%v after=%v", before, after)
			}
			data, readErr := os.ReadFile(path)
			if readErr != nil || string(data) != string(original) {
				t.Fatalf("原损坏文件被改动：data=%q err=%v", data, readErr)
			}
		})
	}
}

// TestLoadReadOnlyAppliesDefaults 验证正常旧数据会在内存中补齐空切片和默认版本。
func TestLoadReadOnlyAppliesDefaults(t *testing.T) {
	dir := t.TempDir()
	data := []byte(`{"version":1,"projects":null}`)
	if err := os.WriteFile(filepath.Join(dir, fileName), data, 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := LoadReadOnly(dir)
	if err != nil {
		t.Fatalf("LoadReadOnly: %v", err)
	}
	if store.Projects() == nil || store.Servers() == nil || store.Accounts() == nil {
		t.Fatal("空清单应在内存中补成非 nil 切片")
	}
}

// TestDeployHistorySnapshotSortedAndIndependent 验证全库快照按时间倒序且复制输出行。
func TestDeployHistorySnapshotSortedAndIndependent(t *testing.T) {
	store, err := LoadReadOnly(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	store.deployHistory.Runs = append(store.deployHistory.Runs,
		domain.DeployRecord{ID: "old", ProjectID: "p1", StartedAt: base, Lines: []string{"old"}},
		domain.DeployRecord{ID: "new", ProjectID: "p2", StartedAt: base.Add(time.Hour), Lines: []string{"new"}},
	)

	snapshot := store.DeployHistorySnapshot()
	if len(snapshot) != 2 || snapshot[0].ID != "new" || snapshot[1].ID != "old" {
		t.Fatalf("快照应最新在前，得到 %+v", snapshot)
	}
	snapshot[0].Lines[0] = "changed"
	if store.deployHistory.Runs[1].Lines[0] != "new" {
		t.Fatal("修改快照输出行不应影响 Store")
	}
}

// directoryEntries 返回目录中的文件名列表，用于断言只读操作没有新增备份或临时文件。
//
// 参数：
//   - t：测试上下文；
//   - dir：待检查目录。
//
// 返回：按文件名排序的条目列表。
func directoryEntries(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	slices.Sort(names)
	return names
}
