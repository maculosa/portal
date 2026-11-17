package storage

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cc.banmao.portal/portal/internal/domain"
)

// TestSaveLoadRoundTrip 验证「变更 → 保存 → 重新加载」后数据完整一致。
func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	p, err := s.Add(filepath.Join(dir, "demo"), "")
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	s.Update(p.ID, func(p *domain.Project) {
		p.Notes = "# 备注\n构建用 make"
		p.Description = "示例项目"
		p.Tags = []string{"go", "demo"}
	})
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatalf("Load again: %v", err)
	}
	got, ok := again.ByID(p.ID)
	if !ok {
		t.Fatalf("项目 %s 未随文件恢复", p.ID)
	}
	if got.Name != "demo" || got.Description != "示例项目" || got.Notes != "# 备注\n构建用 make" {
		t.Errorf("字段不一致: %+v", got)
	}
	if len(got.Tags) != 2 || got.Tags[0] != "go" {
		t.Errorf("标签不一致: %v", got.Tags)
	}
	if again.Warning() != "" {
		t.Errorf("正常文件不应有警告: %q", again.Warning())
	}
}

// TestLoadMissingFile 验证首次启动：目录里没有 portal.json 时得到空库且无错误。
func TestLoadMissingFile(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(s.Projects()) != 0 {
		t.Errorf("空库应有 0 个项目，得到 %d", len(s.Projects()))
	}
	if s.Settings().Editor != "code" {
		t.Errorf("默认编辑器应为 code，得到 %q", s.Settings().Editor)
	}
}

// TestLoadCorruptFile 验证损坏文件被备份为 .bak，并以空库降级启动。
func TestLoadCorruptFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, fileName)
	if err := os.WriteFile(path, []byte("{ 不是 JSON"), 0o644); err != nil {
		t.Fatal(err)
	}

	s, err := Load(dir)
	if err != nil {
		t.Fatalf("损坏文件应降级而不是报错: %v", err)
	}
	if s.Warning() == "" {
		t.Error("应记录损坏警告供界面提示")
	}
	if len(s.Projects()) != 0 {
		t.Errorf("降级后应为空库，得到 %d 个项目", len(s.Projects()))
	}
	backup, err := os.ReadFile(filepath.Join(dir, backupName))
	if err != nil {
		t.Fatalf("备份文件不存在: %v", err)
	}
	if string(backup) != "{ 不是 JSON" {
		t.Errorf("备份内容应为原始损坏内容，得到 %q", backup)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Error("损坏的 portal.json 应已被移走")
	}
}

// TestAddDuplicatePath 验证同路径（含尾部斜杠形式）不会重复添加。
func TestAddDuplicatePath(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	if _, err := s.Add(filepath.Join(dir, "proj"), ""); err != nil {
		t.Fatalf("第一次 Add: %v", err)
	}
	_, err := s.Add(filepath.Join(dir, "proj")+string(filepath.Separator), "")
	if !errors.Is(err, ErrDuplicatePath) {
		t.Fatalf("重复路径应返回 ErrDuplicatePath，得到 %v", err)
	}
	if len(s.Projects()) != 1 {
		t.Errorf("重复添加后应仍只有 1 个项目，得到 %d", len(s.Projects()))
	}
}

// TestUpdateRemoveTouch 验证修改、删除与选中时间记录。
func TestUpdateRemoveTouch(t *testing.T) {
	s, _ := Load(t.TempDir())
	p, _ := s.Add("/tmp/one", "One")

	if !s.Update(p.ID, func(p *domain.Project) { p.Name = "Renamed" }) {
		t.Fatal("Update 应命中已存在的 ID")
	}
	if got, _ := s.ByID(p.ID); got.Name != "Renamed" {
		t.Errorf("名称未更新: %q", got.Name)
	}
	if !s.Touch(p.ID) {
		t.Fatal("Touch 应命中已存在的 ID")
	}
	if got, _ := s.ByID(p.ID); got.LastOpenedAt.IsZero() {
		t.Error("Touch 应记录 LastOpenedAt")
	}
	if s.Update("不存在的 ID", func(*domain.Project) {}) {
		t.Error("Update 未命中时应返回 false")
	}
	if !s.Remove(p.ID) {
		t.Fatal("Remove 应命中已存在的 ID")
	}
	if len(s.Projects()) != 0 {
		t.Errorf("删除后应为空，得到 %d 个项目", len(s.Projects()))
	}
	if s.Remove(p.ID) {
		t.Error("Remove 未命中时应返回 false")
	}
}

// TestSaveLeavesNoTempFiles 验证原子写不留临时文件。
func TestSaveLeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	if _, err := s.Add(filepath.Join(dir, "p"), ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != fileName {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("目录应只含 %s，得到 %v", fileName, names)
	}
}

// TestBump 验证 Bump 只推进 UpdatedAt 时间戳。
func TestBump(t *testing.T) {
	s, _ := Load(t.TempDir())
	p, _ := s.Add("/tmp/bump", "")
	before := p.UpdatedAt
	time.Sleep(time.Millisecond) // 保证时间戳可分辨

	if !s.Bump(p.ID) {
		t.Fatal("Bump 应命中已存在的 ID")
	}
	if got, _ := s.ByID(p.ID); !got.UpdatedAt.After(before) {
		t.Errorf("UpdatedAt 应被推进：%v → %v", before, got.UpdatedAt)
	}
	if s.Bump("不存在的 ID") {
		t.Error("Bump 未命中时应返回 false")
	}
}

