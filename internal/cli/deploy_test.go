// 文件：deploy_test.go
// 功能：验证 deploy --dry-run 的参数、校验、输出和零写入/零远端副作用。
// 作者：Portal
// 日期：2026-12-05

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cc.banmao.portal/portal/internal/domain"
	"cc.banmao.portal/portal/internal/storage"
)

// TestParseDeployPlanFlags 验证服务器位置参数、必填项目和 dry-run 解析。
func TestParseDeployPlanFlags(t *testing.T) {
	server, project, dryRun, err := parseDeployPlanFlags([]string{"prod", "--project", "demo", "--dry-run"})
	if err != nil || server != "prod" || project != "demo" || !dryRun {
		t.Fatalf("解析失败：%q %q %v %v", server, project, dryRun, err)
	}
	server, project, dryRun, err = parseDeployPlanFlags([]string{"--dry-run", "--project=p1", "s1"})
	if err != nil || server != "s1" || project != "p1" || !dryRun {
		t.Fatalf("选项前置解析失败：%q %q %v %v", server, project, dryRun, err)
	}
	for _, args := range [][]string{
		{"--dry-run", "--project", "p1"},
		{"s1", "extra", "--project", "p1", "--dry-run"},
		{"s1", "--dry-run"},
		{"s1", "--project", " ", "--dry-run"},
		{"s1", "--project", "p1", "--unknown"},
	} {
		if _, _, _, err := parseDeployPlanFlags(args); err == nil {
			t.Fatalf("参数 %v 应报错", args)
		}
	}
}

// TestDeployDryRunOutputsAndNoWrites 验证合法计划的 JSON/文本、路径和零数据写入。
func TestDeployDryRunOutputsAndNoWrites(t *testing.T) {
	dir, projectDir := writeDeployCLIFixture(t)
	before := snapshotDataFiles(t, dir)

	t.Run("JSON", func(t *testing.T) {
		stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
		code := Run([]string{"--data-dir", dir, "--json", "deploy", "srv-1", "--project", "p1", "--dry-run"}, stdout, stderr)
		if code != 0 {
			t.Fatalf("code=%d stderr=%s", code, stderr.String())
		}
		var output deployPlanOutput
		if err := json.Unmarshal(stdout.Bytes(), &output); err != nil {
			t.Fatalf("JSON 无效：%v\n%s", err, stdout.String())
		}
		if !output.DryRun || output.Project.ID != "p1" || output.Server.ID != "srv-1" {
			t.Fatalf("标识错误：%+v", output)
		}
		if output.Server.Dir != "/srv/demo" || output.CurrentDir != "/srv/demo/current" {
			t.Fatalf("远端路径错误：%+v", output.Server)
		}
		if !strings.HasPrefix(output.ReleaseDir, "/srv/demo/releases/") {
			t.Fatalf("release 路径错误：%s", output.ReleaseDir)
		}
		if output.LocalSource != filepath.Join(projectDir, "dist") {
			t.Fatalf("本地源错误：%s", output.LocalSource)
		}
		if len(output.Stages) != 7 || !output.Stages[0].Enabled || !output.Stages[4].Enabled || output.Stages[5].Enabled {
			t.Fatalf("阶段或配置开关错误：%+v", output.Stages)
		}
		if output.Config.DeleteExtraneous || output.Config.KeepReleases != 3 {
			t.Fatalf("策略快照错误：%+v", output.Config)
		}
		if strings.Contains(stdout.String(), "secret-build") || strings.Contains(stdout.String(), "secret-post") {
			t.Fatal("预检不应回显命令正文")
		}
	})

	t.Run("文本", func(t *testing.T) {
		stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
		code := Run([]string{"--data-dir", dir, "deploy", "production", "--project", "demo", "--dry-run"}, stdout, stderr)
		if code != 0 {
			t.Fatalf("名称引用应成功：code=%d stderr=%s", code, stderr.String())
		}
		text := stdout.String()
		for _, want := range []string{"部署预检", "将执行", "跳过", "release：", "current：", "保留版本数=3"} {
			if !strings.Contains(text, want) {
				t.Fatalf("文本缺少 %q：%s", want, text)
			}
		}
	})
	assertDataFilesUnchanged(t, dir, before)
}

