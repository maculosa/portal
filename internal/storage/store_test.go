package storage

import (
	"cc.banmao.portal/portal/internal/domain"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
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
func TestServerRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := s.AddServer(domain.Server{
		Name: "生产 web 1",
		Host: "deploy@10.0.0.8",
		Port: 2202,
		User: "deploy",
		Dir:  "~/apps/portal",
	})
	p, err := s.Add(filepath.Join(dir, "proj"), "")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *domain.Project) {
		p.Servers = []domain.ProjectServer{{ServerID: srv.ID, Dir: "/srv/app"}}
	})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Servers()) != 1 {
		t.Fatalf("服务器未随文件恢复：%+v", again.Servers())
	}
	got := again.Servers()[0]
	if got.ID != srv.ID || got.Name != "生产 web 1" || got.Host != "deploy@10.0.0.8" ||
		got.Port != 2202 || got.User != "deploy" || got.Dir != "~/apps/portal" {
		t.Errorf("服务器字段不一致：%+v", got)
	}
	proj, ok := again.ByID(p.ID)
	if !ok || len(proj.Servers) != 1 {
		t.Fatalf("项目引用未随文件恢复：%+v", proj)
	}
	if ref := proj.Servers[0]; ref.ServerID != srv.ID || ref.Dir != "/srv/app" {
		t.Errorf("项目引用字段不一致：%+v", ref)
	}
}

// TestServerOmitEmpty 验证空字段与空清单不写出多余的键。
func TestServerOmitEmpty(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.AddServer(domain.Server{Name: "别名机", Host: "dev-box"}) // Port/User/Dir 均为空
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"port", "user", "dir", "remotePaneWidth"} {
		if strings.Contains(string(data), key) {
			t.Errorf("未设置的空字段不应写出 %q 键：%s", key, data)
		}
	}

	// 完全没有服务器时连 servers 键也不应出现。
	dir2 := t.TempDir()
	s2, _ := Load(dir2)
	if _, err := s2.Add(filepath.Join(dir2, "p"), ""); err != nil {
		t.Fatal(err)
	}
	if err := s2.Save(); err != nil {
		t.Fatal(err)
	}
	data2, err := os.ReadFile(filepath.Join(dir2, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data2), "servers") {
		t.Errorf("空服务器清单不应写出 servers 键：%s", data2)
	}
}

// TestRemoveServerClearsRefs 验证删除服务器会清理所有项目里的引用。
func TestRemoveServerClearsRefs(t *testing.T) {
	s, _ := Load(t.TempDir())
	srvA := s.AddServer(domain.Server{Name: "A", Host: "a"})
	srvB := s.AddServer(domain.Server{Name: "B", Host: "b"})
	// 指针在下一次增删后可能失效，先取出稳定 ID 再操作。
	idA, idB := srvA.ID, srvB.ID
	p1, _ := s.Add("/tmp/p1", "")
	p2, _ := s.Add("/tmp/p2", "")
	p1ID, p2ID := p1.ID, p2.ID
	s.Update(p1ID, func(p *domain.Project) {
		p.Servers = []domain.ProjectServer{{ServerID: idA}, {ServerID: idB}}
	})
	s.Update(p2ID, func(p *domain.Project) {
		p.Servers = []domain.ProjectServer{{ServerID: idA}}
	})

	if !s.RemoveServer(idA) {
		t.Fatal("RemoveServer 应命中已存在的 ID")
	}
	if len(s.Servers()) != 1 || s.Servers()[0].ID != idB {
		t.Errorf("删除后应只剩 B：%+v", s.Servers())
	}
	got1, _ := s.ByID(p1ID)
	if len(got1.Servers) != 1 || got1.Servers[0].ServerID != idB {
		t.Errorf("p1 应只留下 B 的引用：%+v", got1.Servers)
	}
	got2, _ := s.ByID(p2ID)
	if len(got2.Servers) != 0 {
		t.Errorf("p2 的引用应被清空：%+v", got2.Servers)
	}
	if _, ok := s.ServerByID(idA); ok {
		t.Error("被删除的服务器不应再能查到")
	}
	if s.RemoveServer("不存在的 ID") {
		t.Error("RemoveServer 未命中时应返回 false")
	}
}

// TestUpdateServer 验证就地修改服务器字段。
func TestUpdateServer(t *testing.T) {
	s, _ := Load(t.TempDir())
	srv := s.AddServer(domain.Server{Name: "旧名", Host: "old-host"})

	if !s.UpdateServer(srv.ID, func(srv *domain.Server) { srv.Name = "新名"; srv.Port = 22 }) {
		t.Fatal("UpdateServer 应命中已存在的 ID")
	}
	got, _ := s.ServerByID(srv.ID)
	if got.Name != "新名" || got.Port != 22 {
		t.Errorf("字段未更新：%+v", got)
	}
	if s.UpdateServer("不存在的 ID", func(*domain.Server) {}) {
		t.Error("UpdateServer 未命中时应返回 false")
	}
}

