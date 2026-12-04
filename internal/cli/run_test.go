// 文件：run_test.go
// 功能：覆盖 portalctl 的参数解析、数据目录定位、四种输出、错误码与只读约束。
// 作者：Portal
// 日期：2026-12-04

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/service"
	"cc.banmao.portal/portal/internal/storage"
)

// TestRunHelpAndUsageErrors 验证帮助、空命令和非法参数的退出码与输出流。
func TestRunHelpAndUsageErrors(t *testing.T) {
	tests := []struct {
		name       string   // 子测试名称
		args       []string // 命令参数
		wantCode   int      // 期望退出码
		wantStdout string   // 期望标准输出片段
		wantStderr string   // 期望错误输出片段
	}{
		{name: "帮助", args: []string{"--help"}, wantCode: 0, wantStdout: "portalctl"},
		{name: "短帮助", args: []string{"-h"}, wantCode: 0, wantStdout: "projects list"},
		{name: "空参数显示帮助", args: nil, wantCode: 0, wantStdout: "用法"},
		{name: "未知命令", args: []string{"deploy", "run"}, wantCode: 2, wantStderr: "未知命令"},
		{name: "缺少子命令", args: []string{"projects"}, wantCode: 2, wantStderr: "缺少子命令"},
		{name: "多余位置参数", args: []string{"projects", "list", "extra"}, wantCode: 2, wantStderr: "多余参数"},
		{name: "非法 limit", args: []string{"deploy", "history", "--limit", "zero"}, wantCode: 2, wantStderr: "正整数"},
		{name: "零 limit", args: []string{"deploy", "history", "--limit=0"}, wantCode: 2, wantStderr: "正整数"},
		{name: "缺少 data-dir 值", args: []string{"--data-dir"}, wantCode: 2, wantStderr: "缺少目录参数"},
		{name: "空 data-dir", args: []string{"--data-dir="}, wantCode: 2, wantStderr: "不能为空"},
		{name: "独立空 data-dir", args: []string{"--data-dir", ""}, wantCode: 2, wantStderr: "不能为空"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
			code := Run(tt.args, stdout, stderr)
			if code != tt.wantCode {
				t.Fatalf("退出码=%d，期望 %d；stderr=%s", code, tt.wantCode, stderr.String())
			}
			if tt.wantStdout != "" && !strings.Contains(stdout.String(), tt.wantStdout) {
				t.Fatalf("stdout 缺少 %q：%s", tt.wantStdout, stdout.String())
			}
			if tt.wantStderr != "" && !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Fatalf("stderr 缺少 %q：%s", tt.wantStderr, stderr.String())
			}
		})
	}
}

// TestRunListCommandsTextAndJSON 验证四个命令的文本和 JSON 输出，以及全局参数位置。
func TestRunListCommandsTextAndJSON(t *testing.T) {
	dir := writeCLIFixture(t)
	commands := [][]string{
		{"projects", "list"},
		{"servers", "list"},
		{"tasks", "list"},
		{"deploy", "history"},
	}
	for _, command := range commands {
		t.Run(strings.Join(command, "_")+"_text", func(t *testing.T) {
			stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
			args := append([]string{"--data-dir", dir}, command...)
			if code := Run(args, stdout, stderr); code != 0 {
				t.Fatalf("退出码=%d，stderr=%s", code, stderr.String())
			}
			if !strings.Contains(stdout.String(), "ID") && !strings.Contains(stdout.String(), "开始时间") {
				t.Fatalf("文本输出缺少表头：%s", stdout.String())
			}
		})
		t.Run(strings.Join(command, "_")+"_json", func(t *testing.T) {
			stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
			args := append([]string{"--json"}, command...)
			args = append(args, "--data-dir", dir)
			if code := Run(args, stdout, stderr); code != 0 {
				t.Fatalf("退出码=%d，stderr=%s", code, stderr.String())
			}
			var rows []map[string]any
			if err := json.Unmarshal(stdout.Bytes(), &rows); err != nil {
				t.Fatalf("JSON 无效：%v\n%s", err, stdout.String())
			}
			if len(rows) == 0 {
				t.Fatalf("JSON 不应为空：%s", stdout.String())
			}
			for _, row := range rows {
				for _, forbidden := range []string{"command", "env", "lines", "config", "notes", "panels"} {
					if _, exists := row[forbidden]; exists {
						t.Errorf("输出包含敏感字段 %q：%v", forbidden, row)
					}
				}
			}
		})
	}
}