// TestDeployDryRunValidation 覆盖引用歧义、未关联、Host/目录/本地源非法。
func TestDeployDryRunValidation(t *testing.T) {
	dir, _ := writeDeployCLIFixture(t)
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{name: "未知项目", args: []string{"srv-1", "--project", "missing", "--dry-run"}, wantErr: "项目不存在"},
		{name: "未知服务器", args: []string{"missing", "--project", "p1", "--dry-run"}, wantErr: "服务器不存在"},
		{name: "项目未引用", args: []string{"srv-2", "--project", "p1", "--dry-run"}, wantErr: "没有引用"},
		{name: "Host 为空", args: []string{"srv-empty-host", "--project", "p2", "--dry-run"}, wantErr: "服务器目标不能为空"},
		{name: "远端目录为空", args: []string{"srv-empty-dir", "--project", "p3", "--dry-run"}, wantErr: "设置部署目标目录"},
		{name: "本地源缺失", args: []string{"srv-1", "--project", "p4", "--dry-run"}, wantErr: "本地内容必须是存在的目录"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
			code := Run(append([]string{"--data-dir", dir, "deploy"}, tt.args...), stdout, stderr)
			if code != 1 || !strings.Contains(stderr.String(), tt.wantErr) {
				t.Fatalf("code=%d，期望 1 和 %q；stderr=%s", code, tt.wantErr, stderr.String())
			}
			if stdout.Len() != 0 {
				t.Fatalf("校验失败不应输出计划：%s", stdout.String())
			}
		})
	}
}

// TestDeployDryRunAmbiguousNames 验证项目和服务器重名时要求使用 ID。
func TestDeployDryRunAmbiguousNames(t *testing.T) {
	dir, _ := writeDeployCLIFixture(t)
	store, err := storage.LoadReadOnly(dir)
	if err != nil {
		t.Fatal(err)
	}
	store.AddServer(domain.Server{ID: "srv-dup", Name: "production", Host: "dup.example.com", Dir: "/srv/dup"})
	project, err := store.Add(t.TempDir(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	store.Update(project.ID, func(project *domain.Project) {
		project.Servers = []domain.ProjectServer{{ServerID: "srv-1"}}
	})
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"srv-1", "--project", "demo", "--dry-run"},
		{"production", "--project", "p1", "--dry-run"},
	} {
		stderr := &bytes.Buffer{}
		code := Run(append([]string{"--data-dir", dir, "deploy"}, args...), &bytes.Buffer{}, stderr)
		if code != 1 || !strings.Contains(stderr.String(), "不唯一") {
			t.Fatalf("参数 %v 应报告歧义；code=%d stderr=%s", args, code, stderr.String())
		}
	}
}