// TestRemotePaneWidthSetting 验证服务器页列表宽度设置的往返。
func TestRemotePaneWidthSetting(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Settings().RemotePaneWidth; got != 0 {
		t.Errorf("未设置时宽度应为 0（表示用默认值），得到 %v", got)
	}
	s.SetRemotePaneWidth(240)
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Settings().RemotePaneWidth; got != 240 {
		t.Errorf("宽度未随文件恢复，得到 %v", got)
	}
}

// TestServerNotesAndPanelsRoundTrip 验证备注与面板随文档保存与恢复。
func TestServerNotesAndPanelsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := s.AddServer(domain.Server{
		Name:  "生产 web 1",
		Host:  "dev-box",
		Notes: "# 备注\n面板到期 2026-12",
		Panels: []domain.Panel{
			{ID: NewID(), Kind: domain.PanelKindBT, Label: "宝塔", URL: "http://1.2.3.4:8888/abc", Account: "admin"},
			{ID: NewID(), Kind: domain.PanelKind1Panel, URL: "https://1.2.3.4:9999/entrance"},
		},
	})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := again.ServerByID(srv.ID)
	if !ok {
		t.Fatal("服务器未随文件恢复")
	}
	if got.Notes != "# 备注\n面板到期 2026-12" {
		t.Errorf("备注不一致：%q", got.Notes)
	}
	if len(got.Panels) != 2 {
		t.Fatalf("面板数量为 %d，期望 2：%+v", len(got.Panels), got.Panels)
	}
	if p := got.Panels[0]; p.ID == "" || p.Kind != domain.PanelKindBT || p.Label != "宝塔" ||
		p.URL != "http://1.2.3.4:8888/abc" || p.Account != "admin" {
		t.Errorf("第一个面板不一致：%+v", p)
	}
	if p := got.Panels[1]; p.Kind != domain.PanelKind1Panel || p.Label != "" || p.Account != "" {
		t.Errorf("第二个面板不一致：%+v", p)
	}
}

// TestServerNotesPanelsOmitEmpty 验证没有备注与面板时不写出对应键，
// 面板的空字段同样省略。
func TestServerNotesPanelsOmitEmpty(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	s.AddServer(domain.Server{Name: "干净机", Host: "dev-box"})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"notes", "panels"} {
		if strings.Contains(string(data), key) {
			t.Errorf("未设置的空字段不应写出 %q 键：%s", key, data)
		}
	}

	// 只有类型与 ID 的面板：可空字段不应写出。
	dir2 := t.TempDir()
	s2, _ := Load(dir2)
	s2.AddServer(domain.Server{Name: "面板机", Host: "dev-box", Panels: []domain.Panel{{ID: NewID(), Kind: domain.PanelKindBT}}})
	if err := s2.Save(); err != nil {
		t.Fatal(err)
	}
	data2, err := os.ReadFile(filepath.Join(dir2, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data2), "panels") || !strings.Contains(string(data2), domain.PanelKindBT) {
		t.Fatalf("面板应被写出：%s", data2)
	}
	for _, key := range []string{"label", "url", "account"} {
		if strings.Contains(string(data2), key) {
			t.Errorf("面板的空字段不应写出 %q 键：%s", key, data2)
		}
	}
}

// TestServerAssetFieldsRoundTrip 验证资产信息（厂商 / 地区 / 公司 / 标签 / 配置）随文档保存与恢复。
func TestServerAssetFieldsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	spec := domain.ServerSpec{CPU: "2", Memory: "4", Disk: "80", Bandwidth: "5", OS: "CentOS 7.9", Expiry: "2026-12-31"}
	srv := s.AddServer(domain.Server{
		Name: "生产 web 1", Host: "8.140.53.83",
		Vendor: "阿里云", Region: "华东1（杭州）", Company: "宸阳",
		Tags: []string{"生产", "核心"}, Spec: spec, Status: domain.ServerStatusMaintenance,
	})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := again.ServerByID(srv.ID)
	if !ok {
		t.Fatal("服务器未随文件恢复")
	}
	if got.Vendor != "阿里云" || got.Region != "华东1（杭州）" || got.Company != "宸阳" {
		t.Errorf("资产文本字段不一致：%+v", got)
	}
	if len(got.Tags) != 2 || got.Tags[0] != "生产" || got.Tags[1] != "核心" {
		t.Errorf("标签不一致：%q", got.Tags)
	}
	if got.Spec != spec {
		t.Errorf("配置规格不一致：%+v", got.Spec)
	}
	if got.Status != domain.ServerStatusMaintenance {
		t.Errorf("状态不一致：%q", got.Status)
	}
}