// TestSaveFailsWhenDirUnwritable 验证写盘失败会返回错误，而不是静默丢弃。
func TestSaveFailsWhenDirUnwritable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root 不受目录权限限制")
	}
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add(filepath.Join(dir, "p"), ""); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) // 让 t.TempDir 的清理能删掉目录

	if err := s.Save(); err == nil {
		t.Error("目录不可写时 Save 应返回错误")
	}
}

// TestGitBranchWidthSetting 验证分支面板宽度设置的往返。
func TestGitBranchWidthSetting(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Settings().GitBranchWidth; got != 0 {
		t.Errorf("未设置时宽度应为 0（表示用默认值），得到 %v", got)
	}
	s.SetGitBranchWidth(360)
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Settings().GitBranchWidth; got != 360 {
		t.Errorf("宽度未随文件恢复，得到 %v", got)
	}
}

// TestTaskRoundTrip 验证任务随项目保存与恢复。
func TestTaskRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Add(filepath.Join(dir, "proj"), "")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *domain.Project) {
		p.Tasks = []domain.Task{{
			ID:      NewID(),
			Name:    "启动开发服务",
			Command: "npm run dev",
			Dir:     "web",
			Env:     []string{"PORT=3000"},
		}}
	})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := again.ByID(p.ID)
	if !ok || len(got.Tasks) != 1 {
		t.Fatalf("任务未随文件恢复：%+v", got)
	}
	task := got.Tasks[0]
	if task.Name != "启动开发服务" || task.Command != "npm run dev" ||
		task.Dir != "web" || len(task.Env) != 1 || task.Env[0] != "PORT=3000" {
		t.Errorf("任务字段不一致：%+v", task)
	}
	if task.ID == "" {
		t.Error("任务应有稳定 ID")
	}
}

// TestTaskOmitEmpty 验证没有任务的项目不写出 tasks 键。
func TestTaskOmitEmpty(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add(filepath.Join(dir, "plain"), ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "tasks") {
		t.Errorf("空任务列表不应写出 tasks 键：%s", data)
	}
}

// TestServerRoundTrip 验证服务器与项目引用随文档保存与恢复。

func TestForwardCompatibleRead(t *testing.T) {
	dir := t.TempDir()
	data, _ := json.Marshal(map[string]any{
		"version":  99,
		"projects": []map[string]any{{"id": "abc", "name": "未来版本", "path": "/tmp/future"}},
	})
	if err := os.WriteFile(filepath.Join(dir, fileName), data, 0o644); err != nil {
		t.Fatal(err)
	}

	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(s.Projects()) != 1 || s.Projects()[0].Name != "未来版本" {
		t.Errorf("应读取到未来版本的项目: %+v", s.Projects())
	}
	if s.Settings().Editor != "code" {
		t.Errorf("缺失的编辑器设置应补默认值，得到 %q", s.Settings().Editor)
	}
}

// TestPinServer 验证置顶 / 取消服务器：写入 / 读回、空文件不落 pinnedAt 键。

// TestLinkOpenSettings 验证「应用内打开」与「自动填充」两个设置的默认值与读写。
func TestLinkOpenSettings(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if s.Settings().LinksInBrowser || s.Settings().AutoFillPassword {
		t.Fatalf("默认应为应用内打开（LinksInBrowser=false）且不自动填充：%+v", s.Settings())
	}
	s.SetLinksInBrowser(true)
	s.SetAutoFillPassword(true)
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatalf("Load again: %v", err)
	}
	if !again.Settings().LinksInBrowser {
		t.Error("LinksInBrowser 应随文件保存为 true")
	}
	if !again.Settings().AutoFillPassword {
		t.Error("AutoFillPassword 应随文件保存为 true")
	}
}

// TestLinkOpenSettingsOldFile 验证旧数据缺字段时按默认值处理：应用内打开、不自动填充。
func TestLinkOpenSettingsOldFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, fileName)
	data := []byte(`{"version":2,"settings":{"editor":"code"},"projects":[]}`)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if s.Settings().LinksInBrowser {
		t.Error("旧数据缺失 linksInBrowser 时应按应用内打开处理")
	}
	if s.Settings().AutoFillPassword {
		t.Error("旧数据缺失 autoFillPassword 时应保持关闭")
	}
}

func TestIndependentLinkSettingsMigration(t *testing.T) {
	for _, settings := range []string{
		`{"linksInBrowser":true}`,
		`{"linksInBrowser":true,"panelLinksInBrowser":false}`,
		`{"linksInBrowser":false,"panelLinksInBrowser":true}`,
		`{}`,
	} {
		t.Run(settings, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, fileName), []byte(`{"settings":`+settings+`}`), 0600); err != nil {
				t.Fatal(err)
			}
			s, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			wantPanel := settings == `{"linksInBrowser":true}` || settings == `{"linksInBrowser":false,"panelLinksInBrowser":true}`
			if s.Settings().PanelLinksInBrowser != wantPanel {
				t.Fatalf("旧设置迁移错误：%+v", s.Settings())
			}
			s.SetLinksInBrowser(true)
			s.SetPanelLinksInBrowser(false)
			if err := s.Save(); err != nil {
				t.Fatal(err)
			}
			again, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			if !again.Settings().LinksInBrowser || again.Settings().PanelLinksInBrowser {
				t.Fatal("独立 false 值不应在重启后被迁移覆盖")
			}
		})
	}
}
