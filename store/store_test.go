package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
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
	s.Update(p.ID, func(p *Project) {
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

	if !s.Update(p.ID, func(p *Project) { p.Name = "Renamed" }) {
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
	if s.Update("不存在的 ID", func(*Project) {}) {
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
	s.Update(p.ID, func(p *Project) {
		p.Tasks = []Task{{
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
	srv := s.AddServer(Server{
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
	s.Update(p.ID, func(p *Project) {
		p.Servers = []ProjectServer{{ServerID: srv.ID, Dir: "/srv/app"}}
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
	s.AddServer(Server{Name: "别名机", Host: "dev-box"}) // Port/User/Dir 均为空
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
	srvA := s.AddServer(Server{Name: "A", Host: "a"})
	srvB := s.AddServer(Server{Name: "B", Host: "b"})
	// 指针在下一次增删后可能失效，先取出稳定 ID 再操作。
	idA, idB := srvA.ID, srvB.ID
	p1, _ := s.Add("/tmp/p1", "")
	p2, _ := s.Add("/tmp/p2", "")
	p1ID, p2ID := p1.ID, p2.ID
	s.Update(p1ID, func(p *Project) {
		p.Servers = []ProjectServer{{ServerID: idA}, {ServerID: idB}}
	})
	s.Update(p2ID, func(p *Project) {
		p.Servers = []ProjectServer{{ServerID: idA}}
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
	srv := s.AddServer(Server{Name: "旧名", Host: "old-host"})

	if !s.UpdateServer(srv.ID, func(srv *Server) { srv.Name = "新名"; srv.Port = 22 }) {
		t.Fatal("UpdateServer 应命中已存在的 ID")
	}
	got, _ := s.ServerByID(srv.ID)
	if got.Name != "新名" || got.Port != 22 {
		t.Errorf("字段未更新：%+v", got)
	}
	if s.UpdateServer("不存在的 ID", func(*Server) {}) {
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
	srv := s.AddServer(Server{
		Name:  "生产 web 1",
		Host:  "dev-box",
		Notes: "# 备注\n面板到期 2026-12",
		Panels: []Panel{
			{ID: NewID(), Kind: PanelKindBT, Label: "宝塔", URL: "http://1.2.3.4:8888/abc", Account: "admin"},
			{ID: NewID(), Kind: PanelKind1Panel, URL: "https://1.2.3.4:9999/entrance"},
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
	if p := got.Panels[0]; p.ID == "" || p.Kind != PanelKindBT || p.Label != "宝塔" ||
		p.URL != "http://1.2.3.4:8888/abc" || p.Account != "admin" {
		t.Errorf("第一个面板不一致：%+v", p)
	}
	if p := got.Panels[1]; p.Kind != PanelKind1Panel || p.Label != "" || p.Account != "" {
		t.Errorf("第二个面板不一致：%+v", p)
	}
}

// TestServerNotesPanelsOmitEmpty 验证没有备注与面板时不写出对应键，
// 面板的空字段同样省略。
func TestServerNotesPanelsOmitEmpty(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	s.AddServer(Server{Name: "干净机", Host: "dev-box"})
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
	s2.AddServer(Server{Name: "面板机", Host: "dev-box", Panels: []Panel{{ID: NewID(), Kind: PanelKindBT}}})
	if err := s2.Save(); err != nil {
		t.Fatal(err)
	}
	data2, err := os.ReadFile(filepath.Join(dir2, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data2), "panels") || !strings.Contains(string(data2), PanelKindBT) {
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
	spec := ServerSpec{CPU: "2", Memory: "4", Disk: "80", Bandwidth: "5", OS: "CentOS 7.9", Expiry: "2026-12-31"}
	srv := s.AddServer(Server{
		Name: "生产 web 1", Host: "8.140.53.83",
		Vendor: "阿里云", Region: "华东1（杭州）", Company: "宸阳",
		Tags: []string{"生产", "核心"}, Spec: spec, Status: ServerStatusMaintenance,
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
	if got.Status != ServerStatusMaintenance {
		t.Errorf("状态不一致：%q", got.Status)
	}
}

// TestServerAssetOmitEmpty 验证资产信息全空时不写出对应键。
func TestServerAssetOmitEmpty(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	s.AddServer(Server{Name: "干净机", Host: "dev-box"})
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
	srv := s.AddServer(Server{Name: "生产", Host: "dev-box"})
	sid := srv.ID
	p, err := s.Add(filepath.Join(dir, "proj"), "")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *Project) {
		p.Servers = []ProjectServer{{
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
	srv := s.AddServer(Server{Name: "生产", Host: "dev-box"})
	p, err := s.Add(filepath.Join(dir, "proj"), "")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *Project) {
		p.Servers = []ProjectServer{{ServerID: srv.ID, Dir: "/srv/app"}}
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

// TestProjectAccountsRoundTrip 验证服务账号（含凭据、指向的服务器与子目录）随文档保存与恢复。
func TestProjectAccountsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := s.AddServer(Server{Name: "生产 web 1", Host: "dev-box"})
	p, err := s.Add(filepath.Join(dir, "proj"), "")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *Project) {
		p.Accounts = []Account{
			{ID: NewID(), Name: "前台", URL: "https://admin.example.com",
				Credentials: []Credential{
					{ID: NewID(), Account: "admin"},
					{ID: NewID(), Account: "ops"},
				},
				ServerID: srv.ID, Dir: "apps/admin"},
			{ID: NewID(), Name: "宝塔"},
		}
	})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	proj, ok := again.ByID(p.ID)
	if !ok || len(proj.Accounts) != 2 {
		t.Fatalf("账号未随文件恢复：%+v", proj)
	}
	first := proj.Accounts[0]
	if first.ID == "" || first.Name != "前台" || first.URL != "https://admin.example.com" ||
		first.Account != "" || first.ServerID != srv.ID || first.Dir != "apps/admin" {
		t.Errorf("第一个账号不一致：%+v", first)
	}
	if len(first.Credentials) != 2 || first.Credentials[0].Account != "admin" ||
		first.Credentials[1].Account != "ops" || first.Credentials[0].ID == "" {
		t.Errorf("凭据不一致：%+v", first.Credentials)
	}
	if second := proj.Accounts[1]; second.Name != "宝塔" || second.URL != "" || second.ServerID != "" {
		t.Errorf("第二个账号不一致：%+v", second)
	}
}

// TestAccountCredentialsRoundTrip 验证多条凭据（含备注与空账号的一条）随文档保存与恢复。
func TestAccountCredentialsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	p, err := s.Add(filepath.Join(dir, "proj"), "")
	if err != nil {
		t.Fatal(err)
	}
	creds := []Credential{
		{ID: NewID(), Account: "admin", Notes: "仅后台使用"},
		{ID: NewID()},
		{ID: NewID(), Account: "只读"},
	}
	s.Update(p.ID, func(p *Project) {
		p.Accounts = []Account{{ID: NewID(), Name: "前台", Credentials: creds}}
	})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	proj, _ := again.ByID(p.ID)
	got := proj.Accounts[0].Credentials
	if len(got) != 3 {
		t.Fatalf("凭据数量为 %d，期望 3：%+v", len(got), got)
	}
	for i, want := range creds {
		if got[i].ID != want.ID || got[i].Account != want.Account || got[i].Notes != want.Notes {
			t.Errorf("第 %d 条凭据不一致：%+v，期望 %+v", i+1, got[i], want)
		}
	}

	// 空备注不写出 notes 键
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Projects []struct {
			Accounts []struct {
				Credentials []map[string]any `json:"credentials"`
			} `json:"accounts"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	raw := doc.Projects[0].Accounts[0].Credentials
	if _, ok := raw[0]["notes"]; !ok {
		t.Errorf("有备注的凭据应写出 notes：%s", data)
	}
	if _, ok := raw[1]["notes"]; ok {
		t.Errorf("空备注不应写出 notes 键：%s", data)
	}
}

// TestAccountLegacyAccountMigrates 验证旧版单账号在装载时迁移成一条凭据（ID 沿用账号 ID），
// 且保存后文件里不再有账号级的 account 键。
func TestAccountLegacyAccountMigrates(t *testing.T) {
	dir := t.TempDir()
	legacy := `{"version":1,"settings":{"editor":"code"},"projects":[{"id":"p1","name":"旧项目","path":"/tmp/old",
		"accounts":[{"id":"a1","name":"前台","url":"https://admin.example.com","account":"admin"}]}]}`
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}

	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	proj, ok := s.ByID("p1")
	if !ok {
		t.Fatal("旧项目未随文件恢复")
	}
	acc := proj.Accounts[0]
	if acc.Account != "" {
		t.Errorf("旧字段应在装载后清空：%q", acc.Account)
	}
	if len(acc.Credentials) != 1 {
		t.Fatalf("应迁移出 1 条凭据：%+v", acc.Credentials)
	}
	if cred := acc.Credentials[0]; cred.ID != "a1" || cred.Account != "admin" {
		t.Errorf("迁移的凭据应沿用账号 ID 与账号：%+v", cred)
	}

	// 保存后为新结构：写出凭据列表，账号级的 account 键已被清空
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Projects []struct {
			Accounts []map[string]any `json:"accounts"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	raw := doc.Projects[0].Accounts[0]
	if _, ok := raw["account"]; ok {
		t.Errorf("账号级的 account 键应被清空：%s", data)
	}
	if _, ok := raw["credentials"]; !ok {
		t.Errorf("保存后应写出凭据列表：%s", data)
	}
}

// TestAccountOmitEmpty 验证账号的可空字段（域名 / 登录账号 / 服务器 / 子目录）不写出。
func TestAccountOmitEmpty(t *testing.T) {
	dir := t.TempDir()
	s, _ := Load(dir)
	p, err := s.Add(filepath.Join(dir, "proj"), "")
	if err != nil {
		t.Fatal(err)
	}
	s.Update(p.ID, func(p *Project) {
		// 一条空账号的凭据：credentials 键写出，但里面的 account 键应省略。
		p.Accounts = []Account{{ID: NewID(), Name: "宝塔", Credentials: []Credential{{ID: NewID()}}}}
	})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"accounts":`) || !strings.Contains(string(data), "宝塔") {
		t.Fatalf("账号应被写出：%s", data)
	}
	if !strings.Contains(string(data), `"credentials":`) {
		t.Fatalf("凭据列表应被写出：%s", data)
	}
	// 用「引号 + 冒号」精确匹配键名：容器键 accounts 不误伤 account。
	for _, key := range []string{`"url":`, `"account":`, `"serverId":`, `"dir":`} {
		if strings.Contains(string(data), key) {
			t.Errorf("账号的空字段不应写出 %s：%s", key, data)
		}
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