// TestServerAssetOmitEmpty 验证资产信息全空时不写出对应键。
func TestServerAssetOmitEmpty(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	s.AddServer(domain.Server{Name: "干净机", Host: "dev-box"})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"vendor", "region", "company", "tags", "spec", "status"} {
		if strings.Contains(string(data), key) {
			t.Errorf("未设置的资产字段不应写出 %q 键：%s", key, data)
		}
	}
}

// TestProjectServerDeployParamsRoundTrip 验证部署参数随文档保存与恢复。
func TestProjectServerDeployParamsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := s.AddServer(domain.Server{Name: "生产", Host: "dev-box"})
	sid := srv.ID
	p, err := s.Add(filepath.Join(dir, "proj"), "")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *domain.Project) {
		p.Servers = []domain.ProjectServer{{
			ServerID: sid, Dir: "/srv/app",
			Build: "npm run build", Source: "dist",
			Excludes:         []string{"node_modules", "*.log"},
			DeleteExtraneous: true,
			Post:             "systemctl --user restart portal",
		}}
	})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	proj, ok := again.ByID(p.ID)
	if !ok || len(proj.Servers) != 1 {
		t.Fatalf("引用未随文件恢复：%+v", proj)
	}
	ref := proj.Servers[0]
	if ref.Build != "npm run build" || ref.Source != "dist" || !ref.DeleteExtraneous ||
		ref.Post != "systemctl --user restart portal" {
		t.Errorf("部署字段不一致：%+v", ref)
	}
	if len(ref.Excludes) != 2 || ref.Excludes[0] != "node_modules" {
		t.Errorf("排除规则不一致：%v", ref.Excludes)
	}
}

// TestProjectServerDeployOmitEmpty 验证未配置部署参数时不写出对应键。
func TestProjectServerDeployOmitEmpty(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	srv := s.AddServer(domain.Server{Name: "生产", Host: "dev-box"})
	p, err := s.Add(filepath.Join(dir, "proj"), "")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *domain.Project) {
		p.Servers = []domain.ProjectServer{{ServerID: srv.ID, Dir: "/srv/app"}}
	})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"build", "source", "excludes", "deleteExtraneous", "post"} {
		if strings.Contains(string(data), key) {
			t.Errorf("未配置的部署参数不应写出 %q 键：%s", key, data)
		}
	}
}