// TestDeployWithoutDryRunRejectedBeforeDataAccess 验证真实部署在读取数据前以 2 拒绝。
func TestDeployWithoutDryRunRejectedBeforeDataAccess(t *testing.T) {
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	code := Run([]string{"--data-dir", filepath.Join(t.TempDir(), "missing"), "deploy", "s1", "--project", "p1"}, stdout, stderr)
	if code != 2 || !strings.Contains(stderr.String(), "真实部署尚未开放") {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
}

// TestDeployDryRunAllowedWhileAppRunning 验证只读预检不被 App 数据锁拒绝。
func TestDeployDryRunAllowedWhileAppRunning(t *testing.T) {
	dir, _ := writeDeployCLIFixture(t)
	store, err := storage.LoadForApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.ReleaseLock()
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	code := Run([]string{"--data-dir", dir, "deploy", "srv-1", "--project", "p1", "--dry-run"}, stdout, stderr)
	if code != 0 {
		t.Fatalf("App 运行时应允许只读预检：code=%d stderr=%s", code, stderr.String())
	}
}

// TestDeployPlanWriterFailure 验证输出错误不会被误报为参数错误。
func TestDeployPlanWriterFailure(t *testing.T) {
	dir, _ := writeDeployCLIFixture(t)
	code := Run([]string{"--data-dir", dir, "deploy", "srv-1", "--project", "p1", "--dry-run"},
		failingWriter{}, &bytes.Buffer{})
	if code != 1 {
		t.Fatalf("输出失败应返回 1，得到 %d", code)
	}
}

// writeDeployCLIFixture 创建包含合法及各类非法部署配置的临时数据目录。
//
// 返回：数据目录与 p1 的本地项目目录。
func writeDeployCLIFixture(t *testing.T) (dir, projectDir string) {
	t.Helper()
	dir = t.TempDir()
	projectDir = t.TempDir()
	if err := os.Mkdir(filepath.Join(projectDir, "dist"), 0o755); err != nil {
		t.Fatal(err)
	}
	store, err := storage.LoadReadOnly(dir)
	if err != nil {
		t.Fatal(err)
	}
	addProject := func(id, name, path string, refs ...domain.ProjectServer) {
		if path == "" {
			path = t.TempDir()
		}
		project, err := store.Add(path, name)
		if err != nil {
			t.Fatal(err)
		}
		store.Update(project.ID, func(project *domain.Project) {
			project.ID = id
			project.Path = path
			project.Servers = refs
		})
	}
	addProject("p1", "demo", projectDir, domain.ProjectServer{
		ServerID: "srv-1", Dir: "/srv/demo", Source: "dist", Build: "secret-build",
		Post: "secret-post", KeepReleases: 3,
	})
	addProject("p2", "empty-host", "", domain.ProjectServer{ServerID: "srv-empty-host", Dir: "/srv/x"})
	addProject("p3", "empty-dir", "", domain.ProjectServer{ServerID: "srv-empty-dir"})
	missingDir := t.TempDir()
	addProject("p4", "missing-source", missingDir, domain.ProjectServer{ServerID: "srv-1", Dir: "/srv/demo", Source: "missing"})
	store.AddServer(domain.Server{ID: "srv-1", Name: "production", Host: "example.com", User: "deploy"})
	store.AddServer(domain.Server{ID: "srv-2", Name: "unrelated", Host: "other.example.com", Dir: "/srv/other"})
	store.AddServer(domain.Server{ID: "srv-empty-host", Name: "empty-host"})
	store.AddServer(domain.Server{ID: "srv-empty-dir", Name: "empty-dir", Host: "dir.example.com"})
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	return dir, projectDir
}

// snapshotDataFiles 记录数据目录中的文件名、大小和内容摘要。
func snapshotDataFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := make(map[string]string, len(entries))
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		info, err := entry.Info()
		if err != nil {
			t.Fatal(err)
		}
		if entry.IsDir() {
			snapshot[entry.Name()] = "dir"
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		snapshot[entry.Name()] = string(data) + ":" + info.ModTime().String()
	}
	return snapshot
}

// assertDataFilesUnchanged 比较 dry-run 前后的数据目录，禁止新增锁、历史或备份。
func assertDataFilesUnchanged(t *testing.T, dir string, before map[string]string) {
	t.Helper()
	after := snapshotDataFiles(t, dir)
	if len(after) != len(before) {
		t.Fatalf("dry-run 改变了数据目录文件：before=%v after=%v", keysOf(before), keysOf(after))
	}
	for name, value := range before {
		if after[name] != value {
			t.Fatalf("文件 %s 被 dry-run 修改", name)
		}
	}
}

// keysOf 返回文件快照的文件名列表，仅用于失败信息。
func keysOf(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	return keys
}