// TestRunFiltersAndLimit 验证任务项目过滤、部署服务器过滤和条数限制。
func TestRunFiltersAndLimit(t *testing.T) {
	dir := writeCLIFixture(t)
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	code := Run([]string{"tasks", "list", "--project", "p1", "--json", "--data-dir", dir}, stdout, stderr)
	if code != 0 {
		t.Fatalf("任务过滤失败：%s", stderr.String())
	}
	var tasks []service.TaskListItem
	if err := json.Unmarshal(stdout.Bytes(), &tasks); err != nil || len(tasks) != 1 {
		t.Fatalf("任务过滤结果错误：%+v, %v", tasks, err)
	}

	stdout.Reset()
	code = Run([]string{"--data-dir", dir, "deploy", "history", "--server", "srv-2", "--limit", "1", "--json"}, stdout, stderr)
	if code != 0 {
		t.Fatalf("部署过滤失败：%s", stderr.String())
	}
	var runs []service.DeployHistoryItem
	if err := json.Unmarshal(stdout.Bytes(), &runs); err != nil || len(runs) != 1 || runs[0].ID != "old" {
		t.Fatalf("部署过滤结果错误：%+v, %v", runs, err)
	}
}

// TestRunDataErrors 验证未知 ID、缺失目录和损坏文件返回 1，而不是用法错误或写盘恢复。
func TestRunDataErrors(t *testing.T) {
	t.Run("未知项目", func(t *testing.T) {
		dir := writeCLIFixture(t)
		stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
		code := Run([]string{"--data-dir", dir, "tasks", "list", "--project", "missing"}, stdout, stderr)
		if code != 1 || !strings.Contains(stderr.String(), "项目不存在") {
			t.Fatalf("code=%d stderr=%s", code, stderr.String())
		}
	})
	t.Run("目录不存在", func(t *testing.T) {
		stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
		code := Run([]string{"--data-dir", filepath.Join(t.TempDir(), "missing"), "projects", "list"}, stdout, stderr)
		if code != 1 || !strings.Contains(stderr.String(), "数据目录不可访问") {
			t.Fatalf("code=%d stderr=%s", code, stderr.String())
		}
	})
	t.Run("数据目录是文件", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
		code := Run([]string{"--data-dir", path, "projects", "list"}, stdout, stderr)
		if code != 1 || !strings.Contains(stderr.String(), "不是目录") {
			t.Fatalf("code=%d stderr=%s", code, stderr.String())
		}
	})
	t.Run("损坏主数据零写入", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, storageFileNameForTest)
		original := []byte("{broken")
		if err := os.WriteFile(path, original, 0o600); err != nil {
			t.Fatal(err)
		}
		stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
		code := Run([]string{"--data-dir", dir, "projects", "list"}, stdout, stderr)
		if code != 1 || !strings.Contains(stderr.String(), "读取主数据失败") {
			t.Fatalf("code=%d stderr=%s", code, stderr.String())
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != storageFileNameForTest {
			t.Fatalf("只读命令产生了额外文件：%v", entries)
		}
		data, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(data, original) {
			t.Fatalf("损坏文件被修改：%q, %v", data, err)
		}
	})
}

// TestEmptyJSONLists 验证空库输出 [] 而不是 null。
func TestEmptyJSONLists(t *testing.T) {
	dir := t.TempDir()
	for _, command := range [][]string{{"projects", "list"}, {"servers", "list"}, {"tasks", "list"}, {"deploy", "history"}} {
		stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
		args := append([]string{"--json", "--data-dir", dir}, command...)
		if code := Run(args, stdout, stderr); code != 0 {
			t.Fatalf("%v 失败：%s", command, stderr.String())
		}
		if strings.TrimSpace(stdout.String()) != "[]" {
			t.Fatalf("%v 空结果应为 []，得到 %q", command, stdout.String())
		}
	}
}