// TestAccountLibraryRoundTrip 验证全局账号库与项目引用（含子目录）随文档保存与恢复。
func TestAccountLibraryRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := s.AddServer(domain.Server{Name: "生产 web 1", Host: "dev-box"})
	p, err := s.Add(filepath.Join(dir, "proj"), "")
	if err != nil {
		t.Fatal(err)
	}
	creds := []domain.Credential{
		{ID: NewID(), Account: "admin", Notes: "仅后台使用"},
		{ID: NewID()},
		{ID: NewID(), Account: "只读"},
	}
	acc1 := s.AddAccount(domain.Account{Name: "前台", URL: "https://admin.example.com",
		Credentials: creds, ServerID: srv.ID})
	acc2 := s.AddAccount(domain.Account{Name: "宝塔"})
	if !s.AddAccountRef(p.ID, acc1.ID) || !s.AddAccountRef(p.ID, acc2.ID) {
		t.Fatal("引用账号失败")
	}
	if ref, ok := s.AccountRef(p.ID, acc1.ID); ok {
		ref.Dir = "apps/admin"
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	accs := again.Accounts()
	if len(accs) != 2 {
		t.Fatalf("账号未随文件恢复：%+v", accs)
	}
	first := accs[0]
	if first.ID != acc1.ID || first.Name != "前台" || first.URL != "https://admin.example.com" ||
		first.ServerID != srv.ID {
		t.Errorf("第一个账号不一致：%+v", first)
	}
	got := first.Credentials
	if len(got) != 3 {
		t.Fatalf("凭据数量为 %d，期望 3：%+v", len(got), got)
	}
	for i, want := range creds {
		if got[i].ID != want.ID || got[i].Account != want.Account || got[i].Notes != want.Notes {
			t.Errorf("第 %d 条凭据不一致：%+v，期望 %+v", i+1, got[i], want)
		}
		if got[i].SecretRef != "" {
			t.Errorf("新凭据不应写出 SecretRef：%+v", got[i])
		}
	}

	proj, ok := again.ByID(p.ID)
	if !ok || len(proj.Accounts) != 2 {
		t.Fatalf("引用未随文件恢复：%+v", proj)
	}
	if ref := proj.Accounts[0]; ref.AccountID != acc1.ID || ref.Dir != "apps/admin" {
		t.Errorf("第一条引用（含子目录）不一致：%+v", ref)
	}
	if ref := proj.Accounts[1]; ref.AccountID != acc2.ID || ref.Dir != "" {
		t.Errorf("第二条引用不一致：%+v", ref)
	}

	// 空字段省略：第二条账号只写出 id 与 name（url / credentials / serverId / secretRef 都不写）
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Accounts []map[string]any `json:"accounts"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw.Accounts) != 2 {
		t.Fatalf("顶层账号库应写出 2 条：%s", data)
	}
	for _, key := range []string{"url", "credentials", "serverId"} {
		if _, ok := raw.Accounts[1][key]; ok {
			t.Errorf("空账号不应写出 %s 键：%s", key, data)
		}
	}
	if strings.Contains(string(data), "secretRef") {
		t.Errorf("新凭据不应写出 secretRef 键：%s", data)
	}
}

// TestAccountLibraryMigrationV1 验证 v1 文件装载时把项目下的账号提升进全局账号库：
// 项目改建引用（保留子目录）、旧单账号与既有凭据记下旧钥匙串引用名、版本升到 2。
func TestAccountLibraryMigrationV1(t *testing.T) {
	dir := t.TempDir()
	legacy := `{
	  "version": 1,
	  "settings": {"editor": "code"},
	  "projects": [
	    {"id": "p1", "name": "一号", "path": "/tmp/p1", "accounts": [
	      {"id": "a1", "name": "前台", "url": "https://admin.example.com", "account": "admin",
	       "serverId": "srv1", "dir": "apps/admin"},
	      {"id": "a2", "name": "宝塔", "credentials": [{"id": "c1", "account": "ops", "notes": "只读"}]}
	    ]},
	    {"id": "p2", "name": "二号", "path": "/tmp/p2", "accounts": [
	      {"id": "a3", "name": "工行", "dir": "apps/bank", "credentials": [{"id": "c2", "account": "abc"}]}
	    ]},
	    {"id": "p3", "name": "没账号", "path": "/tmp/p3"}
	  ]
	}`
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}

	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	accs := s.Accounts()
	if len(accs) != 3 {
		t.Fatalf("应提升出 3 个账号：%+v", accs)
	}
	// a1：旧单账号字段迁成凭据（ID 沿用账号 ID），域名与服务器原样保留
	a1, ok := s.AccountByID("a1")
	if !ok || a1.Name != "前台" || a1.URL != "https://admin.example.com" || a1.ServerID != "srv1" {
		t.Fatalf("a1 不一致：%+v", a1)
	}
	if len(a1.Credentials) != 1 {
		t.Fatalf("a1 应迁移出 1 条凭据：%+v", a1.Credentials)
	}
	if cred := a1.Credentials[0]; cred.ID != "a1" || cred.Account != "admin" ||
		cred.SecretRef != "project:p1:account:a1" {
		t.Errorf("a1 的凭据应沿用旧引用名：%+v", cred)
	}
	// a2：既有凭据同样记下旧引用名
	a2, _ := s.AccountByID("a2")
	if len(a2.Credentials) != 1 || a2.Credentials[0].SecretRef != "project:p1:account:c1" {
		t.Errorf("a2 的凭据应沿用旧引用名：%+v", a2.Credentials)
	}
	// 项目侧引用：保留各自子目录与顺序；没有旧账号的项目为空
	p1, _ := s.ByID("p1")
	if len(p1.Accounts) != 2 || p1.Accounts[0].AccountID != "a1" || p1.Accounts[0].Dir != "apps/admin" ||
		p1.Accounts[1].AccountID != "a2" || p1.Accounts[1].Dir != "" {
		t.Errorf("p1 的引用不一致：%+v", p1.Accounts)
	}
	p2, _ := s.ByID("p2")
	if len(p2.Accounts) != 1 || p2.Accounts[0].AccountID != "a3" || p2.Accounts[0].Dir != "apps/bank" {
		t.Errorf("p2 的引用不一致：%+v", p2.Accounts)
	}
	if p3, _ := s.ByID("p3"); len(p3.Accounts) != 0 {
		t.Errorf("没有旧账号的项目不应有引用：%+v", p3.Accounts)
	}
	if s.doc.Version != domain.Version {
		t.Errorf("迁移后版本应为 %d，得到 %d", domain.Version, s.doc.Version)
	}

	// 保存后为新结构：顶层账号库写出，项目下是引用（accountId），不再有凭据对象
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Version  int              `json:"version"`
		Accounts []map[string]any `json:"accounts"`
		Projects []struct {
			Accounts []map[string]any `json:"accounts"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Version != domain.Version || len(doc.Accounts) != 3 {
		t.Fatalf("保存后应为 v%d 且写出 3 个账号：%s", domain.Version, data)
	}
	ref := doc.Projects[0].Accounts[0]
	if ref["accountId"] != "a1" || ref["dir"] != "apps/admin" {
		t.Errorf("项目下应写出引用：%s", data)
	}
	if _, ok := ref["credentials"]; ok {
		t.Errorf("项目下不应再写出凭据：%s", data)
	}
}

// TestAccountPinRoundTrip 验证账号置顶时间随文档保存与恢复，取消置顶后不再写出。
func TestAccountPinRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	acc := s.AddAccount(domain.Account{Name: "前台"})
	if s.PinAccount("missing") {
		t.Error("置顶不存在的账号应返回 false")
	}
	if !s.PinAccount(acc.ID) {
		t.Fatal("置顶应成功")
	}
	if got, _ := s.AccountByID(acc.ID); got.PinnedAt.IsZero() {
		t.Error("置顶应记下时间")
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, _ := Load(dir)
	got, ok := again.AccountByID(acc.ID)
	if !ok || got.PinnedAt.IsZero() {
		t.Fatalf("置顶状态应随文件恢复：%+v", got)
	}
	if !again.UnpinAccount(acc.ID) {
		t.Fatal("取消置顶应成功")
	}
	if got, _ := again.AccountByID(acc.ID); !got.PinnedAt.IsZero() {
		t.Errorf("取消置顶应清掉时间：%+v", got.PinnedAt)
	}
	if err := again.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "pinnedAt") {
		t.Errorf("未置顶时不应写出 pinnedAt 键：%s", data)
	}
}

// accountOrder 取出账号库的 ID 顺序（顺序类用例共用）。
func accountOrder(s *Store) []string {
	ids := make([]string, 0, len(s.Accounts()))
	for _, acc := range s.Accounts() {
		ids = append(ids, acc.ID)
	}
	return ids
}