// TestFindDefaultDataDir 验证候选顺序、空配置目录与实际存在目录的命中。
// macOS 默认文件系统不区分大小写，不能同时创建 Portal 和 portal 来断言回退路径。
func TestFindDefaultDataDir(t *testing.T) {
	configDir := t.TempDir()
	candidates := dataDirCandidates(configDir)
	if len(candidates) != 2 || filepath.Base(candidates[0]) != "Portal" || filepath.Base(candidates[1]) != "portal" {
		t.Fatalf("默认目录候选顺序错误：%v", candidates)
	}
	if _, ok := findDefaultDataDir(filepath.Join(configDir, "missing")); ok {
		t.Fatal("目录均不存在时不应命中")
	}
	if err := os.Mkdir(candidates[0], 0o700); err != nil {
		t.Fatal(err)
	}
	got, ok := findDefaultDataDir(configDir)
	if !ok {
		t.Fatal("已创建的数据目录应被命中")
	}
	assertSameFile(t, got, candidates[0])
}

// assertSameFile 比较两个路径的文件身份，兼容大小写不敏感文件系统。
//
// 参数：
//   - t：测试上下文；
//   - first、second：待比较路径。
func assertSameFile(t *testing.T, first, second string) {
	t.Helper()
	firstInfo, err := os.Stat(first)
	if err != nil {
		t.Fatal(err)
	}
	secondInfo, err := os.Stat(second)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(firstInfo, secondInfo) {
		t.Fatalf("路径未指向同一目录：%s != %s", first, second)
	}
}

// TestTableHelpers 验证零时间、端口、提交哈希等展示边界。
func TestTableHelpers(t *testing.T) {
	if formatTime(time.Time{}) != "-" {
		t.Fatal("零时间应显示 -")
	}
	if shortCommit("") != "-" || shortCommit("abc") != "abc" || shortCommit("1234567890") != "12345678" {
		t.Fatal("提交哈希格式化错误")
	}
	var stdout bytes.Buffer
	items := []service.ServerListItem{{Name: "empty"}}
	if err := writeServers(&stdout, items); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "-") {
		t.Fatalf("空端口应显示 -：%s", stdout.String())
	}
}

// TestRunWriterFailure 验证 stdout 写入错误返回 1。
func TestRunWriterFailure(t *testing.T) {
	dir := writeCLIFixture(t)
	stderr := &bytes.Buffer{}
	code := Run([]string{"--data-dir", dir, "projects", "list"}, failingWriter{}, stderr)
	if code != 1 || !strings.Contains(stderr.String(), "写入表格失败") {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
}

// failingWriter 始终返回写入错误，用于测试输出错误处理。
type failingWriter struct{}

// Write 模拟终端或管道写入失败。
//
// 参数：
//   - p：待写入字节。
//
// 返回：固定错误。
func (failingWriter) Write(p []byte) (int, error) { return 0, errors.New("broken pipe") }

// storageFileNameForTest 是主数据文件名的测试常量，避免依赖未导出的 storage 常量。
const storageFileNameForTest = "portal.json"

// writeCLIFixture 在临时目录创建一份完整数据并落盘。
//
// 参数：
//   - t：测试上下文。
//
// 返回：数据目录路径。
func writeCLIFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	store, err := storage.LoadReadOnly(dir)
	if err != nil {
		t.Fatal(err)
	}
	project, err := store.Add(t.TempDir(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	store.Update(project.ID, func(project *domain.Project) {
		project.ID = "p1"
		project.Tasks = []domain.Task{{ID: "task-1", Name: "build", Command: "echo secret-command"}}
	})
	store.AddServer(domain.Server{ID: "srv-1", Name: "production", Host: "example.com", Port: 22})
	store.AddServer(domain.Server{ID: "srv-2", Name: "backup", Host: "backup.example.com"})
	base := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	store.AppendDeploy(domain.DeployRecord{ID: "old", ProjectID: "p1", ServerID: "srv-2", StartedAt: base})
	store.AppendDeploy(domain.DeployRecord{ID: "new", ProjectID: "p1", ServerID: "srv-1", StartedAt: base.Add(time.Hour), Commit: "1234567890abcdef"})
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveDeployHistory(); err != nil {
		t.Fatal(err)
	}
	return dir
}