// TestPinAccountMovesToFront 验证置顶把账号移到库首：其余账号保持相对顺序，
// 且新置顶的仍在最前（最近置顶优先）；顺序随文件保存与恢复。
func TestPinAccountMovesToFront(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	s.AddAccount(domain.Account{ID: "a", Name: "A"})
	s.AddAccount(domain.Account{ID: "b", Name: "B"})
	s.AddAccount(domain.Account{ID: "c", Name: "C"})

	if !s.PinAccount("c") {
		t.Fatal("置顶应成功")
	}
	if got := accountOrder(s); !slices.Equal(got, []string{"c", "a", "b"}) {
		t.Errorf("置顶后顺序应为 c,a,b：%v", got)
	}
	if !s.PinAccount("b") {
		t.Fatal("再次置顶应成功")
	}
	if got := accountOrder(s); !slices.Equal(got, []string{"b", "c", "a"}) {
		t.Errorf("最近置顶的应排在最前：%v", got)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	again, _ := Load(dir)
	if got := accountOrder(again); !slices.Equal(got, []string{"b", "c", "a"}) {
		t.Errorf("顺序应随文件恢复：%v", got)
	}
}

// TestSetAccountOrder 验证按 ID 序列重排账号库：合法序列落盘，非法序列拒绝且不改动。
func TestSetAccountOrder(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	s.AddAccount(domain.Account{ID: "a", Name: "A"})
	s.AddAccount(domain.Account{ID: "b", Name: "B"})
	s.AddAccount(domain.Account{ID: "c", Name: "C"})

	if s.SetAccountOrder([]string{"a", "b"}) {
		t.Error("数量不一致应拒绝")
	}
	if s.SetAccountOrder([]string{"a", "b", "x"}) {
		t.Error("未知 ID 应拒绝")
	}
	if s.SetAccountOrder([]string{"a", "a", "c"}) {
		t.Error("重复 ID 应拒绝")
	}
	if got := accountOrder(s); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("拒绝时不应改动顺序：%v", got)
	}

	if !s.SetAccountOrder([]string{"c", "a", "b"}) {
		t.Fatal("合法序列应重排成功")
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	again, _ := Load(dir)
	if got := accountOrder(again); !slices.Equal(got, []string{"c", "a", "b"}) {
		t.Errorf("顺序应随文件恢复：%v", got)
	}
}

// projectOrder 取出项目清单的 ID 顺序（项目顺序类用例共用）。
func projectOrder(s *Store) []string {
	ids := make([]string, 0, len(s.Projects()))
	for _, p := range s.Projects() {
		ids = append(ids, p.ID)
	}
	return ids
}

// addProjects 往库里按顺序添加几个项目并返回它们的 ID（顺序类用例共用）。
func addProjects(t *testing.T, s *Store, dir string, names ...string) []string {
	t.Helper()
	ids := make([]string, 0, len(names))
	for _, name := range names {
		p, err := s.Add(filepath.Join(dir, name), name)
		if err != nil {
			t.Fatalf("Add(%s): %v", name, err)
		}
		ids = append(ids, p.ID)
	}
	return ids
}

// TestPinProjectMovesToFront 验证项目置顶：移到清单最前、其余保持相对顺序、
// 顺序随文件保存与恢复，取消置顶只清标记。
func TestPinProjectMovesToFront(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	ids := addProjects(t, s, dir, "a", "b", "c")

	if s.PinProject("missing") {
		t.Error("置顶不存在的项目应返回 false")
	}
	if !s.PinProject(ids[2]) {
		t.Fatal("置顶应成功")
	}
	if got := projectOrder(s); !slices.Equal(got, []string{ids[2], ids[0], ids[1]}) {
		t.Errorf("置顶后顺序应为 c,a,b：%v", got)
	}
	if got, _ := s.ByID(ids[2]); got.PinnedAt.IsZero() {
		t.Error("置顶应记下时间")
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, _ := Load(dir)
	if got := projectOrder(again); !slices.Equal(got, []string{ids[2], ids[0], ids[1]}) {
		t.Errorf("顺序应随文件恢复：%v", got)
	}
	if !again.UnpinProject(ids[2]) {
		t.Fatal("取消置顶应成功")
	}
	if got, _ := again.ByID(ids[2]); !got.PinnedAt.IsZero() {
		t.Errorf("取消置顶应清掉时间：%+v", got.PinnedAt)
	}
	if got := projectOrder(again); !slices.Equal(got, []string{ids[2], ids[0], ids[1]}) {
		t.Errorf("取消置顶不应改变顺序：%v", got)
	}
}

// TestSetProjectOrder 验证按 ID 序列重排项目清单：合法序列落盘，非法序列拒绝且不改动。
func TestSetProjectOrder(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	ids := addProjects(t, s, dir, "a", "b", "c")

	if s.SetProjectOrder(ids[:2]) {
		t.Error("数量不一致应拒绝")
	}
	if s.SetProjectOrder([]string{ids[0], ids[1], "x"}) {
		t.Error("未知 ID 应拒绝")
	}
	if s.SetProjectOrder([]string{ids[0], ids[0], ids[2]}) {
		t.Error("重复 ID 应拒绝")
	}
	if got := projectOrder(s); !slices.Equal(got, ids) {
		t.Errorf("拒绝时不应改动顺序：%v", got)
	}

	if !s.SetProjectOrder([]string{ids[2], ids[0], ids[1]}) {
		t.Fatal("合法序列应重排成功")
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	again, _ := Load(dir)
	if got := projectOrder(again); !slices.Equal(got, []string{ids[2], ids[0], ids[1]}) {
		t.Errorf("顺序应随文件恢复：%v", got)
	}
}

// TestOwnerList 验证归属清单的增删、去重与引用计数，以及项目归属的保存往返
// （移除清单条目不清洗已有数据）。
func TestOwnerList(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	if s.AddOwner("  ") || s.AddOwner("") {
		t.Error("空名不应加入清单")
	}
	if !s.AddOwner(" 宸阳 ") {
		t.Fatal("添加应成功（去首尾空白）")
	}
	if !s.AddOwner("跃莱") {
		t.Fatal("添加应成功")
	}
	if s.AddOwner("宸阳") {
		t.Error("重名不应再次加入")
	}
	if got := s.Owners(); !slices.Equal(got, []string{"宸阳", "跃莱"}) {
		t.Fatalf("清单不符：%v", got)
	}

	ids := addProjects(t, s, dir, "a", "b")
	s.Update(ids[0], func(p *domain.Project) { p.Owner = "宸阳" })
	srv := s.AddServer(domain.Server{Name: "s1", Host: "h", Company: "宸阳"})
	if pj, sv := s.OwnerUsage("宸阳"); pj != 1 || sv != 1 {
		t.Errorf("引用计数不符：项目 %d 服务器 %d", pj, sv)
	}
	if pj, sv := s.OwnerUsage("不存在"); pj != 0 || sv != 0 {
		t.Errorf("未使用应为 0：%d / %d", pj, sv)
	}

	if !s.RemoveOwner("跃莱") || s.RemoveOwner("跃莱") {
		t.Error("移除应成功一次、第二次返回 false")
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	again, _ := Load(dir)
	if got := again.Owners(); !slices.Equal(got, []string{"宸阳"}) {
		t.Errorf("清单应随文件恢复：%v", got)
	}
	if got, _ := again.ByID(ids[0]); got.Owner != "宸阳" {
		t.Errorf("项目归属应随文件恢复：%q", got.Owner)
	}

	// 移除仍被使用的条目：已有数据保留原值，不清洗
	if !again.RemoveOwner("宸阳") {
		t.Fatal("移除应成功")
	}
	if got, _ := again.ByID(ids[0]); got.Owner != "宸阳" {
		t.Errorf("移除条目不应清洗项目上的值：%q", got.Owner)
	}
	if got, _ := again.ServerByID(srv.ID); got.Company != "宸阳" {
		t.Errorf("移除条目不应清洗服务器上的值：%q", got.Company)
	}
}

// TestAccountRefAPI 验证引用的增删、幂等、计数与删除账号时的引用清理。
func TestAccountRefAPI(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	p1, err := s.Add(filepath.Join(dir, "p1"), "")
	if err != nil {
		t.Fatal(err)
	}
	p2, err := s.Add(filepath.Join(dir, "p2"), "")
	if err != nil {
		t.Fatal(err)
	}
	acc := s.AddAccount(domain.Account{Name: "前台"})
	if !s.AddAccountRef(p1.ID, acc.ID) {
		t.Fatal("添加引用失败")
	}
	if !s.AddAccountRef(p1.ID, acc.ID) {
		t.Error("重复添加应幂等并返回 true")
	}
	if s.AccountRefCount(acc.ID) != 1 {
		t.Errorf("引用计数应为 1，得到 %d", s.AccountRefCount(acc.ID))
	}
	s.AddAccountRef(p2.ID, acc.ID)
	if s.AccountRefCount(acc.ID) != 2 {
		t.Errorf("引用计数应为 2，得到 %d", s.AccountRefCount(acc.ID))
	}
	if ref, ok := s.AccountRef(p1.ID, acc.ID); !ok || ref.AccountID != acc.ID {
		t.Errorf("应取到引用指针：%+v", ref)
	}
	if !s.RemoveAccountRef(p1.ID, acc.ID) {
		t.Error("移除引用应返回 true")
	}
	if s.RemoveAccountRef(p1.ID, acc.ID) {
		t.Error("未引用时移除应返回 false")
	}

	// 删除账号：清理所有项目里的引用
	if !s.RemoveAccount(acc.ID) {
		t.Fatal("删除账号失败")
	}
	if s.RemoveAccount(acc.ID) {
		t.Error("重复删除应返回 false")
	}
	if _, ok := s.AccountByID(acc.ID); ok {
		t.Error("账号应已删除")
	}
	if s.AccountRefCount(acc.ID) != 0 {
		t.Errorf("删除后引用计数应为 0，得到 %d", s.AccountRefCount(acc.ID))
	}
	p, _ := s.ByID(p2.ID)
	if len(p.Accounts) != 0 {
		t.Errorf("删除账号应清理项目引用：%+v", p.Accounts)
	}
}

// TestAccountPaneWidthSetting 验证账号页列表宽度设置的往返。
func TestAccountPaneWidthSetting(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Settings().AccountPaneWidth; got != 0 {
		t.Errorf("未设置时宽度应为 0（表示用默认值），得到 %v", got)
	}
	s.SetAccountPaneWidth(260)
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Settings().AccountPaneWidth; got != 260 {
		t.Errorf("宽度未随文件恢复，得到 %v", got)
	}
}

// TestForwardCompatibleRead 验证更高版本的文件仍能读取，且缺失字段被补齐。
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
func TestPinServer(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	srv := s.AddServer(domain.Server{Name: "web1"})
	if s.PinServer("missing") {
		t.Error("置顶不存在的服务器应返回 false")
	}
	if !s.PinServer(srv.ID) {
		t.Fatal("置顶应成功")
	}
	if got, _ := s.ServerByID(srv.ID); got.PinnedAt.IsZero() {
		t.Error("置顶应记下时间")
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, _ := Load(dir)
	got, ok := again.ServerByID(srv.ID)
	if !ok || got.PinnedAt.IsZero() {
		t.Fatalf("置顶状态应随文件恢复：%+v", got)
	}
	if !again.UnpinServer(srv.ID) {
		t.Fatal("取消置顶应成功")
	}
	if got, _ := again.ServerByID(srv.ID); !got.PinnedAt.IsZero() {
		t.Errorf("取消置顶应清掉时间：%+v", got.PinnedAt)
	}
	if err := again.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "pinnedAt") {
		t.Errorf("未置顶时不应写出 pinnedAt 键：%s", data)
	}
}

// serverOrder 取出服务器库的 ID 顺序（顺序类用例共用）。
func serverOrder(s *Store) []string {
	ids := make([]string, 0, len(s.Servers()))
	for _, srv := range s.Servers() {
		ids = append(ids, srv.ID)
	}
	return ids
}

// TestPinServerMovesToFront 验证置顶把服务器移到库首：其余服务器保持相对顺序，
// 且新置顶的仍在最前（最近置顶优先）；顺序随文件保存与恢复。
func TestPinServerMovesToFront(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	s.AddServer(domain.Server{ID: "a", Name: "A"})
	s.AddServer(domain.Server{ID: "b", Name: "B"})
	s.AddServer(domain.Server{ID: "c", Name: "C"})

	if !s.PinServer("c") {
		t.Fatal("置顶应成功")
	}
	if got := serverOrder(s); !slices.Equal(got, []string{"c", "a", "b"}) {
		t.Errorf("置顶后顺序应为 c,a,b：%v", got)
	}
	if !s.PinServer("b") {
		t.Fatal("再次置顶应成功")
	}
	if got := serverOrder(s); !slices.Equal(got, []string{"b", "c", "a"}) {
		t.Errorf("最近置顶的应排在最前：%v", got)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, _ := Load(dir)
	if got := serverOrder(again); !slices.Equal(got, []string{"b", "c", "a"}) {
		t.Errorf("顺序应随文件恢复：%v", got)
	}
}

// TestSetServerOrder 验证按 ID 序列重排服务器；非法序列被拒绝且不改动。
func TestSetServerOrder(t *testing.T) {
	s, _ := Load(t.TempDir())
	s.AddServer(domain.Server{ID: "a", Name: "A"})
	s.AddServer(domain.Server{ID: "b", Name: "B"})
	s.AddServer(domain.Server{ID: "c", Name: "C"})

	if !s.SetServerOrder([]string{"c", "b", "a"}) {
		t.Fatal("合法重排应成功")
	}
	if got := serverOrder(s); !slices.Equal(got, []string{"c", "b", "a"}) {
		t.Errorf("重排后顺序应为 c,b,a：%v", got)
	}
	if s.SetServerOrder([]string{"a", "b"}) {
		t.Error("数量不匹配应拒绝")
	}
	if s.SetServerOrder([]string{"a", "b", "x"}) {
		t.Error("未知 ID 应拒绝")
	}
	if got := serverOrder(s); !slices.Equal(got, []string{"c", "b", "a"}) {
		t.Errorf("失败的重排不应改变现有顺序：%v", got)
	}
}

// TestServerRefCount 验证服务器引用计数：跨多个项目引用正确、删除服务器时清理干净。
func TestServerRefCount(t *testing.T) {
	s, _ := Load(t.TempDir())
	srv := s.AddServer(domain.Server{ID: "srv1", Name: "web"})

	// 直接往文档里加两个项目（测试辅助，不走 UI Add）。
	p1 := domain.Project{ID: "p1", Name: "P1", Path: "/tmp/p1"}
	p2 := domain.Project{ID: "p2", Name: "P2", Path: "/tmp/p2"}
	s.doc.Projects = append(s.doc.Projects, p1, p2)

	// 空库不应有人引用。
	if n := s.ServerRefCount(srv.ID); n != 0 {
		t.Errorf("无引用时应为 0，得到 %d", n)
	}
	// p1 引用一次。
	s.doc.Projects[0].Servers = []domain.ProjectServer{{ServerID: srv.ID}}
	if n := s.ServerRefCount(srv.ID); n != 1 {
		t.Errorf("应被 1 个项目引用，得到 %d", n)
	}
	// p2 也引用一次，总数为 2。
	s.doc.Projects[1].Servers = []domain.ProjectServer{{ServerID: srv.ID}}
	if n := s.ServerRefCount(srv.ID); n != 2 {
		t.Errorf("应被 2 个项目引用，得到 %d", n)
	}
	// 删除服务器后引用一并清理。
	s.RemoveServer(srv.ID)
	if slices.ContainsFunc(s.doc.Projects[0].Servers, func(r domain.ProjectServer) bool { return r.ServerID == srv.ID }) {
		t.Error("删除服务器应清理 p1 的引用")
	}
	if slices.ContainsFunc(s.doc.Projects[1].Servers, func(r domain.ProjectServer) bool { return r.ServerID == srv.ID }) {
		t.Error("删除服务器应清理 p2 的引用")
	}
}
